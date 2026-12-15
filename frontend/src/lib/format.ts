export const brl = (cents?: number | null) =>
  ((cents ?? 0) / 100).toLocaleString("pt-BR", { style: "currency", currency: "BRL" });

export const dt = (v?: string | null) =>
  v ? new Date(v).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" }) : "—";

export const d = (v?: string | null) => (v ? new Date(v).toLocaleDateString("pt-BR") : "—");

export const ago = (v?: string | null) => {
  if (!v) return "—";
  const s = (Date.now() - new Date(v).getTime()) / 1000;
  if (s < 60) return "agora";
  if (s < 3600) return `há ${Math.floor(s / 60)} min`;
  if (s < 86400) return `há ${Math.floor(s / 3600)} h`;
  return `há ${Math.floor(s / 86400)} dias`;
};

export const LABELS: Record<string, Record<string, string>> = {
  species: { DOG: "Cão", CAT: "Gato", OTHER: "Outro" },
  sex: { MALE: "Macho", FEMALE: "Fêmea", UNKNOWN: "Não informado" },
  size: { SMALL: "Pequeno", MEDIUM: "Médio", LARGE: "Grande", GIANT: "Gigante" },
  petStatus: { ACTIVE: "Em casa", LOST: "Perdido", FOUND: "Encontrado", INACTIVE: "Inativo" },
  tagStatus: {
    IN_STOCK: "Em estoque", AVAILABLE: "Disponível", ACTIVATION_PENDING: "Ativação pendente", ACTIVE: "Ativa",
    BLOCKED: "Bloqueada", LOST: "Extraviada", REPLACED: "Substituída", RETIRED: "Desativada",
  },
  locStatus: {
    PENDING: "Sem resposta", GRANTED: "Localização enviada", DENIED: "Recusou compartilhar", UNAVAILABLE: "GPS indisponível",
    TIMEOUT: "Tempo esgotado", ERROR: "Erro", MANUAL: "Ponto manual",
  },
  precision: { HIGH: "Alta", MEDIUM: "Média", LOW: "Baixa", MANUAL: "Manual" },
  source: { NFC: "NFC", QR: "QR Code", LINK: "Link", UNKNOWN: "Desconhecida" },
  subStatus: { PENDING: "Aguardando pagamento", AUTHORIZED: "Ativa", PAUSED: "Pausada", CANCELLED: "Cancelada", EXPIRED: "Expirada" },
  payStatus: {
    PENDING: "Pendente", IN_PROCESS: "Em análise", APPROVED: "Aprovado", REJECTED: "Recusado", CANCELLED: "Cancelado",
    REFUNDED: "Estornado", CHARGED_BACK: "Contestado",
  },
  payKind: { SUBSCRIPTION: "Mensalidade", SETUP_FEE: "Adesão" },
  role: { SUPER_ADMIN: "Super admin", ADMIN: "Admin", PARTNER_ADMIN: "Admin parceiro", PARTNER_OPERATOR: "Operador parceiro", CUSTOMER: "Tutor" },
  commission: { PENDING: "Pendente", APPROVED: "Aprovada", PAID: "Paga", CANCELLED: "Cancelada" },
  notif: { PENDING: "Na fila", SENDING: "Enviando", SENT: "Enviada", FAILED: "Falhou", CANCELLED: "Cancelada" },
  template: {
    location_shared: "Nova localização", scan_no_location: "Leitura sem localização", tag_activated: "Tag ativada",
    tag_blocked: "Tag bloqueada", subscription_authorized: "Assinatura aprovada", payment_rejected: "Pagamento recusado",
    subscription_cancelled: "Assinatura cancelada", profile_changed: "Alteração de cadastro", email_verify: "Verificação de e-mail",
    password_reset: "Redefinição de senha", partner_invite: "Convite de equipe", customer_invite: "Convite de cliente",
    health_reminder: "Lembrete de saúde", push_test: "Teste de notificação", referral_earned: "Mês grátis por indicação", payout_paid: "Repasse pago",
    trial_ending: "Mês grátis terminando", subscribe_reminder: "Lembrete para assinar",
  },
};

export const label = (group: string, v?: string | null) => (v ? LABELS[group]?.[v] ?? v : "—");

export const freqLabel = (freq: number, type: string) =>
  type === "days" ? `a cada ${freq} dias` : freq === 1 ? "por mês" : freq === 12 ? "por ano" : `a cada ${freq} meses`;

/** Concordância de gênero para o animal: g("FEMALE", "perdido") → "perdida". */
export const g = (sex: string | null | undefined, word: string) =>
  sex === "FEMALE" ? word.replace(/ão$/, "ona").replace(/o$/, "a") : word;

/** Situação do animal concordando com o sexo ("Perdida", "Encontrada"). */
export const petStatusLabel = (status: string, sex?: string | null) =>
  status === "LOST" ? (sex === "FEMALE" ? "Perdida" : "Perdido")
    : status === "FOUND" ? (sex === "FEMALE" ? "Encontrada" : "Encontrado")
    : label("petStatus", status);

/** 5511977774321 → (11) 97777-4321 (números do Brasil); outros formatos ficam como vieram. */
export const phoneBR = (v?: string | null) => {
  const n = (v ?? "").replace(/\D/g, "").replace(/^55(?=\d{10,11}$)/, "");
  if (n.length === 11) return `(${n.slice(0, 2)}) ${n.slice(2, 7)}-${n.slice(7)}`;
  if (n.length === 10) return `(${n.slice(0, 2)}) ${n.slice(2, 6)}-${n.slice(6)}`;
  return v ?? "";
};
