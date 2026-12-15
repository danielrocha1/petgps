package api

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
)

// ---------------------------------------------------------------- Cupons (admin)

var couponKinds = []string{"FREE_MONTHS", "SETUP_PERCENT", "SETUP_FIXED", "RECURRING_PERCENT", "RECURRING_FIXED", "TRACKING"}

type couponIn struct {
	Code           string     `json:"code"`
	Description    string     `json:"description"`
	Kind           string     `json:"kind"`
	Value          int        `json:"value"`
	MaxRedemptions *int       `json:"max_redemptions"`
	ValidFrom      *time.Time `json:"valid_from"`
	ValidUntil     *time.Time `json:"valid_until"`
	Active         *bool      `json:"active"`
}

func (in *couponIn) validate() error {
	v := newV()
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !couponCodeRe.MatchString(in.Code) {
		v.add("code", "use de 3 a 20 letras e números, sem espaços")
	}
	v.str("description", &in.Description, 0, 200)
	v.oneOf("kind", in.Kind, couponKinds...)
	switch in.Kind {
	case "FREE_MONTHS":
		if in.Value < 1 || in.Value > 12 {
			v.add("value", "de 1 a 12 meses")
		}
	case "SETUP_PERCENT":
		if in.Value < 1 || in.Value > 100 {
			v.add("value", "de 1% a 100%")
		}
	case "RECURRING_PERCENT":
		// o Mercado Pago não aceita mensalidade zerada; meses grátis cobrem esse caso
		if in.Value < 1 || in.Value > 90 {
			v.add("value", "de 1% a 90% (para gratuidade use meses grátis)")
		}
	case "SETUP_FIXED":
		if in.Value < 1 || in.Value > 1_000_000 {
			v.add("value", "valor inválido")
		}
	case "RECURRING_FIXED":
		if in.Value < 1 || in.Value > 100_000 {
			v.add("value", "valor inválido")
		}
	case "TRACKING":
		in.Value = 0 // só identifica a origem do cliente
	}
	if in.MaxRedemptions != nil && *in.MaxRedemptions < 1 {
		v.add("max_redemptions", "mínimo 1")
	}
	if in.ValidFrom != nil && in.ValidUntil != nil && !in.ValidUntil.After(*in.ValidFrom) {
		v.add("valid_until", "deve ser depois do início")
	}
	return v.err()
}

var couponCodeRe = regexp.MustCompile(`^[A-Z0-9]{3,20}$`)

const couponCols = `c.id, c.code, c.description, c.kind, c.value, c.max_redemptions, c.valid_from, c.valid_until, c.active, c.created_at,
	(SELECT count(*) FROM coupon_redemptions r JOIN subscriptions s ON s.id=r.subscription_id WHERE r.coupon_id=c.id AND s.status<>'EXPIRED') AS redemptions,
	(SELECT count(*) FROM (SELECT cc.user_id FROM customer_coupons cc WHERE cc.coupon_id=c.id
		UNION SELECT r.user_id FROM coupon_redemptions r JOIN subscriptions s ON s.id=r.subscription_id WHERE r.coupon_id=c.id AND s.status<>'EXPIRED') u
		WHERE NOT EXISTS (SELECT 1 FROM users x WHERE x.id=u.user_id AND x.deleted_at IS NOT NULL)) AS customers`

func (s *Server) adminCoupons(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT `+couponCols+` FROM coupons c ORDER BY c.active DESC, c.created_at DESC LIMIT 500`)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) adminCreateCoupon(c *fiber.Ctx) error {
	var in couponIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	active := in.Active == nil || *in.Active
	var id string
	err := s.DB.QueryRow(c.UserContext(), `INSERT INTO coupons(code, description, kind, value, max_redemptions, valid_from, valid_until, active, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, in.Code, in.Description, in.Kind, in.Value, in.MaxRedemptions, in.ValidFrom, in.ValidUntil,
		active, mustPrincipal(c).UserID).Scan(&id)
	if isUniqueViolation(err, "coupons_code_key") {
		return &APIError{Status: 409, Code: "code_taken", Message: "já existe um cupom com este código", Fields: map[string]string{"code": "já existe"}}
	}
	if err != nil {
		return err
	}
	if s.codeIsPartner(c.UserContext(), in.Code) {
		s.Log.Warn("cupom com o mesmo código de um parceiro", "code", in.Code)
	}
	s.audit(c, nil, "admin.coupon_created", "coupon", id, map[string]any{"code": in.Code, "kind": in.Kind, "value": in.Value})
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// adminUpdateCoupon: código e regra só mudam enquanto o cupom não foi usado.
func (s *Server) adminUpdateCoupon(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	var in couponIn
	if err := bind(c, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	ctx := c.UserContext()
	var code, kind string
	var value, used int
	if err := s.DB.QueryRow(ctx, `SELECT code, kind, value, (SELECT count(*) FROM coupon_redemptions WHERE coupon_id=$1) FROM coupons WHERE id=$1`, id).
		Scan(&code, &kind, &value, &used); err != nil {
		return notFoundIf(err)
	}
	if used > 0 && (code != in.Code || kind != in.Kind || value != in.Value) {
		return apiErr(409, "coupon_used", "cupom já usado: só dá para mudar descrição, limite, validade e se está ativo")
	}
	active := in.Active == nil || *in.Active
	_, err = s.DB.Exec(ctx, `UPDATE coupons SET code=$2, description=$3, kind=$4, value=$5, max_redemptions=$6, valid_from=$7, valid_until=$8, active=$9, updated_at=now()
		WHERE id=$1`, id, in.Code, in.Description, in.Kind, in.Value, in.MaxRedemptions, in.ValidFrom, in.ValidUntil, active)
	if isUniqueViolation(err, "coupons_code_key") {
		return &APIError{Status: 409, Code: "code_taken", Message: "já existe um cupom com este código", Fields: map[string]string{"code": "já existe"}}
	}
	if err != nil {
		return err
	}
	s.audit(c, nil, "admin.coupon_updated", "coupon", id, map[string]any{"code": in.Code, "active": active})
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) codeIsPartner(ctx context.Context, code string) bool {
	var ok bool
	_ = s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM partners WHERE referral_code=$1)`, code).Scan(&ok)
	return ok
}

// ---------------------------------------------------------------- Oferta (plano + cupom + indicação)

type planTerms struct {
	Name              string
	Freq, Amount      int
	Typ               string
	Commit, Setup     int
	MaxPets           int
}

type offer struct {
	ListAmount      int     // mensalidade do plano
	Amount          int     // mensalidade cobrada (após cupom)
	Setup           int     // adesão cobrada (após cupom; 0 se já paga)
	FreeMonths      int     // total de meses sem cobrança no início
	CouponMonths    int     // ...dos quais pelo cupom
	FriendMonth     bool    // 1 mês por ter sido indicado
	CreditMonths    int     // meses de crédito de quem indicou (prêmios acumulados)
	CouponID        *string  // primeiro cupom aplicado (snapshot na assinatura)
	CouponIDs       []string // todos os cupons aplicados (resgates)
	CouponCode      string   // códigos aplicados, separados por " + "
	CouponText      string
	TrialEndsAt     *time.Time // fim do mês grátis da primeira tag, se ainda em andamento: a cobrança só começa depois
	rewardIDs       []string
}

// firstCharge: data da 1ª mensalidade (nil = cobra já). Os meses grátis contam a partir do fim do mês da primeira tag.
func (o offer) firstCharge(now time.Time) *time.Time {
	if o.FreeMonths == 0 && o.TrialEndsAt == nil {
		return nil
	}
	if o.TrialEndsAt != nil && o.TrialEndsAt.After(now) {
		now = *o.TrialEndsAt
	}
	t := now.AddDate(0, o.FreeMonths, 0)
	return &t
}

func (o offer) JSON() fiber.Map {
	return fiber.Map{"list_amount_cents": o.ListAmount, "amount_cents": o.Amount, "setup_fee_cents": o.Setup, "free_months": o.FreeMonths,
		"coupon_months": o.CouponMonths, "friend_month": o.FriendMonth, "credit_months": o.CreditMonths, "trial_ends_at": o.TrialEndsAt,
		"coupon_code": nilIfEmpty(o.CouponCode), "coupon_text": nilIfEmpty(o.CouponText)}
}

var errCouponInvalid = &APIError{Status: 422, Code: "coupon_invalid", Message: "cupom inválido ou expirado", Fields: map[string]string{"coupon_code": "cupom inválido ou expirado"}}

// buildOffer calcula o que o cliente vai pagar. Não grava nada.
func (s *Server) buildOffer(ctx context.Context, db pgx.Tx, userID string, plan planTerms, couponCode string) (offer, error) {
	o := offer{ListAmount: plan.Amount, Amount: plan.Amount, Setup: plan.Setup}
	var setupPaid, everSubscribed, referred bool
	if err := db.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM payments WHERE user_id=$1 AND kind='SETUP_FEE' AND status='APPROVED'),
		EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND started_at IS NOT NULL),
		(SELECT referred_by_user_id IS NOT NULL FROM users WHERE id=$1),
		(SELECT trial_ends_at FROM users WHERE id=$1 AND trial_ends_at > now() + interval '1 hour')`, userID).Scan(&setupPaid, &everSubscribed, &referred, &o.TrialEndsAt); err != nil {
		return o, err
	}
	if setupPaid {
		o.Setup = 0
	}
	// amigo indicado: 1º mês grátis na primeira assinatura
	if referred && !everSubscribed {
		o.FriendMonth = true
		o.FreeMonths++
	}
	// prêmios de indicação acumulados (quem indicou e ainda não tinha assinatura ativa)
	rows, err := db.Query(ctx, `SELECT id FROM referral_rewards WHERE referrer_id=$1 AND status='EARNED' ORDER BY created_at LIMIT 12`, userID)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return o, err
		}
		o.rewardIDs = append(o.rewardIDs, id)
	}
	rows.Close()
	o.CreditMonths = len(o.rewardIDs)
	o.FreeMonths += o.CreditMonths

	// cupons vinculados ao cadastro na venda (aplicados sozinhos) + o cupom digitado pelo cliente
	type cand struct {
		code  string
		typed bool
	}
	var codes []cand
	arows, err := db.Query(ctx, `SELECT c.code FROM customer_coupons cc JOIN coupons c ON c.id=cc.coupon_id WHERE cc.user_id=$1 ORDER BY cc.created_at, c.code`, userID)
	if err != nil {
		return o, err
	}
	for arows.Next() {
		var code string
		if err := arows.Scan(&code); err != nil {
			arows.Close()
			return o, err
		}
		codes = append(codes, cand{code, false})
	}
	arows.Close()
	if code := strings.ToUpper(strings.TrimSpace(couponCode)); code != "" {
		dup := false
		for _, c := range codes {
			dup = dup || c.code == code
		}
		if !dup {
			codes = append(codes, cand{code, true})
		}
	}
	var texts, applied []string
	for _, cd := range codes {
		code := cd.code
		var id, kind, desc string
		var value int
		var max *int
		var used, mine int
		err := db.QueryRow(ctx, `SELECT c.id, c.kind, c.value, c.description, c.max_redemptions,
			(SELECT count(*) FROM coupon_redemptions r JOIN subscriptions s ON s.id=r.subscription_id WHERE r.coupon_id=c.id AND s.status<>'EXPIRED'),
			(SELECT count(*) FROM coupon_redemptions r JOIN subscriptions s ON s.id=r.subscription_id WHERE r.coupon_id=c.id AND r.user_id=$2 AND s.status<>'EXPIRED')
			FROM coupons c WHERE c.code=$1 AND c.active AND (c.valid_from IS NULL OR c.valid_from <= now()) AND (c.valid_until IS NULL OR c.valid_until > now())`,
			code, userID).Scan(&id, &kind, &value, &desc, &max, &used, &mine)
		if errors.Is(err, pgx.ErrNoRows) || mine > 0 || (max != nil && used >= *max) {
			if !cd.typed {
				continue // cupom da venda que venceu ou já foi usado: só deixa de valer
			}
			return o, errCouponInvalid
		}
		if err != nil {
			return o, err
		}
		var text string
		switch kind {
		case "FREE_MONTHS":
			o.CouponMonths += value
			o.FreeMonths += value
			text = plural(value, "mês grátis", "meses grátis")
		case "SETUP_PERCENT", "SETUP_FIXED":
			if o.Setup == 0 {
				if !cd.typed {
					continue
				}
				return o, &APIError{Status: 422, Code: "coupon_not_applicable", Message: "este cupom é de desconto na adesão, que já foi paga",
					Fields: map[string]string{"coupon_code": "a adesão já foi paga"}}
			}
			if kind == "SETUP_PERCENT" {
				o.Setup = int(math.Round(float64(o.Setup) * float64(100-value) / 100))
				text = itoa(value) + "% de desconto na adesão"
			} else {
				o.Setup = max0(o.Setup - value)
				text = brl(value) + " de desconto na adesão"
			}
		case "RECURRING_PERCENT":
			o.Amount = int(math.Round(float64(o.Amount) * float64(100-value) / 100))
			text = itoa(value) + "% de desconto na mensalidade"
		case "TRACKING":
			text = "código " + code // sem desconto: só registra de onde o cliente veio
		case "RECURRING_FIXED":
			// desconto por mês: no trimestral, 3× por cobrança
			o.Amount -= int(math.Round(float64(value) * monthsOf(plan.Freq, plan.Typ)))
			text = brl(value) + " de desconto por mês"
		}
		if desc != "" {
			text = desc
		}
		if o.CouponID == nil {
			o.CouponID = &id
		}
		o.CouponIDs = append(o.CouponIDs, id)
		applied = append(applied, code)
		texts = append(texts, text)
	}
	// o Mercado Pago exige cobrança > 0
	if o.Amount < 100 {
		o.Amount = 100
	}
	o.CouponCode = strings.Join(applied, " + ")
	o.CouponText = strings.Join(texts, " + ")
	if o.FreeMonths > 12 {
		o.FreeMonths = 12
	}
	return o, nil
}

// checkCoupon mostra ao cliente o efeito do cupom no plano escolhido (sem gravar).
func (s *Server) checkCoupon(c *fiber.Ctx) error {
	ctx := c.UserContext()
	plan, err := s.loadPlanTerms(ctx, c.Query("plan_id"))
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	couponCode, refCode := s.clinicCodeAsReferral(ctx, c.Query("code"), c.Query("referral_code"))
	if refCode != "" {
		if err := s.setReferrer(ctx, tx, mustPrincipal(c).UserID, refCode); err != nil {
			return err
		}
	}
	o, err := s.buildOffer(ctx, tx, mustPrincipal(c).UserID, plan, couponCode)
	if err != nil {
		return err
	}
	return c.JSON(o.JSON()) // rollback: a verificação não grava a indicação
}

func (s *Server) loadPlanTerms(ctx context.Context, planID string) (planTerms, error) {
	var p planTerms
	if !uuidRe.MatchString(planID) {
		return p, apiErr(422, "validation", "plano inválido")
	}
	err := s.DB.QueryRow(ctx, `SELECT name, billing_frequency, billing_frequency_type, amount_cents, commitment_months, setup_fee_cents, max_pets
		FROM subscription_plans WHERE id=$1 AND active`, planID).Scan(&p.Name, &p.Freq, &p.Typ, &p.Amount, &p.Commit, &p.Setup, &p.MaxPets)
	if err != nil {
		return p, apiErr(422, "validation", "plano indisponível")
	}
	return p, nil
}

// ---------------------------------------------------------------- Indique um amigo

const referralAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newReferralCode() string {
	b := make([]byte, 7)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = referralAlphabet[int(b[i])%len(referralAlphabet)]
	}
	return string(b)
}

// ensureReferralCode devolve (criando na primeira vez) o código de indicação do cliente.
func (s *Server) ensureReferralCode(ctx context.Context, userID string) (string, error) {
	var code *string
	if err := s.DB.QueryRow(ctx, `SELECT referral_code FROM users WHERE id=$1`, userID).Scan(&code); err != nil {
		return "", err
	}
	if code != nil {
		return *code, nil
	}
	for i := 0; i < 8; i++ {
		cand := newReferralCode()
		if s.codeIsPartner(ctx, cand) {
			continue
		}
		tag, err := s.DB.Exec(ctx, `UPDATE users SET referral_code=$2 WHERE id=$1 AND referral_code IS NULL`, userID, cand)
		if isUniqueViolation(err, "users_referral_code_key") {
			continue
		}
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 { // outra requisição gerou antes
			return s.ensureReferralCode(ctx, userID)
		}
		return cand, nil
	}
	return "", errors.New("não foi possível gerar o código de indicação")
}

var errReferralInvalid = &APIError{Status: 422, Code: "referral_invalid", Message: "código de indicação inválido",
	Fields: map[string]string{"referral_code": "código não encontrado"}}

// setReferrer grava quem indicou o cliente. Só vale antes da primeira assinatura e nunca para si mesmo.
func (s *Server) setReferrer(ctx context.Context, tx pgx.Tx, userID, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil
	}
	var referrer string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE referral_code=$1 AND role='CUSTOMER' AND status='ACTIVE' AND deleted_at IS NULL`, code).Scan(&referrer); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.setOriginPartner(ctx, tx, userID, code)
		}
		return err
	}
	if referrer == userID {
		return &APIError{Status: 422, Code: "referral_self", Message: "você não pode usar o seu próprio código", Fields: map[string]string{"referral_code": "é o seu próprio código"}}
	}
	var current *string
	var ever bool
	if err := tx.QueryRow(ctx, `SELECT referred_by_user_id, EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND started_at IS NOT NULL) FROM users WHERE id=$1`, userID).
		Scan(&current, &ever); err != nil {
		return err
	}
	if current != nil {
		if *current == referrer {
			return nil
		}
		return &APIError{Status: 422, Code: "referral_already", Message: "sua conta já tem uma indicação registrada", Fields: map[string]string{"referral_code": "já existe uma indicação"}}
	}
	if ever {
		return &APIError{Status: 422, Code: "referral_late", Message: "a indicação vale só para quem ainda não assinou", Fields: map[string]string{"referral_code": "você já assinou antes"}}
	}
	_, err := tx.Exec(ctx, `UPDATE users SET referred_by_user_id=$2 WHERE id=$1`, userID, referrer)
	return err
}

// setOriginPartner vincula o cliente à clínica/parceiro pelo código dela (sem desconto: serve para
// saber de onde o cliente veio e para a comissão). Vale só antes da primeira assinatura.
func (s *Server) setOriginPartner(ctx context.Context, tx pgx.Tx, userID, code string) error {
	var partnerID string
	if err := tx.QueryRow(ctx, `SELECT id FROM partners WHERE referral_code=$1 AND status='ACTIVE' AND deleted_at IS NULL`, code).Scan(&partnerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errReferralInvalid
		}
		return err
	}
	var current *string
	var ever bool
	if err := tx.QueryRow(ctx, `SELECT origin_partner_id, EXISTS(SELECT 1 FROM subscriptions WHERE user_id=$1 AND started_at IS NOT NULL) FROM users WHERE id=$1`, userID).
		Scan(&current, &ever); err != nil {
		return err
	}
	if current != nil {
		if *current == partnerID {
			return nil
		}
		return &APIError{Status: 422, Code: "partner_already", Message: "sua conta já está vinculada a outra clínica", Fields: map[string]string{"referral_code": "já vinculada a outra clínica"}}
	}
	if ever {
		return &APIError{Status: 422, Code: "referral_late", Message: "o código da clínica vale só para quem ainda não assinou", Fields: map[string]string{"referral_code": "você já assinou antes"}}
	}
	_, err := tx.Exec(ctx, `UPDATE users SET origin_partner_id=$2, updated_at=now() WHERE id=$1`, userID, partnerID)
	return err
}

// clinicCodeAsReferral: se o cliente digitou o código de uma clínica no campo de cupom, ele vale como indicação.
func (s *Server) clinicCodeAsReferral(ctx context.Context, coupon, referral string) (string, string) {
	c := strings.ToUpper(strings.TrimSpace(coupon))
	if c != "" && strings.TrimSpace(referral) == "" && s.codeIsPartner(ctx, c) {
		return "", c
	}
	return coupon, referral
}

// myReferral: código, link e prêmios do cliente.
func (s *Server) myReferral(c *fiber.Ctx) error {
	ctx := c.UserContext()
	p := mustPrincipal(c)
	code, err := s.ensureReferralCode(ctx, p.UserID)
	if err != nil {
		return err
	}
	var invited, subscribed, earned, applied int
	if err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users WHERE referred_by_user_id=$1),
		(SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND status<>'CANCELLED'),
		(SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND status='EARNED'),
		(SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND status='APPLIED')`, p.UserID).Scan(&invited, &subscribed, &earned, &applied); err != nil {
		return err
	}
	history, err := s.queryList(ctx, `SELECT r.id, r.status, r.created_at, r.applied_at, r.applied_how, r.applied_cycle_at, split_part(u.name, ' ', 1) AS friend
		FROM referral_rewards r JOIN users u ON u.id=r.referred_id WHERE r.referrer_id=$1 ORDER BY r.created_at DESC LIMIT 50`, p.UserID)
	if err != nil {
		return err
	}
	var by *string
	_ = s.DB.QueryRow(ctx, `SELECT split_part(r.name, ' ', 1) FROM users u JOIN users r ON r.id=u.referred_by_user_id WHERE u.id=$1`, p.UserID).Scan(&by)
	return c.JSON(fiber.Map{"code": code, "link": s.Cfg.PublicBaseURL + "/cadastro?indicacao=" + code, "invited": invited, "subscribed": subscribed,
		"credits_available": earned, "credits_used": applied, "history": history, "referred_by": by})
}

// recordReferralReward: o amigo pagou a 1ª mensalidade → quem indicou ganha 1 mês (uma vez por amigo).
func (s *Server) recordReferralReward(ctx context.Context, tx pgx.Tx, userID, payID string) error {
	var referrer *string
	var friend string
	if err := tx.QueryRow(ctx, `SELECT referred_by_user_id, split_part(name, ' ', 1) FROM users WHERE id=$1`, userID).Scan(&referrer, &friend); err != nil || referrer == nil {
		return err
	}
	var rid string
	err := tx.QueryRow(ctx, `INSERT INTO referral_rewards(referrer_id, referred_id, earned_payment_id) VALUES ($1,$2,$3)
		ON CONFLICT (referred_id) DO NOTHING RETURNING id`, *referrer, userID, payID).Scan(&rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var email, name string
	var active bool
	if err := tx.QueryRow(ctx, `SELECT u.email, split_part(u.name, ' ', 1), u.status='ACTIVE' AND u.deleted_at IS NULL FROM users u WHERE u.id=$1`, *referrer).
		Scan(&email, &name, &active); err != nil || !active {
		return err
	}
	payload := map[string]any{"name": name, "friend": friend, "panel_url": s.Cfg.PublicBaseURL + "/app/indique"}
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: referrer, Channel: notify.Email, Template: "referral_earned", Recipient: email,
		DedupeKey: "referral_earned:" + rid, Payload: payload}); err != nil {
		return err
	}
	return s.enqueuePush(ctx, tx, *referrer, "referral_earned", payload, "referral_earned:"+rid, time.Time{})
}

// releaseAbandonedCredits devolve prêmios reservados em checkouts que não foram concluídos.
func releaseAbandonedCredits(ctx context.Context, db execer) error {
	_, err := db.Exec(ctx, `UPDATE referral_rewards r SET status='EARNED', applied_subscription_id=NULL, applied_at=NULL, applied_how=NULL, updated_at=now()
		FROM subscriptions s WHERE s.id=r.applied_subscription_id AND r.status='APPLIED' AND r.applied_how='NEW_SUBSCRIPTION' AND s.status='EXPIRED'`)
	return err
}

// RunReferralCredits aplica os meses de crédito de quem já paga: pausa a assinatura no Mercado Pago pouco antes
// da próxima cobrança e reativa depois da data, pulando aquela mensalidade (sem estorno).
func (s *Server) RunReferralCredits(ctx context.Context) error {
	if err := releaseAbandonedCredits(ctx, s.DB); err != nil {
		return err
	}
	if !s.MP.Configured() || !s.referralAutoApply(ctx) {
		return nil
	}
	// 1) reativar as que já passaram da data pulada
	rows, err := s.DB.Query(ctx, `SELECT id, mp_preapproval_id FROM subscriptions WHERE status='PAUSED' AND credit_resume_at IS NOT NULL
		AND credit_resume_at <= now() AND mp_preapproval_id IS NOT NULL`)
	if err != nil {
		return err
	}
	type sub struct{ id, mp string }
	var resume []sub
	for rows.Next() {
		var x sub
		if err := rows.Scan(&x.id, &x.mp); err != nil {
			rows.Close()
			return err
		}
		resume = append(resume, x)
	}
	rows.Close()
	for _, x := range resume {
		pre, err := s.MP.UpdatePreapprovalStatus(ctx, x.mp, "authorized")
		if err != nil {
			s.Log.Error("indicação: reativar assinatura", "sub", x.id, "err", err)
			continue
		}
		if err := s.syncSubscription(ctx, pre); err != nil {
			s.Log.Error("indicação: sincronizar reativação", "sub", x.id, "err", err)
		}
		_, _ = s.DB.Exec(ctx, `UPDATE subscriptions SET credit_resume_at=NULL WHERE id=$1 AND status='AUTHORIZED'`, x.id)
	}

	// 2) pausar as que vão cobrar nas próximas 48 h e têm crédito
	rows, err = s.DB.Query(ctx, `SELECT s.id, s.mp_preapproval_id, s.next_billing_at, s.billing_frequency, s.billing_frequency_type, r.id
		FROM subscriptions s JOIN LATERAL (SELECT id FROM referral_rewards WHERE referrer_id=s.user_id AND status='EARNED' ORDER BY created_at LIMIT 1) r ON true
		WHERE s.status='AUTHORIZED' AND s.credit_resume_at IS NULL AND s.mp_preapproval_id IS NOT NULL
		  AND s.next_billing_at BETWEEN now() AND now() + interval '48 hours'`)
	if err != nil {
		return err
	}
	type due struct {
		id, mp, reward string
		next           time.Time
		freq           int
		typ            string
	}
	var pause []due
	for rows.Next() {
		var x due
		if err := rows.Scan(&x.id, &x.mp, &x.next, &x.freq, &x.typ, &x.reward); err != nil {
			rows.Close()
			return err
		}
		pause = append(pause, x)
	}
	rows.Close()
	for _, x := range pause {
		pre, err := s.MP.UpdatePreapprovalStatus(ctx, x.mp, "paused")
		if err != nil {
			s.Log.Error("indicação: pausar assinatura", "sub", x.id, "err", err)
			continue
		}
		// volta 2 dias depois da cobrança pulada (antes da seguinte)
		resumeAt := x.next.Add(48 * time.Hour)
		if _, err := s.DB.Exec(ctx, `UPDATE subscriptions SET credit_resume_at=$2 WHERE id=$1`, x.id, resumeAt); err != nil {
			return err
		}
		if _, err := s.DB.Exec(ctx, `UPDATE referral_rewards SET status='APPLIED', applied_at=now(), applied_how='PAUSED_CYCLE', applied_subscription_id=$2,
			applied_cycle_at=$3, updated_at=now() WHERE id=$1 AND status='EARNED'`, x.reward, x.id, x.next); err != nil {
			return err
		}
		if err := s.syncSubscription(ctx, pre); err != nil {
			s.Log.Error("indicação: sincronizar pausa", "sub", x.id, "err", err)
		}
		_, _ = s.DB.Exec(ctx, `INSERT INTO audit_logs(action, entity_type, entity_id, metadata) VALUES ('referral.credit_applied','subscription',$1,$2)`,
			x.id, map[string]any{"reward_id": x.reward, "skipped_charge": x.next})
	}
	return nil
}

func (s *Server) referralAutoApply(ctx context.Context) bool {
	var on *bool
	_ = s.DB.QueryRow(ctx, `SELECT (value->>'auto_apply')::boolean FROM app_settings WHERE key='referrals'`).Scan(&on)
	return on == nil || *on
}

// ---------------------------------------------------------------- Admin: indicações

func (s *Server) adminReferrals(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `SELECT r.id, r.status, r.created_at, r.applied_at, r.applied_how, r.applied_cycle_at,
		ru.name AS referrer_name, ru.email AS referrer_email, fu.name AS friend_name,
		(SELECT status FROM subscriptions WHERE user_id=r.referrer_id ORDER BY (status IN ('AUTHORIZED','PAUSED')) DESC, created_at DESC LIMIT 1) AS referrer_subscription
		FROM referral_rewards r JOIN users ru ON ru.id=r.referrer_id JOIN users fu ON fu.id=r.referred_id
		ORDER BY r.created_at DESC LIMIT 300`)
	if err != nil {
		return err
	}
	var invited int
	_ = s.DB.QueryRow(c.UserContext(), `SELECT count(*) FROM users WHERE referred_by_user_id IS NOT NULL`).Scan(&invited)
	return c.JSON(fiber.Map{"items": items, "invited": invited, "auto_apply": s.referralAutoApply(c.UserContext())})
}

// adminApplyReferral marca um prêmio como usado manualmente (quando o admin resolve fora do sistema).
func (s *Server) adminApplyReferral(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE referral_rewards SET status='APPLIED', applied_at=now(), applied_how='MANUAL', updated_at=now()
		WHERE id=$1 AND status='EARNED'`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apiErr(409, "invalid_state", "só prêmios disponíveis podem ser marcados como usados")
	}
	s.audit(c, nil, "admin.referral_applied", "referral", id, nil)
	return c.JSON(fiber.Map{"id": id, "status": "APPLIED"})
}

// ---------------------------------------------------------------- utilitários

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
}
