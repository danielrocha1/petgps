package api

import (
	"net/url"
	"testing"
	"time"
)

func TestPlanReminders(t *testing.T) {
	e := newEnv(t)
	day := time.Date(2026, 12, 15, 10, 0, 0, 0, brTZ)
	e.s.Now = func() time.Time { return day }
	run := func() {
		t.Helper()
		if err := e.s.RunPlanReminders(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	sent := func(userID, tpl string) int {
		return e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template=$2 AND channel='EMAIL'`, userID, tpl)
	}
	old := func(id string) {
		e.s.DB.Exec(e.ctx, `UPDATE users SET created_at=now()-interval '3 days' WHERE id=$1`, id)
	}

	free, freeID := e.customer() // sem assinatura
	_, subID := e.customer()     // assinante
	e.subscribe(subID)
	_, newID := e.customer() // conta criada hoje
	_, trialID := e.customer()
	for _, id := range []string{freeID, subID, trialID} {
		old(id)
	}
	e.s.DB.Exec(e.ctx, `UPDATE users SET trial_ends_at=now()+interval '10 days' WHERE id=$1`, trialID)

	run()
	run() // mesma hora/dia: não repete
	if a, b, c, d := sent(freeID, "subscribe_reminder"), sent(subID, "subscribe_reminder"), sent(newID, "subscribe_reminder"), sent(trialID, "subscribe_reminder"); a != 1 || b+c+d != 0 {
		t.Fatalf("convite diário: sem assinatura=%d assinante=%d nova=%d mês grátis=%d", a, b, c, d)
	}
	if sent(trialID, "trial_ending") != 0 {
		t.Fatal("aviso de fim enviado cedo demais")
	}
	e.s.DB.Exec(e.ctx, `UPDATE users SET trial_ends_at=now()+interval '2 days' WHERE id=$1`, trialID)
	run()
	day = day.AddDate(0, 0, 1)
	run()
	if n := sent(trialID, "trial_ending"); n != 1 {
		t.Fatalf("aviso de fim do mês grátis: %d", n)
	}
	if n := sent(freeID, "subscribe_reminder"); n != 2 {
		t.Fatalf("um convite por dia: %d", n)
	}

	// fora do horário não envia
	day = time.Date(2026, 12, 17, 3, 0, 0, 0, brTZ)
	run()
	if n := sent(freeID, "subscribe_reminder"); n != 2 {
		t.Fatal("convite enviado de madrugada")
	}

	// link do e-mail: token errado não vale; o certo para os envios e aparece nas preferências
	expect(t, e.client().do("POST", "/api/public/reminders/stop?u="+freeID+"&t=falso", nil), 403)
	expect(t, e.client().do("POST", "/api/public/reminders/stop?u="+freeID+"&t="+url.QueryEscape(e.s.Signer.Sign("stop-reminders", freeID)), nil), 200)
	if p := free.do("GET", "/api/me/notification-preferences", nil); p.JSON["plan_reminders"] != false {
		t.Fatalf("preferência não desligada: %s", p.Body)
	}
	// salvar outras preferências numa versão antiga do site não religa os lembretes
	expect(t, free.do("PUT", "/api/me/notification-preferences", map[string]any{"whatsapp_enabled": false, "whatsapp_phone": nil, "whatsapp_opt_in": false, "notify_scan_without_location": true}), 200)
	day = time.Date(2026, 12, 18, 10, 0, 0, 0, brTZ)
	run()
	if n := sent(freeID, "subscribe_reminder"); n != 2 {
		t.Fatal("convite enviado depois de parar")
	}
}
