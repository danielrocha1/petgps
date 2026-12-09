// Package mercadopago é um cliente HTTP mínimo e real para a API do Mercado Pago:
// assinaturas (/preapproval_plan, /preapproval), pagamentos autorizados de assinatura,
// pagamentos avulsos (/v1/payments) e Checkout Pro (/checkout/preferences) para a taxa de adesão.
package mercadopago

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("mercado pago não configurado (MP_ACCESS_TOKEN ausente)")

type Client struct {
	BaseURL     string
	AccessToken string
	HTTP        *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), AccessToken: token, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *Client) Configured() bool { return c != nil && c.AccessToken != "" }

type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("mercadopago: HTTP %d: %s", e.Status, e.Body) }

// Retryable indica falhas transitórias (5xx / 429).
func (e *APIError) Retryable() bool { return e.Status >= 500 || e.Status == 429 }

func (c *Client) do(ctx context.Context, method, path string, idemKey string, in, out any) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	if idemKey != "" {
		req.Header.Set("X-Idempotency-Key", idemKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// ---------------------------------------------------------------- Tipos

type AutoRecurring struct {
	Frequency         int     `json:"frequency"`
	FrequencyType     string  `json:"frequency_type"`
	TransactionAmount float64 `json:"transaction_amount"`
	CurrencyID        string  `json:"currency_id"`
	StartDate         string  `json:"start_date,omitempty"`
	EndDate           string  `json:"end_date,omitempty"`
}

type PreapprovalPlanRequest struct {
	Reason        string        `json:"reason"`
	AutoRecurring AutoRecurring `json:"auto_recurring"`
	BackURL       string        `json:"back_url"`
}

type PreapprovalPlan struct {
	ID        string `json:"id"`
	InitPoint string `json:"init_point"`
	Status    string `json:"status"`
}

type PreapprovalRequest struct {
	Reason            string        `json:"reason"`
	ExternalReference string        `json:"external_reference"`
	PayerEmail        string        `json:"payer_email"`
	AutoRecurring     AutoRecurring `json:"auto_recurring"`
	BackURL           string        `json:"back_url"`
	Status            string        `json:"status"` // "pending" → checkout do MP
}

type Preapproval struct {
	ID                string        `json:"id"`
	Status            string        `json:"status"` // pending, authorized, paused, cancelled
	ExternalReference string        `json:"external_reference"`
	InitPoint         string        `json:"init_point"`
	PayerID           int64         `json:"payer_id"`
	NextPaymentDate   string        `json:"next_payment_date"`
	AutoRecurring     AutoRecurring `json:"auto_recurring"`
}

// AuthorizedPayment representa uma cobrança recorrente de uma assinatura.
type AuthorizedPayment struct {
	ID                int64   `json:"id"`
	PreapprovalID     string  `json:"preapproval_id"`
	Status            string  `json:"status"`
	TransactionAmount float64 `json:"transaction_amount"`
	CurrencyID        string  `json:"currency_id"`
	DateCreated       string  `json:"date_created"`
	ExternalReference string  `json:"external_reference"`
	Payment           *struct {
		ID           int64  `json:"id"`
		Status       string `json:"status"`
		StatusDetail string `json:"status_detail"`
	} `json:"payment"`
}

type Payment struct {
	ID                int64   `json:"id"`
	Status            string  `json:"status"` // approved, pending, in_process, rejected, cancelled, refunded, charged_back
	StatusDetail      string  `json:"status_detail"`
	TransactionAmount float64 `json:"transaction_amount"`
	CurrencyID        string  `json:"currency_id"`
	ExternalReference string  `json:"external_reference"`
	DateApproved      string  `json:"date_approved"`
}

type PreferenceItem struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Quantity   int     `json:"quantity"`
	UnitPrice  float64 `json:"unit_price"`
	CurrencyID string  `json:"currency_id"`
}

type PreferenceRequest struct {
	Items             []PreferenceItem  `json:"items"`
	ExternalReference string            `json:"external_reference"`
	NotificationURL   string            `json:"notification_url,omitempty"`
	BackURLs          map[string]string `json:"back_urls,omitempty"`
	AutoReturn        string            `json:"auto_return,omitempty"`
	Payer             map[string]string `json:"payer,omitempty"`
	PaymentMethods    map[string]any    `json:"payment_methods,omitempty"`
}

type Preference struct {
	ID               string `json:"id"`
	InitPoint        string `json:"init_point"`
	SandboxInitPoint string `json:"sandbox_init_point"`
}

// ---------------------------------------------------------------- Endpoints

func (c *Client) CreatePreapprovalPlan(ctx context.Context, r PreapprovalPlanRequest) (*PreapprovalPlan, error) {
	var out PreapprovalPlan
	return &out, c.do(ctx, http.MethodPost, "/preapproval_plan", "", r, &out)
}

func (c *Client) CreatePreapproval(ctx context.Context, idem string, r PreapprovalRequest) (*Preapproval, error) {
	var out Preapproval
	return &out, c.do(ctx, http.MethodPost, "/preapproval", idem, r, &out)
}

func (c *Client) GetPreapproval(ctx context.Context, id string) (*Preapproval, error) {
	var out Preapproval
	return &out, c.do(ctx, http.MethodGet, "/preapproval/"+pathEscape(id), "", nil, &out)
}

// UpdatePreapprovalStatus: "cancelled", "paused" ou "authorized" (reativar).
func (c *Client) UpdatePreapprovalStatus(ctx context.Context, id, status string) (*Preapproval, error) {
	var out Preapproval
	return &out, c.do(ctx, http.MethodPut, "/preapproval/"+pathEscape(id), "", map[string]string{"status": status}, &out)
}

func (c *Client) GetAuthorizedPayment(ctx context.Context, id string) (*AuthorizedPayment, error) {
	var out AuthorizedPayment
	return &out, c.do(ctx, http.MethodGet, "/authorized_payments/"+pathEscape(id), "", nil, &out)
}

func (c *Client) GetPayment(ctx context.Context, id string) (*Payment, error) {
	var out Payment
	return &out, c.do(ctx, http.MethodGet, "/v1/payments/"+pathEscape(id), "", nil, &out)
}

func (c *Client) CreatePreference(ctx context.Context, idem string, r PreferenceRequest) (*Preference, error) {
	var out Preference
	return &out, c.do(ctx, http.MethodPost, "/checkout/preferences", idem, r, &out)
}

// PixPaymentRequest cria um pagamento avulso por Pix (POST /v1/payments).
type PixPaymentRequest struct {
	TransactionAmount float64           `json:"transaction_amount"`
	Description       string            `json:"description"`
	PaymentMethodID   string            `json:"payment_method_id"` // "pix"
	ExternalReference string            `json:"external_reference"`
	NotificationURL   string            `json:"notification_url,omitempty"`
	DateOfExpiration  string            `json:"date_of_expiration,omitempty"`
	Payer             map[string]string `json:"payer"`
}

type PixPayment struct {
	ID                 int64  `json:"id"`
	Status             string `json:"status"`
	PointOfInteraction struct {
		TransactionData struct {
			QRCode       string `json:"qr_code"`
			QRCodeBase64 string `json:"qr_code_base64"`
			TicketURL    string `json:"ticket_url"`
		} `json:"transaction_data"`
	} `json:"point_of_interaction"`
}

func (c *Client) CreatePixPayment(ctx context.Context, idem string, r PixPaymentRequest) (*PixPayment, error) {
	var out PixPayment
	r.PaymentMethodID = "pix"
	return &out, c.do(ctx, http.MethodPost, "/v1/payments", idem, r, &out)
}

func pathEscape(s string) string {
	// IDs do MP são alfanuméricos; rejeita qualquer coisa fora disso.
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_') {
			return "invalid"
		}
	}
	return s
}

// ---------------------------------------------------------------- Webhook

// VerifySignature valida o cabeçalho x-signature ("ts=...,v1=...") conforme a documentação
// do Mercado Pago: HMAC-SHA256 do manifesto "id:{data.id};request-id:{x-request-id};ts:{ts};".
func VerifySignature(secret, xSignature, xRequestID, dataID string, maxSkew time.Duration, now time.Time) bool {
	if secret == "" || xSignature == "" {
		return false
	}
	var ts, v1 string
	for _, part := range strings.Split(xSignature, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "ts":
			ts = kv[1]
		case "v1":
			v1 = kv[1]
		}
	}
	if ts == "" || v1 == "" {
		return false
	}
	if maxSkew > 0 {
		var tsInt int64
		if _, err := fmt.Sscan(ts, &tsInt); err != nil {
			return false
		}
		// ts pode vir em segundos ou milissegundos
		t := time.Unix(tsInt, 0)
		if tsInt > 1e12 {
			t = time.UnixMilli(tsInt)
		}
		if d := now.Sub(t); d > maxSkew || d < -maxSkew {
			return false
		}
	}
	id := dataID
	if isAlnum(id) {
		id = strings.ToLower(id)
	}
	var manifest strings.Builder
	if id != "" {
		manifest.WriteString("id:" + id + ";")
	}
	if xRequestID != "" {
		manifest.WriteString("request-id:" + xRequestID + ";")
	}
	manifest.WriteString("ts:" + ts + ";")
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(manifest.String()))
	expected := hex.EncodeToString(m.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(v1))
}

// SignForTest gera um x-signature válido (usado em testes e no simulador de sandbox local).
func SignForTest(secret, xRequestID, dataID, ts string) string {
	manifest := "id:" + strings.ToLower(dataID) + ";request-id:" + xRequestID + ";ts:" + ts + ";"
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(manifest))
	return "ts=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))
}

func isAlnum(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return true
}
