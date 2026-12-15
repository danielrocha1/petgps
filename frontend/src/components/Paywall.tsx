import { useEffect, useRef, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { Activity, Bell, Lock, MapPin, Phone } from "lucide-react";
import { useAuth } from "../lib/auth";
import { Button, Card, PageHeader } from "../ds";

/** Tutor sem assinatura ativa: cadastra/edita pets, ativa tags e marca perdido/encontrado, mas não acessa o restante. */
export function useFullAccess() {
  const { me } = useAuth();
  return !me || me.role !== "CUSTOMER" || me.full_access;
}

const benefits = [
  { i: MapPin, t: "Mapa com as localizações compartilhadas por quem encontrar seu pet" },
  { i: Activity, t: "Histórico de todas as leituras da tag" },
  { i: Phone, t: "Contatos de emergência na página pública" },
  { i: Bell, t: "Histórico de alertas enviados" },
];

export function SubscriptionCard({ title = "Disponível com a assinatura", children }: { title?: string; children?: ReactNode }) {
  const { me } = useAuth();
  const trialOver = me?.role === "CUSTOMER" && !!me.trial_ends_at && !me.full_access;
  return (
    <Card className="mx-auto max-w-xl text-center">
      <span className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-accent-soft text-on-accent-soft"><Lock className="h-6 w-6" /></span>
      <h2 className="type-h2 text-fg">{trialOver ? "Seu mês grátis terminou" : title}</h2>
      <p className="mt-1 text-sm text-fg-3">{children ?? (trialOver ? "A tag e a página pública continuam funcionando. Assine para voltar a ter:" : "Sem assinatura você continua cadastrando seus animais, ativando tags e marcando perdido ou encontrado. Assine para liberar:")}</p>
      <ul className="mx-auto mt-4 max-w-sm space-y-2 text-left text-sm text-fg-2">
        {benefits.map((b) => <li key={b.t} className="flex gap-2.5"><b.i className="mt-0.5 h-4 w-4 shrink-0 text-secondary dark:text-peach" />{b.t}</li>)}
      </ul>
      <Link to="/app/assinatura" className="mt-5 inline-block"><Button>Ver planos</Button></Link>
    </Card>
  );
}

/** Envolve uma página que exige assinatura. Atualiza o /me ao abrir, para refletir uma assinatura recém-aprovada. */
export function RequireSubscription({ title, children }: { title: string; children: ReactNode }) {
  const { refresh } = useAuth();
  const full = useFullAccess();
  const asked = useRef(false);
  useEffect(() => { if (!full && !asked.current) { asked.current = true; refresh(); } }, [full, refresh]);
  if (full) return <>{children}</>;
  return (
    <>
      <PageHeader title={title} />
      <SubscriptionCard />
    </>
  );
}
