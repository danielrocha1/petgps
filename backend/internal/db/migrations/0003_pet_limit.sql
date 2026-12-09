-- Até 5 animais por assinatura (o limite da conta também é 5 sem assinatura; ver api.PetLimit).
ALTER TABLE subscription_plans ALTER COLUMN max_pets SET DEFAULT 5;
ALTER TABLE subscriptions ALTER COLUMN max_pets SET DEFAULT 5;
UPDATE subscription_plans SET max_pets = 5, updated_at = now() WHERE max_pets <> 5;
UPDATE subscriptions SET max_pets = 5 WHERE max_pets <> 5;
