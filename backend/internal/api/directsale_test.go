package api

import (
	"fmt"
	"testing"
	"time"
)

func TestPublicSignupClosedByDefault(t *testing.T) {
	e := newEnv(t)
	e.s.Cfg.PublicSignup = false
	r := e.client().do("POST", "/api/auth/register", map[string]any{"name": "Ana", "email": uniqueEmail("closed"), "password": "senha-forte-123", "accept_terms": true})
	expect(t, r, 403)
	if code := r.JSON["error"].(map[string]any)["code"]; code != "signup_closed" {
		t.Fatalf("código inesperado: %v", code)
	}
}

func TestAdminDirectSale(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()

	// 1) cadastro do tutor: conta criada sem senha conhecida + convite por e-mail
	r := adm.do("POST", "/api/admin/customers", map[string]any{"name": "Marina Souza", "email": uniqueEmail("venda"), "consent_declared": false})
	expect(t, r, 422)
	email := uniqueEmail("venda")
	r = adm.do("POST", "/api/admin/customers", map[string]any{"name": "Marina Souza", "email": email, "consent_declared": true})
	expect(t, r, 201)
	cust := r.str("id")
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='customer_invite'`, cust); n != 1 {
		t.Fatalf("convite: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id IS NULL`, cust); n != 1 {
		t.Fatal("venda direta não deve ter parceiro de origem")
	}

	// 2) animal
	r = adm.do("POST", "/api/admin/customers/"+cust+"/pets", map[string]any{"name": "Mel", "species": "DOG", "sex": "FEMALE"})
	expect(t, r, 201)
	pet := r.str("id")

	// 3) tag: só do estoque central
	pa, paID := e.partner("Clínica X", refCode())
	_ = pa
	_, partnerCode, _ := e.newTag(&paID)
	expect(t, adm.do("POST", "/api/admin/tags/activate", map[string]any{"code": partnerCode, "pet_id": pet}), 422)
	_, code, _ := e.newTag(nil)
	r = adm.do("POST", "/api/admin/tags/activate", map[string]any{"code": code, "pet_id": pet})
	expect(t, r, 201)
	expect(t, adm.do("POST", "/api/admin/tags/activate", map[string]any{"code": code, "pet_id": pet}), 422)

	d := adm.do("GET", "/api/admin/customers/"+cust, nil)
	expect(t, d, 200)
	pets := d.JSON["pets"].([]any)
	if len(pets) != 1 || pets[0].(map[string]any)["active_codes"] == nil {
		t.Fatalf("tag não aparece ativa: %v", pets)
	}

	if l := adm.do("GET", "/api/admin/customers?q=Marina", nil); len(l.JSON["items"].([]any)) == 0 {
		t.Fatal("cliente da venda direta não aparece na lista")
	}

	// 4) reenvio do convite enquanto o tutor não acessou
	expect(t, adm.do("POST", "/api/admin/customers/"+cust+"/invite", nil), 204)

	// clientes de parceiro não entram pela venda direta, e o parceiro não vê o cliente direto
	r = pa.do("POST", "/api/partner/customers", map[string]any{"name": "Cliente P", "email": uniqueEmail("cp"), "consent_declared": true})
	expect(t, r, 201)
	expect(t, adm.do("GET", "/api/admin/customers/"+r.str("id"), nil), 404)
	expect(t, pa.do("GET", "/api/partner/customers/"+cust, nil), 404)

	// tutor comum não acessa as rotas de venda
	tutor, _ := e.customer()
	expect(t, tutor.do("POST", "/api/admin/customers", map[string]any{"name": "X", "email": uniqueEmail("x"), "consent_declared": true}), 403)
}

func TestAdminSaleWizard(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	_, code, _ := e.newTag(nil)
	pet := map[string]any{"name": "Thor", "species": "DOG", "sex": "MALE", "profile": map[string]any{"contact_phone": "(21) 98888-1111", "show_whatsapp": true}}

	// erros vêm com o prefixo da etapa
	r := adm.do("POST", "/api/admin/sales", map[string]any{"pet": map[string]any{"name": ""}, "customer": map[string]any{}, "access": "INVITE"})
	expect(t, r, 422)
	if _, ok := r.JSON["error"].(map[string]any)["fields"].(map[string]any)["pet.name"]; !ok {
		t.Fatalf("esperava erro em pet.name: %v", r.JSON)
	}
	// senha fraca na hora
	cust := map[string]any{"name": "Ana Lima", "email": uniqueEmail("wz"), "consent_declared": true}
	expect(t, adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust, "access": "PASSWORD", "password": "123"}), 422)

	// tag inválida desfaz tudo (nada fica gravado)
	email := cust["email"].(string)
	r = adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust, "tag_code": "zzzzz-zzzzz", "access": "INVITE"})
	expect(t, r, 422)
	if n := e.count(`SELECT count(*) FROM users WHERE email=$1`, email); n != 0 {
		t.Fatal("venda com tag inválida não deveria criar o tutor")
	}

	// senha na hora: o tutor já consegue entrar, e nada de convite
	r = adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust, "tag_code": code, "access": "PASSWORD", "password": "senha-balcao-2026"})
	expect(t, r, 201)
	uid := r.str("customer_id")
	if r.str("tag_display_code") == "" {
		t.Fatal("tag não foi ativada")
	}
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='customer_invite'`, uid); n != 0 {
		t.Fatal("modo senha não deve enviar convite")
	}
	expect(t, e.client().do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-balcao-2026"}), 200)

	// convite: sem tag, e-mail de definição de senha enviado
	cust2 := map[string]any{"name": "Bruno Reis", "email": uniqueEmail("wz2"), "consent_declared": true}
	r = adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust2, "access": "INVITE"})
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM notification_logs WHERE user_id=$1 AND template='customer_invite'`, r.str("customer_id")); n != 1 {
		t.Fatal("convite não enviado")
	}
}

func TestPartnerSaleWizard(t *testing.T) {
	e := newEnv(t)
	pa, paID := e.partner("Clínica W", refCode())
	_, pbID := e.partner("Clínica Z", refCode())
	_, mine, _ := e.newTag(&paID)
	_, other, _ := e.newTag(&pbID)
	_, central, _ := e.newTag(nil)
	pet := map[string]any{"name": "Mel", "species": "DOG", "sex": "FEMALE", "profile": map[string]any{"contact_phone": "(21) 98888-2222", "show_whatsapp": true}}
	cust := func() map[string]any { return map[string]any{"name": "Carla Dias", "email": uniqueEmail("pw"), "consent_declared": true} }

	// só tags do próprio estoque
	expect(t, pa.do("POST", "/api/partner/sales", map[string]any{"pet": pet, "customer": cust(), "tag_code": other, "access": "INVITE"}), 422)
	expect(t, pa.do("POST", "/api/partner/sales", map[string]any{"pet": pet, "customer": cust(), "tag_code": central, "access": "INVITE"}), 422)

	r := pa.do("POST", "/api/partner/sales", map[string]any{"pet": pet, "customer": cust(), "tag_code": mine, "access": "INVITE"})
	expect(t, r, 201)
	uid := r.str("customer_id")
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id=$2`, uid, paID); n != 1 {
		t.Fatal("cliente deveria ficar vinculado à clínica")
	}
	expect(t, pa.do("GET", "/api/partner/customers/"+uid, nil), 200)

	// tutor comum não vende
	tutor, _ := e.customer()
	expect(t, tutor.do("POST", "/api/partner/sales", map[string]any{"pet": pet, "customer": cust(), "access": "INVITE"}), 403)
}

// Venda direta com clínica de origem e cupons no cadastro: aplicados sozinhos na assinatura.
func TestAdminSaleClinicAndCoupons(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	sfx := fmt.Sprint(time.Now().UnixNano() % 100000)
	_, clinicID := e.partner("Clínica Origem", "VETO"+sfx)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "CINCO" + sfx, "kind": "RECURRING_FIXED", "value": 500}), 201)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": "MES" + sfx, "kind": "FREE_MONTHS", "value": 1}), 201)
	var monthly string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code='mensal'`).Scan(&monthly)
	pet := map[string]any{"name": "Mel", "species": "DOG", "sex": "FEMALE", "profile": map[string]any{"contact_phone": "(21) 98888-2222", "show_whatsapp": true}}
	email := uniqueEmail("origem")
	cust := map[string]any{"name": "Carla Dias", "email": email, "consent_declared": true}

	// cupom inexistente desfaz a venda
	expect(t, adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust, "access": "PASSWORD", "password": "senha-balcao-2026",
		"clinic_id": clinicID, "coupon_codes": []string{"NAOEXISTE" + sfx}}), 422)
	if n := e.count(`SELECT count(*) FROM users WHERE email=$1`, email); n != 0 {
		t.Fatal("venda com cupom inválido não deveria criar o tutor")
	}

	r := adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": cust, "access": "PASSWORD", "password": "senha-balcao-2026",
		"clinic_id": clinicID, "coupon_codes": []string{"cinco" + sfx, "MES" + sfx, "CINCO" + sfx}})
	expect(t, r, 201)
	uid := r.str("customer_id")
	if n := e.count(`SELECT count(*) FROM users WHERE id=$1 AND origin_partner_id=$2 AND sold_directly`, uid, clinicID); n != 1 {
		t.Fatal("cliente sem a clínica de origem")
	}
	if n := e.count(`SELECT count(*) FROM customer_coupons WHERE user_id=$1`, uid); n != 2 {
		t.Fatalf("cupons vinculados: %d", n)
	}
	// continua nas vendas do admin e conta para a clínica
	expect(t, adm.do("GET", "/api/admin/customers/"+uid, nil), 200)
	list := adm.do("GET", "/api/admin/partners?q=VETO"+sfx, nil)
	if items := list.JSON["items"].([]any); len(items) != 1 || toInt(items[0].(map[string]any)["customers"]) != 1 {
		t.Fatalf("clientes da clínica: %s", list.Body)
	}

	// o cliente assina: os dois cupons entram sozinhos
	c := e.client()
	expect(t, c.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-balcao-2026"}), 200)
	e.s.DB.Exec(e.ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, uid)
	chk := c.do("GET", "/api/customer/coupons/check?plan_id="+monthly, nil)
	expect(t, chk, 200)
	if toInt(chk.JSON["amount_cents"]) != 1490 || toInt(chk.JSON["free_months"]) != 1 {
		t.Fatalf("oferta com cupons da venda: %s", chk.Body)
	}
	r = c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": monthly})
	expect(t, r, 201)
	sub := r.str("id")
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND amount_cents=1490 AND free_months=1 AND partner_id=$2`, sub, clinicID); n != 1 {
		t.Fatal("assinatura sem os descontos ou sem a clínica")
	}
	if n := e.count(`SELECT count(*) FROM coupon_redemptions WHERE subscription_id=$1`, sub); n != 2 {
		t.Fatalf("resgates: %d", n)
	}
}

// Cupom de identificação (VET0001, sem desconto) + cupom de R$ 5 na venda: a lista de cupons conta os clientes.
func TestSaleTrackingCoupon(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	sfx := fmt.Sprint(time.Now().UnixNano() % 100000)
	vet, menos := "VET"+sfx, "MENOS"+sfx
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": vet, "kind": "TRACKING", "value": 0}), 201)
	expect(t, adm.do("POST", "/api/admin/coupons", map[string]any{"code": menos, "kind": "RECURRING_FIXED", "value": 500}), 201)
	var monthly string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM subscription_plans WHERE code='mensal'`).Scan(&monthly)
	pet := map[string]any{"name": "Bidu", "species": "DOG", "sex": "MALE", "profile": map[string]any{"contact_phone": "(21) 98888-3333", "show_whatsapp": true}}
	email := uniqueEmail("vet")
	r := adm.do("POST", "/api/admin/sales", map[string]any{"pet": pet, "customer": map[string]any{"name": "Davi Melo", "email": email, "consent_declared": true},
		"access": "PASSWORD", "password": "senha-balcao-2026", "coupon_codes": []string{vet, menos}})
	expect(t, r, 201)
	uid := r.str("customer_id")

	count := func() int {
		l := adm.do("GET", "/api/admin/coupons", nil)
		for _, it := range l.JSON["items"].([]any) {
			if m := it.(map[string]any); m["code"] == vet {
				return toInt(m["customers"])
			}
		}
		return -1
	}
	if n := count(); n != 1 {
		t.Fatalf("clientes do %s após a venda: %d", vet, n)
	}

	c := e.client()
	expect(t, c.do("POST", "/api/auth/login", map[string]any{"email": email, "password": "senha-balcao-2026"}), 200)
	e.s.DB.Exec(e.ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, uid)
	r = c.do("POST", "/api/customer/subscription", map[string]any{"plan_id": monthly})
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE id=$1 AND amount_cents=1490`, r.str("id")); n != 1 {
		t.Fatal("o código de identificação não pode mudar o desconto de R$ 5")
	}
	if n := count(); n != 1 {
		t.Fatalf("cliente contado duas vezes: %d", n)
	}

	// excluir o cliente pelo admin: some da lista, da contagem do cupom e a sessão cai
	expect(t, adm.do("DELETE", "/api/admin/customers/"+uid, nil), 200)
	expect(t, adm.do("GET", "/api/admin/customers/"+uid, nil), 404)
	expect(t, c.do("GET", "/api/me", nil), 401)
	if n := count(); n != 0 {
		t.Fatalf("cliente excluído ainda contado: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM subscriptions WHERE user_id=$1 AND status='AUTHORIZED'`, uid); n != 0 {
		t.Fatal("assinatura continuou ativa após excluir o cliente")
	}
	var staff string
	e.s.DB.QueryRow(e.ctx, `SELECT id FROM users WHERE role<>'CUSTOMER' AND deleted_at IS NULL LIMIT 1`).Scan(&staff)
	expect(t, adm.do("DELETE", "/api/admin/customers/"+staff, nil), 422)
}
