-- PETGPS — schema inicial
CREATE EXTENSION IF NOT EXISTS citext;

-- ---------------------------------------------------------------- RBAC
CREATE TABLE roles (
    code        text PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT ''
);

CREATE TABLE permissions (
    code        text PRIMARY KEY,
    description text NOT NULL
);

CREATE TABLE role_permissions (
    role_code       text NOT NULL REFERENCES roles(code) ON DELETE CASCADE,
    permission_code text NOT NULL REFERENCES permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (role_code, permission_code)
);

-- ---------------------------------------------------------------- Parceiros
CREATE TABLE partners (
    id                        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name                      text NOT NULL,
    legal_name                text,
    document                  text,                -- CNPJ/CPF
    kind                      text NOT NULL DEFAULT 'CLINIC'
                              CHECK (kind IN ('CLINIC','PETSHOP','HOSPITAL','REPRESENTATIVE')),
    email                     citext,
    phone                     text,
    city                      text,
    state                     char(2),
    referral_code             text NOT NULL UNIQUE CHECK (referral_code ~ '^[A-Z0-9]{4,16}$'),
    -- regra de comissão configurável pelo administrador
    commission_setup_percent  numeric(5,2) NOT NULL DEFAULT 0 CHECK (commission_setup_percent BETWEEN 0 AND 100),
    commission_recurring_percent numeric(5,2) NOT NULL DEFAULT 0 CHECK (commission_recurring_percent BETWEEN 0 AND 100),
    commission_recurring_months int NOT NULL DEFAULT 0 CHECK (commission_recurring_months >= 0),
    status                    text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','SUSPENDED','INACTIVE')),
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now(),
    deleted_at                timestamptz
);
CREATE INDEX partners_status_idx ON partners(status) WHERE deleted_at IS NULL;

-- ---------------------------------------------------------------- Usuários
CREATE TABLE users (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email              citext NOT NULL UNIQUE,
    password_hash      text NOT NULL,
    name               text NOT NULL,
    phone              text,
    role               text NOT NULL REFERENCES roles(code),
    email_verified_at  timestamptz,
    origin_partner_id  uuid REFERENCES partners(id) ON DELETE SET NULL,  -- origem comercial do cliente
    status             text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','DISABLED','DELETED')),
    failed_logins      int NOT NULL DEFAULT 0,
    locked_until       timestamptz,
    terms_accepted_at  timestamptz,
    terms_version      text,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);
CREATE INDEX users_role_idx ON users(role);
CREATE INDEX users_origin_partner_idx ON users(origin_partner_id) WHERE origin_partner_id IS NOT NULL;
CREATE INDEX users_created_idx ON users(created_at);

-- vínculo de equipe de parceiro (um usuário pertence a no máximo um parceiro)
CREATE TABLE partner_users (
    user_id    uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    partner_id uuid NOT NULL REFERENCES partners(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_users_partner_idx ON partner_users(partner_id);

CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   bytea NOT NULL UNIQUE,
    user_agent   text,
    ip_hash      text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz
);
CREATE INDEX sessions_user_idx ON sessions(user_id) WHERE revoked_at IS NULL;

CREATE TABLE user_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('EMAIL_VERIFY','PASSWORD_RESET')),
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_tokens_user_idx ON user_tokens(user_id, purpose);

-- ---------------------------------------------------------------- Animais
CREATE TABLE pets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id    uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    partner_id  uuid REFERENCES partners(id) ON DELETE SET NULL,      -- parceiro que cadastrou
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    species     text NOT NULL DEFAULT 'DOG' CHECK (species IN ('DOG','CAT','OTHER')),
    breed       text,
    sex         text NOT NULL DEFAULT 'UNKNOWN' CHECK (sex IN ('MALE','FEMALE','UNKNOWN')),
    birth_date  date,
    size        text CHECK (size IN ('SMALL','MEDIUM','LARGE','GIANT')),
    color       text,
    photo_key   text,
    status      text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','LOST','FOUND','INACTIVE')),
    lost_since  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE INDEX pets_owner_idx ON pets(owner_id) WHERE deleted_at IS NULL;
CREATE INDEX pets_partner_idx ON pets(partner_id) WHERE partner_id IS NOT NULL;
CREATE INDEX pets_status_idx ON pets(status);

CREATE TABLE pet_profiles (
    pet_id              uuid PRIMARY KEY REFERENCES pets(id) ON DELETE CASCADE,
    physical_traits     text NOT NULL DEFAULT '',
    behavior            text NOT NULL DEFAULT '',
    medical_info        text NOT NULL DEFAULT '',
    medical_info_public boolean NOT NULL DEFAULT false,
    medical_critical    boolean NOT NULL DEFAULT false,
    notes               text NOT NULL DEFAULT '',          -- privado
    public_message      text NOT NULL DEFAULT '',
    contact_phone       text,                              -- WhatsApp / ligação (E.164 sem +)
    show_whatsapp       boolean NOT NULL DEFAULT true,
    show_call           boolean NOT NULL DEFAULT false,
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE emergency_contacts (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    pet_id       uuid REFERENCES pets(id) ON DELETE CASCADE,
    name         text NOT NULL,
    phone        text NOT NULL,
    relationship text NOT NULL DEFAULT '',
    show_public  boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX emergency_contacts_owner_idx ON emergency_contacts(owner_id);

-- ---------------------------------------------------------------- Tags
CREATE TABLE tag_batches (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    label       text NOT NULL,
    quantity    int NOT NULL CHECK (quantity > 0),
    partner_id  uuid REFERENCES partners(id) ON DELETE SET NULL,
    created_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE SEQUENCE nfc_tag_serial_seq START 1000;

CREATE TABLE nfc_tags (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- identificador interno (sequencial, NUNCA exposto em URL pública)
    serial              bigint NOT NULL UNIQUE DEFAULT nextval('nfc_tag_serial_seq'),
    -- código público aleatório (~50 bits)
    public_code         text NOT NULL UNIQUE CHECK (public_code ~ '^[0-9a-z]{10}$'),
    activation_pin_enc  text NOT NULL,              -- PIN de ativação cifrado (AES-GCM), exportável nas etiquetas
    batch_id            uuid REFERENCES tag_batches(id) ON DELETE SET NULL,
    status              text NOT NULL DEFAULT 'IN_STOCK' CHECK (status IN
                        ('IN_STOCK','AVAILABLE','ACTIVATION_PENDING','ACTIVE','BLOCKED','LOST','REPLACED','RETIRED')),
    manufactured_at     date,
    activated_at        timestamptz,
    pet_id              uuid REFERENCES pets(id) ON DELETE SET NULL,
    owner_id            uuid REFERENCES users(id) ON DELETE SET NULL,
    partner_id          uuid REFERENCES partners(id) ON DELETE SET NULL,
    replaced_by_tag_id  uuid REFERENCES nfc_tags(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT active_tag_needs_pet CHECK (status <> 'ACTIVE' OR (pet_id IS NOT NULL AND owner_id IS NOT NULL))
);
CREATE INDEX nfc_tags_status_idx ON nfc_tags(status);
CREATE INDEX nfc_tags_pet_idx ON nfc_tags(pet_id) WHERE pet_id IS NOT NULL;
CREATE INDEX nfc_tags_owner_idx ON nfc_tags(owner_id) WHERE owner_id IS NOT NULL;
CREATE INDEX nfc_tags_partner_idx ON nfc_tags(partner_id, status) WHERE partner_id IS NOT NULL;

CREATE TABLE tag_activations (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tag_id       uuid NOT NULL REFERENCES nfc_tags(id) ON DELETE CASCADE,
    pet_id       uuid REFERENCES pets(id) ON DELETE SET NULL,
    owner_id     uuid REFERENCES users(id) ON DELETE SET NULL,
    actor_id     uuid REFERENCES users(id) ON DELETE SET NULL,
    partner_id   uuid REFERENCES partners(id) ON DELETE SET NULL,
    action       text NOT NULL CHECK (action IN ('ACTIVATED','DEACTIVATED','BLOCKED','UNBLOCKED','REPLACED','REPORTED_LOST','RETIRED','ASSIGNED')),
    reason       text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tag_activations_tag_idx ON tag_activations(tag_id, created_at DESC);

-- ---------------------------------------------------------------- Leituras e localização
-- Append-only. Crescimento: índice BRIN em created_at e plano de particionamento mensal (ver DATABASE.md).
CREATE TABLE scan_events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tag_id           uuid NOT NULL REFERENCES nfc_tags(id) ON DELETE CASCADE,
    pet_id           uuid REFERENCES pets(id) ON DELETE SET NULL,
    owner_id         uuid REFERENCES users(id) ON DELETE SET NULL,
    source           text NOT NULL DEFAULT 'UNKNOWN' CHECK (source IN ('NFC','QR','LINK','UNKNOWN')),
    location_status  text NOT NULL DEFAULT 'PENDING' CHECK (location_status IN
                     ('PENDING','GRANTED','DENIED','UNAVAILABLE','TIMEOUT','ERROR','MANUAL')),
    ip_hash          text,
    user_agent       text,
    suspicious       boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX scan_events_tag_idx ON scan_events(tag_id, created_at DESC);
CREATE INDEX scan_events_pet_idx ON scan_events(pet_id, created_at DESC);
CREATE INDEX scan_events_owner_idx ON scan_events(owner_id, created_at DESC);
CREATE INDEX scan_events_created_brin ON scan_events USING brin(created_at);
CREATE INDEX scan_events_throttle_idx ON scan_events(tag_id, ip_hash, created_at DESC);

CREATE TABLE location_events (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    scan_event_id   uuid NOT NULL REFERENCES scan_events(id) ON DELETE CASCADE,
    tag_id          uuid NOT NULL REFERENCES nfc_tags(id) ON DELETE CASCADE,
    pet_id          uuid REFERENCES pets(id) ON DELETE SET NULL,
    owner_id        uuid REFERENCES users(id) ON DELETE SET NULL,
    latitude        double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude       double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    accuracy_m      double precision CHECK (accuracy_m IS NULL OR accuracy_m >= 0),
    method          text NOT NULL CHECK (method IN ('GPS','MANUAL')),
    precision_level text NOT NULL CHECK (precision_level IN ('HIGH','MEDIUM','LOW','MANUAL')),
    captured_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX location_events_owner_idx ON location_events(owner_id, created_at DESC);
CREATE INDEX location_events_pet_idx ON location_events(pet_id, created_at DESC);
CREATE INDEX location_events_scan_idx ON location_events(scan_event_id);
CREATE INDEX location_events_created_brin ON location_events USING brin(created_at);

CREATE TABLE consent_records (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_type   text NOT NULL CHECK (subject_type IN ('VISITOR','USER')),
    user_id        uuid REFERENCES users(id) ON DELETE CASCADE,
    scan_event_id  uuid REFERENCES scan_events(id) ON DELETE CASCADE,
    purpose        text NOT NULL CHECK (purpose IN ('LOCATION_SHARE','TERMS','PRIVACY','WHATSAPP_OPTIN','MARKETING')),
    granted        boolean NOT NULL,
    policy_version text NOT NULL,
    ip_hash        text,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX consent_records_user_idx ON consent_records(user_id) WHERE user_id IS NOT NULL;
CREATE INDEX consent_records_scan_idx ON consent_records(scan_event_id) WHERE scan_event_id IS NOT NULL;

-- ---------------------------------------------------------------- Notificações (outbox)
CREATE TABLE notification_preferences (
    user_id                      uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    email_enabled                boolean NOT NULL DEFAULT true,
    whatsapp_enabled             boolean NOT NULL DEFAULT false,
    whatsapp_phone               text,
    whatsapp_opt_in_at           timestamptz,
    sms_enabled                  boolean NOT NULL DEFAULT false,
    push_enabled                 boolean NOT NULL DEFAULT false,
    notify_scan_without_location boolean NOT NULL DEFAULT true,
    updated_at                   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE notification_logs (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid REFERENCES users(id) ON DELETE SET NULL,
    channel             text NOT NULL CHECK (channel IN ('EMAIL','WHATSAPP','SMS','PUSH')),
    template            text NOT NULL,
    recipient           text NOT NULL,
    payload             jsonb NOT NULL DEFAULT '{}',
    dedupe_key          text NOT NULL UNIQUE,          -- idempotência
    status              text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','SENDING','SENT','FAILED','CANCELLED')),
    attempts            int NOT NULL DEFAULT 0,
    max_attempts        int NOT NULL DEFAULT 6,
    next_attempt_at     timestamptz NOT NULL DEFAULT now(),
    last_error          text,
    provider_message_id text,
    sent_at             timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notification_logs_queue_idx ON notification_logs(next_attempt_at) WHERE status IN ('PENDING','SENDING');
CREATE INDEX notification_logs_user_idx ON notification_logs(user_id, created_at DESC);

-- ---------------------------------------------------------------- Planos e assinaturas
CREATE TABLE subscription_plans (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code                    text NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9_]{2,40}$'),
    name                    text NOT NULL,
    description             text NOT NULL DEFAULT '',
    -- frequência de cobrança (recorrência)
    billing_frequency       int NOT NULL CHECK (billing_frequency > 0),
    billing_frequency_type  text NOT NULL DEFAULT 'months' CHECK (billing_frequency_type IN ('months','days')),
    amount_cents            int NOT NULL CHECK (amount_cents > 0),     -- valor por ciclo
    currency                char(3) NOT NULL DEFAULT 'BRL',
    -- duração contratual (fidelidade). 0 = sem fidelidade
    commitment_months       int NOT NULL DEFAULT 0 CHECK (commitment_months >= 0),
    -- parcelamento: NÃO oferecido até validação da modalidade no checkout
    max_installments        int NOT NULL DEFAULT 1 CHECK (max_installments = 1),
    setup_fee_cents         int NOT NULL DEFAULT 0 CHECK (setup_fee_cents >= 0),  -- adesão
    max_pets                int NOT NULL DEFAULT 1 CHECK (max_pets > 0),
    mp_preapproval_plan_id  text UNIQUE,
    active                  boolean NOT NULL DEFAULT true,
    sort_order              int NOT NULL DEFAULT 0,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subscriptions (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    plan_id              uuid NOT NULL REFERENCES subscription_plans(id) ON DELETE RESTRICT,
    partner_id           uuid REFERENCES partners(id) ON DELETE SET NULL,
    status               text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','AUTHORIZED','PAUSED','CANCELLED','EXPIRED')),
    external_reference   text NOT NULL UNIQUE,
    mp_preapproval_id    text UNIQUE,
    init_point           text,
    -- snapshot das condições contratadas
    amount_cents         int NOT NULL,
    billing_frequency    int NOT NULL,
    billing_frequency_type text NOT NULL,
    commitment_months    int NOT NULL DEFAULT 0,
    max_pets             int NOT NULL DEFAULT 1,
    setup_fee_cents      int NOT NULL DEFAULT 0,
    setup_fee_paid_at    timestamptz,
    setup_fee_init_point text,
    started_at           timestamptz,
    commitment_ends_at   timestamptz,
    next_billing_at      timestamptz,
    cancelled_at         timestamptz,
    cancel_reason        text,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscriptions_user_idx ON subscriptions(user_id);
CREATE INDEX subscriptions_status_idx ON subscriptions(status);
CREATE INDEX subscriptions_partner_idx ON subscriptions(partner_id) WHERE partner_id IS NOT NULL;
-- no máximo uma assinatura viva (autorizada/pausada) por usuário
CREATE UNIQUE INDEX subscriptions_one_live_per_user ON subscriptions(user_id) WHERE status IN ('AUTHORIZED','PAUSED');

CREATE TABLE payments (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             uuid REFERENCES users(id) ON DELETE SET NULL,
    subscription_id     uuid REFERENCES subscriptions(id) ON DELETE SET NULL,
    kind                text NOT NULL CHECK (kind IN ('SUBSCRIPTION','SETUP_FEE')),
    provider            text NOT NULL DEFAULT 'MERCADOPAGO',
    provider_payment_id text NOT NULL,
    status              text NOT NULL CHECK (status IN ('PENDING','IN_PROCESS','APPROVED','REJECTED','CANCELLED','REFUNDED','CHARGED_BACK')),
    status_detail       text,
    amount_cents        int NOT NULL,
    currency            char(3) NOT NULL DEFAULT 'BRL',
    paid_at             timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_payment_id)       -- impede pagamento duplicado
);
CREATE INDEX payments_user_idx ON payments(user_id, created_at DESC);
CREATE INDEX payments_sub_idx ON payments(subscription_id);
CREATE INDEX payments_status_idx ON payments(status);

CREATE TABLE payment_events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider         text NOT NULL DEFAULT 'MERCADOPAGO',
    topic            text NOT NULL,
    action           text,
    resource_id      text NOT NULL,
    request_id       text,
    idempotency_key  text NOT NULL UNIQUE,
    signature_valid  boolean NOT NULL,
    payload          jsonb NOT NULL,
    status           text NOT NULL DEFAULT 'RECEIVED' CHECK (status IN ('RECEIVED','PROCESSED','FAILED','IGNORED')),
    attempts         int NOT NULL DEFAULT 0,
    process_error    text,
    processed_at     timestamptz,
    received_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payment_events_retry_idx ON payment_events(received_at) WHERE status IN ('RECEIVED','FAILED');

-- ---------------------------------------------------------------- Vendas e comissões de parceiros
CREATE TABLE partner_sales (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_id       uuid NOT NULL REFERENCES partners(id) ON DELETE RESTRICT,
    customer_id      uuid REFERENCES users(id) ON DELETE SET NULL,
    subscription_id  uuid REFERENCES subscriptions(id) ON DELETE SET NULL,
    payment_id       uuid UNIQUE REFERENCES payments(id) ON DELETE SET NULL,
    kind             text NOT NULL CHECK (kind IN ('SETUP_FEE','SUBSCRIPTION')),
    amount_cents     int NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_sales_partner_idx ON partner_sales(partner_id, created_at DESC);

CREATE TABLE partner_commissions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_id    uuid NOT NULL REFERENCES partners(id) ON DELETE RESTRICT,
    sale_id       uuid NOT NULL UNIQUE REFERENCES partner_sales(id) ON DELETE CASCADE,
    rate_percent  numeric(5,2) NOT NULL,
    amount_cents  int NOT NULL,
    period        char(7) NOT NULL,             -- YYYY-MM
    status        text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','APPROVED','PAID','CANCELLED')),
    paid_at       timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_commissions_partner_idx ON partner_commissions(partner_id, period);

-- ---------------------------------------------------------------- Auditoria e configurações
CREATE TABLE audit_logs (
    id            bigserial PRIMARY KEY,
    actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    actor_role    text,
    partner_id    uuid REFERENCES partners(id) ON DELETE SET NULL,
    action        text NOT NULL,
    entity_type   text NOT NULL,
    entity_id     text,
    ip_hash       text,
    metadata      jsonb NOT NULL DEFAULT '{}',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_created_idx ON audit_logs(created_at DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs(entity_type, entity_id);
CREATE INDEX audit_logs_actor_idx ON audit_logs(actor_user_id);

CREATE TABLE app_settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users(id) ON DELETE SET NULL
);

-- ---------------------------------------------------------------- Seeds de referência (não são dados pessoais)
INSERT INTO roles(code, name, description) VALUES
 ('SUPER_ADMIN','Super administrador','Acesso total à plataforma'),
 ('ADMIN','Administrador','Operação da plataforma'),
 ('PARTNER_ADMIN','Administrador do parceiro','Gestão da clínica/pet shop'),
 ('PARTNER_OPERATOR','Operador do parceiro','Atendimento na clínica/pet shop'),
 ('CUSTOMER','Tutor','Cliente final');

INSERT INTO permissions(code, description) VALUES
 ('admin.dashboard','Ver indicadores globais'),
 ('admin.users','Gerir usuários'),
 ('admin.pets','Ver todos os animais'),
 ('admin.tags','Gerir estoque e tags'),
 ('admin.scans','Ver leituras globais (sem coordenadas)'),
 ('admin.plans','Gerir planos'),
 ('admin.subscriptions','Gerir assinaturas'),
 ('admin.finance','Ver financeiro'),
 ('admin.partners','Gerir parceiros e comissões'),
 ('admin.audit','Ver auditoria'),
 ('admin.settings','Alterar configurações'),
 ('admin.roles','Atribuir papéis administrativos'),
 ('partner.dashboard','Painel do parceiro'),
 ('partner.customers','Cadastrar e consultar clientes do parceiro'),
 ('partner.tags','Ativar tags do estoque do parceiro'),
 ('partner.sales','Ver vendas e comissões do parceiro'),
 ('partner.users','Gerir equipe do parceiro'),
 ('customer.self','Gerir os próprios animais, tags e assinatura');

INSERT INTO role_permissions(role_code, permission_code)
SELECT 'SUPER_ADMIN', code FROM permissions WHERE code LIKE 'admin.%';
INSERT INTO role_permissions(role_code, permission_code)
SELECT 'ADMIN', code FROM permissions WHERE code LIKE 'admin.%' AND code NOT IN ('admin.roles','admin.settings');
INSERT INTO role_permissions(role_code, permission_code) VALUES
 ('PARTNER_ADMIN','partner.dashboard'),('PARTNER_ADMIN','partner.customers'),('PARTNER_ADMIN','partner.tags'),
 ('PARTNER_ADMIN','partner.sales'),('PARTNER_ADMIN','partner.users'),
 ('PARTNER_OPERATOR','partner.dashboard'),('PARTNER_OPERATOR','partner.customers'),('PARTNER_OPERATOR','partner.tags'),
 ('CUSTOMER','customer.self');

INSERT INTO subscription_plans(code, name, description, billing_frequency, amount_cents, commitment_months, setup_fee_cents, max_pets, sort_order) VALUES
 ('mensal','Mensal','Cobrança recorrente a cada mês, sem fidelidade.',1,1990,0,5000,1,1),
 ('trimestral','Trimestral','Cobrança recorrente a cada 3 meses.',3,4990,0,5000,1,2),
 ('anual','Anual','R$ 15,00 por mês com compromisso de 12 meses.',1,1500,12,5000,1,3);

INSERT INTO app_settings(key, value) VALUES
 ('retention', '{"location_days":365,"scan_ip_hash_days":90,"notification_log_days":365}'),
 ('policy_versions', '{"terms":"2026-12-01","privacy":"2026-12-01","location":"2026-12-01"}'),
 ('billing', '{"require_subscription_for_alerts":false}');
