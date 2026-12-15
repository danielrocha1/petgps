package notify

import (
	"strings"
	"testing"
)

func TestRenderGenderAgreement(t *testing.T) {
	cases := []struct {
		sex, want, notWant string
	}{
		{"FEMALE", "estiver perdida, marque-a como perdida", "perdido"},
		{"MALE", "estiver perdido, marque-o como perdido", "perdida"},
		{"", "estiver perdido, marque-o como perdido", "perdida"}, // sem sexo informado: masculino genérico
	}
	for _, c := range cases {
		_, text, _, err := Render("scan_no_location", map[string]any{"pet_name": "Lola", "pet_sex": c.sex, "when": "agora"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, c.want) || strings.Contains(text, c.notWant) {
			t.Fatalf("sexo %q: texto inesperado: %s", c.sex, text)
		}
	}
	subj, _, _, _ := Render("location_shared", map[string]any{"pet_name": "Lola", "pet_sex": "FEMALE"})
	if !strings.Contains(subj, "foi encontrada") {
		t.Fatalf("assunto sem concordância: %s", subj)
	}
}

func TestRenderPlanReminders(t *testing.T) {
	stop := "https://petgps.test/lembretes/parar?u=1&t=abc"
	subj, text, html, err := Render(SubscribeReminder, map[string]any{"name": "Ana", "pet_name": "Thor", "headline": "veja no mapa", "text": "Com um plano...",
		"panel_url": "https://petgps.test/app/assinatura", "unsubscribe_url": stop})
	if err != nil || subj != "Thor: veja no mapa" || !strings.Contains(text, stop) || !strings.Contains(html, "Parar de receber") {
		t.Fatalf("convite para assinar: %v %q\n%s", err, subj, text)
	}
	subj, _, html, err = Render("trial_ending", map[string]any{"name": "Ana", "pet_name": "Thor", "until": "14/01/2027", "panel_url": "https://petgps.test/app/assinatura"})
	if err != nil || !strings.Contains(subj, "14/01/2027") || strings.Contains(html, "Parar de receber") {
		t.Fatalf("fim do mês grátis: %v %q", err, subj)
	}
}
