package api

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"petgps/internal/mercadopago"
)

// commission cria venda + comissão em aberto para o parceiro no mês dado.
func (e *env) commission(partnerID, period string, cents int) string {
	e.t.Helper()
	var sale, id string
	if err := e.s.DB.QueryRow(e.ctx, `INSERT INTO partner_sales(partner_id, kind, amount_cents) VALUES ($1,'SUBSCRIPTION',$2) RETURNING id`, partnerID, cents*10).Scan(&sale); err != nil {
		e.t.Fatal(err)
	}
	if err := e.s.DB.QueryRow(e.ctx, `INSERT INTO partner_commissions(partner_id, sale_id, rate_percent, amount_cents, period) VALUES ($1,$2,10,$3,$4) RETURNING id`,
		partnerID, sale, cents, period).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestPartnerPayouts(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	pa, partnerID := e.partner("Clínica Repasse", refCode())
	other, _ := e.partner("Outra Clínica", refCode())
	now := time.Now().In(brTZ)
	cur := now.Format("2006-01")
	last := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, brTZ).AddDate(0, -1, 0).Format("2006-01")
	older := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, brTZ).AddDate(0, -2, 0).Format("2006-01")
	e.commission(partnerID, last, 150)
	e.commission(partnerID, last, 300)
	e.commission(partnerID, cur, 99)
	e.commission(partnerID, older, 70)

	expect(t, adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": cur}), 422) // mês ainda aberto
	expect(t, adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": "2026-13"}), 422)
	r := adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": last, "partner_id": partnerID})
	expect(t, r, 200)
	ids := r.JSON["payouts"].([]any)
	if len(ids) != 1 {
		t.Fatalf("repasses criados: %s", r.Body)
	}
	poID := ids[0].(string)
	po := adm.do("GET", "/api/admin/payouts/"+poID, nil)
	if toInt(po.JSON["total_cents"]) != 450 || toInt(po.JSON["commission_count"]) != 2 || po.JSON["status"] != "OPEN" {
		t.Fatalf("repasse: %s", po.Body)
	}
	// fechar de novo não duplica
	expect(t, adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": last}), 200)
	if n := e.count(`SELECT count(*) FROM partner_payouts WHERE partner_id=$1 AND period=$2 AND status<>'CANCELLED'`, partnerID, last); n != 1 {
		t.Fatalf("repasses do mês: %d", n)
	}

	// parceiro vê o repasse e o que ainda está a receber; outro parceiro não vê
	lst := pa.do("GET", "/api/partner/payouts", nil)
	expect(t, lst, 200)
	if len(lst.JSON["items"].([]any)) != 1 || len(lst.JSON["pending"].([]any)) != 2 {
		t.Fatalf("lista do parceiro: %s", lst.Body)
	}
	expect(t, other.do("GET", "/api/partner/payouts/"+poID, nil), 404)
	csvR := pa.do("GET", "/api/partner/payouts/"+poID+"/statement.csv", nil)
	expect(t, csvR, 200)
	if body := string(csvR.Body); !strings.Contains(body, "Total;4,50") || !strings.Contains(body, "Clínica Repasse") {
		t.Fatalf("extrato: %s", body)
	}
	// comissão dentro do repasse não muda sozinha para paga
	var commInPayout string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM partner_commissions WHERE payout_id=$1 LIMIT 1`, poID).Scan(&commInPayout)
	expect(t, adm.do("POST", "/api/admin/commissions/"+commInPayout+"/status", map[string]any{"status": "PAID"}), 409)

	// pagar com comprovante (PDF)
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.WriteField("paid_on", now.Format("2006-01-02"))
	w.WriteField("reference", "PIX E1234567890")
	fw, _ := w.CreateFormFile("receipt", "comprovante pix.pdf")
	fw.Write([]byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF"))
	w.Close()
	paid := adm.do("POST", "/api/admin/payouts/"+poID+"/pay", rawBody{w.FormDataContentType(), b.Bytes()})
	expect(t, paid, 200)
	if paid.JSON["status"] != "PAID" || paid.JSON["has_receipt"] != true {
		t.Fatalf("repasse pago: %s", paid.Body)
	}
	if n := e.count(`SELECT count(*) FROM partner_commissions WHERE payout_id=$1 AND status='PAID'`, poID); n != 2 {
		t.Fatalf("comissões pagas: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE template='payout_paid' AND dedupe_key LIKE $1`, "payout_paid:"+poID+"%"); n != 1 {
		t.Fatal("aviso de repasse pago")
	}
	rc := pa.do("GET", "/api/partner/payouts/"+poID+"/receipt", nil)
	expect(t, rc, 200)
	if !bytes.HasPrefix(rc.Body, []byte("%PDF")) {
		t.Fatal("comprovante baixado diferente do enviado")
	}
	expect(t, other.do("GET", "/api/partner/payouts/"+poID+"/receipt", nil), 404)
	expect(t, adm.do("POST", "/api/admin/payouts/"+poID+"/pay", rawBody{w.FormDataContentType(), b.Bytes()}), 409)
	expect(t, adm.do("POST", "/api/admin/payouts/"+poID+"/cancel", nil), 409)

	// desfazer um repasse em aberto devolve as comissões para "a receber"
	r = adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": older})
	olderID := r.JSON["payouts"].([]any)[0].(string)
	expect(t, adm.do("POST", "/api/admin/payouts/"+olderID+"/cancel", nil), 200)
	if n := e.count(`SELECT count(*) FROM partner_commissions WHERE partner_id=$1 AND period=$2 AND payout_id IS NULL`, partnerID, older); n != 1 {
		t.Fatal("comissão não voltou para a receber")
	}
	// e o mês pode ser fechado de novo
	expect(t, adm.do("POST", "/api/admin/payouts/close", map[string]any{"period": older}), 200)
	if n := e.count(`SELECT count(*) FROM partner_payouts WHERE partner_id=$1 AND period=$2 AND status='OPEN'`, partnerID, older); n != 1 {
		t.Fatal("mês não foi fechado de novo")
	}
}

func TestFunnel(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	pa, partnerID := e.partner("Clínica Funil", refCode())
	_, _, _, tagID, _ := activePetTag(e)
	e.s.DB.Exec(e.ctx, `UPDATE nfc_tags SET partner_id=$2 WHERE id=$1`, tagID, partnerID)

	f := adm.do("GET", "/api/admin/funnel", nil)
	expect(t, f, 200)
	stages := f.JSON["stages"].([]any)
	if len(stages) != 6 || stages[0].(map[string]any)["key"] != "produced" || len(f.JSON["churn"].([]any)) != 12 || f.JSON["by_partner"] == nil {
		t.Fatalf("funil admin: %s", f.Body)
	}
	pf := pa.do("GET", "/api/partner/funnel", nil)
	expect(t, pf, 200)
	ps := pf.JSON["stages"].([]any)
	if ps[0].(map[string]any)["key"] != "distributed" || toInt(ps[0].(map[string]any)["value"]) != 1 || toInt(ps[1].(map[string]any)["value"]) != 1 {
		t.Fatalf("funil do parceiro: %s", pf.Body)
	}
	if pf.JSON["by_partner"] != nil {
		t.Fatal("parceiro não deve ver os outros parceiros")
	}
}

// approveSub simula o MP autorizando a assinatura e aprovando uma mensalidade.
func (e *env) approveSub(subID string, payID int64, amount float64) {
	e.t.Helper()
	var preID string
	e.s.DB.QueryRow(e.ctx, `SELECT mp_preapproval_id FROM subscriptions WHERE id=$1`, subID).Scan(&preID)
	e.mp.set(func() { e.mp.preapprovals[preID].Status = "authorized" })
	expect(e.t, e.webhook("subscription_preapproval", preID, fmt.Sprintf("req-pre-%d", payID), true), 200)
	e.mp.set(func() {
		e.mp.authorized[fmt.Sprint(payID)] = &mercadopago.AuthorizedPayment{ID: payID, PreapprovalID: preID, Status: "processed", TransactionAmount: amount,
			Payment: &struct {
				ID           int64  `json:"id"`
				Status       string `json:"status"`
				StatusDetail string `json:"status_detail"`
			}{ID: payID + 100000, Status: "approved", StatusDetail: "accredited"}}
	})
	expect(e.t, e.webhook("subscription_authorized_payment", fmt.Sprint(payID), fmt.Sprintf("req-pay-%d", payID), true), 200)
}

func TestCouponsAndReferral(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	var annual string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code='anual'`).Scan(&annual)
	sfx := fmt.Sprint(time.Now().UnixNano() % 100000)

	// cupons
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "TOTAL" + sfx, "kind": "RECURRING_PERCENT", "value": 95}), 422)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "com espaço", "kind": "FREE_MONTHS", "value": 1}), 422)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "desc20" + sfx, "kind": "RECURRING_PERCENT", "value": 20, "max_redemptions": 1}), 201)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "DESC20" + sfx, "kind": "SETUP_PERCENT", "value": 50}), 409)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "GRATIS" + sfx, "kind": "FREE_MONTHS", "value": 2}), 201)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "ADESAO" + sfx, "kind": "SETUP_PERCENT", "value": 50,
		"valid_until": time.Now().Add(-time.Hour)}), 201) // já vencido

	// quem indica
	ana, anaID := e.customer()
	ref := ana.do("GET", "/api/customer/referral", nil)
	expect(t, ref, 200)
	code := ref.str("code")
	if len(code) != 7 || !strings.Contains(ref.str("link"), "indicacao="+code) {
		t.Fatalf("código de indicação: %s", ref.Body)
	}
	if ana.do("GET", "/api/customer/referral", nil).str("code") != code {
		t.Fatal("código mudou")
	}
	expect(t, ana.do("GET", "/api/customer/coupons/check?plan_id="+annual+"&referral_code="+code, nil), 422) // próprio código

	// amigo indicado: simulação não grava
	bia, biaID := e.customer()
	chk := bia.do("GET", "/api/customer/coupons/check?plan_id="+annual+"&code=gratis"+sfx+"&referral_code="+code, nil)
	expect(t, chk, 200)
	if toInt(chk.JSON["free_months"]) != 3 || chk.JSON["friend_month"] != true || toInt(chk.JSON["amount_cents"]) != 1500 {
		t.Fatalf("simulação: %s", chk.Body)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND referred_by_user_id IS NOT NULL`, biaID); n != 0 {
		t.Fatal("a simulação gravou a indicação")
	}
	expect(t, bia.do("GET", "/api/customer/coupons/check?plan_id="+annual+"&code=ADESAO"+sfx, nil), 422) // vencido
	expect(t, bia.do("GET", "/api/customer/coupons/check?plan_id="+annual+"&code=NAOEXISTE", nil), 422)

	// assina com 20% na mensalidade + indicação: R$ 12,00 e 1º mês grátis (start_date no MP)
	r := bia.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual, "coupon_code": "DESC20" + sfx, "referral_code": code})
	expect(t, r, 201)
	if toInt(r.JSON["amount_cents"]) != 1200 || toInt(r.JSON["free_months"]) != 1 {
		t.Fatalf("assinatura com cupom: %s", r.Body)
	}
	subID := r.str("id")
	var preID string
	e.s.DB.QueryRow(e.ctx, `SELECT mp_preapproval_id FROM subscriptions WHERE id=$1`, subID).Scan(&preID)
	e.mp.set(func() {
		ar := e.mp.preapprovals[preID].AutoRecurring
		start, err := time.Parse(time.RFC3339, ar.StartDate)
		if ar.TransactionAmount != 12 || err != nil || start.Before(time.Now().AddDate(0, 1, -2)) {
			t.Errorf("MP recebeu: %+v", ar)
		}
	})
	// cupom com 1 uso: outra pessoa não consegue; a mesma pessoa reabrindo o checkout consegue
	cris, _ := e.customer()
	expect(t, cris.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual, "coupon_code": "DESC20" + sfx}), 422)
	r = bia.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual, "coupon_code": "DESC20" + sfx})
	expect(t, r, 201)
	subID = r.str("id")

	// amigo paga a 1ª mensalidade → Ana ganha 1 mês (uma vez só)
	e.approveSub(subID, 7001, 12)
	e.approveSub(subID, 7002, 12)
	if n := e.count(`SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND status='EARNED'`, anaID); n != 1 {
		t.Fatalf("prêmios de indicação: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='referral_earned'`, anaID); n != 1 {
		t.Fatal("aviso de prêmio")
	}
	// depois de assinar, não dá mais para registrar indicação
	expect(t, bia.do("GET", "/api/customer/coupons/check?plan_id="+annual+"&referral_code="+code, nil), 200) // mesma indicação: ok

	// Ana ainda não assina: o crédito vira mês grátis na assinatura dela (e volta se ela abandonar o checkout)
	r = ana.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual})
	expect(t, r, 201)
	if toInt(r.JSON["credit_months"]) != 1 || toInt(r.JSON["free_months"]) != 1 {
		t.Fatalf("crédito na assinatura de quem indicou: %s", r.Body)
	}
	r = ana.do("POST", "/api/customer/subscription", map[string]any{"plan_id": annual}) // abandonou o primeiro checkout
	expect(t, r, 201)
	if toInt(r.JSON["credit_months"]) != 1 {
		t.Fatalf("crédito não voltou após abandono: %s", r.Body)
	}
	anaSub := r.str("id")
	if n := e.count(`SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND status='APPLIED' AND applied_subscription_id=$2`, anaID, anaSub); n != 1 {
		t.Fatal("crédito não reservado na assinatura")
	}

	// Ana assinante ganha outro mês: a assinatura é pausada antes da próxima cobrança e volta depois
	e.approveSub(anaSub, 7101, 15)
	davi, daviID := e.customer()
	_ = davi
	e.s.DB.Exec(e.ctx, `INSERT INTO referral_rewards(referrer_id, referred_id) VALUES ($1,$2)`, anaID, daviID)
	e.s.DB.Exec(e.ctx, `UPDATE subscriptions SET next_billing_at=now()+interval '20 hours' WHERE id=$1`, anaSub)
	if err := e.s.RunReferralCredits(e.ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='PAUSED' AND credit_resume_at > now()`, anaSub); n != 1 {
		t.Fatal("assinatura não foi pausada pelo crédito")
	}
	if n := e.count(`SELECT count(*) FROM referral_rewards WHERE referrer_id=$1 AND applied_how='PAUSED_CYCLE'`, anaID); n != 1 {
		t.Fatal("crédito não marcado como usado")
	}
	if ana.do("GET", "/api/me/", nil).JSON["full_access"] != true {
		t.Fatal("pausa do mês grátis não pode tirar o acesso")
	}
	e.s.DB.Exec(e.ctx, `UPDATE subscriptions SET credit_resume_at=now()-interval '1 minute' WHERE id=$1`, anaSub)
	if err := e.s.RunReferralCredits(e.ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND status='AUTHORIZED' AND credit_resume_at IS NULL`, anaSub); n != 1 {
		t.Fatal("assinatura não voltou depois do mês grátis")
	}
	lst := adm.do("GET", "/api/admin/referrals", nil)
	expect(t, lst, 200)
	if len(lst.JSON["items"].([]any)) < 2 {
		t.Fatalf("indicações no admin: %s", lst.Body)
	}
	cp := adm.do("GET", "/api/admin/coupons", nil)
	for _, it := range cp.JSON["items"].([]any) {
		m := it.(map[string]any)
		if m["code"] == "DESC20"+sfx && toInt(m["redemptions"]) != 1 {
			t.Fatalf("usos do cupom (o checkout abandonado não conta): %v", m)
		}
	}
}

// Código de clínica no pagamento (campo de indicação ou de cupom) e cupom de desconto fixo por mês.
func TestClinicCodeAndFixedCoupon(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	plans := map[string]string{}
	for _, code := range []string{"mensal", "trimestral", "anual"} {
		var id string
		e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code=$1`, code).Scan(&id)
		plans[code] = id
	}
	sfx := fmt.Sprint(time.Now().UnixNano() % 100000)
	_, clinicA := e.partner("Clínica A", "VETA"+sfx)
	_, clinicB := e.partner("Clínica B", "VETB"+sfx)

	// cupom R$ 5 por mês
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "MENOS5" + sfx, "kind": "RECURRING_FIXED", "value": 0}), 422)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "MENOS5" + sfx, "kind": "RECURRING_FIXED", "value": 500}), 201)
	want := map[string]int{"mensal": 1490, "trimestral": 3490, "anual": 1000}
	bia, biaID := e.customer()
	for code, amount := range want {
		chk := bia.do("GET", "/api/customer/coupons/check?plan_id="+plans[code]+"&code=menos5"+sfx, nil)
		expect(t, chk, 200)
		if got := toInt(chk.JSON["amount_cents"]); got != amount {
			t.Fatalf("%s com R$ 5/mês: %d, esperado %d (%s)", code, got, amount, chk.Body)
		}
	}

	// código da clínica no campo de indicação: sem desconto, só vincula (a simulação não grava)
	chk := bia.do("GET", "/api/customer/coupons/check?plan_id="+plans["mensal"]+"&code=MENOS5"+sfx+"&referral_code=veta"+sfx, nil)
	expect(t, chk, 200)
	if toInt(chk.JSON["amount_cents"]) != 1490 || chk.JSON["friend_month"] == true {
		t.Fatalf("clínica + cupom: %s", chk.Body)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id IS NOT NULL`, biaID); n != 0 {
		t.Fatal("a simulação gravou a clínica")
	}
	r := bia.do("POST", "/api/customer/subscription", map[string]any{"plan_id": plans["mensal"], "coupon_code": "MENOS5" + sfx, "referral_code": "VETA" + sfx})
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id=$2`, biaID, clinicA); n != 1 {
		t.Fatal("cliente não vinculado à clínica A")
	}
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND partner_id=$2 AND amount_cents=1490`, r.str("id"), clinicA); n != 1 {
		t.Fatal("assinatura sem a clínica ou sem o desconto")
	}
	// outra clínica depois não troca o vínculo
	expect(t, bia.do("POST", "/api/customer/subscription", map[string]any{"plan_id": plans["mensal"], "referral_code": "VETB" + sfx}), 422)

	// código da clínica digitado no campo de cupom também vale como indicação
	caio, caioID := e.customer()
	r = caio.do("POST", "/api/customer/subscription", map[string]any{"plan_id": plans["anual"], "coupon_code": "vetb" + sfx})
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id=$2`, caioID, clinicB); n != 1 {
		t.Fatal("código de clínica no campo de cupom não vinculou")
	}
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND amount_cents=1500 AND coupon_id IS NULL`, r.str("id")); n != 1 {
		t.Fatal("código de clínica não deve dar desconto")
	}

	// o Admin conta os clientes de cada clínica
	list := adm.do("GET", "/api/admin/partners?q=VETA"+sfx, nil)
	expect(t, list, 200)
	if items := list.JSON["items"].([]any); len(items) != 1 || toInt(items[0].(map[string]any)["customers"]) != 1 {
		t.Fatalf("clientes da clínica A: %s", list.Body)
	}
}
