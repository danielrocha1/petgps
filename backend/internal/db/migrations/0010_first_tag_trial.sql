-- Mês grátis da primeira tag: o tutor tem acesso completo, sem cartão, até esta data.
-- Vale uma vez por conta, a partir da primeira ativação. Quem já tinha ativado tag antes não recebe.
ALTER TABLE users ADD COLUMN trial_ends_at timestamptz;
