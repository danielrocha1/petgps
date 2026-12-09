package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/mercadopago"
	"petgps/internal/notify"
)

var errBillingUnavailable = apiErr(503, "billing_unavailable", "pagamentos temporariamente indisponíveis")

func cents(v float64) int { return int(math.Round(v * 100)) }

func monthsOf(freq int, typ string) float64 {
	if typ == "days" {
		return float64(freq) / 30.0
	}
	return float64(freq)
}

// ---------------------------------------------------------------- Planos

const planCols = `id, code, name, description, billing_frequency, billing_frequency_type, amount_cents, currency,
	commitment_months, max_installments, setup_fee_cents, max_pets, active, sort_order, mp_preapproval_plan_id, created_at, updated_at`

func decoratePlans(items []map[string]any) {
	for _, p := range items {
		amount := toInt(p["amount_cents"])
		freq := toInt(p["billing_frequency"])
		typ, _ := p["billing_frequency_type"].(string)
		commit := toInt(p["commitment_months"])
		m := monthsOf(freq, typ)
		p["monthly_equivalent_cents"] = int(math.Round(float64(amount) / m))
		if commit > 0 {
			// valor total do período contratado (ex.: 12 x R$ 15,00 = R$ 180,00)
			p["commitment_total_cents"] = int(math.Round(float64(amount) * float64(commit) / m))
		} else {
			p["commitment_total_cents"] = nil
		}
		p["installments_available"] = false // parcelamento ainda não validado com o checkout
	}
}

func toInt(v any) int {
	switch n := v.(type) {
	case int32:
		return int(n)
	case int64:
		return int(n)
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

func (s *Server) listActivePlans(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT `+planCols+` FROM subscription_plans WHERE active ORDER BY sort_order, amount_cents`)
	if err != nil {
		return err
	}
	for _, p := range items {
		delete(p, "mp_preapproval_plan_id")
	}
	decoratePlans(items)
	return c.JSON(fiber.Map{"items": items})
}

type planIn struct {
	Code                 string `json:"code"`
	Name                 string `json:"name"`
	Description          string `json:"description"`
	BillingFrequency     int    `json:"billing_frequency"`
	BillingFrequencyType string `json:"billing_frequency_type"`
	AmountCents          int    `json:"amount_cents"`
	CommitmentMonths     int    `json:"commitment_months"`
	SetupFeeCents        int    `json:"setup_fee_cents"`
	MaxPets              int    `json:"max_pets"`
	Active               bool   `json:"active"`
	SortOrder            int    `json:"sort_order"`
}

func (in *planIn) validate() error {
	v := newV()
	in.Code = strings.ToLower(strings.TrimSpace(in.Code))
	if len(in.Code) < 2 || len(in.Code) > 40 || strings.Trim(in.Code, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
		v.add("code", "use letras minúsculas, números e _")
	}
	v.str("name", &in.Name, 2, 80)
	v.str("description", &in.Description, 0, 500)
	if in.BillingFrequencyType == "" {
		in.BillingFrequencyType = "months"
	}
	v.oneOf("billing_frequency_type", in.BillingFrequencyType, "months", "days")
	if in.BillingFrequency < 1 || in.BillingFrequency > 12 && in.BillingFrequencyType == "months" || in.BillingFrequency > 365 {
		v.add("billing_frequency", "frequência inválida")
	}
	if in.AmountCents < 100 || in.AmountCents > 10_000_00 {
		v.add("amount_cents", "valor entre R$ 1,00 e R$ 10.000,00")
	}
	if in.CommitmentMonths < 0 || in.CommitmentMonths > 36 {
		v.add("commitment_months", "entre 0 e 36")
	}
	if in.SetupFeeCents < 0 || in.SetupFeeCents > 10_000_00 {
		v.add("setup_fee_cents", "valor inválido")
	}
	in.MaxPets = PetLimit // regra fixa: até 5 animais por assinatura
	return v.err()
}

func (s *Server) adminPlans(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT `+planCols+`,
		(SELECT count(*) FROM subscriptions s WHERE s.plan_id=sp.id AND s.status='AUTHORIZED') AS active_subscriptions
		FROM subscription_plans sp ORDER BY sort_order, amount_cents`)
	if err != nil {
		return err
	}
	decoratePlans(items)
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) adminCreatePlan(c *fiber.Ctx) error {
	var in planIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var id string
	err := s.DB.QueryRow(c.UserContext(), `INSERT INTO subscription_plans(code, name, description, billing_frequency, billing_frequency_type,
		amount_cents, commitment_months, setup_fee_cents, max_pets, active, sort_order) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		in.Code, in.Name, in.Description, in.BillingFrequency, in.BillingFrequencyType, in.AmountCents, in.CommitmentMonths,
		in.SetupFeeCents, in.MaxPets, in.Active, in.SortOrder).Scan(&id)
	if isUniqueViolation(err, "") {
		return &APIError{Status: 409, Code: "duplicate", Message: "já existe plano com este código", Fields: map[string]string{"code": "em uso"}}
	}
	if err != nil {
		return err
	}
	s.audit(c, nil, "plan.created", "plan", id, map[string]any{"plan": in})
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// adminUpdatePlan: alterações valem para NOVAS assinaturas (as existentes guardam snapshot das condições).
func (s *Server) adminUpdatePlan(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in planIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE subscription_plans SET code=$2, name=$3, description=$4, billing_frequency=$5, billing_frequency_type=$6,
		amount_cents=$7, commitment_months=$8, setup_fee_cents=$9, max_pets=$10, active=$11, sort_order=$12,
		mp_preapproval_plan_id = CASE WHEN amount_cents<>$7 OR billing_frequency<>$5 OR billing_frequency_type<>$6 THEN NULL ELSE mp_preapproval_plan_id END,
		updated_at=now() WHERE id=$1`,
		id, in.Code, in.Name, in.Description, in.BillingFrequency, in.BillingFrequencyType, in.AmountCents, in.CommitmentMonths,
		in.SetupFeeCents, in.MaxPets, in.Active, in.SortOrder)
	if isUniqueViolation(err, "") {
		return &APIError{Status: 409, Code: "duplicate", Message: "já existe plano com este código"}
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	s.audit(c, nil, "plan.updated", "plan", id, map[string]any{"plan": in})
	return c.JSON(fiber.Map{"id": id})
}

// adminSyncPlan registra o plano no Mercado Pago (POST /preapproval_plan).
func (s *Server) adminSyncPlan(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	ctx := c.UserContext()
	var name string
	var freq, amount int
	var typ string
	if err := s.DB.QueryRow(ctx, `SELECT name, billing_frequency, billing_frequency_type, amount_cents FROM subscription_plans WHERE id=$1`, id).
		Scan(&name, &freq, &typ, &amount); err != nil {
		return notFoundIf(err)
	}
	plan, err := s.MP.CreatePreapprovalPlan(ctx, mercadopago.PreapprovalPlanRequest{
		Reason:        "PETGPS - " + name,
		AutoRecurring: mercadopago.AutoRecurring{Frequency: freq, FrequencyType: typ, TransactionAmount: float64(amount) / 100, CurrencyID: "BRL"},
		BackURL:       s.Cfg.PublicBaseURL + "/app/assinatura",
	})
	if err != nil {
		s.Log.Error("mercado pago: criar plano", "err", err)
		return apiErr(502, "mp_error", "o Mercado Pago recusou a criação do plano: "+err.Error())
	}
	if _, err := s.DB.Exec(ctx, `UPDATE subscription_plans SET mp_preapproval_plan_id=$2, updated_at=now() WHERE id=$1`, id, plan.ID); err != nil {
		return err
	}
	s.audit(c, nil, "plan.synced_mp", "plan", id, map[string]any{"mp_id": plan.ID})
	return c.JSON(fiber.Map{"mp_preapproval_plan_id": plan.ID})
}

// ---------------------------------------------------------------- Assinatura do tutor

func (s *Server) mySubscription(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	items, err := s.queryList(c.UserContext(), `SELECT s.id, s.status, s.amount_cents, s.billing_frequency, s.billing_frequency_type,
		s.commitment_months, s.commitment_ends_at, s.max_pets, s.setup_fee_cents, s.setup_fee_paid_at, s.init_point, s.started_at,
		s.next_billing_at, s.cancelled_at, s.created_at, sp.name AS plan_name, sp.code AS plan_code,
		s.list_amount_cents, s.free_months, s.first_charge_at, s.credit_resume_at, co.code AS coupon_code, (s.external_reference LIKE 'pix:%') AS pix
		FROM subscriptions s JOIN subscription_plans sp ON sp.id=s.plan_id LEFT JOIN coupons co ON co.id=s.coupon_id
		WHERE s.user_id=$1 ORDER BY (s.status IN ('AUTHORIZED','PAUSED')) DESC, s.created_at DESC LIMIT 1`, p.UserID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return c.JSON(fiber.Map{"subscription": nil, "billing_enabled": s.MP.Configured(), "last_payment": nil})
	}
	// última cobrança recorrente: permite mostrar "pagamento recusado" com o motivo
	last, err := s.queryList(c.UserContext(), `SELECT status, status_detail, amount_cents, created_at FROM payments
		WHERE subscription_id=$1 AND kind='SUBSCRIPTION' ORDER BY created_at DESC LIMIT 1`, items[0]["id"])
	if err != nil {
		return err
	}
	var lastPayment any
	if len(last) > 0 {
		if d, _ := last[0]["status_detail"].(string); last[0]["status"] == "REJECTED" {
			last[0]["reason"] = rejectReason(d)
		}
		lastPayment = last[0]
	}
	return c.JSON(fiber.Map{"subscription": items[0], "billing_enabled": s.MP.Configured(), "last_payment": lastPayment})
}

func (s *Server) subscribe(c *fiber.Ctx) error {
	var r struct {
		PlanID       string `json:"plan_id"`
		CouponCode   string `json:"coupon_code"`
		ReferralCode string `json:"referral_code"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if !p.EmailVerified {
		return apiErr(403, "email_not_verified", "confirme seu e-mail antes de assinar")
	}
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	ctx := c.UserContext()
	plan, err := s.loadPlanTerms(ctx, r.PlanID)
	if err != nil {
		return err
	}
	var live bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND status IN ('AUTHORIZED','PAUSED'))`, p.UserID).Scan(&live); err != nil {
		return err
	}
	if live {
		return apiErr(409, "already_subscribed", "você já possui uma assinatura ativa; cancele-a antes de trocar de plano")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// checkouts anteriores não concluídos são descartados localmente (e devolvem cupom/créditos reservados)
	if _, err := tx.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED', updated_at=now() WHERE user_id=$1 AND status='PENDING'`, p.UserID); err != nil {
		return err
	}
	if err := releaseAbandonedCredits(ctx, tx); err != nil {
		return err
	}
	if err := s.setReferrer(ctx, tx, p.UserID, r.ReferralCode); err != nil {
		return err
	}
	o, err := s.buildOffer(ctx, tx, p.UserID, plan, r.CouponCode)
	if err != nil {
		return err
	}
	var firstCharge *time.Time
	if o.FreeMonths > 0 {
		t := s.Now().AddDate(0, o.FreeMonths, 0)
		firstCharge = &t
	}
	var subID string
	if err := tx.QueryRow(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
		INSERT INTO subscriptions(id, user_id, plan_id, partner_id, external_reference, amount_cents, billing_frequency,
		billing_frequency_type, commitment_months, max_pets, setup_fee_cents, coupon_id, list_amount_cents, free_months, first_charge_at)
		SELECT n.id, $1, $2, u.origin_partner_id, 'sub:'||n.id, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12 FROM n, users u WHERE u.id=$1 RETURNING id`,
		p.UserID, r.PlanID, o.Amount, plan.Freq, plan.Typ, plan.Commit, plan.MaxPets, o.Setup, o.CouponID, o.ListAmount, o.FreeMonths, firstCharge).Scan(&subID); err != nil {
		return err
	}
	if o.CouponID != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO coupon_redemptions(coupon_id, user_id, subscription_id) VALUES ($1,$2,$3)`, *o.CouponID, p.UserID, subID); err != nil {
			return err
		}
	}
	// créditos de indicação ficam reservados nesta assinatura (voltam se o checkout for abandonado)
	if len(o.rewardIDs) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE referral_rewards SET status='APPLIED', applied_at=now(), applied_how='NEW_SUBSCRIPTION', applied_subscription_id=$2,
			updated_at=now() WHERE id = ANY($1) AND status='EARNED'`, o.rewardIDs, subID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	extRef := "sub:" + subID
	ar := mercadopago.AutoRecurring{Frequency: plan.Freq, FrequencyType: plan.Typ, TransactionAmount: float64(o.Amount) / 100, CurrencyID: "BRL"}
	if firstCharge != nil {
		ar.StartDate = firstCharge.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	pre, err := s.MP.CreatePreapproval(ctx, "petgps-"+subID, mercadopago.PreapprovalRequest{
		Reason:            "PETGPS - Plano " + plan.Name,
		ExternalReference: extRef,
		PayerEmail:        p.Email,
		AutoRecurring:     ar,
		BackURL:           s.Cfg.PublicBaseURL + "/app/assinatura?retorno=1",
		Status:            "pending",
	})
	if err != nil {
		_, _ = s.DB.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED', updated_at=now() WHERE id=$1`, subID)
		_ = releaseAbandonedCredits(ctx, s.DB)
		s.Log.Error("mercado pago: criar assinatura", "sub", subID, "err", err)
		return apiErr(502, "mp_error", "não foi possível iniciar o checkout do Mercado Pago; tente novamente")
	}
	if _, err := s.DB.Exec(ctx, `UPDATE subscriptions SET mp_preapproval_id=$2, init_point=$3, updated_at=now() WHERE id=$1`,
		subID, pre.ID, pre.InitPoint); err != nil {
		return err
	}
	s.audit(c, nil, "subscription.checkout_started", "subscription", subID, map[string]any{"plan_id": r.PlanID, "coupon": o.CouponCode, "free_months": o.FreeMonths})
	out := o.JSON()
	out["id"], out["init_point"] = subID, pre.InitPoint
	return c.Status(201).JSON(out)
}

// payWithPix: pagamento avulso por Pix de UM ciclo do plano (sem renovação automática; a assinatura
// do Mercado Pago só aceita cartão/saldo). Ao aprovar, o webhook ativa a assinatura até o fim do ciclo.
func (s *Server) payWithPix(c *fiber.Ctx) error {
	var r struct {
		PlanID string `json:"plan_id"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if !p.EmailVerified {
		return apiErr(403, "email_not_verified", "confirme seu e-mail antes de assinar")
	}
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	ctx := c.UserContext()
	plan, err := s.loadPlanTerms(ctx, r.PlanID)
	if err != nil {
		return err
	}
	var live bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND status IN ('AUTHORIZED','PAUSED'))`, p.UserID).Scan(&live); err != nil {
		return err
	}
	if live {
		return apiErr(409, "already_subscribed", "você já possui uma assinatura ativa; cancele-a antes de trocar de plano")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED', updated_at=now() WHERE user_id=$1 AND status='PENDING'`, p.UserID); err != nil {
		return err
	}
	if err := releaseAbandonedCredits(ctx, tx); err != nil {
		return err
	}
	var subID string
	if err := tx.QueryRow(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
		INSERT INTO subscriptions(id, user_id, plan_id, partner_id, external_reference, amount_cents, billing_frequency,
		billing_frequency_type, commitment_months, max_pets, setup_fee_cents, list_amount_cents)
		SELECT n.id, $1, $2, u.origin_partner_id, 'pix:'||n.id, $3, $4, $5, 0, $6, $7, $3 FROM n, users u WHERE u.id=$1 RETURNING id`,
		p.UserID, r.PlanID, plan.Amount, plan.Freq, plan.Typ, plan.MaxPets, plan.Setup).Scan(&subID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	pay, err := s.MP.CreatePixPayment(ctx, "petgps-pix-"+subID, mercadopago.PixPaymentRequest{
		TransactionAmount: float64(plan.Amount) / 100,
		Description:       "PETGPS - Plano " + plan.Name + " (Pix)",
		ExternalReference: "pix:" + subID,
		NotificationURL:   s.Cfg.APIBaseURL + "/api/webhooks/mercadopago?source_news=webhooks",
		DateOfExpiration:  s.Now().Add(24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z"),
		Payer:             map[string]string{"email": p.Email},
	})
	if err != nil {
		_, _ = s.DB.Exec(ctx, `UPDATE subscriptions SET status='EXPIRED', updated_at=now() WHERE id=$1`, subID)
		s.Log.Error("mercado pago: criar pix", "sub", subID, "err", err)
		return apiErr(502, "mp_error", "não foi possível gerar o Pix agora; tente novamente")
	}
	td := pay.PointOfInteraction.TransactionData
	if _, err := s.DB.Exec(ctx, `UPDATE subscriptions SET init_point=$2, updated_at=now() WHERE id=$1`, subID, td.TicketURL); err != nil {
		return err
	}
	s.audit(c, nil, "subscription.pix_started", "subscription", subID, map[string]any{"plan_id": r.PlanID, "mp_payment_id": pay.ID})
	return c.Status(201).JSON(fiber.Map{"id": subID, "amount_cents": plan.Amount, "qr_code": td.QRCode, "qr_code_base64": td.QRCodeBase64, "ticket_url": td.TicketURL})
}

// activatePixSubscription ativa a assinatura paga por Pix até o fim do ciclo pago.
func (s *Server) activatePixSubscription(ctx context.Context, subID string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID, email, planName string
	err = tx.QueryRow(ctx, `UPDATE subscriptions s SET status='AUTHORIZED', started_at=COALESCE(started_at, now()),
		next_billing_at = now() + CASE WHEN s.billing_frequency_type='days' THEN make_interval(days => s.billing_frequency)
			ELSE make_interval(months => s.billing_frequency) END, updated_at=now()
		FROM users u, subscription_plans sp WHERE s.id=$1 AND s.status IN ('PENDING','EXPIRED') AND u.id=s.user_id AND sp.id=s.plan_id
		RETURNING s.user_id, u.email, sp.name`, subID).Scan(&userID, &email, &planName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // já ativa (notificação repetida) ou cancelada
	}
	if isUniqueViolation(err, "subscriptions_one_live_per_user") {
		return fmt.Errorf("assinatura Pix %s paga, mas o usuário já tem outra ativa: revisão manual", subID)
	}
	if err != nil {
		return err
	}
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Email, Template: "subscription_authorized",
		Recipient: email, DedupeKey: "sub_authorized:" + subID + ":PENDING",
		Payload: map[string]any{"plan_name": planName, "when": fmtWhen(s.Now()), "panel_url": s.Cfg.PublicBaseURL + "/app/assinatura"}}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(action, entity_type, entity_id, metadata) VALUES ('subscription.status_synced','subscription',$1,$2)`,
		subID, map[string]any{"from": "PENDING", "to": "AUTHORIZED", "source": "pix"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) changeMySubscription(c *fiber.Ctx, from []string, mpStatus, action string) error {
	p := mustPrincipal(c)
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	ctx := c.UserContext()
	var subID string
	var mpID *string
	err := s.DB.QueryRow(ctx, `SELECT id, mp_preapproval_id FROM subscriptions WHERE user_id=$1 AND status = ANY($2) ORDER BY created_at DESC LIMIT 1`,
		p.UserID, from).Scan(&subID, &mpID)
	if err == nil && mpID == nil && mpStatus == "cancelled" {
		// paga por Pix: não existe assinatura no Mercado Pago, cancela só aqui
		if _, err := s.DB.Exec(ctx, `UPDATE subscriptions SET status='CANCELLED', cancelled_at=now(), cancel_reason='customer', updated_at=now() WHERE id=$1`, subID); err != nil {
			return err
		}
		s.audit(c, nil, "subscription."+action, "subscription", subID, map[string]any{"source": "pix"})
		return s.mySubscription(c)
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && mpID == nil) {
		return apiErr(409, "invalid_state", "nenhuma assinatura em estado compatível com esta ação")
	}
	if err != nil {
		return err
	}
	pre, err := s.MP.UpdatePreapprovalStatus(ctx, *mpID, mpStatus)
	if err != nil {
		s.Log.Error("mercado pago: alterar assinatura", "sub", subID, "to", mpStatus, "err", err)
		return apiErr(502, "mp_error", "o Mercado Pago não confirmou a alteração; tente novamente")
	}
	if err := s.syncSubscription(ctx, pre); err != nil {
		return err
	}
	s.audit(c, nil, "subscription."+action, "subscription", subID, nil)
	return s.mySubscription(c)
}

func (s *Server) cancelMySubscription(c *fiber.Ctx) error {
	return s.changeMySubscription(c, []string{"AUTHORIZED", "PAUSED", "PENDING"}, "cancelled", "cancelled")
}
func (s *Server) pauseMySubscription(c *fiber.Ctx) error {
	return s.changeMySubscription(c, []string{"AUTHORIZED"}, "paused", "paused")
}
func (s *Server) reactivateMySubscription(c *fiber.Ctx) error {
	return s.changeMySubscription(c, []string{"PAUSED"}, "authorized", "reactivated")
}

// refreshMySubscription consulta o Mercado Pago (usado no retorno do checkout; o redirecionamento
// em si NUNCA é considerado confirmação).
func (s *Server) refreshMySubscription(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	var mpID string
	err := s.DB.QueryRow(c.UserContext(), `SELECT mp_preapproval_id FROM subscriptions WHERE user_id=$1 AND mp_preapproval_id IS NOT NULL
		AND status IN ('PENDING','AUTHORIZED','PAUSED') ORDER BY created_at DESC LIMIT 1`, p.UserID).Scan(&mpID)
	if err == nil {
		pre, err := s.MP.GetPreapproval(c.UserContext(), mpID)
		if err != nil {
			return apiErr(502, "mp_error", "não foi possível consultar o Mercado Pago agora")
		}
		if err := s.syncSubscription(c.UserContext(), pre); err != nil {
			return err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return s.mySubscription(c)
}

func (s *Server) myPayments(c *fiber.Ctx) error {
	pg := pageOf(c)
	items, err := s.queryList(c.UserContext(), `SELECT id, kind, status, status_detail, amount_cents, currency, paid_at, created_at
		FROM payments WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, mustPrincipal(c).UserID, pg.Limit, pg.Offset)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

// cancelLiveSubscriptions cancela no Mercado Pago e localmente (exclusão de conta, desativação administrativa).
func (s *Server) cancelLiveSubscriptions(ctx context.Context, userID, reason string) error {
	rows, err := s.DB.Query(ctx, `SELECT id, mp_preapproval_id FROM subscriptions WHERE user_id=$1 AND status IN ('PENDING','AUTHORIZED','PAUSED')`, userID)
	if err != nil {
		return err
	}
	type sub struct {
		id   string
		mpID *string
	}
	var subs []sub
	for rows.Next() {
		var x sub
		if err := rows.Scan(&x.id, &x.mpID); err != nil {
			rows.Close()
			return err
		}
		subs = append(subs, x)
	}
	rows.Close()
	for _, x := range subs {
		if x.mpID != nil {
			if !s.MP.Configured() {
				return errBillingUnavailable
			}
			if _, err := s.MP.UpdatePreapprovalStatus(ctx, *x.mpID, "cancelled"); err != nil {
				return err
			}
		}
		if _, err := s.DB.Exec(ctx, `UPDATE subscriptions SET status='CANCELLED', cancelled_at=now(), cancel_reason=$2, updated_at=now() WHERE id=$1`, x.id, reason); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- Sincronização com o Mercado Pago

var preapprovalStatus = map[string]string{"pending": "PENDING", "authorized": "AUTHORIZED", "paused": "PAUSED", "cancelled": "CANCELLED"}

func (s *Server) syncSubscription(ctx context.Context, pre *mercadopago.Preapproval) error {
	status, ok := preapprovalStatus[pre.Status]
	if !ok {
		return fmt.Errorf("status de assinatura desconhecido: %q", pre.Status)
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var subID, userID, prev, planName, email string
	var commit int
	err = tx.QueryRow(ctx, `SELECT s.id, s.user_id, s.status, s.commitment_months, sp.name, u.email FROM subscriptions s
		JOIN subscription_plans sp ON sp.id=s.plan_id JOIN users u ON u.id=s.user_id
		WHERE s.mp_preapproval_id=$1 OR s.external_reference=$2 FOR UPDATE OF s`, pre.ID, pre.ExternalReference).
		Scan(&subID, &userID, &prev, &commit, &planName, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return errIgnore{fmt.Sprintf("assinatura %s não pertence a este sistema", pre.ID)}
	}
	if err != nil {
		return err
	}
	if prev == "CANCELLED" && status != "CANCELLED" {
		return nil // cancelamento é terminal
	}
	var next *time.Time
	if t, err := time.Parse(time.RFC3339, pre.NextPaymentDate); err == nil {
		next = &t
	} else if t, err := time.Parse("2006-01-02T15:04:05.000-07:00", pre.NextPaymentDate); err == nil {
		next = &t
	}
	if prev == "EXPIRED" && status == "PENDING" {
		return nil // checkout abandonado continua expirado
	}
	_, err = tx.Exec(ctx, `UPDATE subscriptions SET status=$2, mp_preapproval_id=$3, next_billing_at=COALESCE($4, next_billing_at),
		started_at = CASE WHEN $2='AUTHORIZED' THEN COALESCE(started_at, now()) ELSE started_at END,
		commitment_ends_at = CASE WHEN $2='AUTHORIZED' AND commitment_ends_at IS NULL AND commitment_months>0
			THEN now() + make_interval(months => commitment_months) ELSE commitment_ends_at END,
		cancelled_at = CASE WHEN $2='CANCELLED' THEN COALESCE(cancelled_at, now()) ELSE cancelled_at END,
		credit_resume_at = CASE WHEN $2='PAUSED' THEN credit_resume_at ELSE NULL END,
		updated_at=now() WHERE id=$1`, subID, status, pre.ID, next)
	if isUniqueViolation(err, "subscriptions_one_live_per_user") {
		return fmt.Errorf("usuário %s já possui outra assinatura ativa; assinatura %s requer revisão manual", userID, subID)
	}
	if err != nil {
		return err
	}
	if prev != status {
		panel := s.Cfg.PublicBaseURL + "/app/assinatura"
		switch status {
		case "AUTHORIZED":
			if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Email, Template: "subscription_authorized",
				Recipient: email, DedupeKey: "sub_authorized:" + subID + ":" + prev,
				Payload: map[string]any{"plan_name": planName, "when": fmtWhen(s.Now()), "panel_url": panel}}); err != nil {
				return err
			}
		case "CANCELLED":
			if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Email, Template: "subscription_cancelled",
				Recipient: email, DedupeKey: "sub_cancelled:" + subID,
				Payload: map[string]any{"plan_name": planName, "when": fmtWhen(s.Now()), "panel_url": panel}}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(action, entity_type, entity_id, metadata) VALUES ('subscription.status_synced','subscription',$1,$2)`,
			subID, map[string]any{"from": prev, "to": status, "source": "mercadopago"}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

type errIgnore struct{ msg string }

func (e errIgnore) Error() string { return e.msg }

var paymentStatus = map[string]string{
	"approved": "APPROVED", "authorized": "PENDING", "pending": "PENDING", "in_process": "IN_PROCESS", "in_mediation": "IN_PROCESS",
	"rejected": "REJECTED", "cancelled": "CANCELLED", "refunded": "REFUNDED", "charged_back": "CHARGED_BACK",
}

type paymentUpsert struct {
	ProviderID   string
	SubID        string
	Kind         string
	Status       string
	StatusDetail string
	AmountCents  int
	PaidAt       *time.Time
}

// recordPayment grava/atualiza um pagamento de forma idempotente (UNIQUE provider_payment_id) e
// aplica efeitos colaterais apenas na transição de status.
func (s *Server) recordPayment(ctx context.Context, pu paymentUpsert) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID, email string
	var partnerID *string
	var startedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT s.user_id, u.email, s.partner_id, s.started_at FROM subscriptions s JOIN users u ON u.id=s.user_id WHERE s.id=$1 FOR UPDATE OF s`, pu.SubID).
		Scan(&userID, &email, &partnerID, &startedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errIgnore{"pagamento de assinatura desconhecida"}
		}
		return err
	}
	var payID, prev string
	err = tx.QueryRow(ctx, `SELECT id, status FROM payments WHERE provider='MERCADOPAGO' AND provider_payment_id=$1 FOR UPDATE`, pu.ProviderID).Scan(&payID, &prev)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `INSERT INTO payments(user_id, subscription_id, kind, provider_payment_id, status, status_detail, amount_cents, paid_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (provider, provider_payment_id) DO NOTHING RETURNING id`,
			userID, pu.SubID, pu.Kind, pu.ProviderID, pu.Status, pu.StatusDetail, pu.AmountCents, pu.PaidAt).Scan(&payID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("corrida ao gravar pagamento %s; será reprocessado", pu.ProviderID)
		}
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if prev == pu.Status {
			return tx.Commit(ctx) // nada mudou: notificação repetida
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET status=$2, status_detail=$3, paid_at=COALESCE(paid_at,$4), updated_at=now() WHERE id=$1`,
			payID, pu.Status, pu.StatusDetail, pu.PaidAt); err != nil {
			return err
		}
	}

	switch pu.Status {
	case "APPROVED":
		if pu.Kind == "SETUP_FEE" {
			if _, err := tx.Exec(ctx, `UPDATE subscriptions SET setup_fee_paid_at=COALESCE(setup_fee_paid_at, now()) WHERE id=$1`, pu.SubID); err != nil {
				return err
			}
		}
		if partnerID != nil {
			if err := s.recordPartnerSale(ctx, tx, *partnerID, userID, pu, payID, startedAt); err != nil {
				return err
			}
		}
		if pu.Kind == "SUBSCRIPTION" {
			// 1ª mensalidade paga por um amigo indicado → prêmio para quem indicou
			var first bool
			if err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM payments WHERE user_id=$1 AND kind='SUBSCRIPTION' AND status='APPROVED' AND id<>$2)`,
				userID, payID).Scan(&first); err != nil {
				return err
			}
			if first {
				if err := s.recordReferralReward(ctx, tx, userID, payID); err != nil {
					return err
				}
			}
		}
	case "REJECTED":
		if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Email, Template: "payment_rejected", Recipient: email,
			DedupeKey: "payment_rejected:" + pu.ProviderID,
			Payload: map[string]any{"amount": brl(pu.AmountCents), "reason": rejectReason(pu.StatusDetail),
				"panel_url": s.Cfg.PublicBaseURL + "/app/assinatura"}}); err != nil {
			return err
		}
	case "REFUNDED", "CHARGED_BACK", "CANCELLED":
		if _, err := tx.Exec(ctx, `UPDATE partner_commissions SET status='CANCELLED', updated_at=now()
			WHERE sale_id IN (SELECT id FROM partner_sales WHERE payment_id=$1) AND status IN ('PENDING','APPROVED')`, payID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, recomputePayoutSQL+`po.id IN (SELECT pc.payout_id FROM partner_commissions pc
			JOIN partner_sales ps ON ps.id=pc.sale_id WHERE ps.payment_id=$1)`, payID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func rejectReason(detail string) string {
	m := map[string]string{
		"cc_rejected_insufficient_amount":   "saldo/limite insuficiente",
		"cc_rejected_bad_filled_date":       "data de validade incorreta",
		"cc_rejected_bad_filled_security_code": "código de segurança incorreto",
		"cc_rejected_card_disabled":         "cartão desabilitado",
		"cc_rejected_high_risk":             "recusado pela análise de risco",
		"cc_rejected_call_for_authorize":    "o banco pediu autorização",
	}
	if r, ok := m[detail]; ok {
		return r
	}
	return "recusado pelo emissor"
}

// recordPartnerSale registra a venda do parceiro e sua comissão (idempotente por payment_id).
func (s *Server) recordPartnerSale(ctx context.Context, tx pgx.Tx, partnerID, userID string, pu paymentUpsert, payID string, startedAt *time.Time) error {
	var setupPct, recPct float64
	var recMonths int
	if err := tx.QueryRow(ctx, `SELECT commission_setup_percent, commission_recurring_percent, commission_recurring_months FROM partners WHERE id=$1`, partnerID).
		Scan(&setupPct, &recPct, &recMonths); err != nil {
		return err
	}
	rate := setupPct
	if pu.Kind == "SUBSCRIPTION" {
		rate = recPct
		if recMonths > 0 && startedAt != nil && s.Now().After(startedAt.AddDate(0, recMonths, 0)) {
			rate = 0
		}
		if recMonths == 0 {
			rate = 0
		}
	}
	var saleID string
	err := tx.QueryRow(ctx, `INSERT INTO partner_sales(partner_id, customer_id, subscription_id, payment_id, kind, amount_cents)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (payment_id) DO NOTHING RETURNING id`,
		partnerID, userID, pu.SubID, payID, pu.Kind, pu.AmountCents).Scan(&saleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // já registrada
	}
	if err != nil {
		return err
	}
	if rate <= 0 {
		return nil
	}
	amount := int(math.Round(float64(pu.AmountCents) * rate / 100))
	_, err = tx.Exec(ctx, `INSERT INTO partner_commissions(partner_id, sale_id, rate_percent, amount_cents, period) VALUES ($1,$2,$3,$4,$5)`,
		partnerID, saleID, rate, amount, s.Now().In(brTZ).Format("2006-01"))
	return err
}

// ---------------------------------------------------------------- Webhook

type mpNotification struct {
	ID     json.RawMessage `json:"id"`
	Type   string          `json:"type"`
	Topic  string          `json:"topic"`
	Action string          `json:"action"`
	Data   struct {
		ID json.RawMessage `json:"id"`
	} `json:"data"`
}

func rawID(r json.RawMessage) string {
	s := strings.Trim(string(r), `"`)
	if s == "null" {
		return ""
	}
	return s
}

func (s *Server) mpWebhook(c *fiber.Ctx) error {
	ctx := c.UserContext()
	body := c.Body()
	var n mpNotification
	_ = json.Unmarshal(body, &n)
	topic := n.Type
	if topic == "" {
		topic = n.Topic
	}
	if topic == "" {
		topic = c.Query("type", c.Query("topic"))
	}
	resourceID := c.Query("data.id", rawID(n.Data.ID))
	if resourceID == "" {
		resourceID = c.Query("id")
	}
	if topic == "" || resourceID == "" || len(resourceID) > 64 {
		return c.SendStatus(200) // nada a processar (ex.: teste de conectividade)
	}
	reqID := c.Get("x-request-id")
	valid := mercadopago.VerifySignature(s.Cfg.MPWebhookSecret, c.Get("x-signature"), reqID, resourceID, 0, s.Now())
	if !valid && (s.Cfg.IsProd() || s.Cfg.MPWebhookSecret != "") {
		s.Log.Warn("webhook mercado pago com assinatura inválida", "topic", topic, "id", resourceID)
		return c.SendStatus(401)
	}
	h := sha256.Sum256(append([]byte(topic+"|"+resourceID+"|"+n.Action+"|"+reqID+"|"), body...))
	key := hex.EncodeToString(h[:])
	if !json.Valid(body) {
		body = []byte(`{}`)
	}
	var evID string
	err := s.DB.QueryRow(ctx, `INSERT INTO payment_events(topic, action, resource_id, request_id, idempotency_key, signature_valid, payload)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (idempotency_key) DO NOTHING RETURNING id`,
		topic, n.Action, resourceID, reqID, key, valid, body).Scan(&evID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.SendStatus(200) // entrega duplicada
	}
	if err != nil {
		return err
	}
	s.processPaymentEvent(ctx, evID, topic, resourceID)
	// sempre 200 após persistir: reprocessamento fica a cargo do nosso retry
	return c.SendStatus(200)
}

func (s *Server) processPaymentEvent(ctx context.Context, evID, topic, resourceID string) {
	err := s.handleMPResource(ctx, topic, resourceID)
	var ign errIgnore
	switch {
	case err == nil:
		_, _ = s.DB.Exec(ctx, `UPDATE payment_events SET status='PROCESSED', attempts=attempts+1, processed_at=now(), process_error=NULL WHERE id=$1`, evID)
	case errors.As(err, &ign):
		_, _ = s.DB.Exec(ctx, `UPDATE payment_events SET status='IGNORED', attempts=attempts+1, processed_at=now(), process_error=$2 WHERE id=$1`, evID, err.Error())
	default:
		s.Log.Error("processar evento mercado pago", "event", evID, "topic", topic, "err", err)
		_, _ = s.DB.Exec(ctx, `UPDATE payment_events SET status='FAILED', attempts=attempts+1, process_error=$2 WHERE id=$1`, evID, truncateStr(err.Error(), 500))
	}
}

func (s *Server) handleMPResource(ctx context.Context, topic, id string) error {
	if !s.MP.Configured() {
		return errBillingUnavailable
	}
	switch topic {
	case "subscription_preapproval", "preapproval":
		pre, err := s.MP.GetPreapproval(ctx, id)
		if err != nil {
			return err
		}
		return s.syncSubscription(ctx, pre)

	case "subscription_authorized_payment", "authorized_payment":
		ap, err := s.MP.GetAuthorizedPayment(ctx, id)
		if err != nil {
			return err
		}
		var subID string
		if err := s.DB.QueryRow(ctx, `SELECT id FROM subscriptions WHERE mp_preapproval_id=$1`, ap.PreapprovalID).Scan(&subID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errIgnore{"cobrança de assinatura desconhecida"}
			}
			return err
		}
		pu := paymentUpsert{ProviderID: "ap_" + strconv.FormatInt(ap.ID, 10), SubID: subID, Kind: "SUBSCRIPTION", AmountCents: cents(ap.TransactionAmount)}
		if ap.Payment != nil && ap.Payment.Status != "" {
			pu.Status = paymentStatus[ap.Payment.Status]
			pu.StatusDetail = ap.Payment.StatusDetail
		} else {
			pu.Status = map[string]string{"processed": "APPROVED", "cancelled": "CANCELLED", "recycling": "PENDING", "scheduled": "PENDING"}[ap.Status]
		}
		if pu.Status == "" {
			pu.Status = "PENDING"
		}
		if pu.Status == "APPROVED" {
			now := s.Now()
			pu.PaidAt = &now
		}
		return s.recordPayment(ctx, pu)

	case "payment":
		pay, err := s.MP.GetPayment(ctx, id)
		if err != nil {
			return err
		}
		ref := pay.ExternalReference
		var kind, subID string
		switch {
		case strings.HasPrefix(ref, "setup:"):
			kind, subID = "SETUP_FEE", strings.TrimPrefix(ref, "setup:")
		case strings.HasPrefix(ref, "pix:"):
			kind, subID = "SUBSCRIPTION", strings.TrimPrefix(ref, "pix:")
		case strings.HasPrefix(ref, "sub:"):
			// cobranças de assinatura chegam como "subscription_authorized_payment"; evita contar duas vezes
			return errIgnore{"pagamento de assinatura tratado via authorized_payment"}
		default:
			return errIgnore{"pagamento sem referência PETGPS"}
		}
		if !uuidRe.MatchString(subID) {
			return errIgnore{"referência inválida"}
		}
		st, ok := paymentStatus[pay.Status]
		if !ok {
			return fmt.Errorf("status de pagamento desconhecido %q", pay.Status)
		}
		pu := paymentUpsert{ProviderID: strconv.FormatInt(pay.ID, 10), SubID: subID, Kind: kind, Status: st, StatusDetail: pay.StatusDetail, AmountCents: cents(pay.TransactionAmount)}
		if t, err := time.Parse(time.RFC3339, pay.DateApproved); err == nil && st == "APPROVED" {
			pu.PaidAt = &t
		} else if st == "APPROVED" {
			now := s.Now()
			pu.PaidAt = &now
		}
		if err := s.recordPayment(ctx, pu); err != nil {
			return err
		}
		if strings.HasPrefix(ref, "pix:") && st == "APPROVED" {
			return s.activatePixSubscription(ctx, subID)
		}
		return nil
	}
	return errIgnore{"tópico não utilizado: " + topic}
}

func (s *Server) retryPaymentEvents(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `SELECT id, topic, resource_id FROM payment_events
		WHERE status IN ('RECEIVED','FAILED') AND attempts < 8 AND received_at < now() - interval '1 minute'
		  AND received_at > now() - interval '3 days' ORDER BY received_at LIMIT 50`)
	if err != nil {
		s.Log.Error("retry eventos mp", "err", err)
		return
	}
	type ev struct{ id, topic, res string }
	var evs []ev
	for rows.Next() {
		var e ev
		if rows.Scan(&e.id, &e.topic, &e.res) == nil {
			evs = append(evs, e)
		}
	}
	rows.Close()
	for _, e := range evs {
		s.processPaymentEvent(ctx, e.id, e.topic, e.res)
	}
}
