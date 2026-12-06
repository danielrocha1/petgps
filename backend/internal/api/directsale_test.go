package api

import "testing"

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
