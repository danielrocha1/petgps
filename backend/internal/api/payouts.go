package api

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
)

// Repasse de comissões: o admin fecha um mês (period AAAA-MM) e cada parceiro com comissões em aberto
// ganha um repasse com o extrato. Ao pagar, o admin anexa o comprovante e as comissões viram PAID.

// recomputePayoutSQL recalcula total e quantidade de um repasse em aberto (complete com a condição: po.id ...).
const recomputePayoutSQL = `UPDATE partner_payouts po SET
	total_cents = (SELECT COALESCE(sum(amount_cents),0) FROM partner_commissions WHERE payout_id=po.id AND status<>'CANCELLED'),
	commission_count = GREATEST(1, (SELECT count(*) FROM partner_commissions WHERE payout_id=po.id AND status<>'CANCELLED')),
	updated_at = now()
	WHERE po.status='OPEN' AND `

var periodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

const payoutCols = `po.id, po.partner_id, pa.name AS partner_name, pa.document AS partner_document, po.period, po.total_cents, po.commission_count,
	po.status, po.paid_at, po.paid_on::text AS paid_on, po.payment_reference, po.notes, po.receipt_name, (po.receipt_data IS NOT NULL) AS has_receipt, po.created_at`

// pendingByPeriod: comissões ainda fora de repasse (a receber), por parceiro e mês.
func (s *Server) pendingByPeriod(ctx context.Context, partnerID *string) ([]map[string]any, error) {
	return s.queryList(ctx, `SELECT pc.partner_id, pa.name AS partner_name, pc.period, count(*) AS commissions, sum(pc.amount_cents) AS amount_cents
		FROM partner_commissions pc JOIN partners pa ON pa.id=pc.partner_id
		WHERE pc.payout_id IS NULL AND pc.status IN ('PENDING','APPROVED') AND ($1::uuid IS NULL OR pc.partner_id=$1)
		GROUP BY pc.partner_id, pa.name, pc.period ORDER BY pc.period DESC, pa.name`, partnerID)
}

func (s *Server) listPayouts(c *fiber.Ctx, partnerID *string) error {
	ctx := c.UserContext()
	args := []any{partnerID}
	cond := []string{"($1::uuid IS NULL OR po.partner_id=$1)"}
	if per := c.Query("period"); periodRe.MatchString(per) {
		args = append(args, per)
		cond = append(cond, fmt.Sprintf("po.period=$%d", len(args)))
	}
	if st := c.Query("status"); st == "OPEN" || st == "PAID" || st == "CANCELLED" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("po.status=$%d", len(args)))
	} else {
		cond = append(cond, "po.status<>'CANCELLED'")
	}
	items, err := s.queryList(ctx, `SELECT `+payoutCols+` FROM partner_payouts po JOIN partners pa ON pa.id=po.partner_id
		WHERE `+strings.Join(cond, " AND ")+` ORDER BY po.period DESC, pa.name LIMIT 300`, args...)
	if err != nil {
		return err
	}
	pending, err := s.pendingByPeriod(ctx, partnerID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "pending": pending})
}

func (s *Server) adminPayouts(c *fiber.Ctx) error {
	var p *string
	if id := c.Query("partner_id"); uuidRe.MatchString(id) {
		p = &id
	}
	return s.listPayouts(c, p)
}

func (s *Server) partnerPayouts(c *fiber.Ctx) error {
	p := pid(c)
	return s.listPayouts(c, &p)
}

// loadPayout devolve o repasse e suas comissões; partnerID restringe ao parceiro (painel do parceiro).
func (s *Server) loadPayout(ctx context.Context, id string, partnerID *string) (map[string]any, error) {
	rows, err := s.queryList(ctx, `SELECT `+payoutCols+` FROM partner_payouts po JOIN partners pa ON pa.id=po.partner_id
		WHERE po.id=$1 AND ($2::uuid IS NULL OR po.partner_id=$2)`, id, partnerID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNotFound
	}
	po := rows[0]
	items, err := s.queryList(ctx, `SELECT pc.id, pc.created_at, ps.kind, ps.amount_cents AS sale_cents, pc.rate_percent::float8 AS rate_percent,
		pc.amount_cents, pc.status, u.name AS customer_name
		FROM partner_commissions pc JOIN partner_sales ps ON ps.id=pc.sale_id LEFT JOIN users u ON u.id=ps.customer_id
		WHERE pc.payout_id=$1 ORDER BY pc.created_at`, id)
	if err != nil {
		return nil, err
	}
	po["commissions"] = items
	return po, nil
}

func (s *Server) adminGetPayout(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	po, err := s.loadPayout(c.UserContext(), id, nil)
	if err != nil {
		return err
	}
	return c.JSON(po)
}

func (s *Server) partnerGetPayout(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	p := pid(c)
	po, err := s.loadPayout(c.UserContext(), id, &p)
	if err != nil {
		return err
	}
	return c.JSON(po)
}

// adminClosePeriod fecha um mês já encerrado: cria um repasse por parceiro com as comissões em aberto do mês.
func (s *Server) adminClosePeriod(c *fiber.Ctx) error {
	var r struct {
		Period    string  `json:"period"`
		PartnerID *string `json:"partner_id"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if !periodRe.MatchString(r.Period) {
		return apiErr(422, "validation", "mês inválido (use AAAA-MM)")
	}
	if r.Period >= s.Now().In(brTZ).Format("2006-01") {
		return apiErr(422, "period_open", "só é possível fechar meses que já terminaram")
	}
	if r.PartnerID != nil && !uuidRe.MatchString(*r.PartnerID) {
		return apiErr(422, "validation", "parceiro inválido")
	}
	ctx := c.UserContext()
	p := mustPrincipal(c)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT partner_id FROM partner_commissions
		WHERE period=$1 AND payout_id IS NULL AND status IN ('PENDING','APPROVED') AND ($2::uuid IS NULL OR partner_id=$2)
		GROUP BY partner_id`, r.Period, r.PartnerID)
	if err != nil {
		return err
	}
	var partners []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		partners = append(partners, id)
	}
	rows.Close()
	created := []string{}
	for _, partner := range partners {
		var poID string
		err := tx.QueryRow(ctx, `INSERT INTO partner_payouts(partner_id, period, total_cents, commission_count, created_by)
			SELECT $1, $2, COALESCE(sum(amount_cents),0), count(*), $3 FROM partner_commissions
			WHERE partner_id=$1 AND period=$2 AND payout_id IS NULL AND status IN ('PENDING','APPROVED')
			ON CONFLICT (partner_id, period) WHERE status <> 'CANCELLED' DO NOTHING RETURNING id`, partner, r.Period, p.UserID).Scan(&poID)
		if errors.Is(err, pgx.ErrNoRows) {
			// já existe repasse aberto/pago no mês: comissões que chegaram depois entram nele se ainda estiver aberto
			if err := tx.QueryRow(ctx, `SELECT id FROM partner_payouts WHERE partner_id=$1 AND period=$2 AND status='OPEN'`, partner, r.Period).Scan(&poID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue // repasse do mês já pago: as novas ficam para o admin decidir
				}
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE partner_commissions SET payout_id=$1, status='APPROVED', updated_at=now()
			WHERE partner_id=$2 AND period=$3 AND payout_id IS NULL AND status IN ('PENDING','APPROVED')`, poID, partner, r.Period); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE partner_payouts SET total_cents=(SELECT COALESCE(sum(amount_cents),0) FROM partner_commissions WHERE payout_id=$1 AND status<>'CANCELLED'),
			commission_count=(SELECT count(*) FROM partner_commissions WHERE payout_id=$1 AND status<>'CANCELLED'), updated_at=now() WHERE id=$1`, poID); err != nil {
			return err
		}
		created = append(created, poID)
	}
	s.audit(c, tx, "admin.payout_period_closed", "payout", "", map[string]any{"period": r.Period, "payouts": len(created)})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"period": r.Period, "payouts": created})
}

var allowedReceiptTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true, "image/webp": true}

// adminPayPayout registra o pagamento do repasse (multipart: paid_on, reference, notes, receipt opcional).
func (s *Server) adminPayPayout(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	paidOn := strings.TrimSpace(c.FormValue("paid_on"))
	ref := strings.TrimSpace(c.FormValue("reference"))
	notes := strings.TrimSpace(c.FormValue("notes"))
	v := newV()
	po := &paidOn
	v.date("paid_on", &po)
	if po == nil && v.fields["paid_on"] == "" {
		v.add("paid_on", "obrigatório")
	}
	v.str("reference", &ref, 0, 200)
	v.str("notes", &notes, 0, 1000)
	var data []byte
	var ct, name string
	if fh, err := c.FormFile("receipt"); err == nil {
		if fh.Size > 5*1024*1024 {
			v.add("receipt", "o comprovante deve ter no máximo 5 MB")
		} else if f, err := fh.Open(); err == nil {
			data, _ = io.ReadAll(io.LimitReader(f, 5*1024*1024+1))
			f.Close()
			ct = http.DetectContentType(data)
			if !allowedReceiptTypes[ct] || len(data) > 5*1024*1024 {
				v.add("receipt", "envie PDF, JPG, PNG ou WEBP")
			}
			name = sanitizeFilename(fh.Filename)
		}
	}
	if err := v.err(); err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var partnerID, period string
	var total int
	err = tx.QueryRow(ctx, `UPDATE partner_payouts SET status='PAID', paid_at=now(), paid_on=$2, payment_reference=$3, notes=$4,
		receipt_data=COALESCE($5, receipt_data), receipt_type=COALESCE($6, receipt_type), receipt_name=COALESCE($7, receipt_name), paid_by=$8, updated_at=now()
		WHERE id=$1 AND status='OPEN' RETURNING partner_id, period, total_cents`,
		id, *po, ref, notes, nilIfEmptyBytes(data), nilIfEmpty(ct), nilIfEmpty(name), mustPrincipal(c).UserID).Scan(&partnerID, &period, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		return apiErr(409, "invalid_state", "só repasses em aberto podem ser pagos")
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE partner_commissions SET status='PAID', paid_at=now(), updated_at=now() WHERE payout_id=$1 AND status IN ('PENDING','APPROVED')`, id); err != nil {
		return err
	}
	// avisa os administradores do parceiro
	rows, err := tx.Query(ctx, `SELECT u.id, u.email, u.name FROM partner_users pu JOIN users u ON u.id=pu.user_id
		WHERE pu.partner_id=$1 AND u.role='PARTNER_ADMIN' AND u.status='ACTIVE' AND u.deleted_at IS NULL`, partnerID)
	if err != nil {
		return err
	}
	type rcpt struct{ id, email, name string }
	var to []rcpt
	for rows.Next() {
		var r rcpt
		if err := rows.Scan(&r.id, &r.email, &r.name); err != nil {
			rows.Close()
			return err
		}
		to = append(to, r)
	}
	rows.Close()
	for _, r := range to {
		uid := r.id
		if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &uid, Channel: notify.Email, Template: "payout_paid", Recipient: r.email,
			DedupeKey: "payout_paid:" + id + ":" + uid, Payload: map[string]any{"name": r.name, "period": periodLabel(period), "amount": brl(total),
				"reference": ref, "panel_url": s.Cfg.PublicBaseURL + "/parceiro/repasses"}}); err != nil {
			return err
		}
	}
	s.audit(c, tx, "admin.payout_paid", "payout", id, map[string]any{"total_cents": total, "reference": ref})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.adminGetPayout(c)
}

func (s *Server) adminCancelPayout(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE partner_payouts SET status='CANCELLED', updated_at=now() WHERE id=$1 AND status='OPEN'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apiErr(409, "invalid_state", "só repasses em aberto podem ser desfeitos")
	}
	if _, err := tx.Exec(ctx, `UPDATE partner_commissions SET payout_id=NULL, updated_at=now() WHERE payout_id=$1`, id); err != nil {
		return err
	}
	s.audit(c, tx, "admin.payout_cancelled", "payout", id, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": id, "status": "CANCELLED"})
}

// ---------------------------------------------------------------- Extrato (CSV) e comprovante

func (s *Server) payoutStatement(c *fiber.Ctx, partnerID *string) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	po, err := s.loadPayout(c.UserContext(), id, partnerID)
	if err != nil {
		return err
	}
	period, _ := po["period"].(string)
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="petgps-repasse-%s.csv"`, period))
	w := csv.NewWriter(c.Response().BodyWriter())
	w.Comma = ';' // Excel em português abre direto
	_, _ = c.Response().BodyWriter().Write([]byte("ï»¿"))
	str := func(k string) string {
		switch v := po[k].(type) {
		case string:
			return v
		case *string:
			if v != nil {
				return *v
			}
		}
		return ""
	}
	_ = w.Write([]string{"Extrato de repasse PETGPS"})
	_ = w.Write([]string{"Parceiro", str("partner_name")})
	_ = w.Write([]string{"CNPJ/CPF", str("partner_document")})
	_ = w.Write([]string{"Mês de referência", periodLabel(period)})
	_ = w.Write([]string{"Situação", map[string]string{"OPEN": "A pagar", "PAID": "Pago", "CANCELLED": "Desfeito"}[str("status")]})
	_ = w.Write([]string{"Pago em", dateBR(str("paid_on"))})
	_ = w.Write([]string{"Referência do pagamento", str("payment_reference")})
	_ = w.Write(nil)
	_ = w.Write([]string{"Data", "Cliente", "Tipo", "Valor da venda", "Comissão (%)", "Valor da comissão", "Situação"})
	total := 0
	items, _ := po["commissions"].([]map[string]any)
	for _, it := range items {
		amount := toInt(it["amount_cents"])
		if it["status"] != "CANCELLED" {
			total += amount
		}
		created := ""
		if t, ok := it["created_at"].(interface{ Format(string) string }); ok {
			created = t.Format("02/01/2006")
		}
		cust, _ := it["customer_name"].(*string)
		name := ""
		if cust != nil {
			name = *cust
		}
		_ = w.Write([]string{created, name, map[string]string{"SETUP_FEE": "Adesão", "SUBSCRIPTION": "Mensalidade"}[fmt.Sprint(it["kind"])],
			brlPlain(toInt(it["sale_cents"])), strings.Replace(fmt.Sprintf("%.2f", it["rate_percent"]), ".", ",", 1), brlPlain(amount),
			map[string]string{"PENDING": "Pendente", "APPROVED": "Aprovada", "PAID": "Paga", "CANCELLED": "Cancelada"}[fmt.Sprint(it["status"])]})
	}
	_ = w.Write(nil)
	_ = w.Write([]string{"", "", "", "", "Total", brlPlain(total)})
	w.Flush()
	return w.Error()
}

func (s *Server) adminPayoutStatement(c *fiber.Ctx) error { return s.payoutStatement(c, nil) }
func (s *Server) partnerPayoutStatement(c *fiber.Ctx) error {
	p := pid(c)
	return s.payoutStatement(c, &p)
}

func (s *Server) payoutReceipt(c *fiber.Ctx, partnerID *string) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var data []byte
	var ct, name *string
	if err := s.DB.QueryRow(c.UserContext(), `SELECT receipt_data, receipt_type, receipt_name FROM partner_payouts
		WHERE id=$1 AND ($2::uuid IS NULL OR partner_id=$2) AND receipt_data IS NOT NULL`, id, partnerID).Scan(&data, &ct, &name); err != nil {
		return notFoundIf(err)
	}
	c.Set("Content-Type", *ct)
	c.Set("Cache-Control", "private, no-store")
	fn := "comprovante"
	if name != nil && *name != "" {
		fn = *name
	}
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fn))
	return c.Send(data)
}

func (s *Server) adminPayoutReceipt(c *fiber.Ctx) error { return s.payoutReceipt(c, nil) }
func (s *Server) partnerPayoutReceipt(c *fiber.Ctx) error {
	p := pid(c)
	return s.payoutReceipt(c, &p)
}

// ---------------------------------------------------------------- utilitários

var monthsPT = []string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

func periodLabel(p string) string {
	if !periodRe.MatchString(p) {
		return p
	}
	m := int(p[5]-'0')*10 + int(p[6]-'0')
	return monthsPT[m-1] + "/" + p[:4]
}

func dateBR(iso string) string {
	if len(iso) < 10 {
		return iso
	}
	return iso[8:10] + "/" + iso[5:7] + "/" + iso[:4]
}

func brlPlain(cents int) string { return strings.TrimPrefix(brl(cents), "R$ ") }

var unsafeFilename = regexp.MustCompile(`[^\p{L}\p{N}._ -]`)

func sanitizeFilename(n string) string {
	n = unsafeFilename.ReplaceAllString(n, "_")
	if len(n) > 100 {
		n = n[len(n)-100:]
	}
	return n
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nilIfEmptyBytes(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}
