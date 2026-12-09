-- Cupom de desconto fixo na mensalidade: value = centavos de desconto POR MÊS
-- (no trimestral o desconto do ciclo é 3× o valor). A mensalidade nunca fica abaixo de R$ 1,00.
ALTER TABLE coupons DROP CONSTRAINT coupons_kind_check;
ALTER TABLE coupons ADD CONSTRAINT coupons_kind_check
    CHECK (kind IN ('FREE_MONTHS','SETUP_PERCENT','SETUP_FIXED','RECURRING_PERCENT','RECURRING_FIXED'));
