package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VAPIDKeys identifica o servidor PETGPS para os serviços de push dos navegadores.
type VAPIDKeys struct{ Public, Private string }

// PushSender envia Web Push. O destinatário (Recipient) é o id em push_subscriptions:
// o endpoint e as chaves do aparelho ficam só no banco, não na fila.
type PushSender struct {
	Pool       *pgxpool.Pool
	Keys       func(ctx context.Context) (VAPIDKeys, error)
	Subscriber string             // e-mail ou URL https de contato (exigido pelo VAPID)
	HTTPClient webpush.HTTPClient // opcional (testes)
}

// PushPayload é o JSON entregue ao service worker (frontend/public/sw.js).
type PushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

func pushPayload(m Message) PushPayload {
	body := strings.TrimSpace(strings.SplitN(strings.TrimSpace(m.Text), "\n\n", 2)[0])
	if r := []rune(body); len(r) > 180 {
		body = string(r[:177]) + "..."
	}
	url, _ := m.Payload["panel_url"].(string)
	if url == "" {
		if t, ok := templates[m.Template]; ok && t.CTAKey != "" {
			url, _ = m.Payload[t.CTAKey].(string)
		}
	}
	if url == "" {
		url, _ = m.Payload["app_url"].(string)
	}
	return PushPayload{Title: m.Subject, Body: body, URL: url, Tag: m.Template}
}

func (p *PushSender) Send(ctx context.Context, m Message) (string, error) {
	var sub webpush.Subscription
	err := p.Pool.QueryRow(ctx, `SELECT endpoint, p256dh, auth FROM push_subscriptions WHERE id=$1`, m.Recipient).
		Scan(&sub.Endpoint, &sub.Keys.P256dh, &sub.Keys.Auth)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", PermanentError{errors.New("aparelho não está mais inscrito")}
	}
	if err != nil {
		return "", err
	}
	keys, err := p.Keys(ctx)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(pushPayload(m))
	if err != nil {
		return "", PermanentError{err}
	}
	resp, err := webpush.SendNotificationWithContext(ctx, body, &sub, &webpush.Options{
		HTTPClient: p.HTTPClient, Subscriber: p.Subscriber, VAPIDPublicKey: keys.Public, VAPIDPrivateKey: keys.Private,
		TTL: 24 * 60 * 60, Urgency: webpush.UrgencyHigh, Topic: "",
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	switch {
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		// inscrição expirada ou revogada pelo usuário no navegador
		_, _ = p.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id=$1`, m.Recipient)
		return "", PermanentError{fmt.Errorf("inscrição expirada (%d)", resp.StatusCode)}
	case resp.StatusCode == 429 || resp.StatusCode >= 500:
		return "", fmt.Errorf("serviço de push respondeu %d: %s", resp.StatusCode, msg)
	case resp.StatusCode >= 400:
		return "", PermanentError{fmt.Errorf("serviço de push recusou (%d): %s", resp.StatusCode, msg)}
	}
	_, _ = p.Pool.Exec(ctx, `UPDATE push_subscriptions SET last_used_at=now() WHERE id=$1`, m.Recipient)
	return resp.Header.Get("Location"), nil
}

// GenerateVAPIDKeys cria um novo par de chaves (base64url, curva P-256).
func GenerateVAPIDKeys() (VAPIDKeys, error) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	return VAPIDKeys{Public: pub, Private: priv}, err
}
