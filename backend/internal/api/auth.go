package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
	"petgps/internal/security"
)

const sessionCookie = "petgps_session"

type Principal struct {
	UserID        string  `json:"id"`
	Email         string  `json:"email"`
	Name          string  `json:"name"`
	Role          string  `json:"role"`
	PartnerID     *string `json:"partner_id"`
	EmailVerified bool    `json:"email_verified"`
	SessionID     string  `json:"-"`
	perms         map[string]bool
}

func (p *Principal) Can(perm string) bool { return p != nil && p.perms[perm] }

func principalOf(c *fiber.Ctx) *Principal {
	p, _ := c.Locals("principal").(*Principal)
	return p
}

func mustPrincipal(c *fiber.Ctx) *Principal { return principalOf(c) }

// dummyHash é usado para gastar o mesmo tempo quando o e-mail não existe (evita enumeração).
var dummyHash, _ = security.HashPassword("dummy-password-0000")

// ---------------------------------------------------------------- Middlewares

func (s *Server) requireAuth(c *fiber.Ctx) error {
	tok := c.Cookies(sessionCookie)
	if tok == "" || len(tok) > 100 {
		return errUnauthorized
	}
	var p Principal
	var lastSeen time.Time
	err := s.DB.QueryRow(c.UserContext(), `
		SELECT s.id, u.id, u.email, u.name, u.role, pu.partner_id, u.email_verified_at IS NOT NULL, s.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		LEFT JOIN partner_users pu ON pu.user_id = u.id
		WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now()
		  AND u.status='ACTIVE' AND u.deleted_at IS NULL`, security.HashToken(tok)).
		Scan(&p.SessionID, &p.UserID, &p.Email, &p.Name, &p.Role, &p.PartnerID, &p.EmailVerified, &lastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		s.clearSessionCookie(c)
		return errUnauthorized
	}
	if err != nil {
		return err
	}
	p.perms = s.perms[p.Role]
	if time.Since(lastSeen) > 5*time.Minute {
		_, _ = s.DB.Exec(c.UserContext(), `UPDATE sessions SET last_seen_at=now() WHERE id=$1`, p.SessionID)
	}
	c.Locals("principal", &p)
	return c.Next()
}

func (s *Server) requirePerm(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !principalOf(c).Can(perm) {
			return errForbidden
		}
		return c.Next()
	}
}

// requirePartner garante que o usuário pertence a um parceiro ativo. O partner_id usado
// em TODAS as consultas do painel de parceiro vem daqui, nunca da requisição.
func (s *Server) requirePartner(c *fiber.Ctx) error {
	p := principalOf(c)
	if p == nil || p.PartnerID == nil || (p.Role != "PARTNER_ADMIN" && p.Role != "PARTNER_OPERATOR") {
		return errForbidden
	}
	var status string
	if err := s.DB.QueryRow(c.UserContext(), `SELECT status FROM partners WHERE id=$1 AND deleted_at IS NULL`, *p.PartnerID).Scan(&status); err != nil || status != "ACTIVE" {
		return apiErr(403, "partner_inactive", "o cadastro do parceiro não está ativo")
	}
	return c.Next()
}

// ---------------------------------------------------------------- Sessão

func (s *Server) startSession(c *fiber.Ctx, userID string) error {
	tok, hash := security.NewToken()
	ua := c.Get("User-Agent")
	if len(ua) > 300 {
		ua = ua[:300]
	}
	exp := s.Now().Add(s.Cfg.SessionTTL)
	if _, err := s.DB.Exec(c.UserContext(), `INSERT INTO sessions(user_id, token_hash, user_agent, ip_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		userID, hash, ua, s.Signer.HashIP(c.IP()), exp); err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: tok, Path: "/", Expires: exp, HTTPOnly: true, Secure: s.Cfg.CookieSecure, SameSite: "Lax"})
	return nil
}

func (s *Server) clearSessionCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: "", Path: "/", Expires: time.Unix(0, 0), HTTPOnly: true, Secure: s.Cfg.CookieSecure, SameSite: "Lax"})
}

// ---------------------------------------------------------------- Cadastro / login

type registerReq struct {
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Password     string  `json:"password"`
	Phone        *string `json:"phone"`
	ReferralCode *string `json:"referral_code"`
	AcceptTerms  bool    `json:"accept_terms"`
	TagCode      string  `json:"tag_code"` // quem tem uma tag ainda não ativada se cadastra mesmo com o autocadastro fechado
	Pet          *petIn  `json:"pet"`      // com a tag: o animal é cadastrado e a tag ativada junto com a conta
}

// tagSignupMaxAccounts: contas criadas por dia com a mesma tag enquanto ela não é ativada (além do limite por IP).
const tagSignupMaxAccounts = 3

// checkTagSignup confere se a tag existe e está livre antes de criar a conta. O código (~50 bits, aleatório) só é
// conhecido por quem leu a tag. A tag só é vinculada depois,
// na ativação, quando o animal já existe. Devolve o id da tag e o parceiro que a vendeu, se houver.
func (s *Server) checkTagSignup(c *fiber.Ctx, code string) (string, *string, error) {
	ctx := c.UserContext()
	invalid := &APIError{Status: 422, Code: "tag_unavailable", Message: "esta tag não está disponível para ativação; confira o código",
		Fields: map[string]string{"tag_code": "código inválido ou tag já ativada"}}
	norm := security.NormalizePublicCode(code)
	if norm == "" {
		return "", nil, invalid
	}
	var id, status string
	var partnerID *string
	err := s.DB.QueryRow(ctx, `SELECT id, status, partner_id FROM nfc_tags WHERE public_code=$1`, norm).Scan(&id, &status, &partnerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, invalid
	}
	if err != nil {
		return "", nil, err
	}
	if !activatable(status) {
		return "", nil, invalid
	}
	var accounts int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE entity_type='tag' AND entity_id=$1
		AND action='tag.signup' AND created_at > now()-interval '1 day'`, id).Scan(&accounts); err != nil {
		return "", nil, err
	}
	if accounts >= tagSignupMaxAccounts {
		return "", nil, apiErr(429, "tag_locked", "muitas tentativas com esta tag; tente mais tarde ou fale com a PETGPS")
	}
	return id, partnerID, nil
}

func (s *Server) register(c *fiber.Ctx) error {
	var r registerReq
	if err := bind(c, &r); err != nil {
		return err
	}
	withTag := strings.TrimSpace(r.TagCode) != ""
	if !s.Cfg.PublicSignup && !withTag {
		return apiErr(403, "signup_closed", "para criar a conta é preciso ter uma tag PETGPS")
	}
	v := newV()
	v.str("name", &r.Name, 2, 120)
	v.email("email", &r.Email)
	v.phone("phone", &r.Phone)
	if err := security.ValidatePassword(r.Password); err != nil {
		v.add("password", err.Error())
	}
	if !r.AcceptTerms {
		v.add("accept_terms", "é necessário aceitar os termos de uso e a política de privacidade")
	}
	if err := v.err(); err != nil {
		return err
	}
	if r.Pet != nil {
		if !withTag {
			return &APIError{Status: 422, Code: "validation", Message: "informe o código da tag", Fields: map[string]string{"tag_code": "obrigatório"}}
		}
		if err := r.Pet.validate(); err != nil {
			return prefixFields(err, "pet.")
		}
	}
	ctx := c.UserContext()
	// o código de indicação pode ser de uma clínica parceira (origem comercial) ou de um cliente (indique um amigo)
	var partnerID, referrerID *string
	if r.ReferralCode != nil && strings.TrimSpace(*r.ReferralCode) != "" {
		code := strings.ToUpper(strings.TrimSpace(*r.ReferralCode))
		var id string
		err := s.DB.QueryRow(ctx, `SELECT id FROM partners WHERE referral_code=$1 AND status='ACTIVE' AND deleted_at IS NULL`, code).Scan(&id)
		if err == nil {
			partnerID = &id
		} else if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE referral_code=$1 AND role='CUSTOMER' AND status='ACTIVE' AND deleted_at IS NULL`, code).Scan(&id); err == nil {
			referrerID = &id
		} else {
			return &APIError{Status: 422, Code: "validation", Message: "código de indicação inválido", Fields: map[string]string{"referral_code": "código não encontrado"}}
		}
	}
	var tagID string
	if withTag {
		id, tagPartner, err := s.checkTagSignup(c, r.TagCode)
		if err != nil {
			return err
		}
		tagID = id
		if tagPartner != nil { // tag do estoque de um parceiro: a origem comercial é dele
			partnerID = tagPartner
		}
	}
	hash, err := security.HashPassword(r.Password)
	if err != nil {
		return err
	}
	// conta, animal e ativação da tag entram juntos: se algo falhar, não sobra conta sem pet
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	userID, err := s.createUserTx(ctx, tx, r.Name, r.Email, hash, r.Phone, "CUSTOMER", partnerID, c)
	if err != nil {
		return err
	}
	out := fiber.Map{"id": userID}
	if tagID != "" {
		s.audit(c, tx, "tag.signup", "tag", tagID, map[string]any{"user_id": userID})
	}
	if r.Pet != nil {
		petID, err := s.insertPet(ctx, tx, userID, nil, *r.Pet)
		if err != nil {
			return err
		}
		t, err := s.lockTagByCode(ctx, tx, r.TagCode)
		if err != nil {
			return tagFieldErr(err)
		}
		if !activatable(t.Status) { // outra pessoa ativou neste meio-tempo
			return tagFieldErr(errTagUnavailable)
		}
		if err := s.activateTag(ctx, tx, t, petID, userID, userID, nil); err != nil {
			return err
		}
		s.audit(c, tx, "tag.activated", "tag", t.ID, map[string]any{"pet_id": petID, "user_id": userID})
		out["pet_id"], out["tag_display_code"] = petID, security.FormatPublicCode(t.Code)
	}
	if referrerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET referred_by_user_id=$2 WHERE id=$1`, userID, *referrerID); err != nil {
			return err
		}
	}
	if err := s.sendVerificationTx(ctx, tx, userID, r.Email, r.Name); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if err := s.startSession(c, userID); err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

// createUser grava usuário + consentimentos + preferências numa transação.
func (s *Server) createUser(ctx context.Context, name, email, hash string, phone *string, role string, partnerID *string, c *fiber.Ctx) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	id, err := s.createUserTx(ctx, tx, name, email, hash, phone, role, partnerID, c)
	if err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

// createUserTx grava usuário + consentimentos + preferências dentro de uma transação já aberta.
func (s *Server) createUserTx(ctx context.Context, tx pgx.Tx, name, email, hash string, phone *string, role string, partnerID *string, c *fiber.Ctx) (string, error) {
	ver := s.policyVersion(ctx, "terms")
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO users(name, email, password_hash, phone, role, origin_partner_id, terms_accepted_at, terms_version)
		VALUES ($1,$2,$3,$4,$5,$6,now(),$7) RETURNING id`, name, email, hash, phone, role, partnerID, ver).Scan(&id)
	if isUniqueViolation(err, "users_email_key") {
		return "", &APIError{Status: 409, Code: "email_taken", Message: "este e-mail já está cadastrado", Fields: map[string]string{"email": "já cadastrado"}}
	}
	if err != nil {
		return "", err
	}
	ipHash := s.Signer.HashIP(c.IP())
	for _, purpose := range []string{"TERMS", "PRIVACY"} {
		if _, err := tx.Exec(ctx, `INSERT INTO consent_records(subject_type, user_id, purpose, granted, policy_version, ip_hash) VALUES ('USER',$1,$2,true,$3,$4)`,
			id, purpose, ver, ipHash); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notification_preferences(user_id) VALUES ($1)`, id); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Server) policyVersion(ctx context.Context, key string) string {
	var v string
	if err := s.DB.QueryRow(ctx, `SELECT value->>$1 FROM app_settings WHERE key='policy_versions'`, key).Scan(&v); err != nil || v == "" {
		return "unknown"
	}
	return v
}

func (s *Server) issueUserToken(ctx context.Context, db execer, userID, purpose string, ttl time.Duration) (string, error) {
	tok, hash := security.NewToken()
	_, err := db.Exec(ctx, `INSERT INTO user_tokens(user_id, purpose, token_hash, expires_at) VALUES ($1,$2,$3,$4)`,
		userID, purpose, hash, s.Now().Add(ttl))
	return tok, err
}

func (s *Server) sendVerification(ctx context.Context, userID, email, name string) error {
	return s.sendVerificationTx(ctx, s.DB, userID, email, name)
}

func (s *Server) sendVerificationTx(ctx context.Context, db execer, userID, email, name string) error {
	tok, err := s.issueUserToken(ctx, db, userID, "EMAIL_VERIFY", 48*time.Hour)
	if err != nil {
		return err
	}
	_, err = notify.Enqueue(ctx, db, notify.Notification{
		UserID: &userID, Channel: notify.Email, Template: "email_verify", Recipient: email,
		Payload:   map[string]any{"name": name, "link": s.Cfg.PublicBaseURL + "/verificar-email?token=" + tok},
		DedupeKey: "email_verify:" + tok[:16],
	})
	return err
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) login(c *fiber.Ctx) error {
	var r loginReq
	if err := bind(c, &r); err != nil {
		return err
	}
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	ctx := c.UserContext()
	var id, hash, status string
	var locked *time.Time
	err := s.DB.QueryRow(ctx, `SELECT id, password_hash, status, locked_until FROM users WHERE email=$1 AND deleted_at IS NULL`, r.Email).
		Scan(&id, &hash, &status, &locked)
	invalid := apiErr(401, "invalid_credentials", "e-mail ou senha incorretos")
	if errors.Is(err, pgx.ErrNoRows) {
		security.VerifyPassword(r.Password, dummyHash)
		return invalid
	}
	if err != nil {
		return err
	}
	if locked != nil && locked.After(s.Now()) {
		return apiErr(429, "locked", "muitas tentativas; tente novamente em alguns minutos")
	}
	if !security.VerifyPassword(r.Password, hash) {
		_, _ = s.DB.Exec(ctx, `UPDATE users SET failed_logins = failed_logins+1,
			locked_until = CASE WHEN failed_logins+1 >= 5 THEN now() + interval '15 minutes' ELSE locked_until END
			WHERE id=$1`, id)
		return invalid
	}
	if status != "ACTIVE" {
		return apiErr(403, "account_disabled", "conta desativada; fale com o suporte")
	}
	_, _ = s.DB.Exec(ctx, `UPDATE users SET failed_logins=0, locked_until=NULL WHERE id=$1`, id)
	if err := s.startSession(c, id); err != nil {
		return err
	}
	return s.meByID(c, id)
}

func (s *Server) logout(c *fiber.Ctx) error {
	if tok := c.Cookies(sessionCookie); tok != "" {
		_, _ = s.DB.Exec(c.UserContext(), `UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, security.HashToken(tok))
	}
	s.clearSessionCookie(c)
	return c.SendStatus(204)
}

// consumeToken valida e marca como usado um token de e-mail/senha.
func (s *Server) consumeToken(ctx context.Context, tx pgx.Tx, tok, purpose string) (string, error) {
	if len(tok) < 20 || len(tok) > 100 {
		return "", apiErr(400, "invalid_token", "link inválido ou expirado")
	}
	var userID string
	err := tx.QueryRow(ctx, `UPDATE user_tokens SET used_at=now()
		WHERE token_hash=$1 AND purpose=$2 AND used_at IS NULL AND expires_at > now() RETURNING user_id`,
		security.HashToken(tok), purpose).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apiErr(400, "invalid_token", "link inválido ou expirado")
	}
	return userID, err
}

func (s *Server) verifyEmail(c *fiber.Ctx) error {
	var r struct {
		Token string `json:"token"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	uid, err := s.consumeToken(ctx, tx, r.Token, "EMAIL_VERIFY")
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at=COALESCE(email_verified_at, now()), updated_at=now() WHERE id=$1`, uid); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"verified": true})
}

func (s *Server) resendVerification(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	if p.EmailVerified {
		return c.JSON(fiber.Map{"verified": true})
	}
	if err := s.sendVerification(c.UserContext(), p.UserID, p.Email, p.Name); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"sent": true})
}

func (s *Server) forgotPassword(c *fiber.Ctx) error {
	var r struct {
		Email string `json:"email"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	ctx := c.UserContext()
	email := strings.ToLower(strings.TrimSpace(r.Email))
	var id string
	err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE email=$1 AND status='ACTIVE' AND deleted_at IS NULL`, email).Scan(&id)
	if err == nil {
		// no máximo 3 pedidos por hora por usuário
		var recent int
		_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM user_tokens WHERE user_id=$1 AND purpose='PASSWORD_RESET' AND created_at > now()-interval '1 hour'`, id).Scan(&recent)
		if recent < 3 {
			tok, err := s.issueUserToken(ctx, s.DB, id, "PASSWORD_RESET", time.Hour)
			if err != nil {
				return err
			}
			if _, err := notify.Enqueue(ctx, s.DB, notify.Notification{UserID: &id, Channel: notify.Email, Template: "password_reset",
				Recipient: email, Payload: map[string]any{"link": s.Cfg.PublicBaseURL + "/redefinir-senha?token=" + tok},
				DedupeKey: "password_reset:" + tok[:16]}); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// resposta idêntica exista ou não o e-mail
	return c.JSON(fiber.Map{"message": "se o e-mail estiver cadastrado, você receberá um link em instantes"})
}

func (s *Server) resetPassword(c *fiber.Ctx) error {
	var r struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if err := security.ValidatePassword(r.Password); err != nil {
		return &APIError{Status: 422, Code: "validation", Message: err.Error(), Fields: map[string]string{"password": err.Error()}}
	}
	hash, err := security.HashPassword(r.Password)
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	uid, err := s.consumeToken(ctx, tx, r.Token, "PASSWORD_RESET")
	if err != nil {
		return err
	}
	var email string
	// o link de redefinição chegou ao e-mail, então ele também fica verificado
	if err := tx.QueryRow(ctx, `UPDATE users SET password_hash=$2, failed_logins=0, locked_until=NULL,
		email_verified_at=COALESCE(email_verified_at, now()), updated_at=now() WHERE id=$1 RETURNING email`, uid, hash).Scan(&email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, uid); err != nil {
		return err
	}
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &uid, Channel: notify.Email, Template: "profile_changed", Recipient: email,
		Payload:   map[string]any{"change": "senha redefinida", "when": fmtWhen(s.Now()), "panel_url": s.Cfg.PublicBaseURL + "/app/seguranca"},
		DedupeKey: "pwreset_done:" + uid + ":" + s.Now().Format(time.RFC3339Nano)}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"reset": true})
}

// ---------------------------------------------------------------- Conta

func (s *Server) me(c *fiber.Ctx) error { return s.meByID(c, mustPrincipal(c).UserID) }

func (s *Server) meByID(c *fiber.Ctx, id string) error {
	var out struct {
		ID            string     `json:"id"`
		Name          string     `json:"name"`
		Email         string     `json:"email"`
		Phone         *string    `json:"phone"`
		Role          string     `json:"role"`
		EmailVerified bool       `json:"email_verified"`
		PartnerID     *string    `json:"partner_id"`
		PartnerName   *string    `json:"partner_name"`
		Permissions   []string   `json:"permissions"`
		FullAccess    bool       `json:"full_access"`   // tutor com assinatura ativa ou no mês grátis (sempre true para outros papéis)
		TrialEndsAt   *time.Time `json:"trial_ends_at"` // mês grátis da primeira tag (pode já ter terminado)
	}
	err := s.DB.QueryRow(c.UserContext(), `SELECT u.id, u.name, u.email, u.phone, u.role, u.email_verified_at IS NOT NULL, pu.partner_id, p.name, u.trial_ends_at
		FROM users u LEFT JOIN partner_users pu ON pu.user_id=u.id LEFT JOIN partners p ON p.id=pu.partner_id WHERE u.id=$1`, id).
		Scan(&out.ID, &out.Name, &out.Email, &out.Phone, &out.Role, &out.EmailVerified, &out.PartnerID, &out.PartnerName, &out.TrialEndsAt)
	if err != nil {
		return err
	}
	out.FullAccess = true
	if out.Role == "CUSTOMER" {
		if out.FullAccess, err = s.hasFullAccess(c.UserContext(), out.ID); err != nil {
			return err
		}
	}
	out.Permissions = []string{}
	for p := range s.perms[out.Role] {
		out.Permissions = append(out.Permissions, p)
	}
	return c.JSON(out)
}

func (s *Server) updateMe(c *fiber.Ctx) error {
	var r struct {
		Name  string  `json:"name"`
		Phone *string `json:"phone"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.str("name", &r.Name, 2, 120)
	v.phone("phone", &r.Phone)
	if err := v.err(); err != nil {
		return err
	}
	p := mustPrincipal(c)
	if _, err := s.DB.Exec(c.UserContext(), `UPDATE users SET name=$2, phone=$3, updated_at=now() WHERE id=$1`, p.UserID, r.Name, r.Phone); err != nil {
		return err
	}
	s.audit(c, nil, "user.profile_updated", "user", p.UserID, nil)
	return s.meByID(c, p.UserID)
}

func (s *Server) changePassword(c *fiber.Ctx) error {
	var r struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if err := security.ValidatePassword(r.New); err != nil {
		return &APIError{Status: 422, Code: "validation", Message: err.Error(), Fields: map[string]string{"new_password": err.Error()}}
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, p.UserID).Scan(&hash); err != nil {
		return err
	}
	if !security.VerifyPassword(r.Current, hash) {
		return &APIError{Status: 422, Code: "validation", Message: "senha atual incorreta", Fields: map[string]string{"current_password": "incorreta"}}
	}
	nh, err := security.HashPassword(r.New)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=now() WHERE id=$1`, p.UserID, nh); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND id<>$2 AND revoked_at IS NULL`, p.UserID, p.SessionID); err != nil {
		return err
	}
	if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &p.UserID, Channel: notify.Email, Template: "profile_changed", Recipient: p.Email,
		Payload:   map[string]any{"change": "senha alterada", "when": fmtWhen(s.Now()), "panel_url": s.Cfg.PublicBaseURL + "/app/seguranca"},
		DedupeKey: "pwchange:" + p.UserID + ":" + s.Now().Format(time.RFC3339Nano)}); err != nil {
		return err
	}
	s.audit(c, tx, "user.password_changed", "user", p.UserID, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"changed": true})
}

func (s *Server) listSessions(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	items, err := s.queryList(c.UserContext(), `SELECT id, user_agent, created_at, last_seen_at, expires_at, id=$2 AS current
		FROM sessions WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>now() ORDER BY last_seen_at DESC`, p.UserID, p.SessionID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *Server) revokeSession(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	p := mustPrincipal(c)
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE sessions SET revoked_at=now() WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, id, p.UserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	if id == p.SessionID {
		s.clearSessionCookie(c)
	}
	return c.SendStatus(204)
}

func (s *Server) revokeOtherSessions(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	tag, err := s.DB.Exec(c.UserContext(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND id<>$2 AND revoked_at IS NULL`, p.UserID, p.SessionID)
	if err != nil {
		return err
	}
	s.audit(c, nil, "user.sessions_revoked", "user", p.UserID, map[string]any{"count": tag.RowsAffected()})
	return c.JSON(fiber.Map{"revoked": tag.RowsAffected()})
}
