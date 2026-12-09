# Variáveis de ambiente

Modelo completo em `.env.example`. Em `APP_ENV=production` a API **se recusa a subir** se faltar algo crítico.

| Variável | Obrigatória em produção | Padrão | Descrição |
|---|---|---|---|
| `APP_ENV` | — | development | `development` ou `production` |
| `HTTP_ADDR` | — | :8080 | endereço da API |
| `DATABASE_URL` | sim | — | conexão PostgreSQL (o Compose monta a partir de `POSTGRES_PASSWORD`) |
| `PUBLIC_BASE_URL` | sim (https) | http://localhost:5173 | URL do site, usada nas URLs das tags e nos links dos e-mails |
| `API_BASE_URL` | sim | http://localhost:8080 | URL pública da API (`notification_url` do MP) |
| `ALLOWED_ORIGINS` | — | = PUBLIC_BASE_URL | origens para CORS/CSRF, separadas por vírgula |
| `SECRET_KEY` | sim (≥32) | chave de desenvolvimento | HMAC de leituras e IPs + cifra dos PINs. **Não troque sem plano de migração** |
| `SESSION_TTL` | — | 720h | validade da sessão |
| `COOKIE_SECURE` | — | true em produção | cookie só via HTTPS |
| `TRUST_PROXY` | — | false (true no Docker) | usa `X-Real-IP` do Nginx |
| `WORKER_ENABLED` | — | true | `serve` também roda worker e manutenção |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` | sim | porta 587 | SMTP com STARTTLS (587) ou TLS (465) |
| `MAIL_FROM` | — | PETGPS <nao-responda@petgps.com.br> | remetente |
| `MP_ACCESS_TOKEN` | sim | — | Access Token do Mercado Pago (teste ou produção) |
| `MP_WEBHOOK_SECRET` | sim | — | assinatura secreta dos webhooks |
| `MP_BASE_URL` | — | https://api.mercadopago.com | |
| `WHATSAPP_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID` | não | — | WhatsApp Cloud API. Sem eles, o canal fica desativado |
| `WHATSAPP_TEMPLATE_LANG` | — | pt_BR | idioma dos templates aprovados |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | não | gerado | chaves de Web Push. Sem elas, a API gera um par na primeira vez e guarda em `app_settings.vapid_keys` (privada cifrada com `SECRET_KEY`; trocar o `SECRET_KEY` exige reinscrever os aparelhos) |
| `VAPID_SUBSCRIBER` | — | nao-responda@petgps.com.br | contato exigido pelo VAPID (e-mail ou URL https) |
| `STORAGE_DRIVER` | — | local | `s3` em produção (ou `local` + `ALLOW_LOCAL_STORAGE=true`) |
| `STORAGE_LOCAL_DIR` | — | ./data/uploads | diretório das fotos no modo local |
| `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_PUBLIC_BASE_URL` | se s3 | — | Cloudflare R2 ou outro serviço compatível com S3 |
| `POSTGRES_PASSWORD` | sim (Compose) | — | senha do banco no Compose |
| `NGINX_SITE` | — | local | `production` ativa HTTPS |
| `SERVER_NAME`, `CERTBOT_EMAIL` | sim (TLS) | — | domínio e e-mail do Let's Encrypt |
| `VITE_MAP_TILE_URL`, `VITE_MAP_ATTRIBUTION` | não | OpenStreetMap | provedor de mapas (aplicado no build do frontend) |
| `PETGPS_ADMIN_PASSWORD` | — | — | usada só pelo comando `create-admin` |
| `TEST_DATABASE_URL` | — | — | banco **descartável** para `go test` (o schema é recriado) |

## Modo de desenvolvimento seguro

Sem credenciais externas e com `APP_ENV=development`:

- e-mails são escritos no log (`[DEV] e-mail não enviado`), nada é enviado;
- pagamentos retornam 503 "pagamentos temporariamente indisponíveis", sem nenhuma simulação de aprovação;
- WhatsApp fica desativado;
- fotos vão para o disco local.

Nada disso é possível em produção: a configuração bloqueia a subida.
