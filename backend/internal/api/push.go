package api

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"petgps/internal/notify"
)

var vapidCache struct {
	sync.Mutex
	keys *notify.VAPIDKeys
}

// VAPIDKeys devolve as chaves de Web Push: do ambiente (VAPID_PUBLIC_KEY/VAPID_PRIVATE_KEY) ou,
// sem elas, um par gerado uma única vez e guardado em app_settings com a chave privada cifrada.
func (s *Server) VAPIDKeys(ctx context.Context) (notify.VAPIDKeys, error) {
	if s.Cfg.VAPIDPublicKey != "" && s.Cfg.VAPIDPrivateKey != "" {
		return notify.VAPIDKeys{Public: s.Cfg.VAPIDPublicKey, Private: s.Cfg.VAPIDPrivateKey}, nil
	}
	vapidCache.Lock()
	defer vapidCache.Unlock()
	if vapidCache.keys != nil {
		return *vapidCache.keys, nil
	}
	type stored struct {
		Public  string `json:"public"`
		Private string `json:"private_sealed"`
	}
	load := func() (*stored, error) {
		var raw []byte
		err := s.DB.QueryRow(ctx, `SELECT value FROM app_settings WHERE key='vapid_keys'`).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var st stored
		return &st, json.Unmarshal(raw, &st)
	}
	st, err := load()
	if err != nil {
		return notify.VAPIDKeys{}, err
	}
	if st == nil {
		k, err := notify.GenerateVAPIDKeys()
		if err != nil {
			return notify.VAPIDKeys{}, err
		}
		sealed, err := s.Signer.SealPIN(k.Private)
		if err != nil {
			return notify.VAPIDKeys{}, err
		}
		v, _ := json.Marshal(stored{Public: k.Public, Private: sealed})
		// outra instância pode ter gerado ao mesmo tempo: vale a que gravou primeiro
		if _, err := s.DB.Exec(ctx, `INSERT INTO app_settings(key, value) VALUES ('vapid_keys', $1) ON CONFLICT (key) DO NOTHING`, v); err != nil {
			return notify.VAPIDKeys{}, err
		}
		if st, err = load(); err != nil {
			return notify.VAPIDKeys{}, err
		}
	}
	priv, err := s.Signer.OpenPIN(st.Private)
	if err != nil {
		return notify.VAPIDKeys{}, err
	}
	vapidCache.keys = &notify.VAPIDKeys{Public: st.Public, Private: priv}
	return *vapidCache.keys, nil
}

// enqueuePush enfileira um push para cada aparelho inscrito do usuário (se ele ativou o push).
func (s *Server) enqueuePush(ctx context.Context, tx pgx.Tx, userID, template string, payload map[string]any, dedupeBase string, sendAt time.Time) error {
	rows, err := tx.Query(ctx, `SELECT ps.id FROM push_subscriptions ps JOIN notification_preferences np ON np.user_id=ps.user_id
		WHERE ps.user_id=$1 AND np.push_enabled ORDER BY ps.created_at DESC LIMIT 10`, userID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := notify.Enqueue(ctx, tx, notify.Notification{UserID: &userID, Channel: notify.Push, Template: template,
			Recipient: id, Payload: payload, DedupeKey: dedupeBase + ":push:" + id, SendAt: sendAt}); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- Rotas /me/push

func (s *Server) pushStatus(c *fiber.Ctx) error {
	ctx := c.UserContext()
	keys, err := s.VAPIDKeys(ctx)
	if err != nil {
		return err
	}
	var enabled bool
	var devices int
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE((SELECT push_enabled FROM notification_preferences WHERE user_id=$1), false),
		(SELECT count(*) FROM push_subscriptions WHERE user_id=$1)`, mustPrincipal(c).UserID).Scan(&enabled, &devices); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"public_key": keys.Public, "enabled": enabled && devices > 0, "devices": devices})
}

type pushSubIn struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (r *pushSubIn) validate() error {
	v := newV()
	if len(r.Endpoint) < 12 || len(r.Endpoint) > 1000 || r.Endpoint[:8] != "https://" {
		v.add("endpoint", "endereço de push inválido")
	}
	if len(r.Keys.P256dh) < 40 || len(r.Keys.P256dh) > 200 || len(r.Keys.Auth) < 10 || len(r.Keys.Auth) > 100 {
		v.add("keys", "chaves de push inválidas")
	}
	return v.err()
}

// subscribePush registra (ou reatribui) o aparelho e liga o push na conta.
func (s *Server) subscribePush(c *fiber.Ctx) error {
	var r pushSubIn
	if err := bind(c, &r); err != nil {
		return err
	}
	if err := r.validate(); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	ua := c.Get("User-Agent")
	if len(ua) > 300 {
		ua = ua[:300]
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions WHERE user_id=$1 AND endpoint<>$2`, p.UserID, r.Endpoint).Scan(&count); err != nil {
		return err
	}
	if count >= 10 {
		// mantém os 9 aparelhos mais recentes
		if _, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE id IN (SELECT id FROM push_subscriptions WHERE user_id=$1 AND endpoint<>$2
			ORDER BY COALESCE(last_used_at, created_at) DESC OFFSET 9)`, p.UserID, r.Endpoint); err != nil {
			return err
		}
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO push_subscriptions(user_id, endpoint, p256dh, auth, user_agent) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (endpoint) DO UPDATE SET user_id=EXCLUDED.user_id, p256dh=EXCLUDED.p256dh, auth=EXCLUDED.auth, user_agent=EXCLUDED.user_agent
		RETURNING id`, p.UserID, r.Endpoint, r.Keys.P256dh, r.Keys.Auth, ua).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notification_preferences(user_id, push_enabled) VALUES ($1, true)
		ON CONFLICT (user_id) DO UPDATE SET push_enabled=true, updated_at=now()`, p.UserID); err != nil {
		return err
	}
	s.audit(c, tx, "push.subscribed", "user", p.UserID, nil)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// unsubscribePush remove o aparelho; sem aparelhos, o push da conta é desligado.
func (s *Server) unsubscribePush(c *fiber.Ctx) error {
	var r struct {
		Endpoint string `json:"endpoint"`
	}
	if err := bind(c, &r); err != nil {
		return err
	}
	p := mustPrincipal(c)
	ctx := c.UserContext()
	if _, err := s.DB.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id=$1 AND endpoint=$2`, p.UserID, r.Endpoint); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE notification_preferences SET push_enabled=false, updated_at=now()
		WHERE user_id=$1 AND NOT EXISTS (SELECT 1 FROM push_subscriptions WHERE user_id=$1)`, p.UserID); err != nil {
		return err
	}
	return c.SendStatus(204)
}

// testPush manda uma notificação de teste para os aparelhos do usuário.
func (s *Server) testPush(c *fiber.Ctx) error {
	p := mustPrincipal(c)
	ctx := c.UserContext()
	var devices int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions ps JOIN notification_preferences np ON np.user_id=ps.user_id
		WHERE ps.user_id=$1 AND np.push_enabled`, p.UserID).Scan(&devices); err != nil {
		return err
	}
	if devices == 0 {
		return apiErr(409, "push_not_registered", "nenhum aparelho com notificações ativas nesta conta; desligue e ligue as notificações de novo")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	base := "push_test:" + p.UserID + ":" + time.Now().UTC().Format("20060102T150405.000")
	if err := s.enqueuePush(ctx, tx, p.UserID, "push_test", map[string]any{"panel_url": s.Cfg.PublicBaseURL + "/app"}, base, time.Time{}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"queued": true})
}
