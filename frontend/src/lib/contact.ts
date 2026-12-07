// WhatsApp de vendas e atendimento da PETGPS (botão "Falar com a PETGPS").
// Formato wa.me: código do país (55) + DDD + número, só dígitos.
export const SALES_WHATSAPP = "5521988628452";

export function salesWhatsAppUrl(text = "Olá! Quero saber mais sobre a tag PETGPS.") {
  return `https://wa.me/${SALES_WHATSAPP}?text=${encodeURIComponent(text)}`;
}
