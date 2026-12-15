package api

import (
	"testing"
	"time"
)

// A primeira tag dá 1 mês com tudo liberado, uma vez por conta; assinando antes do fim, a cobrança começa depois.
func TestFirstTagTrial(t *testing.T) {
	e := newEnv(t)
	cust, id := e.customer()
	pet := e.createPet(cust, "Thor")
	activate := func() {
		_, code, _ := e.newTag(nil)
		expect(t, cust.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pet_id": pet}), 201)
	}
	expect(t, cust.do("GET", "/api/customer/scans", nil), 402) // antes da tag: travado

	activate()
	expect(t, cust.do("GET", "/api/customer/scans", nil), 200)
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND trial_ends_at BETWEEN now()+interval '27 days' AND now()+interval '32 days'`, id); n != 1 {
		t.Fatal("mês grátis não concedido na primeira tag")
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='tag_activated' AND payload ? 'trial_until'`, id); n != 1 {
		t.Fatal("e-mail de ativação sem o mês grátis")
	}

	// assina durante o mês grátis: a 1ª cobrança fica para o fim dele
	var plan string
	if err := e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE active ORDER BY sort_order LIMIT 1`).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	r := cust.do("POST", "/api/customer/subscription", map[string]any{"plan_id": plan})
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM subscriptions s JOIN users u ON u.id=s.user_id WHERE s.id=$1 AND s.free_months=0
		AND abs(extract(epoch FROM s.first_charge_at-u.trial_ends_at)) < 5`, r.str("id")); n != 1 {
		t.Fatalf("cobrança deveria começar no fim do mês grátis: %s", r.Body)
	}

	// terminou: trava de novo, e a segunda tag não dá outro mês
	e.endTrial(id)
	expect(t, cust.do("GET", "/api/customer/scans", nil), 402)
	activate()
	expect(t, cust.do("GET", "/api/customer/scans", nil), 402)
}

// Quem já tinha ativado tag antes da regra não ganha o mês.
func TestTrialOnlyOnFirstActivation(t *testing.T) {
	e := newEnv(t)
	cust, id, petID, _, _ := activePetTag(e)
	e.s.DB.Exec(e.ctx, `UPDATE users SET trial_ends_at=NULL WHERE id=$1`, id)
	_, code, _ := e.newTag(nil)
	expect(t, cust.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pet_id": petID}), 201)
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND trial_ends_at IS NULL`, id); n != 1 {
		t.Fatal("mês grátis concedido fora da primeira tag")
	}
}

func TestOfferFirstCharge(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	trial := now.AddDate(0, 0, 10)
	if (offer{}).firstCharge(now) != nil {
		t.Fatal("sem mês grátis a cobrança é imediata")
	}
	for _, x := range []struct {
		o    offer
		want time.Time
	}{
		{offer{FreeMonths: 1}, now.AddDate(0, 1, 0)},
		{offer{TrialEndsAt: &trial}, trial},
		{offer{FreeMonths: 2, TrialEndsAt: &trial}, trial.AddDate(0, 2, 0)},
	} {
		if got := x.o.firstCharge(now); got == nil || !got.Equal(x.want) {
			t.Fatalf("primeira cobrança: %v (esperado %v)", got, x.want)
		}
	}
}
