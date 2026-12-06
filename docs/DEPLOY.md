# Deploy

## Requisitos

Servidor Linux (2 vCPU / 4 GB atende o piloto) com Docker + Docker Compose, domínio `petgps.com.br` apontando para o servidor e portas 80/443 abertas.

## Primeira subida

```bash
git clone <repo> petgps && cd petgps
cp .env.example .env          # preencha (ver docs/ENVIRONMENT.md)

# 1) Certificado TLS: suba primeiro em HTTP para o desafio ACME
NGINX_SITE=local docker compose up -d --build
docker compose --profile tls run --rm certbot
# 2) Agora em HTTPS
docker compose up -d          # NGINX_SITE=production vem do .env

# 3) Primeiro administrador
docker compose exec -e PETGPS_ADMIN_PASSWORD='senha-forte-aqui' api petgps create-admin voce@petgps.com.br "Seu Nome"
```

As migrations rodam automaticamente quando a API sobe. Health checks: `db` (pg_isready), `api` (`/readyz` consulta o banco), `web`.

Renovação do certificado (cron diário): `docker compose --profile tls run --rm certbot renew && docker compose exec web nginx -s reload`.

## Mercado Pago (sandbox → produção)

1. Em https://www.mercadopago.com.br/developers crie a aplicação e use as **credenciais de teste** em `MP_ACCESS_TOKEN` enquanto homologa.
2. Em *Webhooks*, cadastre `https://petgps.com.br/api/webhooks/mercadopago` com os eventos **Planos e assinaturas** (`subscription_preapproval`, `subscription_authorized_payment`) e **Pagamentos** (`payment`). Copie a *assinatura secreta* para `MP_WEBHOOK_SECRET`.
3. Crie usuários de teste (comprador/vendedor) e faça o fluxo: assinar, pagar adesão, aguardar a 1ª cobrança, pausar, reativar, cancelar. Confira em Admin › Financeiro › Eventos que os webhooks chegam com assinatura **válida**.
4. Teste cartão recusado e confira o e-mail "pagamento recusado".
5. Troque para as credenciais de produção e repita um pagamento real de valor baixo.

O parcelamento continua desativado. Antes de habilitá-lo, valide com o Mercado Pago qual modalidade é suportada para assinaturas e crie uma migration que altere o `CHECK (max_installments = 1)`.

## E-mail

Configure SPF, DKIM e DMARC do domínio remetente no provedor (Resend, SES, Postmark…). Teste com "Esqueci minha senha".

## Fotos (Cloudflare R2)

Crie o bucket, um token S3 com escrita só nesse bucket e um domínio público (ex.: `media.petgps.com.br`). Preencha `S3_*` e `STORAGE_DRIVER=s3`. O `S3_PUBLIC_BASE_URL` também entra na CSP do Nginx.

## Gravação das tags

Admin › Tags › **Gerar lote** e depois baixe as **Etiquetas (CSV)**. Para cada linha:

- grave `url_nfc` no chip NFC (registro NDEF URI; após conferir, aplique o bloqueio de escrita no chip);
- imprima o QR Code com `url_qr` e o código legível;
- imprima o `pin_ativacao` no cartão que vai na embalagem (não na tag).

Para enviar tags a uma clínica: Admin › Tags › **Enviar a parceiro**.

## Escala

- `petgps api` e `petgps worker` podem rodar em containers separados e em várias réplicas. O worker usa `SKIP LOCKED`, então réplicas não duplicam envios.
- Com mais de uma réplica da API, use Redis para o rate limit da aplicação, ou confie no limite do Nginx/Cloudflare.
- Coloque o Cloudflare na frente (cache do `/assets`, WAF, proteção contra robôs).
- PostgreSQL gerenciado com PITR. Plano de particionamento das leituras em docs/DATABASE.md.

## Atualização

```bash
git pull && docker compose up -d --build
```

O deploy é sem perda de dados: as migrations são aditivas e versionadas. Sempre faça backup antes de atualizar.
