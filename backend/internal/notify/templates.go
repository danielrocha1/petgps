package notify

import (
	"bytes"
	"fmt"
	htmltpl "html/template"
	"strings"
	texttpl "text/template"
)

type tpl struct {
	Subject string
	Body    string // texto; também usado no HTML (escapado) com quebras de linha
	CTA     string // rótulo do botão
	CTAKey  string // chave do payload com a URL do botão
}

// Todos os campos do payload são escapados no HTML (html/template).
var templates = map[string]tpl{
	"location_shared": {
		Subject: "📍 {{.pet_name}} foi encontrad{{.g}} — localização recebida",
		Body: `Alguém leu a identificação de {{.pet_name}} e compartilhou a localização.

Data e hora: {{.when}}
Coordenadas: {{.lat}}, {{.lng}}
Precisão: {{.accuracy}}
Método: {{.method}}

Abrir no mapa: {{.map_url}}
Ver no painel PETGPS: {{.panel_url}}

Se você não reconhece esta leitura, acesse o painel para bloquear a tag.`,
		CTA: "Abrir no mapa", CTAKey: "map_url",
	},
	"scan_no_location": {
		Subject: "{{.pet_name}}: a identificação foi lida",
		Body: `A identificação de {{.pet_name}} foi lida em {{.when}}, mas quem leu não compartilhou a localização.

Se {{.pet_name}} estiver perdid{{.g}}, marque-{{.g}} como perdid{{.g}} no painel e aguarde contato pelo WhatsApp.`,
		CTA: "Abrir painel", CTAKey: "panel_url",
	},
	"tag_activated": {
		Subject: "Tag PETGPS ativada para {{.pet_name}}",
		Body:    "A tag {{.tag_code}} foi ativada e vinculada a {{.pet_name}} em {{.when}}.{{if .trial_until}}\n\nVocê ganhou 1 mês grátis com tudo liberado, até {{.trial_until}}. Não é preciso cartão.{{end}}\n\nSe não foi você, bloqueie a tag no painel imediatamente.",
		CTA:     "Abrir painel", CTAKey: "panel_url",
	},
	"tag_blocked": {
		Subject: "Tag PETGPS bloqueada",
		Body:    "A tag {{.tag_code}} ({{.pet_name}}) foi bloqueada em {{.when}}. Leituras dessa tag não mostram mais o perfil do animal.",
		CTA:     "Abrir painel", CTAKey: "panel_url",
	},
	"subscription_authorized": {
		Subject: "Assinatura PETGPS ativa",
		Body:    "Sua assinatura do plano {{.plan_name}} foi confirmada pelo Mercado Pago em {{.when}}. Obrigado por proteger seu pet!",
		CTA:     "Ver assinatura", CTAKey: "panel_url",
	},
	"payment_rejected": {
		Subject: "Pagamento recusado — ação necessária",
		Body:    "Uma cobrança de {{.amount}} da sua assinatura PETGPS foi recusada ({{.reason}}). Atualize o meio de pagamento no Mercado Pago para manter a proteção ativa.",
		CTA:     "Ver assinatura", CTAKey: "panel_url",
	},
	"subscription_cancelled": {
		Subject: "Assinatura PETGPS cancelada",
		Body:    "Sua assinatura do plano {{.plan_name}} foi cancelada em {{.when}}. As tags continuam vinculadas, mas os alertas serão desativados.",
		CTA:     "Reativar", CTAKey: "panel_url",
	},
	"profile_changed": {
		Subject: "Alteração de cadastro na sua conta PETGPS",
		Body:    "Detectamos uma alteração na sua conta: {{.change}} ({{.when}}). Se não foi você, troque sua senha e encerre as sessões ativas.",
		CTA:     "Segurança da conta", CTAKey: "panel_url",
	},
	"email_verify": {
		Subject: "Confirme seu e-mail no PETGPS",
		Body:    "Olá, {{.name}}! Confirme seu e-mail para ativar alertas de localização. O link expira em 48 horas.",
		CTA:     "Confirmar e-mail", CTAKey: "link",
	},
	"password_reset": {
		Subject: "Redefinição de senha PETGPS",
		Body:    "Recebemos um pedido de redefinição de senha. O link expira em 1 hora. Se não foi você, ignore este e-mail.",
		CTA:     "Redefinir senha", CTAKey: "link",
	},
	"customer_invite": {
		Subject: "Bem-vindo(a) ao PETGPS",
		Body:    "Olá, {{.name}}! {{.partner_name}} criou sua conta PETGPS. Defina sua senha pelo link abaixo (expira em 48 horas) para acompanhar seus animais, tags e alertas.",
		CTA:     "Definir senha", CTAKey: "link",
	},
	"push_test": {
		Subject: "Notificações ativadas",
		Body:    "Pronto! Este aparelho vai receber os alertas do PETGPS na hora.",
		CTA:     "Abrir painel", CTAKey: "panel_url",
	},
	"trial_ending": {
		Subject: "Seu mês grátis no PETGPS termina em {{.until}}",
		Body: `Olá, {{.name}}! Seu mês grátis termina em {{.until}}.

Depois dessa data, a tag de {{.pet_name}} e a página pública continuam funcionando, mas o mapa, o histórico de leituras, os contatos de emergência e o histórico de alertas ficam bloqueados.

Assine antes e não perca nada: a 1ª mensalidade só é cobrada quando o mês grátis terminar.`,
		CTA: "Escolher meu plano", CTAKey: "panel_url",
	},
	SubscribeReminder: {
		Subject: "{{.pet_name}}: {{.headline}}",
		Body: `Olá, {{.name}}! {{.text}}

Escolha um plano para ter a proteção completa de {{.pet_name}}.`,
		CTA: "Ver planos", CTAKey: "panel_url",
	},
	"health_reminder": {
		Subject: "{{.pet_name}}: {{.record_name}} {{.due_text}}",
		Body: `Lembrete da carteira de saúde de {{.pet_name}}: {{.record_kind}} "{{.record_name}}" {{.due_text}} ({{.due_date}}).

Última aplicação: {{.applied_date}}.

Depois de aplicar, registre a nova dose na carteira de saúde para receber o próximo lembrete.`,
		CTA: "Abrir carteira de saúde", CTAKey: "panel_url",
	},
	"referral_earned": {
		Subject: "Você ganhou 1 mês grátis no PETGPS",
		Body: `Olá, {{.name}}! {{.friend}} assinou o PETGPS com a sua indicação e você ganhou 1 mês grátis.

Se você já assina, a próxima mensalidade não será cobrada. Se ainda não assina, o mês grátis vale na sua assinatura.`,
		CTA: "Ver minhas indicações", CTAKey: "panel_url",
	},
	"payout_paid": {
		Subject: "Repasse PETGPS de {{.period}} pago: {{.amount}}",
		Body: `Olá, {{.name}}! O repasse das suas comissões de {{.period}} foi pago.

Valor: {{.amount}}
Referência do pagamento: {{.reference}}

O extrato e o comprovante estão no painel do parceiro, em Repasses.`,
		CTA: "Ver extrato", CTAKey: "panel_url",
	},
	"partner_invite": {
		Subject: "Seu acesso ao painel PETGPS de {{.partner_name}}",
		Body:    "Olá, {{.name}}! Você foi adicionado(a) à equipe de {{.partner_name}} no PETGPS. Defina sua senha pelo link abaixo (expira em 48 horas).",
		CTA:     "Definir senha", CTAKey: "link",
	},
}

var layout = htmltpl.Must(htmltpl.New("layout").Parse(`<!doctype html><html lang="pt-BR"><body style="margin:0;background:#faf6f0;font-family:Arial,Helvetica,sans-serif;color:#172033">
<table width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:24px">
<table width="560" cellpadding="0" cellspacing="0" style="background:#fff;border-radius:16px;overflow:hidden">
<tr><td style="background:#14233c;padding:20px 28px;color:#fff;font-size:20px;font-weight:bold">PET<span style="color:#ffb48a">GPS</span></td></tr>
<tr><td style="padding:28px;font-size:15px;line-height:1.6">
<h1 style="font-size:19px;margin:0 0 16px">{{.Subject}}</h1>
{{range .Lines}}<p style="margin:0 0 10px">{{.}}</p>{{end}}
{{if .CTAURL}}<p style="margin:24px 0"><a href="{{.CTAURL}}" style="background:#c4462a;color:#fff;padding:12px 22px;border-radius:10px;text-decoration:none;font-weight:bold">{{.CTA}}</a></p>{{end}}
</td></tr>
<tr><td style="padding:16px 28px;font-size:12px;color:#5c6475;border-top:1px solid #e7e1d6">PETGPS — identificação inteligente para animais. Você recebe este e-mail porque possui uma conta PETGPS.{{if .StopURL}}<br><a href="{{.StopURL}}" style="color:#5c6475">Parar de receber estes lembretes</a>{{end}}</td></tr>
</table></td></tr></table></body></html>`))

// Render produz assunto, texto e HTML.
func Render(name string, payload map[string]any) (subject, text, html string, err error) {
	t, ok := templates[name]
	if !ok {
		return "", "", "", fmt.Errorf("template %q inexistente", name)
	}
	payload = withGender(payload)
	subject, err = execText(t.Subject, payload)
	if err != nil {
		return
	}
	text, err = execText(t.Body, payload)
	if err != nil {
		return
	}
	var ctaURL string
	if t.CTAKey != "" {
		if v, ok := payload[t.CTAKey].(string); ok && (strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://")) {
			ctaURL = v
		}
	}
	stopURL, _ := payload["unsubscribe_url"].(string)
	if !strings.HasPrefix(stopURL, "https://") && !strings.HasPrefix(stopURL, "http://") {
		stopURL = ""
	}
	var buf bytes.Buffer
	err = layout.Execute(&buf, map[string]any{
		"Subject": subject,
		"Lines":   strings.Split(text, "\n"),
		"CTA":     t.CTA,
		"CTAURL":  htmltpl.URL(ctaURL), // já validado como http(s)
		"StopURL": htmltpl.URL(stopURL),
	})
	if err != nil {
		return
	}
	if ctaURL != "" && !strings.Contains(text, ctaURL) {
		text += "\n\n" + t.CTA + ": " + ctaURL
	}
	if stopURL != "" {
		text += "\n\nParar de receber estes lembretes: " + stopURL
	}
	return subject, text, buf.String(), nil
}

// withGender acrescenta "g" ("o"/"a") conforme o sexo do animal, para concordância nos textos.
func withGender(p map[string]any) map[string]any {
	out := make(map[string]any, len(p)+1)
	for k, v := range p {
		out[k] = v
	}
	out["g"] = "o"
	if p["pet_sex"] == "FEMALE" {
		out["g"] = "a"
	}
	return out
}

func execText(src string, data map[string]any) (string, error) {
	t, err := texttpl.New("t").Option("missingkey=zero").Parse(src)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}

// TemplateNames lista os templates registrados.
func TemplateNames() []string {
	out := make([]string, 0, len(templates))
	for k := range templates {
		out = append(out, k)
	}
	return out
}
