// Package notify implementa a fila de notificações (outbox transacional em PostgreSQL),
// os templates e os canais de envio (e-mail SMTP, WhatsApp Cloud API).
//
// Garantias:
//   - Idempotência: cada notificação tem dedupe_key UNIQUE; reenfileirar não duplica.
//   - Desacoplamento: o registro de localização é gravado antes e independente do envio;
//     falhas de envio só afetam a linha em notification_logs.
//   - Reentrega: backoff exponencial até max_attempts; lease de 5 min protege contra worker que cai.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Channel string

const (
	Email    Channel = "EMAIL"
	WhatsApp Channel = "WHATSAPP"
	SMS      Channel = "SMS"
	Push     Channel = "PUSH"
)

// SubscribeReminder: convite diário para assinar. Vai sempre para o fim da fila, atrás dos alertas.
const SubscribeReminder = "subscribe_reminder"

type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Notification struct {
	UserID    *string
	Channel   Channel
	Template  string
	Recipient string
	Payload   map[string]any
	DedupeKey string
	SendAt    time.Time // zero = agora
}

// Enqueue grava a notificação (pode participar da transação do chamador).
// Retorna false se a dedupe_key já existia.
func Enqueue(ctx context.Context, db Execer, n Notification) (bool, error) {
	if n.DedupeKey == "" || n.Recipient == "" || n.Template == "" {
		return false, errors.New("notify: dedupe_key, recipient e template são obrigatórios")
	}
	if _, ok := templates[n.Template]; !ok {
		return false, fmt.Errorf("notify: template desconhecido %q", n.Template)
	}
	payload, err := json.Marshal(n.Payload)
	if err != nil {
		return false, err
	}
	sendAt := n.SendAt
	if sendAt.IsZero() {
		sendAt = time.Now()
	}
	tag, err := db.Exec(ctx, `INSERT INTO notification_logs(user_id, channel, template, recipient, payload, dedupe_key, next_attempt_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (dedupe_key) DO NOTHING`,
		n.UserID, string(n.Channel), n.Template, n.Recipient, payload, n.DedupeKey, sendAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Cancel cancela uma notificação ainda pendente.
func Cancel(ctx context.Context, db Execer, dedupeKey string) error {
	_, err := db.Exec(ctx, `UPDATE notification_logs SET status='CANCELLED', updated_at=now()
		WHERE dedupe_key=$1 AND status='PENDING'`, dedupeKey)
	return err
}

// CancelPrefix cancela as notificações pendentes cuja dedupe_key começa com prefix
// (ex.: o e-mail e os pushes de um mesmo aviso).
func CancelPrefix(ctx context.Context, db Execer, prefix string) error {
	_, err := db.Exec(ctx, `UPDATE notification_logs SET status='CANCELLED', updated_at=now()
		WHERE starts_with(dedupe_key, $1) AND status='PENDING'`, prefix)
	return err
}

// ---------------------------------------------------------------- Envio

type Message struct {
	Channel   Channel
	Recipient string
	Template  string
	Subject   string
	Text      string
	HTML      string
	Payload   map[string]any
}

type Sender interface {
	Send(ctx context.Context, m Message) (providerID string, err error)
}

// PermanentError sinaliza falha que não deve ser re-tentada (ex.: destinatário inválido).
type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }

type Worker struct {
	Pool    *pgxpool.Pool
	Senders map[Channel]Sender
	BaseURL string // URL pública do frontend (links nos e-mails)
	Log     *slog.Logger
	Batch   int
}

// ProcessOnce processa um lote; retorna quantas notificações foram tratadas.
func (w *Worker) ProcessOnce(ctx context.Context) (int, error) {
	batch := w.Batch
	if batch == 0 {
		batch = 20
	}
	rows, err := w.Pool.Query(ctx, `
		UPDATE notification_logs n SET status='SENDING', attempts=attempts+1, updated_at=now(),
		       next_attempt_at = now() + interval '5 minutes'
		WHERE id IN (
			SELECT id FROM notification_logs
			WHERE status IN ('PENDING','SENDING') AND next_attempt_at <= now()
			ORDER BY (template = $2), next_attempt_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING id, channel, template, recipient, payload, attempts, max_attempts`, batch, SubscribeReminder)
	if err != nil {
		return 0, err
	}
	type job struct {
		id, channel, template, recipient string
		payload                          []byte
		attempts, max                    int
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.channel, &j.template, &j.recipient, &j.payload, &j.attempts, &j.max); err != nil {
			rows.Close()
			return 0, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, j := range jobs {
		var payload map[string]any
		_ = json.Unmarshal(j.payload, &payload)
		providerID, sendErr := w.send(ctx, Channel(j.channel), j.template, j.recipient, payload)
		if sendErr == nil {
			_, err = w.Pool.Exec(ctx, `UPDATE notification_logs SET status='SENT', sent_at=now(), updated_at=now(),
				provider_message_id=NULLIF($2,''), last_error=NULL WHERE id=$1`, j.id, providerID)
		} else {
			var perm PermanentError
			final := errors.As(sendErr, &perm) || j.attempts >= j.max
			backoff := time.Duration(1<<min(j.attempts, 10)) * 30 * time.Second
			if final {
				_, err = w.Pool.Exec(ctx, `UPDATE notification_logs SET status='FAILED', last_error=$2, updated_at=now() WHERE id=$1`,
					j.id, truncate(sendErr.Error(), 500))
			} else {
				_, err = w.Pool.Exec(ctx, `UPDATE notification_logs SET status='PENDING', last_error=$2, updated_at=now(),
					next_attempt_at=now()+$3::interval WHERE id=$1`, j.id, truncate(sendErr.Error(), 500), fmt.Sprintf("%d seconds", int(backoff.Seconds())))
			}
			if w.Log != nil {
				w.Log.Warn("notificação falhou", "id", j.id, "template", j.template, "attempt", j.attempts, "final", final, "err", sendErr)
			}
		}
		if err != nil {
			return len(jobs), err
		}
	}
	return len(jobs), nil
}

func (w *Worker) send(ctx context.Context, ch Channel, tpl, recipient string, payload map[string]any) (string, error) {
	sender, ok := w.Senders[ch]
	if !ok || sender == nil {
		return "", PermanentError{fmt.Errorf("canal %s não configurado", ch)}
	}
	if payload == nil {
		payload = map[string]any{}
	}
	payload["app_url"] = w.BaseURL
	subject, text, html, err := Render(tpl, payload)
	if err != nil {
		return "", PermanentError{err}
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return sender.Send(sctx, Message{Channel: ch, Recipient: recipient, Template: tpl, Subject: subject, Text: text, HTML: html, Payload: payload})
}

// Run executa o worker até o contexto ser cancelado.
func (w *Worker) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		for {
			n, err := w.ProcessOnce(ctx)
			if err != nil {
				if w.Log != nil && ctx.Err() == nil {
					w.Log.Error("worker de notificações", "err", err)
				}
				break
			}
			if n == 0 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

