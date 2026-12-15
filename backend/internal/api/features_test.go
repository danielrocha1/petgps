package api

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"petgps/internal/notify"
)

func pngPhoto(t *testing.T) rawBody {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{200, 100, 50, 255})
	var pb bytes.Buffer
	if err := png.Encode(&pb, img); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fw, _ := w.CreateFormFile("photo", "x.png")
	fw.Write(pb.Bytes())
	w.Close()
	return rawBody{ContentType: w.FormDataContentType(), Data: b.Bytes()}
}

func TestPetGallery(t *testing.T) {
	e := newEnv(t)
	owner, _, petID, _, code := activePetTag(e)
	other, _ := e.customer()

	var ids []string
	for i := 0; i < GalleryLimit; i++ {
		r := owner.do("POST", "/api/customer/pets/"+petID+"/photos", pngPhoto(t))
		expect(t, r, 201)
		ids = append(ids, r.str("id"))
	}
	expect(t, owner.do("POST", "/api/customer/pets/"+petID+"/photos", pngPhoto(t)), 422)
	// outro tutor não mexe na galeria
	expect(t, other.do("POST", "/api/customer/pets/"+petID+"/photos", pngPhoto(t)), 404)
	expect(t, other.do("DELETE", "/api/customer/pets/"+petID+"/photos/"+ids[0], nil), 404)
	// texto disfarçado de imagem é recusado
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fw, _ := w.CreateFormFile("photo", "x.png")
	fw.Write([]byte("não sou uma imagem"))
	w.Close()
	expect(t, owner.do("DELETE", "/api/customer/pets/"+petID+"/photos/"+ids[5], nil), 204)
	expect(t, owner.do("POST", "/api/customer/pets/"+petID+"/photos", rawBody{w.FormDataContentType(), b.Bytes()}), 415)

	// foto da galeria vira principal; sem principal anterior, sai da galeria
	r := owner.do("POST", "/api/customer/pets/"+petID+"/photos/"+ids[0]+"/main", nil)
	expect(t, r, 200)
	d := owner.do("GET", "/api/customer/pets/"+petID, nil)
	if d.JSON["photo_url"] == nil || len(d.JSON["photos"].([]any)) != GalleryLimit-2 {
		t.Fatalf("detalhe após trocar principal: %s", d.Body)
	}
	// a antiga principal volta para a galeria na próxima troca
	expect(t, owner.do("POST", "/api/customer/pets/"+petID+"/photos/"+ids[1]+"/main", nil), 200)
	if n := e.count(`SELECT count(*) FROM pet_photos WHERE pet_id=$1`, petID); n != GalleryLimit-2 {
		t.Fatalf("galeria após segunda troca: %d", n)
	}

	// página pública mostra a galeria
	pub := e.client().do("GET", "/api/public/tags/"+code, nil)
	expect(t, pub, 200)
	if ph := pub.JSON["pet"].(map[string]any)["photos"].([]any); len(ph) != GalleryLimit-2 {
		t.Fatalf("galeria pública: %s", pub.Body)
	}
}

func TestHealthWallet(t *testing.T) {
	e := newEnv(t)
	owner, ownerID := e.customer()
	petID := e.createPet(owner, "Mel")
	other, _ := e.customer()
	base := "/api/customer/pets/" + petID + "/health"

	h := owner.do("GET", base, nil)
	expect(t, h, 200)
	if len(h.JSON["records"].([]any)) != 0 {
		t.Fatalf("carteira nova: %s", h.Body)
	}
	expect(t, other.do("GET", base, nil), 404)
	expect(t, owner.do("PUT", base, map[string]any{"neutered": true, "neutered_on": "2024-03-10", "microchip": "985112003456789",
		"allergies": "frango", "weight_kg": 12.5, "vet_name": "Dra. Ana", "vet_phone": "(11) 3333-4444"}), 200)
	expect(t, owner.do("PUT", base, map[string]any{"weight_kg": 900}), 422)
	h = owner.do("GET", base, nil)
	if p := h.JSON["profile"].(map[string]any); p["microchip"] != "985112003456789" || p["neutered"] != true || p["weight_kg"] != 12.5 {
		t.Fatalf("perfil de saúde: %s", h.Body)
	}

	today := time.Now()
	day := func(d int) string { return today.AddDate(0, 0, d).Format("2006-01-02") }
	// validação: próxima dose antes da aplicação, data futura de aplicação
	expect(t, owner.do("POST", base+"/records", map[string]any{"kind": "VACCINE", "name": "V10", "applied_on": day(-3), "next_due_on": day(-10)}), 422)
	expect(t, owner.do("POST", base+"/records", map[string]any{"kind": "VACCINE", "name": "V10", "applied_on": day(5)}), 422)
	expect(t, owner.do("POST", base+"/records", map[string]any{"kind": "XX", "name": "V10", "applied_on": day(-1)}), 422)

	v10 := owner.do("POST", base+"/records", map[string]any{"kind": "VACCINE", "name": "V10", "applied_on": day(-358), "next_due_on": day(7)})
	expect(t, v10, 201)
	verm := owner.do("POST", base+"/records", map[string]any{"kind": "DEWORMER", "name": "Drontal", "applied_on": day(-90), "next_due_on": day(0)})
	expect(t, verm, 201)
	// raiva já renovada: o registro antigo não gera lembrete
	expect(t, owner.do("POST", base+"/records", map[string]any{"kind": "VACCINE", "name": "Raiva", "applied_on": day(-365), "next_due_on": day(2)}), 201)
	expect(t, owner.do("POST", base+"/records", map[string]any{"kind": "VACCINE", "name": "raiva", "applied_on": day(-2), "next_due_on": day(363)}), 201)
	expect(t, other.do("PUT", base+"/records/"+v10.str("id"), map[string]any{"kind": "VACCINE", "name": "x", "applied_on": day(-1)}), 404)

	up := owner.do("GET", "/api/customer/health/upcoming", nil)
	expect(t, up, 200)
	if n := len(up.JSON["items"].([]any)); n != 2 {
		t.Fatalf("próximas doses: %s", up.Body)
	}

	// lembretes: 7 dias antes (V10) e no dia (vermífugo); rodar de novo não duplica
	for i := 0; i < 2; i++ {
		if err := e.s.RunHealthReminders(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='health_reminder' AND channel='EMAIL'`, ownerID); n != 2 {
		t.Fatalf("lembretes de saúde: %d", n)
	}
	var subj string
	_ = e.s.DB.QueryRow(e.ctx, `SELECT payload->>'due_text' FROM notification_logs WHERE dedupe_key LIKE $1`, "health:"+verm.str("id")+"%").Scan(&subj)
	if subj != "vence hoje" {
		t.Fatalf("texto do lembrete do dia: %q", subj)
	}

	expect(t, owner.do("DELETE", base+"/records/"+v10.str("id"), nil), 204)
	expect(t, owner.do("DELETE", base+"/records/"+v10.str("id"), nil), 404)
}

// fakePushService faz o papel do serviço de push do navegador (FCM, Mozilla, Apple).
type fakePushService struct {
	mu     sync.Mutex
	srv    *httptest.Server
	status int
	got    []string // cabeçalhos Authorization recebidos
}

func newFakePush(t *testing.T) *fakePushService {
	f := &fakePushService{status: 201}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.got = append(f.got, r.Header.Get("Authorization")+"|"+r.Header.Get("Content-Encoding"))
		w.WriteHeader(f.status)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func browserKeys(t *testing.T) map[string]any {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return map[string]any{"p256dh": base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), "auth": base64.RawURLEncoding.EncodeToString(auth)}
}

func TestWebPush(t *testing.T) {
	e := newEnv(t)
	owner, ownerID, _, _, code := activePetTag(e)
	push := newFakePush(t)

	st := owner.do("GET", "/api/me/push", nil)
	expect(t, st, 200)
	if st.str("public_key") == "" || st.JSON["enabled"] != false {
		t.Fatalf("status inicial do push: %s", st.Body)
	}
	// a chave é estável e não aparece nas configurações do admin
	if owner.do("GET", "/api/me/push", nil).str("public_key") != st.str("public_key") {
		t.Fatal("chave VAPID mudou")
	}
	expect(t, owner.do("POST", "/api/me/push/subscriptions", map[string]any{"endpoint": "http://inseguro/x", "keys": browserKeys(t)}), 422)
	endpoint := push.srv.URL + "/push/abc"
	expect(t, owner.do("POST", "/api/me/push/subscriptions", map[string]any{"endpoint": endpoint, "keys": browserKeys(t)}), 201)
	if owner.do("GET", "/api/me/push", nil).JSON["enabled"] != true {
		t.Fatal("push deveria estar ativo")
	}

	e.endTrial(ownerID) // sem o mês grátis: conta sem acesso ao mapa do painel

	// localização compartilhada gera e-mail e push
	v := e.client()
	r := v.do("GET", "/api/public/tags/"+code, nil)
	expect(t, v.do("POST", "/api/public/scans/"+r.str("scan_id")+"/location", map[string]any{"token": r.str("scan_token"),
		"latitude": -23.5, "longitude": -46.6, "accuracy": 12.0, "method": "GPS", "consent": true}), 201)
	var pushPayload []byte
	if err := e.s.DB.QueryRow(e.ctx, `SELECT payload FROM notification_logs WHERE user_id=$1 AND channel='PUSH' AND template='location_shared'`, ownerID).Scan(&pushPayload); err != nil {
		t.Fatal("push de localização não enfileirado: ", err)
	}
	// sem assinatura, o push abre o Google Maps (o mapa do painel é da assinatura)
	if !strings.Contains(string(pushPayload), "google.com/maps") || strings.Contains(string(pushPayload), `"panel_url":"`+testOrigin) {
		t.Fatalf("payload do push: %s", pushPayload)
	}

	// o worker entrega pelo serviço de push com VAPID e conteúdo cifrado
	w := &notify.Worker{Pool: e.s.DB, BaseURL: testOrigin, Senders: map[notify.Channel]notify.Sender{
		notify.Email: &notify.LogSender{Log: e.s.Log},
		notify.Push:  &notify.PushSender{Pool: e.s.DB, Keys: e.s.VAPIDKeys, Subscriber: "teste@petgps.test", HTTPClient: push.srv.Client()},
	}}
	// o banco de teste é compartilhado: só as notificações deste tutor entram no lote
	process := func() {
		t.Helper()
		if _, err := e.s.DB.Exec(e.ctx, `UPDATE notification_logs SET next_attempt_at = CASE WHEN user_id=$1 THEN now() ELSE now() + interval '1 day' END
			WHERE status IN ('PENDING','SENDING')`, ownerID); err != nil {
			t.Fatal(err)
		}
		if _, err := w.ProcessOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	process()
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND channel='PUSH' AND template='location_shared' AND status='SENT'`, ownerID); n != 1 {
		var st, le string
		_ = e.s.DB.QueryRow(e.ctx, `SELECT status, COALESCE(last_error,'') FROM notification_logs WHERE user_id=$1 AND channel='PUSH'`, ownerID).Scan(&st, &le)
		t.Fatalf("push não enviado: %d %s %s", n, st, le)
	}
	push.mu.Lock()
	if len(push.got) == 0 || !strings.HasPrefix(push.got[0], "vapid t=") || !strings.HasSuffix(push.got[0], "|aes128gcm") {
		t.Fatalf("requisição de push: %v", push.got)
	}
	push.mu.Unlock()

	// inscrição expirada (410) é removida e o envio não é re-tentado
	push.mu.Lock()
	push.status = 410
	push.mu.Unlock()
	expect(t, owner.do("POST", "/api/me/push/test", nil), 200)
	process()
	if n := e.count(`SELECT count(*) FROM push_subscriptions WHERE user_id=$1`, ownerID); n != 0 {
		t.Fatal("inscrição expirada não foi removida")
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='push_test' AND status='FAILED'`, ownerID); n != 1 {
		t.Fatal("push para inscrição expirada deveria falhar de vez")
	}

	// descadastrar desliga o push
	expect(t, owner.do("POST", "/api/me/push/subscriptions", map[string]any{"endpoint": endpoint, "keys": browserKeys(t)}), 201)
	expect(t, owner.do("DELETE", "/api/me/push/subscriptions", map[string]any{"endpoint": endpoint}), 204)
	if owner.do("GET", "/api/me/push", nil).JSON["enabled"] != false {
		t.Fatal("push deveria estar desligado")
	}
	var settings []byte
	_ = e.s.DB.QueryRow(e.ctx, `SELECT 1`).Scan(new(int))
	adm := e.admin()
	settings = adm.do("GET", "/api/admin/settings", nil).Body
	if strings.Contains(string(settings), "vapid") {
		t.Fatal("chave VAPID exposta nas configurações")
	}
	_ = json.Valid(settings)
}
