-- Venda direta (admin) pode informar a clínica de origem: o cliente fica vinculado à clínica
-- (origin_partner_id) e continua visível nas vendas do admin.
ALTER TABLE users ADD COLUMN sold_directly boolean NOT NULL DEFAULT false;
UPDATE users SET sold_directly = true WHERE role='CUSTOMER' AND origin_partner_id IS NULL;

-- Cupons vinculados ao cadastro do cliente na venda: aplicados automaticamente quando ele assinar.
CREATE TABLE customer_coupons (
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    coupon_id   uuid NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    assigned_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, coupon_id)
);
