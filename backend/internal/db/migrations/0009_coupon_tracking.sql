-- Cupom só de identificação (sem desconto): serve para saber de onde o cliente veio
-- (ex.: VET0001 para cada clínica). Guarda value = 0.
ALTER TABLE coupons DROP CONSTRAINT coupons_kind_check;
ALTER TABLE coupons ADD CONSTRAINT coupons_kind_check
    CHECK (kind IN ('FREE_MONTHS','SETUP_PERCENT','SETUP_FIXED','RECURRING_PERCENT','RECURRING_FIXED','TRACKING'));
ALTER TABLE coupons DROP CONSTRAINT coupons_value_check;
ALTER TABLE coupons ADD CONSTRAINT coupons_value_check CHECK (value > 0 OR (kind = 'TRACKING' AND value = 0));
