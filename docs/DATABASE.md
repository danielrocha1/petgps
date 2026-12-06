# Banco de dados

PostgreSQL 16+ (testado no 18). Migrations em `backend/internal/db/migrations/NNNN_nome.sql`, embutidas no binário e aplicadas em ordem, cada uma dentro de transação, com controle em `schema_migrations` e advisory lock (seguro com várias instâncias subindo juntas). Rodam automaticamente no início ou via `petgps migrate`.

**Regra:** nunca edite uma migration já aplicada em produção. Crie `0002_...sql`.

## Entidades

| Tabela | Função | Exclusão |
|---|---|---|
| roles, permissions, role_permissions | RBAC | referência |
| users | contas (todos os papéis). `origin_partner_id` = origem comercial | soft delete + anonimização (LGPD) |
| partners | clínicas/pet shops/representantes, código de indicação, regra de comissão | soft delete |
| partner_users | vínculo funcionário ↔ parceiro (1 parceiro por usuário) | cascade |
| sessions | sessões (hash SHA-256 do token) | expurgo após 30 dias |
| user_tokens | verificação de e-mail / redefinição de senha (uso único) | expurgo |
| pets / pet_profiles | animal e perfil (público/privado) | soft delete |
| emergency_contacts | contatos alternativos | hard delete |
| tag_batches | lotes de fabricação/importação | — |
| nfc_tags | tags: `serial` interno sequencial, `public_code` aleatório, PIN cifrado | nunca apagadas (status) |
| tag_activations | histórico de ativação/bloqueio/substituição | append-only |
| scan_events | cada abertura da página pública | append-only, IP pseudonimizado |
| location_events | cada coordenada recebida (GPS ou manual) | append-only, retenção configurável |
| consent_records | consentimentos (termos, privacidade, localização, WhatsApp) | append-only |
| notification_preferences / notification_logs | preferências e fila/outbox de envio | retenção configurável |
| subscription_plans | planos configuráveis | desativação (`active=false`) |
| subscriptions | assinatura + snapshot das condições | mantidas |
| payments | pagamentos (único por `provider_payment_id`) | mantidos (obrigação fiscal) |
| payment_events | webhooks recebidos (idempotência por chave) | mantidos |
| partner_sales / partner_commissions | origem comercial e comissão por venda | mantidos |
| audit_logs | trilha de auditoria | append-only |
| app_settings | retenção, cobrança, versões de políticas | — |

## Constraints importantes

- `nfc_tags.public_code` UNIQUE + `CHECK ~ '^[0-9a-z]{10}$'`. Tag `ACTIVE` exige `pet_id` e `owner_id`.
- `subscriptions_one_live_per_user`: índice único parcial, no máximo uma assinatura `AUTHORIZED`/`PAUSED` por usuário.
- `subscription_plans.max_installments CHECK (= 1)`: parcelamento bloqueado até validação.
- `payments (provider, provider_payment_id)` UNIQUE, `partner_sales.payment_id` UNIQUE, `partner_commissions.sale_id` UNIQUE: impedem pagamento e comissão em dobro.
- `notification_logs.dedupe_key` e `payment_events.idempotency_key` UNIQUE.
- Coordenadas com `CHECK` de faixa. `accuracy_m >= 0`.

## Índices

Tag (`public_code`, `partner_id,status`, `pet_id`, `owner_id`), animal (`owner_id`, `partner_id`, `status`), leituras (`tag_id,created_at`, `pet_id,created_at`, `owner_id,created_at`, `tag_id,ip_hash,created_at` para o anti-spam, BRIN em `created_at`), localizações (`owner_id,created_at`, `pet_id,created_at`, BRIN), parceiros (`users.origin_partner_id`, `partner_sales.partner_id,created_at`), fila (`notification_logs.next_attempt_at` parcial em PENDING/SENDING), auditoria (`created_at`, `entity_type,entity_id`).

## Crescimento do histórico de leituras

`scan_events` e `location_events` são append-only e crescem com o uso. Estratégia:

1. **Agora**: índices compostos por dono/tag + BRIN em `created_at` (barato e eficiente para dados inseridos em ordem temporal). A retenção apaga localizações antigas e anula `ip_hash`/`user_agent` (padrão: 365 e 90 dias).
2. **Acima de ~50 milhões de linhas**: converter as duas tabelas em particionamento por mês (`PARTITION BY RANGE (created_at)`), com uma migration que cria a tabela particionada, copia os dados e troca os nomes. A retenção passa a ser `DROP` de partição. As FKs que apontam para `scan_events` precisam incluir `created_at` ou virar validação na aplicação.
3. Réplica de leitura para os relatórios do painel master.

## Backup

`pg_dump -Fc` diário + WAL archiving (PITR) no provedor gerenciado. Teste a restauração mensalmente.
