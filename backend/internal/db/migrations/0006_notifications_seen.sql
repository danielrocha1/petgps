-- Até quando o usuário já viu as notificações do sino (vale para todos os aparelhos dele).
ALTER TABLE users ADD COLUMN notifications_seen_at timestamptz;
