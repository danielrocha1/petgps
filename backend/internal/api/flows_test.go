package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"image/png"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"petgps/internal/mercadopago"
	"petgps/internal/notify"
	"petgps/internal/security"
)

// ---------------------------------------------------------------- Cadastro, login e sessão

func TestAuthFlow(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	email := uniqueEmail("auth")

	// validação
	r := c.do("POST", "/api/auth/register", map[string]any{"name": "A", "email": "x", "password": "123", "accept_terms": false})
	expect(t, r, 422)
	fields := r.JSON["error"].(map[string]any)["fields"].(map[string]any)
	for _, f := range []string{"name", "email", "password", "accept_terms"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("campo %s deveria ter erro", f)
		}
	}

	expect(t, c.do("POST", "/api/auth/register", map[string]any{"name": "Ana Teste", "email": email, "password": "senha-forte-123", "accept_terms": true}), 201)
	// e-mail duplicado
	expect(t, e.client().do("POST", "/api/auth/register", map[string]any{"name": "Outra", "email": strings.ToUpper(email), "password": "senha-forte-123", "accept_terms": true}), 409)
	// sessão criada no cadastro
	me := c.do("GET", "/api/me/", nil)
	expect(t, me, 200)
	if me.str("email") != email || me.str("role") != "CUSTOMER" || me.JSON["email_verified"] != false {
		t.Fatalf("me inesperado: %s", me.Body)
	}
	// consentimentos e e-mail de verificação registrados
	if n := e.count(`SELECT count(*) FROM consent_records cr JOIN users u ON u.id=cr.user_id WHERE u.email=$1`, email); n != 2 {
		t.Fatalf("esperado 2 consentimentos, obtido %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE recipient=$1 AND template='email_verify'`, email); n != 1 {
		t.Fatalf("verificação de e-mail não enfileirada")
	}

	// logout invalida a sessão
	expect(t, c.do("POST", "/api/auth/logout", nil), 204)
	expect(t, c.do("GET", "/api/me/", nil), 401)

	// senha errada; e-mail inexistente devolve a mesma mensagem
	bad := e.client().do("POST", "/api/auth/login", map[string]any{"email": email, "password": "errada-000000"})
	none := e.client().do("POST", "/api/auth/login", map[string]any{"email": "naoexiste@example.test", "password": "errada-000000"})
	expect(t, bad, 401)
	expect(t, none, 401)
	if string(bad.Body) != string(none.Body) {
		t.Fatal("respostas de login permitem enumerar e-mails")
	}
	expect(t, c.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-forte-123"}), 200)
	expect(t, c.do("GET", "/api/me/", nil), 200)
}

func TestLoginLockout(t *testing.T) {
	e := newEnv(t)
	c, _ := e.customer()
	var email string
	email = c.do("GET", "/api/me/", nil).str("email")
	for i := 0; i < 5; i++ {
		e.client().do("POST", "/api/auth/login", map[string]any{"email": email, "password": "errada-000000"})
	}
	r := e.client().do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-forte-123"})
	expect(t, r, 429) // bloqueado mesmo com a senha correta
}

func TestPasswordResetAndSessions(t *testing.T) {
	e := newEnv(t)
	c, uid := e.customer()
	email := c.do("GET", "/api/me/", nil).str("email")
	other := e.client()
	expect(t, other.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-forte-123"}), 200)

	// revoga as outras sessões
	r := c.do("POST", "/api/me/sessions/revoke-others", nil)
	expect(t, r, 200)
	expect(t, other.do("GET", "/api/me/", nil), 401)

	// fluxo de redefinição com token gerado diretamente (o e-mail real contém o mesmo token)
	tok, err := e.s.issueUserToken(e.ctx, e.s.DB, uid, "PASSWORD_RESET", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	anon := e.client()
	expect(t, anon.do("POST", "/api/auth/forgot-password", map[string]any{"email": email}), 200)
	expect(t, anon.do("POST", "/api/auth/reset-password", map[string]any{"token": tok, "password": "nova-senha-456"}), 200)
	// token de uso único
	expect(t, anon.do("POST", "/api/auth/reset-password", map[string]any{"token": tok, "password": "nova-senha-789"}), 400)
	// todas as sessões antigas caem
	expect(t, c.do("GET", "/api/me/", nil), 401)
	expect(t, anon.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "nova-senha-456"}), 200)
}

// ---------------------------------------------------------------- Permissões e CSRF

func TestPermissionsAndCSRF(t *testing.T) {
	e := newEnv(t)
	anon := e.client()
	expect(t, anon.do("GET", "/api/customer/pets", nil), 401)
	expect(t, anon.do("GET", "/api/admin/dashboard", nil), 401)

	cust, _ := e.customer()
	expect(t, cust.do("GET", "/api/admin/dashboard", nil), 403)
	expect(t, cust.do("GET", "/api/admin/users", nil), 403)
	expect(t, cust.do("GET", "/api/partner/dashboard", nil), 403)

	adm := e.admin()
	expect(t, adm.do("GET", "/api/admin/dashboard", nil), 200)
	// admin não tem painel de tutor
	expect(t, adm.do("GET", "/api/customer/pets", nil), 403)

	// requisição com cookie vinda de origem não permitida é recusada
	r := cust.do("POST", "/api/customer/pets", map[string]any{"name": "X"}, "Origin", "https://evil.example")
	expect(t, r, 403)
	if !strings.Contains(string(r.Body), "csrf") {
		t.Fatalf("esperado erro csrf: %s", r.Body)
	}
}

// ---------------------------------------------------------------- Animais e isolamento entre tutores

func TestPetsIsolation(t *testing.T) {
	e := newEnv(t)
	a, _ := e.customer()
	b, _ := e.customer()
	petA := e.createPet(a, "Rex")

	expect(t, a.do("GET", "/api/customer/pets/"+petA, nil), 200)
	expect(t, b.do("GET", "/api/customer/pets/"+petA, nil), 404)
	expect(t, b.do("PUT", "/api/customer/pets/"+petA, map[string]any{"name": "Roubado"}), 404)
	expect(t, b.do("DELETE", "/api/customer/pets/"+petA, nil), 404)
	expect(t, b.do("POST", "/api/customer/pets/"+petA+"/status", map[string]any{"status": "LOST"}), 404)

	// validação de telefone/whatsapp
	expect(t, a.do("POST", "/api/customer/pets", map[string]any{"name": "Y", "profile": map[string]any{"show_whatsapp": true}}), 422)

	r := a.do("POST", "/api/customer/pets/"+petA+"/status", map[string]any{"status": "LOST"})
	expect(t, r, 200)
	list := a.do("GET", "/api/customer/pets", nil)
	if items := list.JSON["items"].([]any); len(items) != 1 || items[0].(map[string]any)["status"] != "LOST" {
		t.Fatalf("lista inesperada: %s", list.Body)
	}
	if bl := b.do("GET", "/api/customer/pets", nil); len(bl.JSON["items"].([]any)) != 0 {
		t.Fatal("tutor B vê animais do tutor A")
	}
}

// ---------------------------------------------------------------- Tags: ativação, bloqueio, substituição

func TestTagActivationLifecycle(t *testing.T) {
	e := newEnv(t)
	a, _ := e.customer()
	b, _ := e.customer()
	pet := e.createPet(a, "Luna")
	tagID, code, pin := e.newTag(nil)

	// PIN errado e animal de outro tutor
	expect(t, a.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pin": "000000x", "pet_id": pet}), 422)
	expect(t, b.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pin": pin, "pet_id": pet}), 422)
	// código formatado com hífen e maiúsculas é aceito
	r := a.do("POST", "/api/customer/tags/activate", map[string]any{"code": strings.ToUpper(security.FormatPublicCode(code)), "pin": pin, "pet_id": pet})
	expect(t, r, 201)
	// não pode ativar duas vezes
	petB := e.createPet(b, "Outro")
	expect(t, b.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pin": pin, "pet_id": petB}), 422)
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE template='tag_activated' AND dedupe_key LIKE $1`, "tag_activated:"+tagID+"%"); n != 1 {
		t.Fatalf("notificação de ativação: %d", n)
	}

	pub := e.client()
	expect(t, pub.do("GET", "/api/public/tags/"+code, nil), 200)

	// bloqueio: página pública não expõe nada
	expect(t, b.do("POST", "/api/customer/tags/"+tagID+"/block", nil), 409) // não é dono
	expect(t, a.do("POST", "/api/customer/tags/"+tagID+"/block", nil), 200)
	r = pub.do("GET", "/api/public/tags/"+code, nil)
	expect(t, r, 404)
	if strings.Contains(string(r.Body), "Luna") {
		t.Fatal("tag bloqueada expôs dados")
	}
	expect(t, a.do("POST", "/api/customer/tags/"+tagID+"/unblock", nil), 200)

	// substituição
	_, code2, pin2 := e.newTag(nil)
	r = a.do("POST", "/api/customer/tags/"+tagID+"/replace", map[string]any{"code": code2, "pin": pin2})
	expect(t, r, 200)
	expect(t, pub.do("GET", "/api/public/tags/"+code, nil), 404)
	expect(t, pub.do("GET", "/api/public/tags/"+code2, nil), 200)
	if n := e.count(`SELECT count(*) FROM nfc_tags WHERE id=$1 AND status='REPLACED'`, tagID); n != 1 {
		t.Fatal("tag antiga não marcada como REPLACED")
	}
}

func TestPublicCodeEntropyAndValidation(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20000; i++ {
		c := security.NewPublicCode()
		if security.NormalizePublicCode(c) != c {
			t.Fatalf("código inválido gerado: %s", c)
		}
		if seen[c] {
			t.Fatalf("colisão em 20k códigos: %s", c)
		}
		seen[c] = true
	}
	for _, bad := range []string{"", "abc", "../../etc", "abcde-fghj!", "1 OR 1=1--", strings.Repeat("a", 11)} {
		if security.NormalizePublicCode(bad) != "" {
			t.Errorf("aceitou código inválido %q", bad)
		}
	}
}

// ---------------------------------------------------------------- Página pública e geolocalização

func activePetTag(e *env) (owner *client, ownerID, petID, tagID, code string) {
	owner, ownerID = e.customer()
	petID = e.createPet(owner, "Thor")
	tagID, code, pin := e.newTag(nil)
	expect(e.t, owner.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pin": pin, "pet_id": petID}), 201)
	return
}

func TestPublicScanAndLocation(t *testing.T) {
	e := newEnv(t)
	owner, ownerID, petID, tagID, code := activePetTag(e)

	// tag inexistente e código malformado: mesma resposta genérica
	expect(t, e.client().do("GET", "/api/public/tags/zzzzzzzzzz", nil), 404)
	expect(t, e.client().do("GET", "/api/public/tags/%27%20or%201=1", nil), 404)

	visitor := e.client()
	r := visitor.do("GET", "/api/public/tags/"+code+"?s=nfc", nil)
	expect(t, r, 200)
	body := string(r.Body)
	for _, leak := range []string{"segredo", "nota privada", ownerID, "email", "98888"} {
		if strings.Contains(body, leak) {
			t.Fatalf("página pública vazou %q: %s", leak, body)
		}
	}
	pet := r.JSON["pet"].(map[string]any)
	if pet["name"] != "Thor" || pet["has_whatsapp"] != true {
		t.Fatalf("perfil público inesperado: %s", body)
	}
	scanID, token := r.str("scan_id"), r.str("scan_token")

	// recarregar a página não cria novo evento
	r2 := visitor.do("GET", "/api/public/tags/"+code, nil)
	if r2.str("scan_id") != scanID {
		t.Fatal("recarga gerou nova leitura")
	}
	// outro visitante gera outro evento
	if e.client().do("GET", "/api/public/tags/"+code, nil).str("scan_id") == scanID {
		t.Fatal("visitantes diferentes compartilharam a leitura")
	}
	if n := e.count(`SELECT count(*) FROM scan_events WHERE tag_id=$1`, tagID); n != 2 {
		t.Fatalf("esperado 2 leituras, obtido %d", n)
	}
	if n := e.count(`SELECT count(*) FROM scan_events WHERE id=$1 AND source='NFC'`, scanID); n != 1 {
		t.Fatal("origem NFC não registrada")
	}
	// aviso "sem localização" agendado
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE dedupe_key=$1 AND status='PENDING'`, "scan_noloc:"+scanID); n != 1 {
		t.Fatal("aviso de leitura sem localização não agendado")
	}

	loc := func(tok string, body map[string]any) resp {
		body["token"] = tok
		return visitor.do("POST", "/api/public/scans/"+scanID+"/location", body)
	}
	// sem consentimento, token inválido, coordenadas inválidas
	expect(t, loc(token, map[string]any{"latitude": -23.55, "longitude": -46.63, "accuracy": 12.0, "method": "GPS", "consent": false}), 422)
	expect(t, loc("forjado", map[string]any{"latitude": -23.55, "longitude": -46.63, "accuracy": 12.0, "method": "GPS", "consent": true}), 403)
	expect(t, loc(token, map[string]any{"latitude": 123.0, "longitude": -46.63, "method": "GPS", "consent": true}), 422)

	r = loc(token, map[string]any{"latitude": -23.5505199, "longitude": -46.6333094, "accuracy": 12.4, "method": "GPS", "consent": true, "captured_at": time.Now().UnixMilli()})
	expect(t, r, 201)
	if r.str("precision_level") != "HIGH" {
		t.Fatalf("precisão: %s", r.Body)
	}
	// precisão baixa não é tratada como precisa; manual é identificado como manual
	expect(t, loc(token, map[string]any{"latitude": -23.56, "longitude": -46.64, "accuracy": 2500.0, "method": "GPS", "consent": true}), 201)
	expect(t, loc(token, map[string]any{"latitude": -23.57, "longitude": -46.65, "accuracy": 5.0, "method": "MANUAL", "consent": true}), 201)
	levels := map[string]int{}
	rows, _ := e.s.DB.Query(e.ctx, `SELECT precision_level, accuracy_m IS NULL FROM location_events WHERE scan_event_id=$1`, scanID)
	for rows.Next() {
		var l string
		var accNull bool
		rows.Scan(&l, &accNull)
		levels[l]++
		if l == "MANUAL" && !accNull {
			t.Error("localização manual não deve ter precisão")
		}
	}
	rows.Close()
	if levels["HIGH"] != 1 || levels["LOW"] != 1 || levels["MANUAL"] != 1 {
		t.Fatalf("níveis de precisão: %v", levels)
	}
	// consentimento registrado e aviso "sem localização" cancelado; alertas de localização enfileirados (1 por envio)
	if n := e.count(`SELECT count(*) FROM consent_records WHERE scan_event_id=$1 AND purpose='LOCATION_SHARE' AND granted`, scanID); n != 3 {
		t.Fatalf("consentimentos: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE dedupe_key=$1 AND status='CANCELLED'`, "scan_noloc:"+scanID); n != 1 {
		t.Fatal("aviso sem localização não foi cancelado")
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE template='location_shared' AND user_id=$1`, ownerID); n != 3 {
		t.Fatalf("alertas de localização: %d", n)
	}
	// limite por leitura
	loc(token, map[string]any{"latitude": -23.5, "longitude": -46.6, "accuracy": 10.0, "method": "GPS", "consent": true})
	loc(token, map[string]any{"latitude": -23.5, "longitude": -46.6, "accuracy": 10.0, "method": "GPS", "consent": true})
	expect(t, loc(token, map[string]any{"latitude": -23.5, "longitude": -46.6, "accuracy": 10.0, "method": "GPS", "consent": true}), 429)

	// histórico do tutor (assinante) contém as coordenadas; outro tutor assinante não vê nada
	e.subscribe(ownerID)
	h := owner.do("GET", "/api/customer/locations", nil)
	expect(t, h, 200)
	if len(h.JSON["items"].([]any)) != 5 {
		t.Fatalf("histórico: %s", h.Body)
	}
	other, otherID := e.customer()
	e.subscribe(otherID)
	if len(other.do("GET", "/api/customer/locations", nil).JSON["items"].([]any)) != 0 {
		t.Fatal("outro tutor vê localizações")
	}
	if len(other.do("GET", "/api/customer/scans", nil).JSON["items"].([]any)) != 0 {
		t.Fatal("outro tutor vê leituras")
	}
	// leitura expira para envio de localização
	if _, err := e.s.DB.Exec(e.ctx, `UPDATE scan_events SET created_at=now()-interval '2 hours' WHERE id=$1`, scanID); err != nil {
		t.Fatal(err)
	}
	expect(t, loc(token, map[string]any{"latitude": -23.5, "longitude": -46.6, "method": "MANUAL", "consent": true}), 410)

	// contato WhatsApp exige leitura válida
	v2 := e.client()
	r = v2.do("GET", "/api/public/tags/"+code, nil)
	c := v2.do("GET", "/api/public/scans/"+r.str("scan_id")+"/contact?kind=whatsapp&token="+r.str("scan_token"), nil)
	expect(t, c, 200)
	if !strings.HasPrefix(c.str("url"), "https://wa.me/5511988887777?text=") {
		t.Fatalf("link whatsapp: %s", c.Body)
	}
	expect(t, v2.do("GET", "/api/public/scans/"+r.str("scan_id")+"/contact?kind=whatsapp&token=x", nil), 403)
	_ = petID
}

func TestLocationDeniedStillAllowsContact(t *testing.T) {
	e := newEnv(t)
	_, _, _, _, code := activePetTag(e)
	v := e.client()
	r := v.do("GET", "/api/public/tags/"+code, nil)
	id, tok := r.str("scan_id"), r.str("scan_token")
	expect(t, v.do("POST", "/api/public/scans/"+id+"/location-status", map[string]any{"token": tok, "status": "DENIED"}), 200)
	if n := e.count(`SELECT count(*) FROM scan_events WHERE id=$1 AND location_status='DENIED'`, id); n != 1 {
		t.Fatal("negação não registrada")
	}
	if n := e.count(`SELECT count(*) FROM consent_records WHERE scan_event_id=$1 AND NOT granted`, id); n != 1 {
		t.Fatal("recusa de consentimento não registrada")
	}
	expect(t, v.do("GET", "/api/public/scans/"+id+"/contact?kind=whatsapp&token="+tok, nil), 200)
}

func TestSuspiciousScansDoNotNotify(t *testing.T) {
	e := newEnv(t)
	_, ownerID, _, _, code := activePetTag(e)
	bot := e.client()
	bot.ua = "curl/8.0"
	r := bot.do("GET", "/api/public/tags/"+code, nil)
	expect(t, r, 200)
	if n := e.count(`SELECT count(*) FROM scan_events WHERE id=$1 AND suspicious`, r.str("scan_id")); n != 1 {
		t.Fatal("leitura automatizada não marcada como suspeita")
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='scan_no_location'`, ownerID); n != 0 {
		t.Fatal("leitura suspeita gerou notificação")
	}
}

// ---------------------------------------------------------------- Notificações

type flakySender struct {
	fails int32
	sent  atomic.Int32
}

func (f *flakySender) Send(_ context.Context, m notify.Message) (string, error) {
	if atomic.AddInt32(&f.fails, -1) >= 0 {
		return "", errors.New("smtp indisponível")
	}
	f.sent.Add(1)
	if !strings.Contains(m.HTML, "<") || m.Subject == "" {
		return "", notify.PermanentError{Err: errors.New("render vazio")}
	}
	return "msg-1", nil
}

func TestNotificationWorkerRetryAndIdempotency(t *testing.T) {
	e := newEnv(t)
	_, ownerID, _, _, code := activePetTag(e)
	v := e.client()
	r := v.do("GET", "/api/public/tags/"+code, nil)
	expect(t, v.do("POST", "/api/public/scans/"+r.str("scan_id")+"/location", map[string]any{"token": r.str("scan_token"),
		"latitude": -22.9, "longitude": -43.2, "accuracy": 30.0, "method": "GPS", "consent": true}), 201)

	// reenfileirar com a mesma chave não duplica
	ok, err := notify.Enqueue(e.ctx, e.s.DB, notify.Notification{UserID: &ownerID, Channel: notify.Email, Template: "location_shared",
		Recipient: "x@example.test", DedupeKey: "loc:dup-test", Payload: map[string]any{"pet_name": "Thor"}})
	if err != nil || !ok {
		t.Fatal(err)
	}
	ok, _ = notify.Enqueue(e.ctx, e.s.DB, notify.Notification{UserID: &ownerID, Channel: notify.Email, Template: "location_shared",
		Recipient: "x@example.test", DedupeKey: "loc:dup-test", Payload: map[string]any{"pet_name": "Thor"}})
	if ok {
		t.Fatal("notificação duplicada aceita")
	}

	sender := &flakySender{fails: 1}
	w := &notify.Worker{Pool: e.s.DB, Senders: map[notify.Channel]notify.Sender{notify.Email: sender}, BaseURL: testOrigin}
	// isola o teste: somente as notificações deste dono ficam elegíveis agora
	if _, err := e.s.DB.Exec(e.ctx, `UPDATE notification_logs SET next_attempt_at=now()+interval '1 day' WHERE status='PENDING' AND (user_id IS DISTINCT FROM $1 OR template<>'location_shared')`, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.ProcessOnce(e.ctx); err != nil {
		t.Fatal(err)
	}
	// a primeira falhou e foi reagendada; a localização continua registrada
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='location_shared' AND status='PENDING' AND attempts=1 AND last_error IS NOT NULL`, ownerID); n != 1 {
		t.Fatalf("esperada 1 notificação reagendada, obtido %d", n)
	}
	if n := e.count(`SELECT count(*) FROM location_events WHERE owner_id=$1`, ownerID); n != 1 {
		t.Fatal("falha de envio afetou o registro de localização")
	}
	e.s.DB.Exec(e.ctx, `UPDATE notification_logs SET next_attempt_at=now() WHERE user_id=$1 AND template='location_shared' AND status='PENDING'`, ownerID)
	w.ProcessOnce(e.ctx)
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='location_shared' AND status='SENT'`, ownerID); n != 2 {
		t.Fatalf("esperadas 2 enviadas, obtido %d", n)
	}
	// conteúdo do e-mail de localização
	subj, text, html, err := notify.Render("location_shared", map[string]any{"pet_name": "<b>Thor</b>", "when": "agora", "lat": "-22.900000", "lng": "-43.200000",
		"accuracy": "alta (±30 m)", "method": "GPS", "map_url": "https://www.google.com/maps/search/?api=1&query=-22.9,-43.2", "panel_url": "http://app.test/app"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subj, "Thor") || !strings.Contains(text, "-22.900000, -43.200000") || !strings.Contains(text, "±30 m") {
		t.Fatalf("e-mail sem dados obrigatórios: %s", text)
	}
	if strings.Contains(html, "<b>Thor</b>") {
		t.Fatal("HTML do e-mail não escapou conteúdo")
	}
}

// ---------------------------------------------------------------- Parceiros: isolamento multi-tenant

func (e *env) partner(name, ref string) (*client, string) {
	var id string
	if err := e.s.DB.QueryRow(e.ctx, `INSERT INTO partners(name, referral_code, commission_setup_percent, commission_recurring_percent, commission_recurring_months)
		VALUES ($1,$2,30,10,12) RETURNING id`, name, ref).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	email := uniqueEmail("staff")
	hash, _ := security.HashPassword("senha-staff-123")
	var uid string
	if err := e.s.DB.QueryRow(e.ctx, `INSERT INTO users(email, name, password_hash, role, email_verified_at) VALUES ($1,'Staff',$2,'PARTNER_ADMIN',now()) RETURNING id`, email, hash).Scan(&uid); err != nil {
		e.t.Fatal(err)
	}
	e.s.DB.Exec(e.ctx, `INSERT INTO partner_users(user_id, partner_id) VALUES ($1,$2)`, uid, id)
	c := e.client()
	expect(e.t, c.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-staff-123"}), 200)
	return c, id
}

func refCode() string { return fmt.Sprintf("R%d", time.Now().UnixNano()%1_000_000_000) }

func TestPartnerIsolation(t *testing.T) {
	e := newEnv(t)
	pa, paID := e.partner("Clínica A", refCode())
	pb, pbID := e.partner("Clínica B", refCode())

	r := pa.do("POST", "/api/partner/customers", map[string]any{"name": "Cliente A", "email": uniqueEmail("ca"), "consent_declared": true})
	expect(t, r, 201)
	custA := r.str("id")
	r = pa.do("POST", "/api/partner/customers/"+custA+"/pets", map[string]any{"name": "Bob"})
	expect(t, r, 201)
	petA := r.str("id")

	// clínica B não enxerga nem altera nada da clínica A
	expect(t, pb.do("GET", "/api/partner/customers/"+custA, nil), 404)
	expect(t, pb.do("POST", "/api/partner/customers/"+custA+"/pets", map[string]any{"name": "Intruso"}), 404)
	if l := pb.do("GET", "/api/partner/customers", nil); len(l.JSON["items"].([]any)) != 0 {
		t.Fatal("clínica B lista clientes da clínica A")
	}
	// e-mail de cliente existente não é "capturado" por outro parceiro
	email := pa.do("GET", "/api/partner/customers/"+custA, nil).JSON["customer"].(map[string]any)["email"].(string)
	expect(t, pb.do("POST", "/api/partner/customers", map[string]any{"name": "Xavier", "email": email, "consent_declared": true}), 409)

	// tags: B não ativa tag do estoque de A, nem para animal de cliente de A
	_, codeA, _ := e.newTag(&paID)
	_, codeB, _ := e.newTag(&pbID)
	expect(t, pb.do("POST", "/api/partner/tags/activate", map[string]any{"code": codeA, "pet_id": petA}), 404)
	expect(t, pa.do("POST", "/api/partner/tags/activate", map[string]any{"code": codeB, "pet_id": petA}), 422)
	expect(t, pa.do("POST", "/api/partner/tags/activate", map[string]any{"code": codeA, "pet_id": petA}), 201)
	if l := pb.do("GET", "/api/partner/tags", nil); int(l.JSON["total"].(float64)) != 1 {
		t.Fatalf("clínica B deveria ver só a própria tag: %s", l.Body)
	}
	// parceiro não acessa admin nem painel de tutor
	expect(t, pa.do("GET", "/api/admin/partners", nil), 403)
	expect(t, pa.do("GET", "/api/customer/pets", nil), 403)
	// tutor não acessa painel de parceiro
	cust, _ := e.customer()
	expect(t, cust.do("GET", "/api/partner/customers", nil), 403)
	// parceiro suspenso perde o acesso
	e.s.DB.Exec(e.ctx, `UPDATE partners SET status='SUSPENDED' WHERE id=$1`, paID)
	expect(t, pa.do("GET", "/api/partner/dashboard", nil), 403)
}

// ---------------------------------------------------------------- Mercado Pago: assinaturas e webhooks

func (e *env) webhook(topic, id, reqID string, valid bool) resp {
	ts := fmt.Sprint(time.Now().Unix())
	sig := mercadopago.SignForTest(testWebhookSecret, reqID, id, ts)
	if !valid {
		sig = mercadopago.SignForTest("outro-segredo", reqID, id, ts)
	}
	return e.client().do("POST", "/api/webhooks/mercadopago?type="+topic+"&data.id="+id,
		map[string]any{"type": topic, "action": "updated", "data": map[string]any{"id": id}},
		"x-signature", sig, "x-request-id", reqID)
}

func TestSubscriptionLifecycle(t *testing.T) {
	e := newEnv(t)
	pa, partnerID := e.partner("Clínica Pagante", refCode())
	_ = pa
	var ref string
	e.s.DB.QueryRow(e.ctx, `SELECT referral_code FROM partners WHERE id=$1`, partnerID).Scan(&ref)

	c := e.client()
	email := uniqueEmail("assinante")
	r := c.do("POST", "/api/auth/register", map[string]any{"name": "Assinante", "email": email, "password": "senha-forte-123", "accept_terms": true, "referral_code": ref})
	expect(t, r, 201)
	uid := r.str("id")

	var annual string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code='anual'`).Scan(&annual)
	// e-mail não verificado
	expect(t, c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual}), 403)
	e.s.DB.Exec(e.ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, uid)

	// falha externa: MP fora do ar
	e.mp.set(func() { e.mp.fail = true })
	expect(t, c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual}), 502)
	e.mp.set(func() { e.mp.fail = false })
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE user_id=$1 AND status='EXPIRED'`, uid); n != 1 {
		t.Fatal("assinatura com falha no MP não foi expirada")
	}

	r = c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual})
	expect(t, r, 201)
	subID := r.str("id")
	if !strings.HasPrefix(r.str("init_point"), "https://mp.test/checkout/") {
		t.Fatalf("init_point: %s", r.Body)
	}
	var preID string
	e.s.DB.QueryRow(e.ctx, `SELECT mp_preapproval_id FROM subscriptions WHERE id=$1`, subID).Scan(&preID)
	// condições do plano anual: R$ 15/mês, compromisso 12 meses, sem parcelamento
	e.mp.set(func() {
		p := e.mp.preapprovals[preID]
		if p.AutoRecurring.TransactionAmount != 15 || p.AutoRecurring.Frequency != 1 || p.ExternalReference != "sub:"+subID {
			t.Errorf("preapproval enviado ao MP: %+v", p)
		}
	})

	// o retorno do checkout sozinho não aprova nada
	s := c.do("GET", "/api/customer/subscription", nil).JSON["subscription"].(map[string]any)
	if s["status"] != "PENDING" {
		t.Fatalf("status antes da confirmação: %v", s["status"])
	}

	// webhook com assinatura inválida é recusado
	e.mp.set(func() { e.mp.preapprovals[preID].Status = "authorized" })
	expect(t, e.webhook("subscription_preapproval", preID, "req-bad", false), 401)
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='PENDING'`, subID); n != 1 {
		t.Fatal("webhook inválido alterou a assinatura")
	}
	// webhook válido → consulta a API do MP → AUTHORIZED
	expect(t, e.webhook("subscription_preapproval", preID, "req-1", true), 200)
	expect(t, e.webhook("subscription_preapproval", preID, "req-1", true), 200) // reentrega idêntica
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='AUTHORIZED' AND commitment_ends_at > now() + interval '11 months'`, subID); n != 1 {
		t.Fatal("assinatura não autorizada após webhook")
	}
	if n := e.count(`SELECT count(*) FROM payment_events WHERE resource_id=$1 AND signature_valid`, preID); n != 1 {
		t.Fatalf("eventos de pagamento duplicados: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='subscription_authorized'`, uid); n != 1 {
		t.Fatal("notificação de assinatura aprovada")
	}

	// cobrança recorrente aprovada → pagamento + venda + comissão do parceiro (10%)
	e.mp.set(func() {
		e.mp.authorized["9001"] = &mercadopago.AuthorizedPayment{ID: 9001, PreapprovalID: preID, Status: "processed", TransactionAmount: 15,
			Payment: &struct {
				ID           int64  `json:"id"`
				Status       string `json:"status"`
				StatusDetail string `json:"status_detail"`
			}{ID: 555, Status: "approved", StatusDetail: "accredited"}}
	})
	expect(t, e.webhook("subscription_authorized_payment", "9001", "req-2", true), 200)
	expect(t, e.webhook("subscription_authorized_payment", "9001", "req-3", true), 200) // mesmo pagamento, outra entrega
	if n := e.count(`SELECT count(*) FROM payments WHERE subscription_id=$1 AND status='APPROVED' AND amount_cents=1500`, subID); n != 1 {
		t.Fatalf("pagamentos aprovados: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM partner_commissions WHERE partner_id=$1 AND amount_cents=150`, partnerID); n != 1 {
		t.Fatalf("comissão do parceiro: %d", n)
	}

	// cobrança recusada → pagamento REJECTED + aviso
	e.mp.set(func() {
		e.mp.authorized["9002"] = &mercadopago.AuthorizedPayment{ID: 9002, PreapprovalID: preID, Status: "recycling", TransactionAmount: 15,
			Payment: &struct {
				ID           int64  `json:"id"`
				Status       string `json:"status"`
				StatusDetail string `json:"status_detail"`
			}{ID: 556, Status: "rejected", StatusDetail: "cc_rejected_insufficient_amount"}}
	})
	expect(t, e.webhook("subscription_authorized_payment", "9002", "req-4", true), 200)
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='payment_rejected'`, uid); n != 1 {
		t.Fatal("aviso de pagamento recusado")
	}

	// a adesão é paga na entrega da tag: não há mais checkout online para ela
	expect(t, c.do("POST", "/api/customer/subscription/setup-fee", nil), 404)
	// pagamentos de adesão antigos (external_reference "setup:") continuam sendo processados pelo webhook
	e.mp.set(func() {
		e.mp.payments["777"] = &mercadopago.Payment{ID: 777, Status: "approved", TransactionAmount: 50, ExternalReference: "setup:" + subID, DateApproved: time.Now().Format(time.RFC3339)}
	})
	expect(t, e.webhook("payment", "777", "req-5", true), 200)
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND setup_fee_paid_at IS NOT NULL`, subID); n != 1 {
		t.Fatal("adesão não marcada como paga")
	}
	if n := e.count(`SELECT count(*) FROM partner_commissions WHERE partner_id=$1 AND amount_cents=1500`, partnerID); n != 1 {
		t.Fatal("comissão de adesão (30% de R$ 50)")
	}

	// estorno cancela comissão
	e.mp.set(func() { e.mp.payments["777"].Status = "refunded" })
	expect(t, e.webhook("payment", "777", "req-6", true), 200)
	if n := e.count(`SELECT count(*) FROM partner_commissions WHERE partner_id=$1 AND amount_cents=1500 AND status='CANCELLED'`, partnerID); n != 1 {
		t.Fatal("estorno não cancelou comissão")
	}

	// segunda assinatura bloqueada; pausa, reativação e cancelamento passam pelo MP
	expect(t, c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual}), 409)
	r = c.do("POST", "/api/customer/subscription/pause", nil)
	expect(t, r, 200)
	if r.JSON["subscription"].(map[string]any)["status"] != "PAUSED" {
		t.Fatalf("pausa: %s", r.Body)
	}
	r = c.do("POST", "/api/customer/subscription/reactivate", nil)
	expect(t, r, 200)
	r = c.do("POST", "/api/customer/subscription/cancel", nil)
	expect(t, r, 200)
	if r.JSON["subscription"].(map[string]any)["status"] != "CANCELLED" {
		t.Fatalf("cancelamento: %s", r.Body)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='subscription_cancelled'`, uid); n != 1 {
		t.Fatal("aviso de cancelamento")
	}
	// cancelamento é terminal mesmo se chegar webhook antigo
	e.mp.set(func() { e.mp.preapprovals[preID].Status = "authorized" })
	expect(t, e.webhook("subscription_preapproval", preID, "req-7", true), 200)
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='CANCELLED'`, subID); n != 1 {
		t.Fatal("webhook atrasado reativou assinatura cancelada")
	}
	// pagamento de outra origem é ignorado
	e.mp.set(func() { e.mp.payments["888"] = &mercadopago.Payment{ID: 888, Status: "approved", ExternalReference: "outro-sistema"} })
	expect(t, e.webhook("payment", "888", "req-8", true), 200)
	if n := e.count(`SELECT count(*) FROM payment_events WHERE resource_id='888' AND status='IGNORED'`); n != 1 {
		t.Fatal("pagamento externo deveria ser ignorado")
	}
}

func TestWebhookSignature(t *testing.T) {
	ts := fmt.Sprint(time.Now().Unix())
	sig := mercadopago.SignForTest("s3cr3t", "req", "ABC123", ts)
	if !mercadopago.VerifySignature("s3cr3t", sig, "req", "ABC123", 5*time.Minute, time.Now()) {
		t.Fatal("assinatura válida recusada (id alfanumérico deve ser minúsculo)")
	}
	if mercadopago.VerifySignature("s3cr3t", sig, "outra-req", "ABC123", 0, time.Now()) {
		t.Fatal("request-id diferente aceito")
	}
	if mercadopago.VerifySignature("s3cr3t", sig, "req", "ABC123", time.Minute, time.Now().Add(time.Hour)) {
		t.Fatal("assinatura antiga aceita")
	}
	if mercadopago.VerifySignature("", sig, "req", "ABC123", 0, time.Now()) {
		t.Fatal("segredo vazio aceito")
	}
}

// ---------------------------------------------------------------- Admin, LGPD

func TestAdminTagBatchAndExports(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	r := adm.do("POST", "/api/admin/tags/batch", map[string]any{"label": "Lote 1", "quantity": 25})
	expect(t, r, 201)
	batch := r.str("batch_id")
	if n := e.count(`SELECT count(*) FROM nfc_tags WHERE batch_id=$1 AND status='IN_STOCK'`, batch); n != 25 {
		t.Fatalf("tags criadas: %d", n)
	}
	labels := adm.do("GET", "/api/admin/batches/"+batch+"/labels.csv", nil)
	expect(t, labels, 200)
	lines := strings.Split(strings.TrimSpace(string(labels.Body)), "\n")
	if len(lines) != 26 || !strings.Contains(lines[1], "/p/") || !strings.Contains(lines[1], "?s=nfc") {
		t.Fatalf("etiquetas: %d linhas, %q", len(lines), lines[1])
	}
	// ZIP de QR Codes: um PNG por tag (QR do link + código embaixo) e o CSV de etiquetas
	qz := adm.do("GET", "/api/admin/batches/"+batch+"/qrcodes.zip", nil)
	expect(t, qz, 200)
	zr, err := zip.NewReader(bytes.NewReader(qz.Body), int64(len(qz.Body)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	pngs, hasCSV, pdfs := 0, false, 0
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".png") {
			pngs++
			if pngs == 1 {
				rc, _ := f.Open()
				cfg, err := png.DecodeConfig(rc)
				rc.Close()
				if err != nil || cfg.Width != 600 || cfg.Height != 750 {
					t.Fatalf("png %s: %v %dx%d", f.Name, err, cfg.Width, cfg.Height)
				}
			}
		}
		hasCSV = hasCSV || f.Name == "etiquetas.csv"
		if f.Name == "qrcodes-a4.pdf" || f.Name == "qrcodes-a3.pdf" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			if bytes.HasPrefix(b, []byte("%PDF-1.4")) && bytes.Contains(b, []byte("/Count 1 ")) && bytes.HasSuffix(b, []byte("%%EOF\n")) {
				pdfs++
			}
		}
	}
	if pngs != 25 || !hasCSV || pdfs != 2 {
		t.Fatalf("zip: %d pngs, csv=%v, pdfs=%d", pngs, hasCSV, pdfs)
	}
	// PIN exportado funciona para ativação
	cols := strings.Split(lines[1], ",")
	cust, _ := e.customer()
	pet := e.createPet(cust, "Mel")
	expect(t, cust.do("POST", "/api/customer/tags/activate", map[string]any{"code": cols[1], "pin": cols[4], "pet_id": pet}), 201)

	// Só em estoque: a tag ativada fica de fora (24 de 25); o lote completo continua com 25
	for q, want := range map[string]int{"?so=estoque": 24, "": 25} {
		r := adm.do("GET", "/api/admin/batches/"+batch+"/qrcodes.zip"+q, nil)
		expect(t, r, 200)
		zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
		if err != nil {
			t.Fatalf("zip %q: %v", q, err)
		}
		n := 0
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, ".png") {
				if strings.Contains(f.Name, cols[0]) && q != "" {
					t.Fatalf("tag ativada %s veio no ZIP só estoque", cols[0])
				}
				n++
			}
		}
		if n != want {
			t.Fatalf("zip %q: %d pngs, esperado %d", q, n, want)
		}
	}

	// Metade rosa, metade azul: só as disponíveis, sem repetir código; com quantidade ímpar a que sobra é rosa
	halves := func() (rosa, azul int) {
		t.Helper()
		r := adm.do("GET", "/api/admin/batches/"+batch+"/qrcodes.zip?cores=metade", nil)
		expect(t, r, 200)
		zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
		if err != nil {
			t.Fatalf("zip cores: %v", err)
		}
		names, seen := map[string]bool{}, map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
			if f.Name != "etiquetas.csv" {
				continue
			}
			rc, _ := f.Open()
			rows, err := csv.NewReader(rc).ReadAll()
			rc.Close()
			if err != nil {
				t.Fatalf("csv cores: %v", err)
			}
			for _, row := range rows[1:] {
				if seen[row[1]] || row[0] == cols[0] {
					t.Fatalf("tag repetida ou já ativada: %v", row[:4])
				}
				seen[row[1]] = true
				if row[2] == "rosa" {
					rosa++
				} else {
					azul++
				}
			}
		}
		if !names["qrcodes-a3-rosa.pdf"] || !names["qrcodes-a3-azul.pdf"] || names["qrcodes-a3.pdf"] {
			t.Fatalf("zip cores: %v", names)
		}
		return
	}
	if r, a := halves(); r != 12 || a != 12 {
		t.Fatalf("24 disponíveis: %d rosa, %d azul", r, a)
	}
	cols2 := strings.Split(lines[2], ",")
	pet2 := e.createPet(cust, "Thor")
	expect(t, cust.do("POST", "/api/customer/tags/activate", map[string]any{"code": cols2[1], "pin": cols2[4], "pet_id": pet2}), 201)
	if r, a := halves(); r != 12 || a != 11 {
		t.Fatalf("23 disponíveis: %d rosa, %d azul", r, a)
	}

	dash := adm.do("GET", "/api/admin/dashboard", nil)
	expect(t, dash, 200)
	if dash.JSON["metrics"].(map[string]any)["tags_total"].(float64) < 25 {
		t.Fatal("dashboard não contabiliza tags")
	}
	for _, ent := range []string{"users", "tags", "partners", "payments", "commissions"} {
		expect(t, adm.do("GET", "/api/admin/export/"+ent, nil), 200)
	}
	expect(t, cust.do("GET", "/api/admin/export/users", nil), 403)
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action='tags.batch_created' AND entity_id=$1`, batch); n != 1 {
		t.Fatal("auditoria do lote")
	}
	// admin não vê coordenadas individuais: apenas grade agregada
	g := adm.do("GET", "/api/admin/scans/heatmap", nil)
	expect(t, g, 200)
}

func TestLGPDExportAndDelete(t *testing.T) {
	e := newEnv(t)
	owner, ownerID, _, tagID, code := activePetTag(e)
	v := e.client()
	r := v.do("GET", "/api/public/tags/"+code, nil)
	v.do("POST", "/api/public/scans/"+r.str("scan_id")+"/location", map[string]any{"token": r.str("scan_token"), "latitude": -10.0, "longitude": -50.0, "accuracy": 10.0, "method": "GPS", "consent": true})

	ex := owner.do("GET", "/api/me/export", nil)
	expect(t, ex, 200)
	for _, k := range []string{"conta", "animais", "localizacoes", "consentimentos"} {
		if _, ok := ex.JSON[k]; !ok {
			t.Fatalf("exportação sem %s", k)
		}
	}
	expect(t, owner.do("POST", "/api/me/delete-account", map[string]any{"password": "senha-forte-123", "confirm": "nao"}), 422)
	expect(t, owner.do("POST", "/api/me/delete-account", map[string]any{"password": "errada-1234567", "confirm": "EXCLUIR"}), 422)
	expect(t, owner.do("POST", "/api/me/delete-account", map[string]any{"password": "senha-forte-123", "confirm": "EXCLUIR"}), 200)
	if n := e.count(`SELECT count(*) FROM location_events WHERE owner_id=$1`, ownerID); n != 0 {
		t.Fatal("localizações não removidas")
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND status='DELETED' AND email LIKE 'excluido+%' AND phone IS NULL`, ownerID); n != 1 {
		t.Fatal("usuário não anonimizado")
	}
	if n := e.count(`SELECT count(*) FROM nfc_tags WHERE id=$1 AND status='RETIRED'`, tagID); n != 1 {
		t.Fatal("tag não aposentada")
	}
	expect(t, e.client().do("GET", "/api/public/tags/"+code, nil), 404)
	expect(t, owner.do("GET", "/api/me/", nil), 401)
}

func TestRetention(t *testing.T) {
	e := newEnv(t)
	_, ownerID, _, _, code := activePetTag(e)
	v := e.client()
	r := v.do("GET", "/api/public/tags/"+code, nil)
	v.do("POST", "/api/public/scans/"+r.str("scan_id")+"/location", map[string]any{"token": r.str("scan_token"), "latitude": -10.0, "longitude": -50.0, "accuracy": 10.0, "method": "GPS", "consent": true})
	e.s.DB.Exec(e.ctx, `UPDATE location_events SET created_at=now()-interval '400 days' WHERE owner_id=$1`, ownerID)
	e.s.DB.Exec(e.ctx, `UPDATE scan_events SET created_at=now()-interval '100 days' WHERE owner_id=$1`, ownerID)
	if err := e.s.RunRetention(e.ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM location_events WHERE owner_id=$1`, ownerID); n != 0 {
		t.Fatal("retenção de localização")
	}
	if n := e.count(`SELECT count(*) FROM scan_events WHERE owner_id=$1 AND ip_hash IS NOT NULL`, ownerID); n != 0 {
		t.Fatal("retenção do hash de IP")
	}
}

// ---------------------------------------------------------------- Endpoints de apoio ao redesign

func TestTagCheckForActivation(t *testing.T) {
	e := newEnv(t)
	a, _ := e.customer()
	b, _ := e.customer()
	pet := e.createPet(a, "Nina")
	tagID, code, pin := e.newTag(nil)
	state := func(c *client, code string) string {
		r := c.do("GET", "/api/customer/tags/check?code="+code, nil)
		expect(t, r, 200)
		return r.str("state")
	}
	if s := state(a, "x!"); s != "invalid" {
		t.Fatalf("esperado invalid, obtido %s", s)
	}
	if s := state(a, "zzzzzzzzzz"); s != "unavailable" {
		t.Fatalf("inexistente: %s", s)
	}
	if s := state(a, code); s != "available" {
		t.Fatalf("nova: %s", s)
	}
	scansBefore := e.count(`SELECT count(*) FROM scan_events WHERE tag_id=$1`, tagID)
	expect(t, a.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pin": pin, "pet_id": pet}), 201)
	if s := state(a, code); s != "mine_active" {
		t.Fatalf("minha ativa: %s", s)
	}
	if s := state(b, code); s != "taken" {
		t.Fatalf("de outro: %s", s)
	}
	expect(t, a.do("POST", "/api/customer/tags/"+tagID+"/block", nil), 200)
	if s := state(a, code); s != "mine_blocked" {
		t.Fatalf("minha bloqueada: %s", s)
	}
	if s := state(b, code); s != "unavailable" {
		t.Fatalf("bloqueada de outro deve ser genérica: %s", s)
	}
	if n := e.count(`SELECT count(*) FROM scan_events WHERE tag_id=$1`, tagID); n != scansBefore {
		t.Fatal("verificação de tag registrou leitura")
	}
}

func TestDashboardsSeries(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	r := adm.do("GET", "/api/admin/dashboard?days=7", nil)
	expect(t, r, 200)
	if d := r.JSON["daily"].([]any); len(d) != 7 {
		t.Fatalf("série com %d dias", len(d))
	}
	for _, k := range []string{"period", "recent_scans", "recent_subscriptions", "recent_activity", "top_partners"} {
		if _, ok := r.JSON[k]; !ok {
			t.Fatalf("dashboard sem %s", k)
		}
	}
	pa, _ := e.partner("Clínica Série", refCode())
	pr := pa.do("GET", "/api/partner/dashboard", nil)
	expect(t, pr, 200)
	if d := pr.JSON["daily"].([]any); len(d) != 30 {
		t.Fatalf("série do parceiro com %d dias", len(d))
	}
}

// ---------------------------------------------------------------- Relato da perda

func TestLostReport(t *testing.T) {
	e := newEnv(t)
	owner, _, petID, _, code := activePetTag(e)
	status := "/api/customer/pets/" + petID + "/status"
	publicReport := func() string {
		r := e.client().do("GET", "/api/public/tags/"+code, nil)
		expect(t, r, 200)
		s, _ := r.JSON["pet"].(map[string]any)["lost_report"].(string)
		return s
	}

	// relato privado: o tutor vê, a página pública não
	expect(t, owner.do("POST", status, map[string]any{"status": "LOST", "lost_report": "  Fugiu no parque, rua X  ", "lost_report_public": false}), 200)
	d := owner.do("GET", "/api/customer/pets/"+petID, nil)
	if d.str("lost_report") != "Fugiu no parque, rua X" || d.JSON["lost_report_public"] != false {
		t.Fatalf("relato do tutor: %s", d.Body)
	}
	if s := publicReport(); s != "" {
		t.Fatalf("relato privado apareceu na página pública: %q", s)
	}

	// relato público aparece para quem encontrou; lost_since não muda ao editar o relato
	since := d.str("lost_since")
	expect(t, owner.do("POST", status, map[string]any{"status": "LOST", "lost_report": "Fugiu assustado com fogos", "lost_report_public": true}), 200)
	if s := publicReport(); s != "Fugiu assustado com fogos" {
		t.Fatalf("relato público: %q", s)
	}
	if d2 := owner.do("GET", "/api/customer/pets/"+petID, nil); d2.str("lost_since") != since {
		t.Fatal("editar o relato mudou a data da perda")
	}

	// limite de tamanho
	expect(t, owner.do("POST", status, map[string]any{"status": "LOST", "lost_report": strings.Repeat("a", 1001)}), 422)

	// encontrado: relato apagado
	expect(t, owner.do("POST", status, map[string]any{"status": "FOUND"}), 200)
	if d3 := owner.do("GET", "/api/customer/pets/"+petID, nil); d3.str("lost_report") != "" {
		t.Fatalf("relato não foi apagado: %s", d3.Body)
	}
}

func TestPixPayment(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	email := uniqueEmail("pix")
	r := c.do("POST", "/api/auth/register", map[string]any{"name": "Cliente Pix", "email": email, "password": "senha-forte-123", "accept_terms": true})
	expect(t, r, 201)
	uid := r.str("id")
	e.s.DB.Exec(e.ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, uid)
	var monthly string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code='mensal'`).Scan(&monthly)

	// o botão de Pix saiu do site, mas assinaturas Pix já criadas continuam sendo ativadas pelo webhook
	expect(t, c.do("POST", "/api/customer/subscription/pix", map[string]any{"plan_id": monthly}), 404)
	var subID string
	if err := e.s.DB.QueryRow(e.ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
		INSERT INTO subscriptions(id, user_id, plan_id, external_reference, amount_cents, billing_frequency, billing_frequency_type)
		SELECT n.id, $1, $2, 'pix:'||n.id, 1990, 1, 'months' FROM n RETURNING id`, uid, monthly).Scan(&subID); err != nil {
		t.Fatal(err)
	}
	pid := time.Now().UnixNano() / 1000
	payID := fmt.Sprint(pid)
	e.mp.set(func() {
		e.mp.payments[payID] = &mercadopago.Payment{ID: pid, Status: "pending", TransactionAmount: 19.9, ExternalReference: "pix:" + subID}
	})

	// Pix pago → webhook de pagamento → assinatura ativa por 1 ciclo
	e.mp.set(func() { e.mp.payments[payID].Status, e.mp.payments[payID].DateApproved = "approved", time.Now().Format(time.RFC3339) })
	expect(t, e.webhook("payment", payID, "req-pix-1", true), 200)
	expect(t, e.webhook("payment", payID, "req-pix-2", true), 200) // reentrega
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='AUTHORIZED' AND next_billing_at > now() + interval '27 days'`, subID); n != 1 {
		t.Fatal("assinatura Pix não ativada após pagamento")
	}
	if n := e.count(`SELECT count(*) FROM payments WHERE subscription_id=$1 AND kind='SUBSCRIPTION' AND status='APPROVED'`, subID); n != 1 {
		t.Fatalf("pagamento Pix registrado: %d", n)
	}
	r = c.do("GET", "/api/customer/subscription", nil)
	if r.JSON["subscription"].(map[string]any)["pix"] != true {
		t.Fatalf("flag pix: %s", r.Body)
	}

	// pausa não existe para Pix; cancelamento é local
	expect(t, c.do("POST", "/api/customer/subscription/pause", nil), 409)
	r = c.do("POST", "/api/customer/subscription/cancel", nil)
	expect(t, r, 200)
	if r.JSON["subscription"].(map[string]any)["status"] != "CANCELLED" {
		t.Fatalf("cancelamento Pix: %s", r.Body)
	}
}
