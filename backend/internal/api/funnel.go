package api

import (
	"context"

	"github.com/gofiber/fiber/v2"
)

// Funil comercial: tags produzidas → distribuídas → ativadas → assinantes → ativos/cancelados,
// churn mensal dos últimos 12 meses e taxa de ativação por lote e por parceiro.
// partnerID != nil restringe tudo ao parceiro (tags do estoque dele e clientes de origem dele).
func (s *Server) funnel(ctx context.Context, partnerID *string) (fiber.Map, error) {
	var st [7]int64
	if err := s.DB.QueryRow(ctx, `
	WITH t AS (SELECT * FROM nfc_tags WHERE $1::uuid IS NULL OR partner_id=$1),
	     sb AS (SELECT * FROM subscriptions WHERE ($1::uuid IS NULL OR partner_id=$1) AND started_at IS NOT NULL)
	SELECT
	  (SELECT count(*) FROM t),
	  (SELECT count(*) FROM t WHERE partner_id IS NOT NULL OR status <> 'IN_STOCK'),
	  (SELECT count(*) FROM t WHERE activated_at IS NOT NULL),
	  (SELECT count(DISTINCT ta.owner_id) FROM tag_activations ta JOIN t ON t.id=ta.tag_id WHERE ta.action='ACTIVATED'),
	  (SELECT count(DISTINCT user_id) FROM sb),
	  (SELECT count(DISTINCT user_id) FROM sb WHERE status='AUTHORIZED'),
	  (SELECT count(DISTINCT user_id) FROM sb WHERE status='CANCELLED'
	     AND NOT EXISTS (SELECT 1 FROM subscriptions x WHERE x.user_id=sb.user_id AND x.status IN ('AUTHORIZED','PAUSED')))`,
		partnerID).Scan(&st[0], &st[1], &st[2], &st[3], &st[4], &st[5], &st[6]); err != nil {
		return nil, err
	}
	stages := []fiber.Map{
		{"key": "produced", "label": "Tags produzidas", "value": st[0]},
		{"key": "distributed", "label": "Distribuídas / vendidas", "value": st[1]},
		{"key": "activated", "label": "Ativadas", "value": st[2]},
		{"key": "customers", "label": "Tutores com tag ativada", "value": st[3]},
		{"key": "subscribers", "label": "Assinaram", "value": st[4]},
		{"key": "active", "label": "Assinantes ativos", "value": st[5]},
	}
	if partnerID != nil {
		stages = stages[1:] // o parceiro não vê a produção da fábrica
		stages[0]["label"] = "Tags recebidas"
	}

	churn, err := s.queryList(ctx, `
	WITH sb AS (SELECT * FROM subscriptions WHERE ($1::uuid IS NULL OR partner_id=$1) AND started_at IS NOT NULL
	              AND status IN ('AUTHORIZED','PAUSED','CANCELLED')),
	     m AS (SELECT generate_series(date_trunc('month', now()) - interval '11 months', date_trunc('month', now()), interval '1 month') AS start)
	SELECT to_char(m.start, 'YYYY-MM') AS period,
	  (SELECT count(*) FROM sb WHERE started_at < m.start AND (cancelled_at IS NULL OR cancelled_at >= m.start)) AS active_start,
	  (SELECT count(*) FROM sb WHERE started_at >= m.start AND started_at < m.start + interval '1 month') AS new,
	  (SELECT count(*) FROM sb WHERE cancelled_at >= m.start AND cancelled_at < m.start + interval '1 month') AS cancelled
	FROM m ORDER BY m.start`, partnerID)
	if err != nil {
		return nil, err
	}
	for _, r := range churn {
		a, c := toInt(r["active_start"]), toInt(r["cancelled"])
		if a > 0 {
			r["churn_percent"] = float64(c) * 100 / float64(a)
		} else {
			r["churn_percent"] = nil
		}
	}

	byBatch, err := s.queryList(ctx, `SELECT b.id, b.label, b.created_at, pa.name AS partner_name, count(t.id) AS tags,
	    count(t.activated_at) AS activated,
	    count(DISTINCT t.owner_id) FILTER (WHERE EXISTS (SELECT 1 FROM subscriptions x WHERE x.user_id=t.owner_id AND x.status='AUTHORIZED')) AS subscribers
	  FROM tag_batches b JOIN nfc_tags t ON t.batch_id=b.id LEFT JOIN partners pa ON pa.id=b.partner_id
	  WHERE $1::uuid IS NULL OR t.partner_id=$1
	  GROUP BY b.id, b.label, b.created_at, pa.name ORDER BY b.created_at DESC LIMIT 50`, partnerID)
	if err != nil {
		return nil, err
	}
	rate(byBatch, "activated", "tags", "activation_percent")

	out := fiber.Map{"stages": stages, "churn": churn, "by_batch": byBatch,
		"subscribers_cancelled": st[6], "subscribers_ever": st[4]}
	if st[4] > 0 {
		out["churn_total_percent"] = float64(st[6]) * 100 / float64(st[4])
	}
	if partnerID == nil {
		byPartner, err := s.queryList(ctx, `SELECT pa.id, pa.name, pa.city, pa.state,
		    (SELECT count(*) FROM nfc_tags t WHERE t.partner_id=pa.id) AS tags,
		    (SELECT count(*) FROM nfc_tags t WHERE t.partner_id=pa.id AND t.activated_at IS NOT NULL) AS activated,
		    (SELECT count(*) FROM users u WHERE u.origin_partner_id=pa.id AND u.deleted_at IS NULL) AS customers,
		    (SELECT count(DISTINCT user_id) FROM subscriptions s WHERE s.partner_id=pa.id AND s.started_at IS NOT NULL) AS subscribers,
		    (SELECT count(DISTINCT user_id) FROM subscriptions s WHERE s.partner_id=pa.id AND s.status='AUTHORIZED') AS active,
		    (SELECT count(DISTINCT user_id) FROM subscriptions s WHERE s.partner_id=pa.id AND s.status='CANCELLED' AND s.started_at IS NOT NULL
		       AND NOT EXISTS (SELECT 1 FROM subscriptions x WHERE x.user_id=s.user_id AND x.status IN ('AUTHORIZED','PAUSED'))) AS cancelled
		  FROM partners pa WHERE pa.deleted_at IS NULL ORDER BY active DESC, tags DESC LIMIT 100`)
		if err != nil {
			return nil, err
		}
		rate(byPartner, "activated", "tags", "activation_percent")
		rate(byPartner, "cancelled", "subscribers", "churn_percent")
		out["by_partner"] = byPartner
	}
	return out, nil
}

// rate grava em cada linha num*100/den (nil quando den = 0).
func rate(rows []map[string]any, num, den, key string) {
	for _, r := range rows {
		if d := toInt(r[den]); d > 0 {
			r[key] = float64(toInt(r[num])) * 100 / float64(d)
		} else {
			r[key] = nil
		}
	}
}

func (s *Server) adminFunnel(c *fiber.Ctx) error {
	out, err := s.funnel(c.UserContext(), nil)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) partnerFunnel(c *fiber.Ctx) error {
	p := pid(c)
	out, err := s.funnel(c.UserContext(), &p)
	if err != nil {
		return err
	}
	return c.JSON(out)
}
