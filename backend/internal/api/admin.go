package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"petgps/internal/security"
)

// ---------------------------------------------------------------- Dashboard

func (s *Server) adminDashboard(c *fiber.Ctx) error {
	ctx := c.UserContext()
	days := c.QueryInt("days", 30)
	if days < 7 || days > 365 {
		days = 30
	}
	m := map[string]int64{}
	q := `SELECT
	 (SELECT count(*) FROM users WHERE deleted_at IS NULL AND role='CUSTOMER'),
	 (SELECT count(*) FROM pets WHERE deleted_at IS NULL),
	 (SELECT count(*) FROM pets WHERE deleted_at IS NULL AND status<>'INACTIVE'),
	 (SELECT count(*) FROM nfc_tags),
	 (SELECT count(*) FROM nfc_tags WHERE status='ACTIVE'),
	 (SELECT count(*) FROM nfc_tags WHERE status IN ('IN_STOCK','AVAILABLE')),
	 (SELECT count(*) FROM subscriptions WHERE status='AUTHORIZED'),
	 (SELECT count(*) FROM subscriptions WHERE status='CANCELLED'),
	 (SELECT count(*) FROM subscriptions WHERE status='PENDING'),
	 (SELECT count(*) FROM payments WHERE status IN ('PENDING','IN_PROCESS')),
	 (SELECT count(*) FROM payments WHERE status='REJECTED' AND created_at > now()-interval '30 days'),
	 (SELECT count(*) FROM scan_events),
	 (SELECT count(*) FROM scan_events WHERE created_at > now()-interval '30 days'),
	 (SELECT count(*) FROM location_events),
	 (SELECT count(*) FROM partners WHERE status='ACTIVE' AND deleted_at IS NULL),
	 (SELECT count(*) FROM pets WHERE status='LOST' AND deleted_at IS NULL),
	 (SELECT COALESCE(sum(CASE WHEN billing_frequency_type='days' THEN amount_cents*30.0/billing_frequency ELSE amount_cents*1.0/billing_frequency END),0)::bigint
	    FROM subscriptions WHERE status='AUTHORIZED'),
	 (SELECT COALESCE(sum(amount_cents),0) FROM payments WHERE status='APPROVED' AND paid_at >= date_trunc('month', now())),
	 (SELECT count(*) FROM notification_logs WHERE status='FAILED' AND created_at > now()-interval '7 days'),
	 (SELECT count(*) FROM payment_events WHERE status='FAILED'),
	 (SELECT count(*) FROM subscriptions WHERE status='PENDING' AND created_at < now()-interval '2 days'),
	 (SELECT count(*) FROM scan_events WHERE suspicious AND created_at > now()-interval '7 days')`
	keys := []string{"customers", "pets", "pets_active", "tags_total", "tags_active", "tags_available", "subscriptions_active", "subscriptions_cancelled",
		"subscriptions_pending", "payments_pending", "payments_rejected_30d", "scans_total", "scans_30d", "locations_total",
		"partners_active", "pets_lost", "mrr_cents", "revenue_month_cents", "notifications_failed_7d", "payment_events_failed",
		"subscriptions_pending_stale", "scans_suspicious_7d"}
	vals := make([]int64, len(keys))
	ptrs := make([]any, len(keys))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := s.DB.QueryRow(ctx, q).Scan(ptrs...); err != nil {
		return err
	}
	for i, k := range keys {
		m[k] = vals[i]
	}
	m["arr_cents"] = m["mrr_cents"] * 12

	// período atual vs. período anterior de mesmo tamanho
	period := map[string]map[string]int64{}
	var cur, prev [6]int64
	pq := `SELECT
	 (SELECT COALESCE(sum(amount_cents),0) FROM payments WHERE status='APPROVED' AND paid_at >= $1 AND paid_at < $2),
	 (SELECT count(*) FROM users WHERE role='CUSTOMER' AND created_at >= $1 AND created_at < $2),
	 (SELECT count(*) FROM tag_activations WHERE action='ACTIVATED' AND created_at >= $1 AND created_at < $2),
	 (SELECT count(*) FROM subscriptions WHERE started_at >= $1 AND started_at < $2),
	 (SELECT count(*) FROM scan_events WHERE created_at >= $1 AND created_at < $2),
	 (SELECT count(*) FROM location_events WHERE created_at >= $1 AND created_at < $2)`
	// mesmo início das séries diárias (meia-noite), para os totais baterem com os gráficos
	now := s.Now()
	var from time.Time
	if err := s.DB.QueryRow(ctx, `SELECT date_trunc('day', now()) - make_interval(days => $1 - 1)`, days).Scan(&from); err != nil {
		return err
	}
	if err := s.DB.QueryRow(ctx, pq, from, now).Scan(&cur[0], &cur[1], &cur[2], &cur[3], &cur[4], &cur[5]); err != nil {
		return err
	}
	if err := s.DB.QueryRow(ctx, pq, from.AddDate(0, 0, -days), from).Scan(&prev[0], &prev[1], &prev[2], &prev[3], &prev[4], &prev[5]); err != nil {
		return err
	}
	for i, k := range []string{"revenue_cents", "signups", "activations", "new_subscriptions", "scans", "locations"} {
		period[k] = map[string]int64{"current": cur[i], "previous": prev[i]}
	}

	// séries diárias reais
	series, err := s.queryList(ctx, `SELECT d::date AS day,
		(SELECT count(*) FROM scan_events WHERE created_at >= d AND created_at < d + interval '1 day') AS scans,
		(SELECT count(*) FROM location_events WHERE created_at >= d AND created_at < d + interval '1 day') AS locations,
		(SELECT count(*) FROM users WHERE role='CUSTOMER' AND created_at >= d AND created_at < d + interval '1 day') AS signups,
		(SELECT count(*) FROM tag_activations WHERE action='ACTIVATED' AND created_at >= d AND created_at < d + interval '1 day') AS activations,
		(SELECT COALESCE(sum(amount_cents),0) FROM payments WHERE status='APPROVED' AND paid_at >= d AND paid_at < d + interval '1 day') AS revenue_cents,
		(SELECT count(*) FROM subscriptions WHERE started_at < d + interval '1 day'
		   AND status IN ('AUTHORIZED','PAUSED','CANCELLED') AND (cancelled_at IS NULL OR cancelled_at >= d + interval '1 day')) AS subscribers
		FROM generate_series(date_trunc('day', now()) - make_interval(days => $1 - 1), date_trunc('day', now()), interval '1 day') d ORDER BY d`, days)
	if err != nil {
		return err
	}
	byPlan, err := s.queryList(ctx, `SELECT sp.name, count(*) AS active,
		COALESCE(sum(CASE WHEN s.billing_frequency_type='days' THEN s.amount_cents*30.0/s.billing_frequency ELSE s.amount_cents*1.0/s.billing_frequency END),0)::bigint AS mrr_cents
		FROM subscriptions s JOIN subscription_plans sp ON sp.id=s.plan_id
		WHERE s.status='AUTHORIZED' GROUP BY sp.name ORDER BY active DESC`)
	if err != nil {
		return err
	}
	topPartners, err := s.queryList(ctx, `SELECT p.id, p.name, p.city, p.state,
		(SELECT count(*) FROM users u WHERE u.origin_partner_id=p.id AND u.deleted_at IS NULL) AS customers,
		(SELECT count(*) FROM nfc_tags t WHERE t.partner_id=p.id AND t.status='ACTIVE') AS tags_active,
		(SELECT count(*) FROM nfc_tags t WHERE t.partner_id=p.id AND t.status='AVAILABLE') AS tags_available,
		(SELECT COALESCE(sum(amount_cents),0) FROM partner_sales ps WHERE ps.partner_id=p.id AND ps.created_at >= $1) AS sales_cents
		FROM partners p WHERE p.deleted_at IS NULL AND p.status='ACTIVE' ORDER BY sales_cents DESC, customers DESC LIMIT 6`, from)
	if err != nil {
		return err
	}
	recentScans, err := s.queryList(ctx, `SELECT se.id, se.created_at, se.source, se.location_status, se.suspicious, p.name AS pet_name, t.public_code
		FROM scan_events se JOIN nfc_tags t ON t.id=se.tag_id LEFT JOIN pets p ON p.id=se.pet_id ORDER BY se.created_at DESC LIMIT 6`)
	if err != nil {
		return err
	}
	for _, it := range recentScans {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		delete(it, "public_code")
	}
	recentSubs, err := s.queryList(ctx, `SELECT s.id, s.status, s.amount_cents, s.created_at, u.name AS customer_name, sp.name AS plan_name
		FROM subscriptions s JOIN users u ON u.id=s.user_id JOIN subscription_plans sp ON sp.id=s.plan_id ORDER BY s.created_at DESC LIMIT 6`)
	if err != nil {
		return err
	}
	activity, err := s.queryList(ctx, `SELECT a.id, a.created_at, a.action, a.entity_type, u.name AS actor_name
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id ORDER BY a.id DESC LIMIT 8`)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"days": days, "metrics": m, "period": period, "daily": series, "subscriptions_by_plan": byPlan,
		"top_partners": topPartners, "recent_scans": recentScans, "recent_subscriptions": recentSubs, "recent_activity": activity})
}

// ---------------------------------------------------------------- Usuários / animais

func (s *Server) adminUsers(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"u.deleted_at IS NULL"}
	if r := c.Query("role"); r != "" {
		args = append(args, r)
		cond = append(cond, fmt.Sprintf("u.role=$%d", len(args)))
	}
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond = append(cond, fmt.Sprintf("(u.name ILIKE $%d OR u.email ILIKE $%[1]d)", len(args)))
	}
	w := strings.Join(cond, " AND ")
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users u WHERE `+w, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT u.id, u.name, u.email, u.phone, u.role, u.status, u.created_at,
		u.email_verified_at IS NOT NULL AS email_verified, op.name AS origin_partner, pp.name AS staff_partner,
		(SELECT count(*) FROM pets p WHERE p.owner_id=u.id AND p.deleted_at IS NULL) AS pets
		FROM users u LEFT JOIN partners op ON op.id=u.origin_partner_id
		LEFT JOIN partner_users pu ON pu.user_id=u.id LEFT JOIN partners pp ON pp.id=pu.partner_id
		WHERE %s ORDER BY u.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return listResponse(c, items, total, pg)
}

func (s *Server) adminUpdateUser(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var r struct {
		Role   *string `json:"role"`
		Status *string `json:"status"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if id == p.UserID {
		return apiErr(422, "validation", "você não pode alterar o próprio papel/status")
	}
	ctx := c.UserContext()
	var curRole string
	if err := s.DB.QueryRow(ctx, `SELECT role FROM users WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&curRole); err != nil {
		return notFoundIf(err)
	}
	isAdminRole := func(r string) bool { return r == "SUPER_ADMIN" || r == "ADMIN" }
	if r.Role != nil {
		v := newV()
		v.oneOf("role", *r.Role, "SUPER_ADMIN", "ADMIN", "CUSTOMER")
		if err := v.err(); err != nil {
			return err // papéis de parceiro são atribuídos pelo cadastro de equipe do parceiro
		}
		if (isAdminRole(*r.Role) || isAdminRole(curRole)) && !p.Can("admin.roles") {
			return errForbidden
		}
	}
	if isAdminRole(curRole) && !p.Can("admin.roles") {
		return errForbidden
	}
	if r.Status != nil {
		v := newV()
		v.oneOf("status", *r.Status, "ACTIVE", "DISABLED")
		if err := v.err(); err != nil {
			return err
		}
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET role=COALESCE($2, role), status=COALESCE($3, status), updated_at=now() WHERE id=$1`, id, r.Role, r.Status); err != nil {
		return err
	}
	if (r.Status != nil && *r.Status == "DISABLED") || r.Role != nil {
		_, _ = s.DB.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
	}
	s.audit(c, nil, "admin.user_updated", "user", id, map[string]any{"role": r.Role, "status": r.Status})
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) adminPets(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"p.deleted_at IS NULL"}
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("p.status=$%d", len(args)))
	}
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond = append(cond, fmt.Sprintf("(p.name ILIKE $%d OR u.email ILIKE $%[1]d)", len(args)))
	}
	w := strings.Join(cond, " AND ")
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM pets p JOIN users u ON u.id=p.owner_id WHERE `+w, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT p.id, p.name, p.species, p.breed, p.sex, p.status, p.lost_since, CASE WHEN p.status='LOST' THEN p.lost_report END AS lost_report, p.photo_key, p.created_at, u.name AS owner_name, u.email AS owner_email,
		pa.name AS partner_name, (SELECT count(*) FROM nfc_tags t WHERE t.pet_id=p.id AND t.status='ACTIVE') AS active_tags
		FROM pets p JOIN users u ON u.id=p.owner_id LEFT JOIN partners pa ON pa.id=p.partner_id
		WHERE %s ORDER BY p.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	s.attachPhotos(items, "photo_key", "photo_url")
	return listResponse(c, items, total, pg)
}

// ---------------------------------------------------------------- Leituras (sem coordenadas individuais)

func (s *Server) adminScans(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"true"}
	if st := c.Query("location_status"); st != "" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("se.location_status=$%d", len(args)))
	}
	if c.Query("suspicious") == "1" {
		cond = append(cond, "se.suspicious")
	}
	w := strings.Join(cond, " AND ")
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM scan_events se WHERE `+w, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT se.id, se.created_at, se.source, se.location_status, se.suspicious, t.public_code,
		p.name AS pet_name, EXISTS(SELECT 1 FROM location_events l WHERE l.scan_event_id=se.id) AS has_location
		FROM scan_events se JOIN nfc_tags t ON t.id=se.tag_id LEFT JOIN pets p ON p.id=se.pet_id
		WHERE %s ORDER BY se.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	for _, it := range items {
		code, _ := it["public_code"].(string)
		it["display_code"] = security.FormatPublicCode(code)
		delete(it, "public_code")
	}
	return listResponse(c, items, total, pg)
}

// adminScanGrid: mapa de ocorrências agregado em células de ~1 km (2 casas decimais), sem pontos individuais.
func (s *Server) adminScanGrid(c *fiber.Ctx) error {
	days := c.QueryInt("days", 90)
	if days < 1 || days > 365 {
		days = 90
	}
	items, err := s.queryList(c.UserContext(), `SELECT round(latitude::numeric, 2)::float8 AS lat, round(longitude::numeric, 2)::float8 AS lng, count(*) AS count
		FROM location_events WHERE created_at > now() - make_interval(days => $1) GROUP BY 1,2 HAVING count(*) >= 1 ORDER BY count DESC LIMIT 2000`, days)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "cell": "~1km", "days": days})
}

// ---------------------------------------------------------------- Assinaturas e financeiro

func (s *Server) adminSubscriptions(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"true"}
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("s.status=$%d", len(args)))
	}
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond = append(cond, fmt.Sprintf("(u.email ILIKE $%d OR u.name ILIKE $%[1]d)", len(args)))
	}
	w := strings.Join(cond, " AND ")
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM subscriptions s JOIN users u ON u.id=s.user_id WHERE `+w, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT s.id, s.status, s.amount_cents, s.billing_frequency, s.billing_frequency_type, s.commitment_months,
		s.started_at, s.next_billing_at, s.cancelled_at, s.created_at, s.mp_preapproval_id, s.setup_fee_paid_at,
		u.name AS customer_name, u.email AS customer_email, sp.name AS plan_name, pa.name AS partner_name
		FROM subscriptions s JOIN users u ON u.id=s.user_id JOIN subscription_plans sp ON sp.id=s.plan_id LEFT JOIN partners pa ON pa.id=s.partner_id
		WHERE %s ORDER BY s.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return listResponse(c, items, total, pg)
}

func (s *Server) adminRefreshSubscription(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	var mpID *string
	if err := s.DB.QueryRow(c.UserContext(), `SELECT mp_preapproval_id FROM subscriptions WHERE id=$1`, id).Scan(&mpID); err != nil {
		return notFoundIf(err)
	}
	if mpID == nil {
		return apiErr(409, "no_mp", "assinatura sem vínculo no Mercado Pago")
	}
	pre, err := s.MP.GetPreapproval(c.UserContext(), *mpID)
	if err != nil {
		return apiErr(502, "mp_error", err.Error())
	}
	if err := s.syncSubscription(c.UserContext(), pre); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"status": pre.Status})
}

func (s *Server) adminPayments(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"true"}
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("p.status=$%d", len(args)))
	}
	w := strings.Join(cond, " AND ")
	var total int64
	var sumApproved int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*), COALESCE(sum(amount_cents) FILTER (WHERE status='APPROVED'),0) FROM payments p WHERE `+w, args...).Scan(&total, &sumApproved); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT p.id, p.kind, p.status, p.status_detail, p.amount_cents, p.provider_payment_id, p.paid_at, p.created_at,
		u.email AS customer_email FROM payments p LEFT JOIN users u ON u.id=p.user_id
		WHERE %s ORDER BY p.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "approved_sum_cents": sumApproved, "limit": pg.Limit, "offset": pg.Offset})
}

func (s *Server) adminPaymentEvents(c *fiber.Ctx) error {
	pg := pageOf(c)
	items, err := s.queryList(c.UserContext(), `SELECT id, topic, action, resource_id, signature_valid, status, attempts, process_error, received_at, processed_at
		FROM payment_events ORDER BY received_at DESC LIMIT $1 OFFSET $2`, pg.Limit, pg.Offset)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

// ---------------------------------------------------------------- Parceiros e comissões

type partnerIn struct {
	Name                       string  `json:"name"`
	LegalName                  *string `json:"legal_name"`
	Document                   *string `json:"document"`
	Kind                       string  `json:"kind"`
	Email                      string  `json:"email"`
	Phone                      *string `json:"phone"`
	City                       *string `json:"city"`
	State                      *string `json:"state"`
	ReferralCode               string  `json:"referral_code"`
	CommissionSetupPercent     float64 `json:"commission_setup_percent"`
	CommissionRecurringPercent float64 `json:"commission_recurring_percent"`
	CommissionRecurringMonths  int     `json:"commission_recurring_months"`
	Status                     string  `json:"status"`
}

func (in *partnerIn) validate() error {
	v := newV()
	v.str("name", &in.Name, 2, 120)
	v.optStr("legal_name", &in.LegalName, 160)
	v.optStr("document", &in.Document, 20)
	if in.Kind == "" {
		in.Kind = "CLINIC"
	}
	v.oneOf("kind", in.Kind, "CLINIC", "PETSHOP", "HOSPITAL", "REPRESENTATIVE")
	v.email("email", &in.Email)
	v.phone("phone", &in.Phone)
	v.optStr("city", &in.City, 80)
	v.optStr("state", &in.State, 2)
	if in.State != nil {
		u := strings.ToUpper(*in.State)
		in.State = &u
	}
	in.ReferralCode = strings.ToUpper(strings.TrimSpace(in.ReferralCode))
	if in.ReferralCode == "" {
		tok, _ := security.NewToken()
		in.ReferralCode = strings.ToUpper(strings.NewReplacer("-", "", "_", "").Replace(tok))[:8]
	}
	if len(in.ReferralCode) < 4 || len(in.ReferralCode) > 16 || strings.Trim(in.ReferralCode, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		v.add("referral_code", "4 a 16 letras/números")
	}
	for f, p := range map[string]float64{"commission_setup_percent": in.CommissionSetupPercent, "commission_recurring_percent": in.CommissionRecurringPercent} {
		if p < 0 || p > 100 {
			v.add(f, "entre 0 e 100")
		}
	}
	if in.CommissionRecurringMonths < 0 || in.CommissionRecurringMonths > 120 {
		v.add("commission_recurring_months", "entre 0 e 120")
	}
	if in.Status == "" {
		in.Status = "ACTIVE"
	}
	v.oneOf("status", in.Status, "ACTIVE", "SUSPENDED", "INACTIVE")
	return v.err()
}

func (s *Server) adminPartners(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := "p.deleted_at IS NULL"
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond += " AND (p.name ILIKE $1 OR p.referral_code ILIKE $1 OR p.city ILIKE $1)"
	}
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM partners p WHERE `+cond, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT p.id, p.name, p.legal_name, p.document, p.kind, p.email, p.phone, p.city, p.state, p.referral_code,
		p.commission_setup_percent::float8, p.commission_recurring_percent::float8, p.commission_recurring_months, p.status, p.created_at,
		(SELECT count(*) FROM users u WHERE u.origin_partner_id=p.id) AS customers,
		(SELECT count(*) FROM nfc_tags t WHERE t.partner_id=p.id AND t.status='AVAILABLE') AS tags_available,
		(SELECT count(*) FROM nfc_tags t WHERE t.partner_id=p.id AND t.status='ACTIVE') AS tags_active
		FROM partners p WHERE %s ORDER BY p.created_at DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return listResponse(c, items, total, pg)
}

func (s *Server) adminCreatePartner(c *fiber.Ctx) error {
	var in partnerIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var id string
	err := s.DB.QueryRow(c.UserContext(), `INSERT INTO partners(name, legal_name, document, kind, email, phone, city, state, referral_code,
		commission_setup_percent, commission_recurring_percent, commission_recurring_months, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
		in.Name, in.LegalName, in.Document, in.Kind, in.Email, in.Phone, in.City, in.State, in.ReferralCode,
		in.CommissionSetupPercent, in.CommissionRecurringPercent, in.CommissionRecurringMonths, in.Status).Scan(&id)
	if isUniqueViolation(err, "") {
		return &APIError{Status: 409, Code: "duplicate", Message: "código de indicação já em uso", Fields: map[string]string{"referral_code": "em uso"}}
	}
	if err != nil {
		return err
	}
	s.audit(c, nil, "admin.partner_created", "partner", id, nil)
	return c.Status(201).JSON(fiber.Map{"id": id, "referral_code": in.ReferralCode})
}

func (s *Server) adminUpdatePartner(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in partnerIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE partners SET name=$2, legal_name=$3, document=$4, kind=$5, email=$6, phone=$7, city=$8, state=$9,
		referral_code=$10, commission_setup_percent=$11, commission_recurring_percent=$12, commission_recurring_months=$13, status=$14, updated_at=now()
		WHERE id=$1 AND deleted_at IS NULL`,
		id, in.Name, in.LegalName, in.Document, in.Kind, in.Email, in.Phone, in.City, in.State, in.ReferralCode,
		in.CommissionSetupPercent, in.CommissionRecurringPercent, in.CommissionRecurringMonths, in.Status)
	if isUniqueViolation(err, "") {
		return &APIError{Status: 409, Code: "duplicate", Message: "código de indicação já em uso"}
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	s.audit(c, nil, "admin.partner_updated", "partner", id, map[string]any{"commission_setup": in.CommissionSetupPercent, "commission_recurring": in.CommissionRecurringPercent, "status": in.Status})
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) adminCreatePartnerUser(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var ok bool
	if err := s.DB.QueryRow(c.UserContext(), `SELECT true FROM partners WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&ok); err != nil {
		return notFoundIf(err)
	}
	return s.createPartnerUser(c, id)
}

func (s *Server) adminCommissions(c *fiber.Ctx) error {
	pg := pageOf(c)
	ctx := c.UserContext()
	args := []any{}
	cond := []string{"true"}
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond = append(cond, fmt.Sprintf("pc.status=$%d", len(args)))
	}
	if pid := c.Query("partner_id"); uuidRe.MatchString(pid) {
		args = append(args, pid)
		cond = append(cond, fmt.Sprintf("pc.partner_id=$%d", len(args)))
	}
	if per := c.Query("period"); len(per) == 7 {
		args = append(args, per)
		cond = append(cond, fmt.Sprintf("pc.period=$%d", len(args)))
	}
	w := strings.Join(cond, " AND ")
	var total, sum int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*), COALESCE(sum(amount_cents),0) FROM partner_commissions pc WHERE `+w, args...).Scan(&total, &sum); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT pc.id, pc.period, pc.status, pc.rate_percent::float8, pc.amount_cents, pc.created_at, pc.paid_at,
		pa.name AS partner_name, ps.kind, ps.amount_cents AS sale_cents
		FROM partner_commissions pc JOIN partners pa ON pa.id=pc.partner_id JOIN partner_sales ps ON ps.id=pc.sale_id
		WHERE %s ORDER BY pc.created_at DESC LIMIT $%d OFFSET $%d`, w, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "total": total, "sum_cents": sum, "limit": pg.Limit, "offset": pg.Offset})
}

func (s *Server) adminSetCommissionStatus(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var r struct {
		Status string `json:"status"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	from := map[string][]string{"APPROVED": {"PENDING"}, "PAID": {"APPROVED"}, "CANCELLED": {"PENDING", "APPROVED"}}[r.Status]
	if from == nil {
		return apiErr(422, "validation", "status inválido")
	}
	// comissões dentro de um repasse mudam pelo repasse (pagar/desfazer), não individualmente
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE partner_commissions SET status=$2, paid_at = CASE WHEN $2='PAID' THEN now() ELSE paid_at END, updated_at=now()
		WHERE id=$1 AND status = ANY($3) AND (payout_id IS NULL OR $2='CANCELLED')`, id, r.Status, from)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apiErr(409, "invalid_state", "transição não permitida")
	}
	if _, err := s.DB.Exec(c.UserContext(), recomputePayoutSQL+`po.id = (SELECT payout_id FROM partner_commissions WHERE id=$1)`, id); err != nil {
		return err
	}
	s.audit(c, nil, "admin.commission_status", "commission", id, map[string]any{"status": r.Status})
	return c.JSON(fiber.Map{"id": id, "status": r.Status})
}

// ---------------------------------------------------------------- Notificações, auditoria, configurações

func (s *Server) adminNotifications(c *fiber.Ctx) error {
	pg := pageOf(c)
	args := []any{}
	cond := "true"
	if st := c.Query("status"); st != "" {
		args = append(args, st)
		cond = "status=$1"
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(c.UserContext(), fmt.Sprintf(`SELECT id, channel, template, status, attempts, last_error, created_at, sent_at, next_attempt_at
		FROM notification_logs WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) adminRetryNotification(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE notification_logs SET status='PENDING', attempts=0, next_attempt_at=now(), updated_at=now()
		WHERE id=$1 AND status='FAILED'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apiErr(409, "invalid_state", "só notificações com falha podem ser reenviadas")
	}
	s.audit(c, nil, "admin.notification_retry", "notification", id, nil)
	return c.JSON(fiber.Map{"id": id, "status": "PENDING"})
}

func (s *Server) adminAudit(c *fiber.Ctx) error {
	pg := pageOf(c)
	args := []any{}
	cond := "true"
	if pg.Q != "" {
		args = append(args, likeQ(pg.Q))
		cond = "(a.action ILIKE $1 OR a.entity_type ILIKE $1 OR a.entity_id ILIKE $1)"
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(c.UserContext(), fmt.Sprintf(`SELECT a.id, a.created_at, a.action, a.entity_type, a.entity_id, a.actor_role, u.email AS actor_email, a.metadata
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id WHERE %s ORDER BY a.id DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) adminGetSettings(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT key, value, updated_at FROM app_settings WHERE key <> 'vapid_keys' ORDER BY key`)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "integrations": fiber.Map{
		"mercadopago": s.MP.Configured(), "email_smtp": s.Cfg.SMTPHost != "",
		"whatsapp": s.whatsAppConfigured(), "storage": s.Cfg.StorageDriver,
	}})
}

func (s *Server) adminPutSetting(c *fiber.Ctx) error {
	key := c.Params("key")
	type schema = map[string]string // campo → tipo
	schemas := map[string]schema{
		"retention":       {"location_days": "int", "scan_ip_hash_days": "int", "notification_log_days": "int"},
		"billing":         {"require_subscription_for_alerts": "bool"},
		"policy_versions": {"terms": "string", "privacy": "string", "location": "string"},
		"referrals":       {"auto_apply": "bool"},
		"reminders":       {"subscribe_daily": "bool"},
	}
	sc, ok := schemas[key]
	if !ok {
		return errNotFound
	}
	var raw map[string]any
	if err := json.Unmarshal(c.Body(), &raw); err != nil {
		return apiErr(400, "bad_json", "JSON inválido")
	}
	for k, v := range raw {
		typ, ok := sc[k]
		if !ok {
			return apiErr(422, "validation", "campo desconhecido: "+k)
		}
		switch typ {
		case "int":
			f, ok := v.(float64)
			if !ok || f < 1 || f > 3650 || f != float64(int(f)) {
				return apiErr(422, "validation", k+": inteiro entre 1 e 3650")
			}
		case "bool":
			if _, ok := v.(bool); !ok {
				return apiErr(422, "validation", k+": booleano")
			}
		case "string":
			if sv, ok := v.(string); !ok || len(sv) < 1 || len(sv) > 40 {
				return apiErr(422, "validation", k+": texto")
			}
		}
	}
	if len(raw) != len(sc) {
		return apiErr(422, "validation", "informe todos os campos")
	}
	p := mustPrincipal(c)
	if _, err := s.DB.Exec(c.UserContext(), `INSERT INTO app_settings(key, value, updated_by) VALUES ($1,$2,$3)
		ON CONFLICT (key) DO UPDATE SET value=$2, updated_by=$3, updated_at=now()`, key, raw, p.UserID); err != nil {
		return err
	}
	s.audit(c, nil, "admin.setting_updated", "setting", key, raw)
	return c.JSON(fiber.Map{"key": key, "value": raw})
}

// ---------------------------------------------------------------- Exportação CSV

var exports = map[string]struct {
	perm string
	sql  string
}{
	"users":         {"admin.users", `SELECT u.id, u.name, u.email, u.phone, u.role, u.status, u.created_at, p.name AS origin_partner FROM users u LEFT JOIN partners p ON p.id=u.origin_partner_id WHERE u.deleted_at IS NULL ORDER BY u.created_at`},
	"pets":          {"admin.pets", `SELECT p.id, p.name, p.species, p.breed, p.status, p.created_at, u.email AS owner_email FROM pets p JOIN users u ON u.id=p.owner_id WHERE p.deleted_at IS NULL ORDER BY p.created_at`},
	"tags":          {"admin.tags", `SELECT t.serial, t.public_code, t.status, t.activated_at, pa.name AS partner, t.created_at FROM nfc_tags t LEFT JOIN partners pa ON pa.id=t.partner_id ORDER BY t.serial`},
	"subscriptions": {"admin.subscriptions", `SELECT s.id, u.email, sp.name AS plan, s.status, s.amount_cents, s.started_at, s.cancelled_at, s.created_at FROM subscriptions s JOIN users u ON u.id=s.user_id JOIN subscription_plans sp ON sp.id=s.plan_id ORDER BY s.created_at`},
	"payments":      {"admin.finance", `SELECT p.id, u.email, p.kind, p.status, p.amount_cents, p.provider_payment_id, p.paid_at, p.created_at FROM payments p LEFT JOIN users u ON u.id=p.user_id ORDER BY p.created_at`},
	"partners":      {"admin.partners", `SELECT id, name, document, kind, email, phone, city, state, referral_code, commission_setup_percent::float8, commission_recurring_percent::float8, status, created_at FROM partners WHERE deleted_at IS NULL ORDER BY created_at`},
	"commissions":   {"admin.partners", `SELECT pc.id, pa.name AS partner, pc.period, pc.status, pc.rate_percent::float8, pc.amount_cents, pc.paid_at FROM partner_commissions pc JOIN partners pa ON pa.id=pc.partner_id ORDER BY pc.created_at`},
	"scans":         {"admin.scans", `SELECT se.id, se.created_at, se.source, se.location_status, se.suspicious, t.public_code FROM scan_events se JOIN nfc_tags t ON t.id=se.tag_id ORDER BY se.created_at DESC LIMIT 100000`},
}

func (s *Server) adminExport(c *fiber.Ctx) error {
	e, ok := exports[c.Params("entity")]
	if !ok {
		return errNotFound
	}
	if !mustPrincipal(c).Can(e.perm) {
		return errForbidden
	}
	rows, err := s.DB.Query(c.UserContext(), e.sql)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="petgps-%s-%s.csv"`, c.Params("entity"), time.Now().Format("20060102")))
	w := csv.NewWriter(c.Response().BodyWriter())
	var header []string
	for _, f := range rows.FieldDescriptions() {
		header = append(header, string(f.Name))
	}
	_ = w.Write(header)
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return err
		}
		rec := make([]string, len(vals))
		for i, v := range vals {
			switch x := v.(type) {
			case nil:
				rec[i] = ""
			case [16]byte:
				rec[i] = fmt.Sprintf("%x-%x-%x-%x-%x", x[0:4], x[4:6], x[6:8], x[8:10], x[10:16])
			case time.Time:
				rec[i] = x.Format(time.RFC3339)
			default:
				rec[i] = csvSafe(fmt.Sprint(x))
			}
		}
		_ = w.Write(rec)
	}
	w.Flush()
	s.audit(c, nil, "admin.export", "export", c.Params("entity"), nil)
	return rows.Err()
}

// csvSafe neutraliza injeção de fórmulas em planilhas.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}
