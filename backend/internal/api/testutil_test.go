package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"petgps/internal/config"
	"petgps/internal/db"
	"petgps/internal/mercadopago"
	"petgps/internal/storage"
)

// Testes de integração usam um PostgreSQL real: defina TEST_DATABASE_URL
// (ex.: postgres://postgres@localhost:55432/petgps_test). Sem ela, são ignorados.

const testOrigin = "http://app.test"
const testWebhookSecret = "whsec-test"

var (
	testPool *pgxpool.Pool
	poolOnce sync.Once
	poolErr  error
)

func getPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido; testes de integração ignorados")
	}
	poolOnce.Do(func() {
		ctx := context.Background()
		testPool, poolErr = db.Connect(ctx, url)
		if poolErr != nil {
			return
		}
		_, poolErr = testPool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
		if poolErr != nil {
			return
		}
		_, poolErr = db.Migrate(ctx, testPool)
	})
	if poolErr != nil {
		t.Fatal(poolErr)
	}
	return testPool
}

// ---------------------------------------------------------------- Mercado Pago falso (somente testes)

type fakeMP struct {
	mu           sync.Mutex
	srv          *httptest.Server
	preapprovals map[string]*mercadopago.Preapproval
	authorized   map[string]*mercadopago.AuthorizedPayment
	payments     map[string]*mercadopago.Payment
	fail         bool
	calls        []string
	seq          int
}

func newFakeMP() *fakeMP {
	f := &fakeMP{preapprovals: map[string]*mercadopago.Preapproval{}, authorized: map[string]*mercadopago.AuthorizedPayment{}, payments: map[string]*mercadopago.Payment{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	return f
}

func (f *fakeMP) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if r.Header.Get("Authorization") != "Bearer TEST-token" {
		w.WriteHeader(401)
		return
	}
	if f.fail {
		w.WriteHeader(500)
		w.Write([]byte(`{"message":"internal"}`))
		return
	}
	body, _ := io.ReadAll(r.Body)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	out := func(v any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == "POST" && r.URL.Path == "/preapproval":
		var req mercadopago.PreapprovalRequest
		json.Unmarshal(body, &req)
		f.seq++
		id := fmt.Sprintf("pre%d-%d", time.Now().UnixNano(), f.seq) // único entre testes (banco compartilhado)
		p := &mercadopago.Preapproval{ID: id, Status: "pending", ExternalReference: req.ExternalReference, InitPoint: "https://mp.test/checkout/" + id, AutoRecurring: req.AutoRecurring}
		f.preapprovals[id] = p
		out(p)
	case r.Method == "GET" && parts[0] == "preapproval" && len(parts) == 2:
		p, ok := f.preapprovals[parts[1]]
		if !ok {
			w.WriteHeader(404)
			return
		}
		out(p)
	case r.Method == "PUT" && parts[0] == "preapproval" && len(parts) == 2:
		p, ok := f.preapprovals[parts[1]]
		if !ok {
			w.WriteHeader(404)
			return
		}
		var req struct{ Status string }
		json.Unmarshal(body, &req)
		p.Status = req.Status
		out(p)
	case r.Method == "GET" && parts[0] == "authorized_payments":
		a, ok := f.authorized[parts[1]]
		if !ok {
			w.WriteHeader(404)
			return
		}
		out(a)
	case r.Method == "GET" && len(parts) == 3 && parts[1] == "payments":
		p, ok := f.payments[parts[2]]
		if !ok {
			w.WriteHeader(404)
			return
		}
		out(p)
	case r.Method == "POST" && r.URL.Path == "/v1/payments":
		var req mercadopago.PixPaymentRequest
		json.Unmarshal(body, &req)
		if req.PaymentMethodID != "pix" {
			w.WriteHeader(400)
			return
		}
		f.seq++
		id := time.Now().UnixNano()/1000 + int64(f.seq)
		f.payments[fmt.Sprint(id)] = &mercadopago.Payment{ID: id, Status: "pending", TransactionAmount: req.TransactionAmount, ExternalReference: req.ExternalReference}
		var pp mercadopago.PixPayment
		pp.ID, pp.Status = id, "pending"
		pp.PointOfInteraction.TransactionData.QRCode = "00020126pix-copia-e-cola"
		pp.PointOfInteraction.TransactionData.QRCodeBase64 = "iVBORw0KGgo="
		pp.PointOfInteraction.TransactionData.TicketURL = fmt.Sprintf("https://mp.test/pix/%d", id)
		out(pp)
	case r.Method == "POST" && r.URL.Path == "/checkout/preferences":
		out(mercadopago.Preference{ID: "pref1", InitPoint: "https://mp.test/pref/1"})
	case r.Method == "POST" && r.URL.Path == "/preapproval_plan":
		out(mercadopago.PreapprovalPlan{ID: "plan1", Status: "active"})
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeMP) set(fn func()) { f.mu.Lock(); fn(); f.mu.Unlock() }

// ---------------------------------------------------------------- Servidor e cliente de teste

type env struct {
	t   *testing.T
	s   *Server
	mp  *fakeMP
	ctx context.Context
	now time.Time
}

func newEnv(t *testing.T) *env {
	pool := getPool(t)
	mp := newFakeMP()
	t.Cleanup(mp.srv.Close)
	cfg := &config.Config{
		Env: "test", PublicBaseURL: testOrigin, APIBaseURL: "http://api.test", AllowedOrigins: []string{testOrigin},
		SecretKey: []byte("test-secret-key-0123456789-abcdefghijkl"), SessionTTL: time.Hour,
		MPWebhookSecret: testWebhookSecret, StorageDriver: "local", TrustProxy: true, PublicSignup: true,
	}
	var logOut io.Writer = io.Discard
	if os.Getenv("PETGPS_TEST_LOG") != "" {
		logOut = os.Stderr
	}
	log := slog.New(slog.NewTextHandler(logOut, nil))
	store := &storage.Local{Dir: t.TempDir(), BaseURL: "http://api.test/media"}
	s, err := New(cfg, pool, log, mercadopago.New(mp.srv.URL, "TEST-token"), store)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, s: s, mp: mp, ctx: context.Background(), now: time.Now()}
	return e
}

type client struct {
	e       *env
	cookies map[string]string
	ip      string
	ua      string
}

var clientSeq atomic.Int64

// client cria um visitante com IP próprio (contador: no Windows o relógio tem baixa resolução e repetia IPs).
func (e *env) client() *client {
	n := clientSeq.Add(1)
	return &client{e: e, cookies: map[string]string{}, ip: fmt.Sprintf("10.%d.%d.%d", (n>>16)%250+1, (n>>8)%256, n%250+1), ua: "Mozilla/5.0 (Linux; Android 14) Mobile Safari"}
}

type resp struct {
	Status int
	Body   []byte
	JSON   map[string]any
}

func (c *client) do(method, path string, body any, hdr ...string) resp {
	c.e.t.Helper()
	var rd io.Reader
	ct := "application/json"
	if raw, ok := body.(rawBody); ok {
		rd, ct = bytes.NewReader(raw.Data), raw.ContentType
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("X-Test-No-Limit", "1")
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("X-Real-IP", c.ip)
	req.RemoteAddr = c.ip + ":1234"
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	res, err := c.e.s.App.Test(req, 10000)
	if err != nil {
		c.e.t.Fatal(err)
	}
	for _, ck := range res.Cookies() {
		if ck.Value == "" {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck.Value
		}
	}
	b, _ := io.ReadAll(res.Body)
	r := resp{Status: res.StatusCode, Body: b}
	_ = json.Unmarshal(b, &r.JSON)
	return r
}

func (r resp) str(k string) string {
	v, _ := r.JSON[k].(string)
	return v
}

func expect(t *testing.T, r resp, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status %d (esperado %d): %s", r.Status, status, r.Body)
	}
}

var uniq int64

func uniqueEmail(prefix string) string {
	uniq++
	return fmt.Sprintf("%s%d.%d@example.test", prefix, time.Now().UnixNano(), uniq)
}

// customer cria e loga um tutor com e-mail já verificado.
func (e *env) customer() (*client, string) {
	c := e.client()
	email := uniqueEmail("tutor")
	r := c.do("POST", "/api/auth/register", map[string]any{"name": "Tutor Teste", "email": email, "password": "senha-forte-123", "accept_terms": true})
	expect(e.t, r, 201)
	id := r.str("id")
	if _, err := e.s.DB.Exec(e.ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, id); err != nil {
		e.t.Fatal(err)
	}
	return c, id
}

// subscribe dá ao tutor uma assinatura ativa (AUTHORIZED) direto no banco.
func (e *env) subscribe(userID string) {
	e.t.Helper()
	if _, err := e.s.DB.Exec(e.ctx, `INSERT INTO subscriptions(user_id, plan_id, status, external_reference, amount_cents, billing_frequency, billing_frequency_type)
		SELECT $1::uuid, id, 'AUTHORIZED', 'test:'||$1::text, amount_cents, billing_frequency, billing_frequency_type FROM subscription_plans ORDER BY sort_order LIMIT 1`, userID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) admin() *client {
	email := uniqueEmail("admin")
	if err := e.s.CreateAdmin(e.ctx, email, "Admin Teste", "senha-admin-123"); err != nil {
		e.t.Fatal(err)
	}
	c := e.client()
	expect(e.t, c.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-admin-123"}), 200)
	return c
}

func (e *env) createPet(c *client, name string) string {
	r := c.do("POST", "/api/customer/pets", map[string]any{"name": name, "species": "DOG", "sex": "MALE",
		"profile": map[string]any{"contact_phone": "(11) 98888-7777", "show_whatsapp": true, "medical_info": "segredo", "notes": "nota privada"}})
	expect(e.t, r, 201)
	return r.str("id")
}

// newTag cria uma tag no estoque (opcionalmente de um parceiro) e devolve código e PIN.
func (e *env) newTag(partnerID *string) (id, code, pin string) {
	tx, err := e.s.DB.Begin(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	var batch string
	if err := tx.QueryRow(e.ctx, `INSERT INTO tag_batches(label, quantity, partner_id) VALUES ('t',1,$1) RETURNING id`, partnerID).Scan(&batch); err != nil {
		e.t.Fatal(err)
	}
	tags, err := e.s.createTags(e.ctx, tx, 1, batch, partnerID, nil, nil, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	return tags[0].ID, tags[0].Code, tags[0].PIN
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.s.DB.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// rawBody envia o corpo como está (ex.: multipart com foto).
type rawBody struct {
	ContentType string
	Data        []byte
}
