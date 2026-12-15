package api

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"petgps/internal/notify"
)

// Lembretes de plano: o aviso de que o mês grátis está acabando (uma vez, 3 dias antes) e o convite diário para
// assinar, enviado a quem não tem assinatura.
const (
	trialEndingDays   = 3
	remindersFromHour = 9 // horário de Brasília
	remindersToHour   = 20
)

// subscribeHeadlines: um assunto por dia, em rodízio, para não repetir o mesmo e-mail. {pet} vira o nome do animal.
var subscribeHeadlines = []struct{ subject, text string }{
	{"veja no mapa onde a tag foi lida", "Com um plano, cada localização compartilhada por quem encontrar {pet} aparece no seu mapa."},
	{"mais gente para atender quem encontrar", "Com um plano, seus contatos de emergência aparecem na página da tag. Se você não puder atender, outra pessoa atende."},
	{"saiba quando a tag foi lida", "Com um plano, você vê o histórico de todas as leituras da tag de {pet}, com data e hora."},
	{"todos os alertas em um só lugar", "Com um plano, o histórico de alertas fica guardado no seu painel, para você consultar quando precisar."},
}

// dailyReminderOn: liga/desliga geral do convite diário (Admin › Configurações).
func (s *Server) dailyReminderOn(ctx context.Context) bool {
	var raw []byte
	if err := s.DB.QueryRow(ctx, `SELECT value FROM app_settings WHERE key='reminders'`).Scan(&raw); err != nil {
		return false
	}
	var cfg struct {
		Daily bool `json:"subscribe_daily"`
	}
	return json.Unmarshal(raw, &cfg) == nil && cfg.Daily
}

// RunPlanReminders roda de hora em hora e só enfileira em horário comercial; a dedupe_key garante um envio por
// cliente (fim do mês grátis) ou por cliente e dia (convite para assinar).
func (s *Server) RunPlanReminders(ctx context.Context) error {
	now := s.Now().In(brTZ)
	if now.Hour() < remindersFromHour || now.Hour() >= remindersToHour || !s.MP.Configured() {
		return nil
	}
	if err := s.trialEndingReminders(ctx); err != nil {
		return err
	}
	if !s.dailyReminderOn(ctx) {
		return nil
	}
	return s.dailySubscribeReminders(ctx, now)
}

type reminderTarget struct {
	userID, email, name string
	pet                 *string
	trialEnds           *time.Time
}

// reminderTargets lista clientes ativos sem assinatura que atendem à condição cond (SQL fixo, sem dados externos).
func (s *Server) reminderTargets(ctx context.Context, cond string, args ...any) ([]reminderTarget, error) {
	rows, err := s.DB.Query(ctx, `SELECT u.id, u.email, u.name, u.trial_ends_at,
		(SELECT p.name FROM pets p WHERE p.owner_id=u.id AND p.deleted_at IS NULL ORDER BY p.created_at LIMIT 1)
		FROM users u LEFT JOIN notification_preferences np ON np.user_id=u.id
		WHERE u.role='CUSTOMER' AND u.status='ACTIVE' AND u.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id=u.id AND s.status IN ('AUTHORIZED','PAUSED'))
		  AND `+cond, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []reminderTarget
	for rows.Next() {
		var r reminderTarget
		if err := rows.Scan(&r.userID, &r.email, &r.name, &r.trialEnds, &r.pet); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func firstName(n string) string { n, _, _ = strings.Cut(strings.TrimSpace(n), " "); return n }

func (r reminderTarget) petName() string {
	if r.pet == nil || *r.pet == "" {
		return "seu pet"
	}
	return *r.pet
}

func (s *Server) trialEndingReminders(ctx context.Context) error {
	list, err := s.reminderTargets(ctx, `u.trial_ends_at > now() AND u.trial_ends_at <= now() + make_interval(days => $1)`, trialEndingDays)
	if err != nil {
		return err
	}
	for _, r := range list {
		payload := map[string]any{"name": firstName(r.name), "pet_name": r.petName(), "until": r.trialEnds.In(brTZ).Format("02/01/2006"),
			"panel_url": s.Cfg.PublicBaseURL + "/app/assinatura"}
		base := "trial_ending:" + r.userID
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			return err
		}
		_, err = notify.Enqueue(ctx, tx, notify.Notification{UserID: &r.userID, Channel: notify.Email, Template: "trial_ending",
			Recipient: r.email, Payload: payload, DedupeKey: base + ":email"})
		if err == nil {
			err = s.enqueuePush(ctx, tx, r.userID, "trial_ending", payload, base, time.Time{})
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		_ = tx.Rollback(ctx) // sem efeito depois do commit
		if err != nil {
			return err
		}
	}
	return nil
}

// dailySubscribeReminders: só e-mail confirmado, fora do mês grátis, conta com mais de 1 dia e sem pedido de parar.
func (s *Server) dailySubscribeReminders(ctx context.Context, now time.Time) error {
	list, err := s.reminderTargets(ctx, `u.email_verified_at IS NOT NULL AND (u.trial_ends_at IS NULL OR u.trial_ends_at <= now())
		AND u.created_at < now() - interval '1 day' AND COALESCE(np.plan_reminders, true)`)
	if err != nil {
		return err
	}
	h := subscribeHeadlines[now.YearDay()%len(subscribeHeadlines)]
	day := now.Format("2006-01-02")
	for _, r := range list {
		q := "?u=" + r.userID + "&t=" + url.QueryEscape(s.Signer.Sign("stop-reminders", r.userID))
		payload := map[string]any{"name": firstName(r.name), "pet_name": r.petName(), "headline": h.subject,
			"text":               strings.ReplaceAll(h.text, "{pet}", r.petName()),
			"panel_url":          s.Cfg.PublicBaseURL + "/app/assinatura",
			"unsubscribe_url":    s.Cfg.PublicBaseURL + "/lembretes/parar" + q,
			"unsubscribe_1click": s.Cfg.PublicBaseURL + "/api/public/reminders/stop" + q}
		if _, err := notify.Enqueue(ctx, s.DB, notify.Notification{UserID: &r.userID, Channel: notify.Email, Template: notify.SubscribeReminder,
			Recipient: r.email, Payload: payload, DedupeKey: "subscribe_daily:" + r.userID + ":" + day}); err != nil {
			return err
		}
	}
	return nil
}

// stopReminders atende o link do e-mail (sem login) e o cancelamento em 1 clique dos provedores (RFC 8058).
// Sempre POST: só abrir o link, como fazem os antivírus de e-mail, não cancela nada.
func (s *Server) stopReminders(c *fiber.Ctx) error {
	id := c.Query("u")
	if !uuidRe.MatchString(id) || !s.Signer.Verify(c.Query("t"), "stop-reminders", id) {
		return apiErr(403, "invalid_token", "link inválido; desligue os lembretes em Notificações, no seu painel")
	}
	ctx := c.UserContext()
	if _, err := s.DB.Exec(ctx, `INSERT INTO notification_preferences(user_id, plan_reminders)
		SELECT id, false FROM users WHERE id=$1 AND deleted_at IS NULL
		ON CONFLICT (user_id) DO UPDATE SET plan_reminders=false, updated_at=now()`, id); err != nil {
		return err
	}
	if err := notify.CancelPrefix(ctx, s.DB, "subscribe_daily:"+id); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"stopped": true})
}
