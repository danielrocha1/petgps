package api

import (
	"testing"
)

func tagSignupBody(email, code string) map[string]any {
	return map[string]any{"name": "Ana Lima", "email": email, "password": "senha-forte-123", "accept_terms": true, "tag_code": code}
}

// Autocadastro fechado: só cria conta quem tem uma tag ainda não ativada; depois cadastra o animal e ativa.
func TestSignupWithTag(t *testing.T) {
	e := newEnv(t)
	e.s.Cfg.PublicSignup = false
	tagID, code, _ := e.newTag(nil)
	email := uniqueEmail("tagnova")

	c := e.client()
	expect(t, c.do("POST", "/api/auth/register", tagSignupBody(email, "zzzzzzzzzz")), 422)
	if n := e.count(`SELECT count(*) FROM users WHERE email=$1`, email); n != 0 {
		t.Fatal("conta criada com tag inexistente")
	}

	expect(t, c.do("POST", "/api/auth/register", tagSignupBody(email, code)), 201)
	if n := e.count(`SELECT count(*) FROM nfc_tags WHERE id=$1 AND owner_id IS NULL`, tagID); n != 1 {
		t.Fatal("a tag só deve ser vinculada na ativação")
	}

	// já logado: cadastra o animal e ativa
	r := c.do("POST", "/api/customer/pets", map[string]any{"name": "Thor", "species": "DOG", "sex": "MALE"})
	expect(t, r, 201)
	expect(t, c.do("POST", "/api/customer/tags/activate", map[string]any{"code": code, "pet_id": r.str("id")}), 201)

	// tag ativa não serve mais para criar conta
	expect(t, e.client().do("POST", "/api/auth/register", tagSignupBody(uniqueEmail("tagnova"), code)), 422)
}

// O limite é por tag, não só por IP: um QR exposto não serve para criar contas sem parar.
func TestSignupTagLimit(t *testing.T) {
	e := newEnv(t)
	e.s.Cfg.PublicSignup = false
	_, code, _ := e.newTag(nil)
	for i := 0; i < tagSignupMaxAccounts; i++ {
		expect(t, e.client().do("POST", "/api/auth/register", tagSignupBody(uniqueEmail("limite"), code)), 201)
	}
	expect(t, e.client().do("POST", "/api/auth/register", tagSignupBody(uniqueEmail("limite"), code)), 429)
}

// Quem vende lê a tag: o admin vê o estoque central e o parceiro só reconhece o próprio estoque.
func TestStaffCheckTag(t *testing.T) {
	e := newEnv(t)
	adm := e.admin()
	pa, paID := e.partner("Clínica Check", "CHECKTAG1")
	pb, _ := e.partner("Clínica Outra", "CHECKTAG2")
	_, central, _ := e.newTag(nil)
	_, stock, _ := e.newTag(&paID)
	state := func(c *client, path, code string) string {
		r := c.do("GET", "/api/"+path+"/tags/check?code="+code, nil)
		expect(t, r, 200)
		return r.str("state")
	}
	for _, x := range []struct {
		c                *client
		path, code, want string
	}{
		{adm, "admin", central, "available"}, {adm, "admin", stock, "partner_stock"}, {adm, "admin", "zzzzzzzzzz", "unavailable"},
		{pa, "partner", stock, "available"}, {pa, "partner", central, "not_in_stock"}, {pb, "partner", stock, "not_in_stock"},
		{pb, "partner", "zzzzzzzzzz", "not_in_stock"},
	} {
		if got := state(x.c, x.path, x.code); got != x.want {
			t.Fatalf("%s %s: %s (esperado %s)", x.path, x.code, got, x.want)
		}
	}
	expect(t, pa.do("GET", "/api/admin/tags/check?code="+stock, nil), 403)
	if n := e.count(`SELECT count(*) FROM scan_events se JOIN nfc_tags t ON t.id=se.tag_id WHERE t.public_code IN ($1,$2)`, central, stock); n != 0 {
		t.Fatal("consultar a tag não pode registrar leitura")
	}
}

// Triagem: o pet vem antes do dono e tudo é gravado junto (conta + animal + tag ativa), ou nada.
func TestSignupWithPetActivatesTag(t *testing.T) {
	e := newEnv(t)
	e.s.Cfg.PublicSignup = false
	tagID, code, _ := e.newTag(nil)
	email := uniqueEmail("triagem")
	body := tagSignupBody(email, code)
	pet := func(name string) map[string]any {
		return map[string]any{"name": name, "species": "DOG", "sex": "MALE", "profile": map[string]any{"contact_phone": "11988887777", "show_whatsapp": true}}
	}

	// animal inválido: aponta o campo e não cria a conta
	body["pet"] = pet("")
	c := e.client()
	r := c.do("POST", "/api/auth/register", body)
	expect(t, r, 422)
	if f, _ := r.JSON["error"].(map[string]any)["fields"].(map[string]any); f["pet.name"] == nil {
		t.Fatalf("campo do animal não apontado: %s", r.Body)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email=$1`, email); n != 0 {
		t.Fatal("conta criada sem o animal")
	}

	body["pet"] = pet("Thor")
	r = c.do("POST", "/api/auth/register", body)
	expect(t, r, 201)
	if n := e.count(`SELECT count(*) FROM nfc_tags WHERE id=$1 AND status='ACTIVE' AND pet_id=$2 AND owner_id=$3`, tagID, r.str("pet_id"), r.str("id")); n != 1 {
		t.Fatalf("tag não ativada: %s", r.Body)
	}
	expect(t, c.do("GET", "/api/customer/pets/"+r.str("pet_id"), nil), 200) // já logado

	// sem tag, o animal não abre o cadastro
	noTag := tagSignupBody(uniqueEmail("triagem"), "")
	noTag["pet"] = pet("Mel")
	expect(t, e.client().do("POST", "/api/auth/register", noTag), 403)
}

// Foto enviada na venda: só de clientes da própria clínica ou venda direta, e nunca por cima da foto existente.
func TestStaffPetPhoto(t *testing.T) {
	e := newEnv(t)
	pa, paID := e.partner("Clínica Foto", refCode())
	pb, _ := e.partner("Clínica Foto B", refCode())
	adm := e.admin()
	_, code, _ := e.newTag(&paID)
	r := pa.do("POST", "/api/partner/sales", map[string]any{
		"pet":      map[string]any{"name": "Nina", "species": "CAT", "sex": "FEMALE", "profile": map[string]any{"contact_phone": "11988887777", "show_whatsapp": true}},
		"customer": map[string]any{"name": "Rui Alves", "email": uniqueEmail("foto"), "phone": "11988887777", "consent_declared": true},
		"tag_code": code, "access": "INVITE", "password": "",
	})
	expect(t, r, 201)
	path := "/pets/" + r.str("pet_id") + "/photo"
	expect(t, pb.do("POST", "/api/partner"+path, pngPhoto(t)), 404)
	expect(t, adm.do("POST", "/api/admin"+path, pngPhoto(t)), 404) // cliente da clínica não é da venda direta
	expect(t, pa.do("POST", "/api/partner"+path, pngPhoto(t)), 200)
	expect(t, pa.do("POST", "/api/partner"+path, pngPhoto(t)), 409)
}
