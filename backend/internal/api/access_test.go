package api

import (
	"strings"
	"testing"
)

// Limite de 5 animais por conta e funções que exigem assinatura ativa.
func TestPetLimitAndSubscriptionGate(t *testing.T) {
	e := newEnv(t)
	cust, id := e.customer()

	for i := 0; i < PetLimit; i++ {
		e.createPet(cust, "Pet")
	}
	r := cust.do("POST", "/api/customer/pets", map[string]any{"name": "Sexto", "species": "DOG", "sex": "MALE"})
	expect(t, r, 422)
	if !strings.Contains(string(r.Body), "pet_limit") {
		t.Fatalf("esperava erro de limite: %s", r.Body)
	}

	// sem assinatura: edita animal e marca perdido/encontrado
	pets := cust.do("GET", "/api/customer/pets", nil)
	expect(t, pets, 200)
	petID := pets.JSON["items"].([]any)[0].(map[string]any)["id"].(string)
	expect(t, cust.do("POST", "/api/customer/pets/"+petID+"/status", map[string]any{"status": "LOST", "lost_report": "sumiu no parque"}), 200)
	expect(t, cust.do("POST", "/api/customer/pets/"+petID+"/status", map[string]any{"status": "FOUND"}), 200)

	// ...mas não vê leituras, mapa nem contatos; o histórico de notificações vem vazio e travado
	for _, p := range []string{"/api/customer/scans", "/api/customer/locations", "/api/customer/contacts"} {
		expect(t, cust.do("GET", p, nil), 402)
	}
	expect(t, cust.do("POST", "/api/customer/contacts", map[string]any{"name": "Ana", "phone": "(11) 97777-6666"}), 402)
	n := cust.do("GET", "/api/me/notifications", nil)
	expect(t, n, 200)
	if n.JSON["locked"] != true {
		t.Fatalf("histórico deveria estar travado: %s", n.Body)
	}
	me := cust.do("GET", "/api/me/", nil)
	if me.JSON["full_access"] != false {
		t.Fatalf("full_access sem assinatura: %s", me.Body)
	}
	ov := cust.do("GET", "/api/customer/overview", nil)
	if ov.JSON["full_access"] != false || len(ov.JSON["latest_locations"].([]any)) != 0 {
		t.Fatalf("overview sem assinatura: %s", ov.Body)
	}

	// com assinatura ativa tudo libera; o limite continua 5
	e.subscribe(id)
	for _, p := range []string{"/api/customer/scans", "/api/customer/locations", "/api/customer/contacts"} {
		expect(t, cust.do("GET", p, nil), 200)
	}
	if cust.do("GET", "/api/me/", nil).JSON["full_access"] != true {
		t.Fatal("full_access com assinatura")
	}
	hist := cust.do("GET", "/api/me/notifications", nil)
	if hist.JSON["locked"] != nil || hist.JSON["seen_at"] != nil {
		t.Fatalf("histórico deveria estar liberado e nada visto ainda: %s", hist.Body)
	}
	// abrir o sino marca tudo como visto (vale para todos os aparelhos)
	expect(t, cust.do("POST", "/api/me/notifications/seen", nil), 204)
	if cust.do("GET", "/api/me/notifications", nil).JSON["seen_at"] == nil {
		t.Fatal("seen_at deveria vir preenchido depois de abrir o sino")
	}
	expect(t, cust.do("POST", "/api/customer/pets", map[string]any{"name": "Sexto", "species": "DOG", "sex": "MALE"}), 422)
}
