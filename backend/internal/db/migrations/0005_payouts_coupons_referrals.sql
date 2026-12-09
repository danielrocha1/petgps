-- ---------------------------------------------------------------- Repasse de comissões
-- Fechamento mensal: junta as comissões de um parceiro num mês (period) e registra o pagamento com comprovante.
CREATE TABLE partner_payouts (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_id        uuid NOT NULL REFERENCES partners(id) ON DELETE RESTRICT,
    period            char(7) NOT NULL CHECK (period ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    total_cents       int NOT NULL CHECK (total_cents >= 0),
    commission_count  int NOT NULL CHECK (commission_count > 0),
    status            text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','PAID','CANCELLED')),
    paid_at           timestamptz,
    paid_on           date,                         -- data informada do pagamento (PIX/TED)
    payment_reference text NOT NULL DEFAULT '' CHECK (length(payment_reference) <= 200),
    notes             text NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    -- comprovante guardado no banco (não fica em storage público)
    receipt_data      bytea,
    receipt_type      text,
    receipt_name      text,
    created_by        uuid REFERENCES users(id) ON DELETE SET NULL,
    paid_by           uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (status <> 'PAID' OR paid_at IS NOT NULL)
);
CREATE UNIQUE INDEX partner_payouts_one_per_period ON partner_payouts(partner_id, period) WHERE status <> 'CANCELLED';
CREATE INDEX partner_payouts_partner ON partner_payouts(partner_id, period DESC);

ALTER TABLE partner_commissions ADD COLUMN payout_id uuid REFERENCES partner_payouts(id) ON DELETE SET NULL;
CREATE INDEX partner_commissions_payout ON partner_commissions(payout_id);
CREATE INDEX partner_commissions_partner_period ON partner_commissions(partner_id, period);

-- ---------------------------------------------------------------- Cupons
CREATE TABLE coupons (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code             text NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9]{3,20}$'),
    description      text NOT NULL DEFAULT '' CHECK (length(description) <= 200),
    -- FREE_MONTHS: adia a 1ª mensalidade em N meses · SETUP_PERCENT/SETUP_FIXED: desconto na adesão
    -- RECURRING_PERCENT: desconto em % na mensalidade, durante toda a assinatura
    kind             text NOT NULL CHECK (kind IN ('FREE_MONTHS','SETUP_PERCENT','SETUP_FIXED','RECURRING_PERCENT')),
    value            int NOT NULL CHECK (value > 0),  -- meses, % ou centavos
    max_redemptions  int CHECK (max_redemptions IS NULL OR max_redemptions > 0),
    valid_from       timestamptz,
    valid_until      timestamptz,
    active           boolean NOT NULL DEFAULT true,
    created_by       uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (kind NOT IN ('SETUP_PERCENT','RECURRING_PERCENT') OR value <= 100),
    CHECK (kind <> 'FREE_MONTHS' OR value <= 12)
);

-- Um uso por cliente; o uso de um checkout abandonado (assinatura EXPIRED) não conta.
CREATE TABLE coupon_redemptions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    coupon_id       uuid NOT NULL REFERENCES coupons(id) ON DELETE RESTRICT,
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subscription_id uuid NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX coupon_redemptions_coupon ON coupon_redemptions(coupon_id);
CREATE INDEX coupon_redemptions_user ON coupon_redemptions(user_id);

-- Condições aplicadas à assinatura (snapshot).
ALTER TABLE subscriptions
    ADD COLUMN coupon_id          uuid REFERENCES coupons(id) ON DELETE SET NULL,
    ADD COLUMN list_amount_cents  int,              -- valor do plano antes do desconto
    ADD COLUMN free_months        int NOT NULL DEFAULT 0 CHECK (free_months >= 0),
    ADD COLUMN first_charge_at    timestamptz,      -- 1ª mensalidade (start_date no Mercado Pago)
    -- mês grátis por indicação: a assinatura fica pausada no MP até esta data e volta sozinha
    ADD COLUMN credit_resume_at   timestamptz;

-- ---------------------------------------------------------------- Indique um amigo
ALTER TABLE users
    ADD COLUMN referral_code       text UNIQUE CHECK (referral_code ~ '^[A-Z0-9]{6,12}$'),
    ADD COLUMN referred_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX users_referred_by ON users(referred_by_user_id);

-- Prêmio de quem indicou: 1 mês grátis quando o amigo paga a 1ª mensalidade.
CREATE TABLE referral_rewards (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    referrer_id             uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    referred_id             uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    status                  text NOT NULL DEFAULT 'EARNED' CHECK (status IN ('EARNED','APPLIED','CANCELLED')),
    earned_payment_id       uuid REFERENCES payments(id) ON DELETE SET NULL,
    applied_subscription_id uuid REFERENCES subscriptions(id) ON DELETE SET NULL,
    applied_at              timestamptz,
    applied_how             text CHECK (applied_how IN ('PAUSED_CYCLE','NEW_SUBSCRIPTION','MANUAL')),
    applied_cycle_at        timestamptz,            -- cobrança que deixou de acontecer
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX referral_rewards_referrer ON referral_rewards(referrer_id, status);
