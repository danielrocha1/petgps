package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"petgps/internal/security"
)

// ---------------------------------------------------------------- Histórico de leituras (tutor)

func (s *Server) listMyScans(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	pg := pageOf(c)
	args := []any{p.UserID}
	cond := "se.owner_id=$1"
	if pid := c.Query("pet_id"); uuidRe.MatchString(pid) {
		args = append(args, pid)
		cond += fmt.Sprintf(" AND se.pet_id=$%d", len(args))
	}
	ctx := c.UserContext()
	var total int64
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM scan_events se WHERE `+cond, args...).Scan(&total); err != nil {
		return err
	}
	args = append(args, pg.Limit, pg.Offset)
	items, err := s.queryList(ctx, fmt.Sprintf(`SELECT se.id, se.created_at, se.source, se.location_status, se.suspicious, se.pet_id, p.name AS pet_name,
		t.public_code, l.id AS location_id, l.latitude, l.longitude, l.accuracy_m, l.method, l.precision_level
		FROM scan_events se JOIN nfc_tags t ON t.id=se.tag_id LEFT JOIN pets p ON p.id=se.pet_id
		LEFT JOIN LATERAL (SELECT * FROM location_events le WHERE le.scan_event_id=se.id ORDER BY le.created_at DESC LIMIT 1) l ON true
		WHERE %s ORDER BY se.created_at DESC LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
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

// listMyLocations: pontos para o mapa do tutor (somente do próprio tutor).
func (s *Server) listMyLocations(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	days := c.QueryInt("days", 90)
	if days < 1 || days > 730 {
		days = 90
	}
	args := []any{p.UserID, days}
	cond := "l.owner_id=$1 AND l.created_at > now() - make_interval(days => $2)"
	if pid := c.Query("pet_id"); uuidRe.MatchString(pid) {
		args = append(args, pid)
		cond += " AND l.pet_id=$3"
	}
	items, err := s.queryList(c.UserContext(), `SELECT l.id, l.latitude, l.longitude, l.accuracy_m, l.method, l.precision_level, l.created_at,
		l.captured_at, l.pet_id, p.name AS pet_name, l.scan_event_id
		FROM location_events l LEFT JOIN pets p ON p.id=l.pet_id WHERE `+cond+` ORDER BY l.created_at DESC LIMIT 1000`, args...)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items})
}

// ---------------------------------------------------------------- Preferências de notificação

func (s *Server) getNotifPrefs(c *fiber.Ctx) error {
	items, err := s.queryList(c.UserContext(), `INSERT INTO notification_preferences(user_id) VALUES ($1)
		ON CONFLICT (user_id) DO UPDATE SET user_id=EXCLUDED.user_id
		RETURNING email_enabled, whatsapp_enabled, whatsapp_phone, whatsapp_opt_in_at, notify_scan_without_location, plan_reminders`, mustPrincipal(c).UserID)
	if err != nil {
		return err
	}
	items[0]["whatsapp_available"] = s.whatsAppConfigured()
	return c.JSON(items[0])
}

// whatsAppConfigured indica se há número do WhatsApp Business configurado;
// sem ele a opção some das preferências e nada é enfileirado nesse canal.
func (s *Server) whatsAppConfigured() bool {
	return s.Cfg.WhatsAppToken != "" && s.Cfg.WhatsAppPhoneNumberID != ""
}

func (s *Server) putNotifPrefs(c *fiber.Ctx) error {
	var r struct {
		WhatsAppEnabled           bool    `json:"whatsapp_enabled"`
		WhatsAppPhone             *string `json:"whatsapp_phone"`
		WhatsAppOptIn             bool    `json:"whatsapp_opt_in"`
		NotifyScanWithoutLocation bool    `json:"notify_scan_without_location"`
		PlanReminders             *bool   `json:"plan_reminders"` // ausente: mantém como está
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	v := newV()
	v.phone("whatsapp_phone", &r.WhatsAppPhone)
	if r.WhatsAppEnabled && (r.WhatsAppPhone == nil || !r.WhatsAppOptIn) {
		v.add("whatsapp_opt_in", "para receber alertas por WhatsApp informe o número e autorize o recebimento")
	}
	if err := v.err(); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// e-mail é o canal obrigatório de segurança e de alertas (sempre ativo)
	if _, err := tx.Exec(ctx, `INSERT INTO notification_preferences(user_id, whatsapp_enabled, whatsapp_phone, whatsapp_opt_in_at, notify_scan_without_location, plan_reminders)
		VALUES ($1,$2,$3, CASE WHEN $2 THEN now() END, $4, COALESCE($5::boolean, true))
		ON CONFLICT (user_id) DO UPDATE SET whatsapp_enabled=$2, whatsapp_phone=$3,
		  whatsapp_opt_in_at = CASE WHEN $2 THEN COALESCE(notification_preferences.whatsapp_opt_in_at, now()) ELSE NULL END,
		  notify_scan_without_location=$4, plan_reminders=COALESCE($5::boolean, notification_preferences.plan_reminders), updated_at=now()`,
		p.UserID, r.WhatsAppEnabled, r.WhatsAppPhone, r.NotifyScanWithoutLocation, r.PlanReminders); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO consent_records(subject_type, user_id, purpose, granted, policy_version, ip_hash)
		VALUES ('USER',$1,'WHATSAPP_OPTIN',$2,$3,$4)`, p.UserID, r.WhatsAppEnabled, s.policyVersion(ctx, "privacy"), s.Signer.HashIP(c.IP())); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.getNotifPrefs(c)
}

func (s *Server) myNotifications(c *fiber.Ctx) error {
	if p := mustPrincipal(c); p.Role == "CUSTOMER" {
		ok, err := s.hasFullAccess(c.UserContext(), p.UserID)
		if err != nil {
			return err
		}
		if !ok {
			// O histórico de notificações faz parte da assinatura; os alertas continuam saindo.
			return c.JSON(fiber.Map{"items": []any{}, "locked": true})
		}
	}
	pg := pageOf(c)
	items, err := s.queryList(c.UserContext(), `SELECT id, channel, template, status, attempts, created_at, sent_at
		FROM notification_logs WHERE user_id=$1 AND template <> 'subscribe_reminder' ORDER BY created_at DESC LIMIT $2 OFFSET $3`, mustPrincipal(c).UserID, pg.Limit, pg.Offset)
	if err != nil {
		return err
	}
	var seen *time.Time
	if err := s.DB.QueryRow(c.UserContext(), `SELECT notifications_seen_at FROM users WHERE id=$1`, mustPrincipal(c).UserID).Scan(&seen); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"items": items, "seen_at": seen})
}

// markNotificationsSeen: o usuário abriu o sino; o que chegou até agora deixa de contar como novo.
func (s *Server) markNotificationsSeen(c *fiber.Ctx) error {
	if _, err := s.DB.Exec(c.UserContext(), `UPDATE users SET notifications_seen_at=now() WHERE id=$1`, mustPrincipal(c).UserID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// ---------------------------------------------------------------- LGPD: portabilidade e exclusão

func (s *Server) exportMyData(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	ctx := c.UserContext()
	q := map[string]string{
		"conta":                 `SELECT id, name, email, phone, role, email_verified_at, created_at, terms_accepted_at, terms_version FROM users WHERE id=$1`,
		"animais":               `SELECT p.*, pp.physical_traits, pp.behavior, pp.medical_info, pp.medical_info_public, pp.notes, pp.public_message, pp.contact_phone FROM pets p JOIN pet_profiles pp ON pp.pet_id=p.id WHERE p.owner_id=$1`,
		"contatos_emergencia":   `SELECT id, pet_id, name, phone, relationship, show_public, created_at FROM emergency_contacts WHERE owner_id=$1`,
		"tags":                  `SELECT id, public_code, status, activated_at, pet_id FROM nfc_tags WHERE owner_id=$1`,
		"leituras":              `SELECT id, tag_id, pet_id, source, location_status, created_at FROM scan_events WHERE owner_id=$1 ORDER BY created_at`,
		"localizacoes":          `SELECT id, scan_event_id, latitude, longitude, accuracy_m, method, precision_level, created_at FROM location_events WHERE owner_id=$1 ORDER BY created_at`,
		"assinaturas":           `SELECT id, plan_id, status, amount_cents, billing_frequency, billing_frequency_type, commitment_months, started_at, cancelled_at, created_at FROM subscriptions WHERE user_id=$1`,
		"pagamentos":            `SELECT id, kind, status, amount_cents, currency, paid_at, created_at FROM payments WHERE user_id=$1`,
		"consentimentos":        `SELECT purpose, granted, policy_version, created_at FROM consent_records WHERE user_id=$1 ORDER BY created_at`,
		"notificacoes":          `SELECT channel, template, status, created_at, sent_at FROM notification_logs WHERE user_id=$1 ORDER BY created_at`,
		"preferencias":          `SELECT * FROM notification_preferences WHERE user_id=$1`,
		"saude":                 `SELECT h.* FROM pet_health h JOIN pets p ON p.id=h.pet_id WHERE p.owner_id=$1`,
		"saude_registros":       `SELECT r.* FROM pet_health_records r JOIN pets p ON p.id=r.pet_id WHERE p.owner_id=$1 ORDER BY r.applied_on`,
		"indicacoes":            `SELECT id, status, created_at, applied_at, applied_how FROM referral_rewards WHERE referrer_id=$1`,
		"cupons_usados":         `SELECT c.code, r.created_at FROM coupon_redemptions r JOIN coupons c ON c.id=r.coupon_id WHERE r.user_id=$1`,
		"aparelhos_push":        `SELECT id, user_agent, created_at, last_used_at FROM push_subscriptions WHERE user_id=$1`,
		"sessoes":               `SELECT created_at, last_seen_at, user_agent, revoked_at FROM sessions WHERE user_id=$1`,
	}
	out := map[string]any{"gerado_em": s.Now().UTC(), "formato": "PETGPS export v1"}
	for k, sql := range q {
		items, err := s.queryList(ctx, sql, p.UserID)
		if err != nil {
			return err
		}
		out[k] = items
	}
	s.audit(c, nil, "lgpd.export", "user", p.UserID, nil)
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	c.Set("Content-Type", "application/json; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="petgps-meus-dados.json"`)
	return c.Send(b)
}

func (s *Server) deleteMyAccount(c *fiber.Ctx) error {
	var r struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	if strings.ToUpper(strings.TrimSpace(r.Confirm)) != "EXCLUIR" {
		return &APIError{Status: 422, Code: "validation", Message: "digite EXCLUIR para confirmar", Fields: map[string]string{"confirm": "digite EXCLUIR"}}
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	if p.Role != "CUSTOMER" {
		return apiErr(403, "forbidden", "contas administrativas e de parceiros são encerradas pelo administrador")
	}
	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, p.UserID).Scan(&hash); err != nil {
		return err
	}
	if !security.VerifyPassword(r.Password, hash) {
		return &APIError{Status: 422, Code: "validation", Message: "senha incorreta", Fields: map[string]string{"password": "incorreta"}}
	}
	// encerra cobranças antes de apagar qualquer dado
	if err := s.cancelLiveSubscriptions(ctx, p.UserID, "exclusão de conta (LGPD)"); err != nil {
		return apiErr(502, "billing_error", "não foi possível cancelar a assinatura no Mercado Pago agora; tente novamente em instantes")
	}
	keys, err := s.anonymizeUser(ctx, p.UserID)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := s.Store.Delete(ctx, k); err != nil {
			s.Log.Warn("falha ao remover foto na exclusão de conta", "key", k, "err", err)
		}
	}
	s.audit(c, nil, "lgpd.account_deleted", "user", p.UserID, nil)
	s.clearSessionCookie(c)
	return c.JSON(fiber.Map{"deleted": true})
}

// anonymizeUser remove dados pessoais e mantém apenas registros exigidos por obrigação legal/fiscal
// (pagamentos), desvinculados de dados identificáveis. Retorna chaves de fotos a apagar.
func (s *Server) anonymizeUser(ctx context.Context, userID string) ([]string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var keys []string
	rows, err := tx.Query(ctx, `SELECT photo_key FROM pets WHERE owner_id=$1 AND photo_key IS NOT NULL
		UNION ALL SELECT ph.photo_key FROM pet_photos ph JOIN pets p ON p.id=ph.pet_id WHERE p.owner_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil {
			keys = append(keys, k)
		}
	}
	rows.Close()
	random, _ := security.NewToken()
	stmts := []string{
		`UPDATE nfc_tags SET status='RETIRED', updated_at=now() WHERE owner_id=$1 AND status IN ('ACTIVE','BLOCKED','LOST')`,
		`DELETE FROM location_events WHERE owner_id=$1`,
		`UPDATE scan_events SET ip_hash=NULL, user_agent=NULL WHERE owner_id=$1`,
		`DELETE FROM emergency_contacts WHERE owner_id=$1`,
		`UPDATE pet_profiles SET physical_traits='', behavior='', medical_info='', notes='', public_message='', contact_phone=NULL
		   WHERE pet_id IN (SELECT id FROM pets WHERE owner_id=$1)`,
		`UPDATE pets SET name='Removido', breed=NULL, color=NULL, birth_date=NULL, photo_key=NULL, status='INACTIVE',
		   deleted_at=COALESCE(deleted_at, now()) WHERE owner_id=$1`,
		`DELETE FROM notification_preferences WHERE user_id=$1`,
		`DELETE FROM push_subscriptions WHERE user_id=$1`,
		`DELETE FROM pet_health WHERE pet_id IN (SELECT id FROM pets WHERE owner_id=$1)`,
		`DELETE FROM pet_health_records WHERE pet_id IN (SELECT id FROM pets WHERE owner_id=$1)`,
		`DELETE FROM pet_photos WHERE pet_id IN (SELECT id FROM pets WHERE owner_id=$1)`,
		`UPDATE notification_logs SET recipient='removido', payload='{}' WHERE user_id=$1`,
		`UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,
		`DELETE FROM user_tokens WHERE user_id=$1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, userID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET email='excluido+'||id||'@invalid.petgps', name='Conta excluída', phone=NULL, referral_code=NULL,
		password_hash=$2, status='DELETED', deleted_at=now(), updated_at=now() WHERE id=$1`, userID, "!"+random); err != nil {
		return nil, err
	}
	return keys, tx.Commit(ctx)
}

// ---------------------------------------------------------------- Retenção de dados

// RunRetention aplica a política de retenção configurada em app_settings.retention.
func (s *Server) RunRetention(ctx context.Context) error {
	var raw []byte
	if err := s.DB.QueryRow(ctx, `SELECT value FROM app_settings WHERE key='retention'`).Scan(&raw); err != nil {
		return err
	}
	var r struct {
		LocationDays     int `json:"location_days"`
		ScanIPHashDays   int `json:"scan_ip_hash_days"`
		NotificationDays int `json:"notification_log_days"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	jobs := []struct {
		days int
		sql  string
	}{
		{r.LocationDays, `DELETE FROM location_events WHERE created_at < now() - make_interval(days => $1)`},
		{r.ScanIPHashDays, `UPDATE scan_events SET ip_hash=NULL, user_agent=NULL WHERE created_at < now() - make_interval(days => $1) AND ip_hash IS NOT NULL`},
		{r.NotificationDays, `DELETE FROM notification_logs WHERE created_at < now() - make_interval(days => $1) AND status IN ('SENT','FAILED','CANCELLED')`},
		{30, `DELETE FROM sessions WHERE expires_at < now() - make_interval(days => $1) OR revoked_at < now() - make_interval(days => $1)`},
		{30, `DELETE FROM user_tokens WHERE expires_at < now() - make_interval(days => $1)`},
	}
	for _, j := range jobs {
		if j.days <= 0 {
			continue
		}
		tag, err := s.DB.Exec(ctx, j.sql, j.days)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			s.Log.Info("retenção aplicada", "rows", tag.RowsAffected(), "sql", strings.Fields(j.sql)[0]+" "+strings.Fields(j.sql)[2])
		}
	}
	return nil
}

// RunMaintenance roda tarefas periódicas (retenção diária e reprocessamento de webhooks falhos).
func (s *Server) RunMaintenance(ctx context.Context) {
	retention := time.NewTicker(6 * time.Hour)
	webhooks := time.NewTicker(time.Minute)
	defer retention.Stop()
	defer webhooks.Stop()
	if err := s.RunRetention(ctx); err != nil {
		s.Log.Error("retenção", "err", err)
	}
	health := time.NewTicker(time.Hour)
	defer health.Stop()
	if err := s.RunHealthReminders(ctx); err != nil {
		s.Log.Error("lembretes de saúde", "err", err)
	}
	if err := s.RunPlanReminders(ctx); err != nil {
		s.Log.Error("lembretes de plano", "err", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-retention.C:
			if err := s.RunRetention(ctx); err != nil {
				s.Log.Error("retenção", "err", err)
			}
		case <-webhooks.C:
			s.retryPaymentEvents(ctx)
		case <-health.C:
			if err := s.RunHealthReminders(ctx); err != nil {
				s.Log.Error("lembretes de saúde", "err", err)
			}
			if err := s.RunPlanReminders(ctx); err != nil {
				s.Log.Error("lembretes de plano", "err", err)
			}
			if err := s.RunReferralCredits(ctx); err != nil {
				s.Log.Error("créditos de indicação", "err", err)
			}
		}
	}
}
