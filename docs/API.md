# API

Base: `/api`. JSON em UTF-8. Autenticação por cookie `petgps_session` (HttpOnly, SameSite=Lax, Secure em produção). Requisições que alteram estado com cookie precisam de `Origin`/`Referer` permitido (proteção CSRF).

Erros: `{"error": {"code": "validation", "message": "…", "fields": {"campo": "motivo"}}}`. Códigos HTTP usuais: 401 sem sessão, 403 sem permissão/CSRF, 404 inexistente ou fora do seu escopo (não revela existência), 409 conflito de estado, 422 validação, 429 limite, 502 falha no Mercado Pago, 503 integração não configurada.

Listagens: `?page=1&limit=25&q=texto` → `{items, total, limit, offset}`.

## Saúde
| Método | Rota | |
|---|---|---|
| GET | `/healthz` | processo vivo |
| GET | `/readyz` | banco acessível |

## Público (sem login)
| Método | Rota | Descrição |
|---|---|---|
| GET | `/public/tags/:code?s=nfc\|qr` | Abre o perfil público e registra a leitura. Retorna `state: active` (com `scan_id`, `scan_token`, `pet`) ou `not_activated`. 404 genérico para bloqueada/inválida |
| POST | `/public/scans/:id/location` | `{token, latitude, longitude, accuracy, method: GPS\|MANUAL, captured_at, consent: true}` |
| POST | `/public/scans/:id/location-status` | `{token, status: DENIED\|UNAVAILABLE\|TIMEOUT\|ERROR}` |
| GET | `/public/scans/:id/contact?kind=whatsapp\|call&token=` | `{url}` (wa.me / tel:) |
| GET | `/public/plans` | Planos ativos com equivalente mensal e total do compromisso |
| GET | `/public/partners/:ref` | Nome do parceiro do código de indicação |
| POST | `/webhooks/mercadopago` | Webhook do MP (assinatura `x-signature` obrigatória) |

## Autenticação e conta
| Método | Rota | |
|---|---|---|
| POST | `/auth/register` | `{name, email, password, phone?, referral_code?, accept_terms, tag_code?, pet?}` — com o `tag_code` de uma tag ainda não ativada, cria a conta; com `pet` (mesmo formato de `/customer/pets`), cadastra o animal e ativa a tag na mesma transação e devolve `pet_id` e `tag_display_code` (422 `tag_unavailable` se a tag não estiver livre; 429 `tag_locked` após 3 contas por dia na mesma tag). Sem tag, responde 403 `signup_closed`, a menos que `PUBLIC_SIGNUP=true`. A conta também pode ser criada pelo admin (venda direta) ou pelo parceiro. |
| POST | `/auth/login` · `/auth/logout` | |
| POST | `/auth/verify-email` | `{token}` |
| POST | `/auth/forgot-password` · `/auth/reset-password` | `{email}` · `{token, password}` |
| GET/PATCH | `/me/` | perfil |
| POST | `/me/password` | `{current_password, new_password}` (encerra outras sessões) |
| POST | `/me/resend-verification` | |
| GET | `/me/sessions` · DELETE `/me/sessions/:id` · POST `/me/sessions/revoke-others` | |
| GET/PUT | `/me/notification-preferences` | opt-in de WhatsApp |
| GET | `/me/push` | chave pública VAPID e se o push está ativo |
| POST/DELETE | `/me/push/subscriptions` | inscreve/remove este navegador (`{endpoint, keys:{p256dh, auth}}` / `{endpoint}`) |
| POST | `/me/push/test` | envia uma notificação de teste aos aparelhos da conta |
| GET | `/me/notifications` | histórico |
| GET | `/me/export` | JSON com todos os dados (LGPD) |
| POST | `/me/delete-account` | `{password, confirm: "EXCLUIR"}` |

## Tutor (`customer.self`)
| Método | Rota |
|---|---|
| GET | `/customer/overview` |
| GET/POST | `/customer/pets` · GET/PUT/DELETE `/customer/pets/:id` · POST `/customer/pets/:id/photo` (multipart `photo`, JPG/PNG/WEBP ≤5 MB) · POST `/customer/pets/:id/status` |
| GET/PUT | `/customer/pets/:id/health` | carteira de saúde: castração, microchip, alergias, peso, veterinário + registros |
| POST · PUT/DELETE | `/customer/pets/:id/health/records` · `/customer/pets/:id/health/records/:rid` | vacinas, vermífugos, exames e consultas (`next_due_on` gera lembrete 7 dias antes e no dia) |
| GET | `/customer/coupons/check?plan_id=&code=&referral_code=` | simula o preço com cupom e código de amigo (não grava) |
| POST | `/customer/subscription` | `{plan_id, coupon_code?, referral_code?}`: meses grátis viram `start_date` no Mercado Pago |
| GET | `/customer/referral` | código, link e meses ganhos no "indique um amigo" |
| GET | `/customer/health/upcoming` | próximas doses (atrasadas ou em até 30 dias) de todos os animais |
| POST · DELETE | `/customer/pets/:id/photos` · `/customer/pets/:id/photos/:photoId` | galeria (até 6 fotos extras, multipart `photo`); aparece na página pública |
| POST | `/customer/pets/:id/photos/:photoId/main` | troca a foto principal por uma da galeria |
| GET/POST | `/customer/contacts` · PUT/DELETE `/customer/contacts/:id` |
| POST | `/public/reminders/stop?u=&t=` — desliga o convite diário para assinar (link assinado do e-mail, sem login) |
| GET | `/customer/tags/check?code=` → `available \| mine_active \| mine_blocked \| taken \| unavailable \| invalid` (não registra leitura; tag bloqueada de terceiros responde `unavailable`) |
| POST | `/admin/pets/:id/photo` · `/partner/pets/:id/photo` — foto enviada na venda (multipart `photo`), só para clientes da própria venda/clínica e se o animal ainda não tem foto (409 `photo_exists`) |
| GET | `/admin/tags/check?code=` · `/partner/tags/check?code=` — diz se a tag lida pode ser ativada na venda (`available`, `partner_stock`, `not_in_stock`, `unavailable`), sem registrar leitura |
| GET | `/customer/tags` · POST `/customer/tags/activate` `{code, pet_id}` · POST `/customer/tags/:id/block\|unblock` · POST `/customer/tags/:id/replace` `{code}` |
| GET | `/customer/scans?pet_id=` · `/customer/locations?days=&pet_id=` |
| GET/POST | `/customer/subscription` (`{plan_id}` → `init_point`) · POST `/customer/subscription/setup-fee\|cancel\|pause\|reactivate\|refresh` |
| GET | `/customer/payments` |

## Parceiro (isolado pelo parceiro da sessão)
| Método | Rota | Permissão |
|---|---|---|
| GET | `/partner/dashboard` | partner.dashboard |
| GET/POST | `/partner/customers` · GET `/partner/customers/:id` · POST `/partner/customers/:id/pets` · POST `/partner/customers/:id/invite` (reenvia o convite) | partner.customers |
| POST | `/partner/sales` — mesma venda completa do admin, com tag do estoque da própria clínica; o tutor fica vinculado ao parceiro | partner.customers + partner.tags |
| GET | `/partner/tags` · POST `/partner/tags/activate` `{code, pet_id}` | partner.tags |
| GET | `/partner/sales` · `/partner/commissions` | partner.sales |
| GET | `/partner/payouts` · `/partner/payouts/:id` · `/partner/payouts/:id/statement.csv` · `/partner/payouts/:id/receipt` | partner.sales (repasses, extrato CSV e comprovante) |
| GET | `/partner/funnel` | partner.dashboard (funil, churn mensal e ativação por lote do parceiro) |
| GET/POST | `/partner/users` · DELETE `/partner/users/:id` | partner.users |

## Administração
| Método | Rota | Permissão |
|---|---|---|
| GET | `/admin/dashboard?days=7..365` — indicadores, comparação com o período anterior, séries diárias (receita, assinantes, ativações, leituras), planos, parceiros, atividade recente | admin.dashboard |
| GET | `/admin/users` · PATCH `/admin/users/:id` `{role?, status?}` | admin.users (+ admin.roles para papéis admin) |
| GET/POST | Venda direta: `/admin/customers` · GET `/admin/customers/:id` · POST `/admin/customers/:id/pets` · POST `/admin/customers/:id/invite` — tutores sem parceiro de origem | admin.users |
| POST | `/admin/sales` `{pet, customer, tag_code?, access: INVITE\|PASSWORD, password?}` — venda completa numa transação (animal → dono → tag → acesso); erros de campo vêm com prefixo `pet.` / `customer.` | admin.users + admin.tags |
| POST | `/admin/tags/activate` `{code, pet_id}` — só tags do estoque central (sem parceiro) | admin.tags |
| GET | `/admin/pets` | admin.pets |
| GET | `/admin/tags` · POST `/admin/tags/batch` · POST `/admin/tags/import` (CSV) · POST `/admin/tags/assign` · POST `/admin/tags/:id/status` · GET `/admin/tags/:id/qr.png` · GET `/admin/batches` · GET `/admin/batches/:id/labels.csv` · GET `/admin/batches/:id/qrcodes.zip` (um PNG de QR por tag com o código embaixo + etiquetas.csv) | admin.tags |
| GET | `/admin/scans` · `/admin/scans/heatmap` (agregado ~1 km) | admin.scans |
| GET/POST | `/admin/plans` · PUT `/admin/plans/:id` · POST `/admin/plans/:id/sync` (POST /preapproval_plan) | admin.plans |
| GET | `/admin/subscriptions` · POST `/admin/subscriptions/:id/refresh` | admin.subscriptions |
| GET | `/admin/payments` · `/admin/payment-events` | admin.finance |
| GET/POST | `/admin/partners` · PUT `/admin/partners/:id` · POST `/admin/partners/:id/users` · GET `/admin/commissions` · POST `/admin/commissions/:id/status` | admin.partners |
| GET | `/admin/notifications` · POST `/admin/notifications/:id/retry` · GET `/admin/audit` | admin.audit |
| GET | `/admin/settings` · PUT `/admin/settings/:key` (retention, billing, policy_versions) | admin.dashboard / admin.settings |
| GET · POST | `/admin/payouts` · `/admin/payouts/close` (`{period: "AAAA-MM", partner_id?}`, só meses encerrados) | admin.partners |
| GET · POST | `/admin/payouts/:id` · `/admin/payouts/:id/pay` (multipart: `paid_on`, `reference`, `notes`, `receipt` PDF/imagem ≤5 MB) · `/admin/payouts/:id/cancel` · GET `statement.csv` / `receipt` | admin.partners |
| GET | `/admin/funnel` | admin.dashboard (funil, churn mensal, ativação por lote e por parceiro) |
| GET/POST · PUT | `/admin/coupons` · `/admin/coupons/:id` (FREE_MONTHS, SETUP_PERCENT, SETUP_FIXED, RECURRING_PERCENT) | admin.plans |
| GET · POST | `/admin/referrals` · `/admin/referrals/:id/apply` (marca prêmio como usado manualmente) | admin.subscriptions |
| GET | `/admin/export/:entity` (users, pets, tags, subscriptions, payments, partners, commissions, scans) | permissão da entidade |
