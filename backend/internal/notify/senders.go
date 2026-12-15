package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// ---------------------------------------------------------------- SMTP

// SMTPSender envia e-mails por SMTP com STARTTLS (porta 587) ou TLS implícito (465).
// Compatível com Resend, Amazon SES, Postmark, SendGrid, Mailgun etc.
type SMTPSender struct {
	Host, User, Password, From string
	Port                       int
}

func (s *SMTPSender) Send(ctx context.Context, m Message) (string, error) {
	to, err := mail.ParseAddress(m.Recipient)
	if err != nil {
		return "", PermanentError{fmt.Errorf("destinatário inválido: %w", err)}
	}
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return "", PermanentError{fmt.Errorf("MAIL_FROM inválido: %w", err)}
	}
	msgID := randomID() + "@petgps"
	boundary := "petgps-" + randomID()
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: <%s>\r\nDate: %s\r\nMIME-Version: 1.0\r\n",
		from.String(), to.String(), mime.QEncoding.Encode("utf-8", m.Subject), msgID, time.Now().Format(time.RFC1123Z))
	// cancelamento em 1 clique no próprio Gmail/Outlook (RFC 8058)
	if u, _ := m.Payload["unsubscribe_1click"].(string); strings.HasPrefix(u, "https://") && !strings.ContainsAny(u, "\r\n<>") {
		fmt.Fprintf(&b, "List-Unsubscribe: <%s>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n", u)
	}
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", boundary, m.Text)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n--%s--\r\n", boundary, m.HTML, boundary)

	addr := net.JoinHostPort(s.Host, fmt.Sprint(s.Port))
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	if s.Port == 465 {
		conn, err = tls.DialWithDialer(&d, "tcp", addr, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return "", err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return "", err
	}
	defer c.Close()
	if s.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return "", errors.New("servidor SMTP sem STARTTLS; recusando envio sem criptografia")
		}
		if err := c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return "", err
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return "", err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return "", err
	}
	if err := c.Rcpt(to.Address); err != nil {
		var te *textproto.Error
		if errors.As(err, &te) && te.Code >= 500 {
			return "", PermanentError{err}
		}
		return "", err
	}
	w, err := c.Data()
	if err != nil {
		return "", err
	}
	if _, err := w.Write(b.Bytes()); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return msgID, c.Quit()
}

// ---------------------------------------------------------------- Desenvolvimento

// LogSender apenas registra o e-mail no log. Usado SOMENTE fora de produção (config impede em produção).
type LogSender struct{ Log *slog.Logger }

func (l *LogSender) Send(_ context.Context, m Message) (string, error) {
	l.Log.Info("[DEV] e-mail não enviado (SMTP não configurado)", "to", m.Recipient, "subject", m.Subject, "body", m.Text)
	return "dev-" + randomID(), nil
}

// ---------------------------------------------------------------- WhatsApp Cloud API

// WhatsAppSender usa a API oficial (graph.facebook.com) com templates pré-aprovados pela Meta.
// Só é usado para usuários com opt-in registrado (notification_preferences.whatsapp_opt_in_at).
type WhatsAppSender struct {
	Token, PhoneNumberID, Lang string
	BaseURL                    string // padrão https://graph.facebook.com/v21.0
	HTTP                       *http.Client
}

// Mapeamento template interno → template aprovado na Meta + parâmetros do corpo.
var waTemplates = map[string]struct {
	Name   string
	Params []string
}{
	"location_shared":  {"petgps_localizacao", []string{"pet_name", "when", "accuracy", "map_url"}},
	"scan_no_location": {"petgps_leitura", []string{"pet_name", "when"}},
}

func (w *WhatsAppSender) Send(ctx context.Context, m Message) (string, error) {
	t, ok := waTemplates[m.Template]
	if !ok {
		return "", PermanentError{fmt.Errorf("template %s não disponível no WhatsApp", m.Template)}
	}
	params := make([]map[string]string, 0, len(t.Params))
	for _, p := range t.Params {
		params = append(params, map[string]string{"type": "text", "text": fmt.Sprint(m.Payload[p])})
	}
	body := map[string]any{
		"messaging_product": "whatsapp",
		"to":                strings.TrimPrefix(m.Recipient, "+"),
		"type":              "template",
		"template": map[string]any{
			"name":       t.Name,
			"language":   map[string]string{"code": w.Lang},
			"components": []any{map[string]any{"type": "body", "parameters": params}},
		},
	}
	raw, _ := json.Marshal(body)
	base := w.BaseURL
	if base == "" {
		base = "https://graph.facebook.com/v21.0"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/"+w.PhoneNumberID+"/messages", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+w.Token)
	req.Header.Set("Content-Type", "application/json")
	hc := w.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 500 || resp.StatusCode == 429 {
		return "", fmt.Errorf("whatsapp HTTP %d: %s", resp.StatusCode, out)
	}
	if resp.StatusCode >= 300 {
		return "", PermanentError{fmt.Errorf("whatsapp HTTP %d: %s", resp.StatusCode, out)}
	}
	var r struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(out, &r)
	if len(r.Messages) > 0 {
		return r.Messages[0].ID, nil
	}
	return "", nil
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
