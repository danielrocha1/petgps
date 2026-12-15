# Segurança e LGPD

## Controles implementados

| Tema | Implementação |
|---|---|
| Senhas | Argon2id (64 MB, t=2), mínimo de 10 caracteres com letras e números. Após 5 erros, bloqueio de 15 min. Login com tempo constante e mesma resposta para e-mail inexistente |
| Sessão | Token opaco de 256 bits. No banco fica só o SHA-256. Cookie HttpOnly + SameSite=Lax + Secure. Encerramento de sessões individual ou "todas as outras". Troca ou redefinição de senha revoga sessões |
| CSRF | Requisições com cookie que alteram estado exigem `Origin`/`Referer` em `ALLOWED_ORIGINS` |
| CORS | Restrito a `ALLOWED_ORIGINS` com credenciais |
| Autorização | RBAC no backend (`requirePerm`). Isolamento por dono (`owner_id` da sessão) e por parceiro (`partner_users` da sessão). IDs fora do escopo retornam 404 |
| SQL Injection | 100% consultas parametrizadas (pgx). Filtros de listagem usam placeholders e `ILIKE` com escape de `%`/`_` |
| XSS | React escapa a saída. E-mails com `html/template`. CSP restritiva no Nginx (`script-src 'self'`). Uploads validados pelo conteúdo (JPG/PNG/WEBP) e servidos com `nosniff` |
| Injeção em planilhas | Exportação CSV neutraliza células iniciadas por `= + - @` |
| Rate limiting | Nginx (10 req/s geral, 2 req/s públicas) + aplicação por rota (login 10/min, página pública 40/min, envio de localização 12/min, ativação 10/min) |
| Enumeração de tags | Código público aleatório de 10 caracteres (≈50 bits, `crypto/rand`), nunca sequencial. Tag inválida, bloqueada ou desconhecida → mesmo 404 sem dados. Ativação exige login e o código da tag, com rate limit; o PIN do lote (cifrado com AES-256-GCM) não é mais pedido. Risco aceito: quem ler o QR de uma tag ainda não vendida pode ativá-la |
| Manipulação de leitura | Envio de localização exige `scan_token` HMAC do evento, prazo de 1 h, no máximo 5 envios por leitura e coordenadas validadas |
| Spam / robôs | Reaproveitamento por IP (2 min), marcação de leituras suspeitas (volume ou user-agent de robô) sem notificação, aviso "sem localização" limitado a 1 por tag a cada 30 min |
| Webhooks | HMAC `x-signature` do Mercado Pago validado. Idempotência por chave. Estado sempre confirmado consultando a API do MP |
| Pagamentos | Nenhum dado de cartão trafega ou é armazenado (checkout do MP). Access Token só no servidor |
| Credenciais | Só em variáveis de ambiente. Em produção a aplicação não sobe sem `SECRET_KEY` forte, SMTP, MP e HTTPS |
| Auditoria | `audit_logs` para ativação/bloqueio de tags, alterações de plano/parceiro/papel, exportações, exclusões e alterações de assinatura |
| Transporte | HTTPS obrigatório (Nginx + HSTS). Geolocalização do navegador só funciona em contexto seguro |

## LGPD

- **Minimização**: o IP de quem lê a tag não é guardado, apenas um HMAC (`ip_hash`) para antifraude, apagado após 90 dias. A página pública mostra só o que o tutor marcou como público. Telefone só via ação de contato.
- **Consentimento**: aceite de termos/privacidade registrado com versão (`consent_records`). A localização do visitante só é coletada após toque explícito e permissão do navegador, e cada consentimento ou recusa fica registrado. O WhatsApp exige opt-in explícito.
- **Localização**: vai **apenas** ao tutor. Clínicas nunca veem coordenadas. O admin vê só agregados de ~1 km.
- **Direitos do titular**: exportação completa em JSON (`/me/export`) e exclusão de conta. A exclusão cancela a assinatura no MP, apaga localizações, contatos, fotos e dados dos animais, aposenta as tags e anonimiza a conta. Pagamentos ficam anonimizados por obrigação fiscal.
- **Retenção** configurável em Admin › Configurações (padrão: localizações 365 dias, hash de IP 90 dias, notificações 365 dias), aplicada a cada 6 h.
- **Documentos iniciais**: `/privacidade` e `/termos`, com trechos `[REVISÃO JURÍDICA]` pendentes (controlador/DPO, bases legais, operadores, transferência internacional, regras de cancelamento e foro).

## Responsabilidades operacionais

- Rotacionar `SECRET_KEY` invalida os PINs cifrados das tags ainda não ativadas. Faça a rotação só com plano de re-cifragem.
- Ative 2FA nas contas do Mercado Pago, Cloudflare, provedor de e-mail e servidor.
- Restrinja o acesso ao PostgreSQL à rede interna. Faça backup cifrado.
- Monitore `notification_logs` com status FAILED e `payment_events` com status FAILED (ambos aparecem no painel master).
