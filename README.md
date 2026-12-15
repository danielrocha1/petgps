# PETGPS

Plataforma SaaS multiempresa de identificação inteligente de animais: tags **NFC + QR Code**, página pública do animal, **localização colaborativa com consentimento**, alertas por e-mail/WhatsApp, **assinaturas recorrentes no Mercado Pago** e painéis para administrador master, clínicas parceiras e tutores.

> A PETGPS **não é um rastreador GPS**. A tag NFC não tem GPS: a localização vem do navegador de quem lê a tag, apenas com autorização explícita dessa pessoa.

## Estrutura

```
petgps/
├── backend/            API + worker em Go (Fiber, pgx/SQL, PostgreSQL)
│   ├── cmd/petgps/     binário único: serve | api | worker | migrate | seed-demo | create-admin
│   └── internal/
│       ├── api/        handlers HTTP, regras de negócio, testes de integração
│       ├── db/         conexão e migrations versionadas (embutidas no binário)
│       ├── mercadopago/ cliente real da API do MP + validação de webhook
│       ├── notify/     fila de notificações (outbox), templates, SMTP, WhatsApp Cloud API
│       ├── security/   Argon2id, tokens, códigos públicos, HMAC, AES-GCM
│       └── storage/    disco local ou S3/Cloudflare R2
├── frontend/           React + TypeScript + Tailwind (Vite), PWA — design system em src/ds
├── deploy/nginx/       Nginx (SPA + proxy + TLS + cabeçalhos de segurança)
├── docker-compose.yml
├── .env.example
└── docs/               ARCHITECTURE, DATABASE, API, SECURITY, DEPLOY, ENVIRONMENT, DESIGN-SYSTEM, UX-AUDIT
```

## Rodando localmente

Pré-requisitos: Go 1.26+, Node 22+, PostgreSQL 16+.

```powershell
# 1) Banco
createdb petgps_dev

# 2) API (aplica migrations automaticamente). Sem SMTP/Mercado Pago, roda em modo desenvolvimento:
#    e-mails vão para o log e pagamentos ficam desativados.
$env:DATABASE_URL="postgres://postgres@localhost:5432/petgps_dev?sslmode=disable"
$env:PUBLIC_BASE_URL="http://localhost:5173"; $env:API_BASE_URL="http://localhost:5173"
cd backend; go run ./cmd/petgps seed-demo; go run ./cmd/petgps serve

# 3) Frontend (outro terminal) — o Vite faz proxy de /api e /media para :8080
cd frontend; npm install; npm run dev
```

Abra http://localhost:5173. O `seed-demo` cria contas **fictícias** (senha `petgps-demo-2026`):

| Conta | Papel |
|---|---|
| admin@demo.petgps.test | SUPER_ADMIN |
| clinica@demo.petgps.test | PARTNER_ADMIN (código `DEMO2026`) |
| tutor@demo.petgps.test | CUSTOMER, com o pet "Thor" e uma tag ativa |

O comando imprime a URL da tag ativa (`/p/xxxxx-xxxxx`) e o código de uma tag livre para testar a ativação.

## Testes

```powershell
cd backend
$env:TEST_DATABASE_URL="postgres://postgres@localhost:5432/petgps_test?sslmode=disable"
go test ./... -p 1
```

Os testes de integração rodam contra **PostgreSQL real** (o schema `public` do banco de teste é recriado) e um servidor HTTP falso do Mercado Pago **usado só nos testes**. Cobrem: cadastro, login, bloqueio por tentativas, redefinição de senha e sessões, permissões e CSRF, isolamento entre tutores e entre clínicas, animais, ativação/bloqueio/substituição de tags, entropia dos códigos, leitura pública sem vazamento de dados, geolocalização (precisão alta/baixa/manual, consentimento, limites, expiração), recusa de localização, leituras suspeitas, fila de notificações (falha, retry, idempotência, escape de HTML), assinatura completa no Mercado Pago (webhook inválido, reentrega, cobrança aprovada/recusada, adesão, estorno, pausa, reativação, cancelamento, webhook atrasado, falha externa), lote/etiquetas/exportações, exportação e exclusão LGPD e retenção.

Frontend: `npm run typecheck` e `npm run build`.

## Decisões de negócio adotadas (configuráveis)

Pontos que ficaram em aberto na concepção foram modelados de forma **configurável no painel**, sem travar o desenvolvimento:

| Tema | Como está | Onde mudar |
|---|---|---|
| Plano anual "R$ 15" | R$ 15,00/mês com compromisso de 12 meses (R$ 180 no período) | Admin › Planos |
| Mensal / trimestral | R$ 19,90/mês e R$ 49,90 a cada 3 meses | Admin › Planos |
| Adesão | R$ 50,00, cobrada uma única vez por cliente (Checkout Pro) | Admin › Planos |
| Parcelamento | **Bloqueado** (`max_installments = 1` no banco) até validar a modalidade no checkout do MP | migration + produto |
| Animais por assinatura | 1 (campo `max_pets` por plano) | Admin › Planos |
| Parceria com clínicas | Comissão sobre adesão e/ou mensalidades por N meses **e** estoque próprio de tags (revenda) | Admin › Parceiros |
| Mês grátis | 1 mês com tudo liberado, sem cartão, na **primeira tag** que o tutor ativa (uma vez por conta). Assinando antes do fim, a 1ª mensalidade só é cobrada depois | `internal/api/access.go` |
| Alertas sem assinatura | Enviados (desligável). A página pública **sempre** funciona | Admin › Configurações |

## Estado atual e próximos passos

Implementado e testado: tudo descrito acima. Antes do lançamento comercial:

1. **Revisão jurídica** da Política de Privacidade e dos Termos (`frontend/src/pages/public/Legal.tsx`, trechos marcados `[REVISÃO JURÍDICA]`), incluindo regra de cancelamento antecipado de planos com compromisso.
2. **Homologação no Mercado Pago** com credenciais de teste (ver docs/DEPLOY.md): fluxo de assinatura sem plano associado com `status=pending`, webhooks e checklist de qualidade do MP.
3. Aprovar na Meta os templates de WhatsApp `petgps_localizacao` e `petgps_leitura`.
4. Provedor de mapas contratado para volume alto (OpenStreetMap tem política de uso justo).
5. Escala horizontal: o rate limit da API é por instância (memória); com mais de uma instância, o limite do Nginx continua valendo, e o limite da aplicação deve migrar para Redis.
6. SMS: a arquitetura de canais (`notify.Sender`) está pronta, mas não há provedor integrado. Push no navegador já funciona (Web Push/VAPID, sem provedor pago); no iPhone exige o PETGPS instalado na tela de início (iOS 16.4+).
