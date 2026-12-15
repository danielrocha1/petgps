-- Convite diário para assinar: preferência do cliente (link "parar de receber") e chave geral no admin.
ALTER TABLE notification_preferences ADD COLUMN plan_reminders boolean NOT NULL DEFAULT true;
INSERT INTO app_settings(key, value) VALUES ('reminders', '{"subscribe_daily":true}') ON CONFLICT (key) DO NOTHING;
