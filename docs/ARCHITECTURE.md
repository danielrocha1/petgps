# Arquitetura

## Visão geral

```
 Celular de quem encontrou ──HTTPS──┐
 Tutores / clínicas / admin ──HTTPS─┤
                                    ▼
                         ┌────────────────────┐
                         │ Nginx              │  SPA React (PWA), TLS, CSP/HSTS,
                         │                    │  rate limit por IP, proxy /api e /media
                         └─────────┬──────────┘
                                   ▼
                         ┌────────────────────┐        ┌──────────────────────┐
                         │ petgps serve (Go)  │──────▶ │ Mercado Pago API     │
                         │  • API Fiber       │◀────── │ (webhooks assinados) │
                         │  • worker notific. │        └──────────────────────┘
                         │  • manutenção      │──────▶ SMTP transacional / WhatsApp Cloud API
                         └─────────┬──────────┘──────▶ Cloudflare R2 (fotos)
                                   ▼
                         ┌────────────────────┐
                         │ PostgreSQL         │  dados + fila (outbox) + auditoria
                         └────────────────────┘
```

**Simplicidade operacional**: um único binário Go e um PostgreSQL. A fila de notificações e o reprocessamento de webhooks usam o próprio PostgreSQL (`FOR UPDATE SKIP LOCKED`), sem Redis/RabbitMQ. O binário roda API e worker juntos (`serve`) ou separados (`api`, `worker`) para escalar de forma independente.

## Multi-tenant

Uma plataforma para todos. O isolamento é feito no backend, nunca no frontend:

| Papel | Escopo de dados |
|---|---|
| SUPER_ADMIN / ADMIN | Global. Admin **não vê coordenadas individuais**: o mapa é agregado em células de ~1 km |
| PARTNER_ADMIN / PARTNER_OPERATOR | Só clientes com `users.origin_partner_id = partner` e tags com `nfc_tags.partner_id = partner`. O `partner_id` vem da **sessão** (`partner_users`), nunca da requisição. Sem coordenadas nem dados médicos |
| CUSTOMER | Só registros com `owner_id = usuário` |
| Visitante | Página pública: apenas dados que o tutor marcou como públicos |

Permissões ficam em `roles`/`permissions`/`role_permissions` e são carregadas na subida da API (`requirePerm`).

## Fluxo de leitura da tag

1. A tag NFC grava `https://petgps.com.br/p/abcde-fghjk?s=nfc` e o QR Code grava a mesma URL com `?s=qr`.
2. A SPA chama `GET /api/public/tags/:code`. O backend valida o formato, busca a tag e:
   - tag nova (estoque) → `not_activated` (leva à ativação);
   - bloqueada/substituída/desconhecida → `404` genérico, **sem nenhum dado**;
   - ativa → cria `scan_events` e devolve perfil público + `scan_id` + `scan_token` (HMAC).
3. Recarregar no mesmo IP dentro de 2 min reaproveita o evento. Mais de 30 leituras/hora ou user-agent de robô marcam a leitura como suspeita, e leituras suspeitas não notificam.
4. É agendado um aviso "leitura sem localização" para daqui a 3 min (no máximo um a cada 30 min por tag).
5. Assim que a página abre, ela pede a localização do **GPS do celular** de quem leu a tag (`getCurrentPosition`, alta precisão, timeout de 20 s). O navegador mostra a janela "Permitir localização?" e a página explica que a localização vai só para a família. Nada é coletado sem essa permissão.
6. `POST /api/public/scans/:id/location`, com o token e `consent: true`, grava `consent_records` + `location_events` (append-only), classifica a precisão (≤50 m alta, ≤500 m média, acima disso baixa; ponto manual = MANUAL), cancela o aviso "sem localização" e enfileira o alerta de localização, **na mesma transação**.
7. Se o visitante recusar, ou se der timeout ou o GPS estiver indisponível, o status é registrado e a página orienta a ativar a localização e tentar de novo. O WhatsApp nunca é bloqueado. O visitante não marca ponto em mapa: a coordenada é sempre a do GPS do aparelho.
8. O telefone do tutor só sai via `GET /scans/:id/contact` com token válido. Assim a página pública não expõe o número até que alguém peça contato.

## Notificações

`notification_logs` funciona como outbox transacional:

- `dedupe_key UNIQUE`: idempotência (ex.: `loc:<location_id>:email`).
- O worker reivindica lotes com `FOR UPDATE SKIP LOCKED` e faz lease de 5 min. Em caso de falha, aplica backoff exponencial até `max_attempts`. Erros permanentes (destinatário inválido, template inexistente) não são re-tentados.
- Uma falha de envio **nunca** afeta o registro da localização: as transações são separadas.
- Canais: `EMAIL` (SMTP com STARTTLS obrigatório) e `WHATSAPP` (Cloud API oficial, só com opt-in registrado em `notification_preferences` + `consent_records`). SMS e push entram implementando `notify.Sender`.
- Sem `SMTP_HOST` fora de produção, o `LogSender` grava o e-mail no log. Em produção a configuração exige SMTP.

## Pagamentos (Mercado Pago)

- **Assinatura**: `POST /preapproval` (sem plano associado, `status=pending`, `external_reference = sub:<uuid>`). O tutor é redirecionado ao `init_point`.
- **Adesão**: Checkout Pro (`POST /checkout/preferences`, `external_reference = setup:<uuid>`, `installments: 1`).
- **Confirmação somente pelo backend**: webhook (assinatura HMAC `x-signature` validada) → grava `payment_events` (idempotente) → **consulta a API do MP** (`/preapproval/:id`, `/authorized_payments/:id`, `/v1/payments/:id`) → atualiza o estado. O retorno do checkout apenas dispara essa mesma consulta.
- Eventos com falha são reprocessados a cada minuto, até 8 tentativas em 3 dias.
- `payments (provider, provider_payment_id) UNIQUE` impede pagamento duplicado. Efeitos colaterais (comissão, e-mail) só acontecem na **transição** de status.
- Cancelamento é terminal: um webhook atrasado não reativa a assinatura.
- Frequência (`billing_frequency`), duração contratual (`commitment_months`), parcelas (`max_installments`, travado em 1), valor por ciclo e data de renovação (`next_billing_at`) são campos separados. As assinaturas guardam um **snapshot** das condições contratadas.

## Frontend

React 19 + React Router 7 + Tailwind 4 + Leaflet. Sessão por cookie HttpOnly na mesma origem (Nginx ou proxy do Vite), sem token no `localStorage`. O PWA faz cache só do app shell; respostas da API nunca são armazenadas. Áreas: `/p/:code` (pública, mobile-first), `/app` (tutor), `/parceiro`, `/admin`.
