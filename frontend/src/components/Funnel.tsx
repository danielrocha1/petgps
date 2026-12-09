import { useFetch } from "../lib/hooks";
import { d } from "../lib/format";
import { Card, CardHeader, ChartCard, ErrorState, LoadingState, TimeChart, cx } from "../ds";

type Stage = { key: string; label: string; value: number };
type ChurnRow = { period: string; active_start: number; new: number; cancelled: number; churn_percent: number | null };
type BatchRow = { id: string; label: string; created_at: string; partner_name: string | null; tags: number; activated: number; subscribers: number; activation_percent: number | null };
type PartnerRow = { id: string; name: string; city: string | null; state: string | null; tags: number; activated: number; customers: number; subscribers: number; active: number; cancelled: number; activation_percent: number | null; churn_percent: number | null };
export type FunnelData = { stages: Stage[]; churn: ChurnRow[]; by_batch: BatchRow[]; by_partner?: PartnerRow[]; churn_total_percent?: number; subscribers_cancelled: number; subscribers_ever: number };

export const pct = (v: number | null | undefined, digits = 0) => (v === null || v === undefined ? "—" : `${v.toLocaleString("pt-BR", { maximumFractionDigits: digits })}%`);
const monthLabel = (p: string) => { const s = new Date(p + "-01T12:00:00").toLocaleDateString("pt-BR", { month: "short", year: "2-digit" }).replace(".", ""); return s.charAt(0).toUpperCase() + s.slice(1); };

/** Funil comercial + churn mensal + ativação por lote (e por parceiro, no admin). */
export function FunnelView({ path }: { path: string }) {
  const f = useFetch<FunnelData>(path);
  if (f.error) return <ErrorState message={f.error} onRetry={f.reload} />;
  if (!f.data) return <LoadingState variant="cards" rows={3} />;
  const { stages, churn, by_batch, by_partner } = f.data;
  const top = Math.max(1, stages[0]?.value ?? 0);
  const last = churn[churn.length - 1];
  return (
    <div className="space-y-6">
      <Card>
        <CardHeader title="Funil" description="Do estoque à assinatura. A porcentagem compara com a etapa anterior." />
        <ol className="space-y-2.5">
          {stages.map((s, i) => {
            const prev = i > 0 ? stages[i - 1].value : null;
            const conv = prev ? (s.value * 100) / prev : null;
            return (
              <li key={s.key} className="grid grid-cols-[minmax(0,11rem)_1fr_auto] items-center gap-3 text-sm sm:grid-cols-[14rem_1fr_7rem]">
                <span className="truncate font-medium text-fg">{s.label}</span>
                <span className="h-7 overflow-hidden rounded-lg bg-sunken">
                  <span className={cx("flex h-full min-w-[3rem] items-center rounded-lg px-2 text-[12px] font-semibold tabular text-white dark:text-navy", i < 2 ? "bg-secondary/70" : "bg-secondary")}
                    style={{ width: `${Math.max(4, (s.value * 100) / top)}%` }}>{s.value.toLocaleString("pt-BR")}</span>
                </span>
                <span className="text-right text-[12.5px] tabular text-fg-3">{conv === null ? "" : `${pct(conv, 1)} da anterior`}</span>
              </li>
            );
          })}
          <li className="grid grid-cols-[minmax(0,11rem)_1fr_auto] items-center gap-3 border-t border-line pt-2.5 text-sm sm:grid-cols-[14rem_1fr_7rem]">
            <span className="font-medium text-fg">Cancelaram</span>
            <span className="text-[13px] text-fg-3">{f.data.subscribers_cancelled.toLocaleString("pt-BR")} de {f.data.subscribers_ever.toLocaleString("pt-BR")} que já assinaram</span>
            <span className="text-right font-semibold tabular text-danger">{pct(f.data.churn_total_percent, 1)}</span>
          </li>
        </ol>
      </Card>

      <ChartCard title="Assinantes e cancelamentos por mês" description={last ? `Churn de ${monthLabel(last.period)}: ${pct(last.churn_percent, 1)} (cancelados ÷ ativos no início do mês)` : undefined}
        empty={churn.every((c) => !c.new && !c.cancelled && !c.active_start)} emptyText="Ainda não há assinaturas no período.">
        <TimeChart kind="bar" area={false} x="day" data={churn.map((c) => ({ day: c.period + "-01", new: c.new, cancelled: c.cancelled }))}
          series={[{ key: "new", label: "Novos assinantes", color: "var(--success)" }, { key: "cancelled", label: "Cancelamentos", color: "var(--danger)" }]} />
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[520px] text-[13px]">
            <thead><tr className="text-left text-fg-3"><th className="py-1.5 font-medium">Mês</th><th className="text-right font-medium">Ativos no início</th><th className="text-right font-medium">Novos</th><th className="text-right font-medium">Cancelados</th><th className="text-right font-medium">Churn</th></tr></thead>
            <tbody className="divide-y divide-line">
              {[...churn].reverse().map((c) => (
                <tr key={c.period}><td className="py-1.5">{monthLabel(c.period)}</td><td className="text-right tabular">{c.active_start}</td><td className="text-right tabular">{c.new}</td>
                  <td className="text-right tabular">{c.cancelled}</td><td className={cx("text-right font-semibold tabular", (c.churn_percent ?? 0) > 5 && "text-danger")}>{pct(c.churn_percent, 1)}</td></tr>
              ))}
            </tbody>
          </table>
        </div>
      </ChartCard>

      {by_partner && (
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Por parceiro" description="Ativação das tags recebidas e cancelamento dos clientes de origem" /></div>
          <div className="overflow-x-auto px-5 pb-4 sm:px-6">
            <table className="w-full min-w-[720px] text-[13px]">
              <thead><tr className="text-left text-fg-3"><th className="py-2 font-medium">Parceiro</th><th className="text-right font-medium">Tags</th><th className="text-right font-medium">Ativadas</th>
                <th className="text-right font-medium">Taxa de ativação</th><th className="text-right font-medium">Assinaram</th><th className="text-right font-medium">Ativos</th><th className="text-right font-medium">Churn</th></tr></thead>
              <tbody className="divide-y divide-line">
                {by_partner.map((p) => (
                  <tr key={p.id}><td className="py-2"><span className="font-medium text-fg">{p.name}</span>{p.city && <span className="block text-[12px] text-fg-3">{p.city}{p.state ? `/${p.state}` : ""}</span>}</td>
                    <td className="text-right tabular">{p.tags}</td><td className="text-right tabular">{p.activated}</td><td className="text-right font-semibold tabular">{pct(p.activation_percent)}</td>
                    <td className="text-right tabular">{p.subscribers}</td><td className="text-right tabular">{p.active}</td><td className={cx("text-right tabular", (p.churn_percent ?? 0) > 20 && "text-danger")}>{pct(p.churn_percent)}</td></tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Por lote de tags" description="Quantas tags de cada lote já foram ativadas e viraram assinantes" /></div>
        <div className="overflow-x-auto px-5 pb-4 sm:px-6">
          <table className="w-full min-w-[620px] text-[13px]">
            <thead><tr className="text-left text-fg-3"><th className="py-2 font-medium">Lote</th><th className="text-right font-medium">Tags</th><th className="text-right font-medium">Ativadas</th>
              <th className="text-right font-medium">Taxa de ativação</th><th className="text-right font-medium">Assinantes ativos</th></tr></thead>
            <tbody className="divide-y divide-line">
              {by_batch.length === 0 && <tr><td colSpan={5} className="py-6 text-center text-fg-3">Nenhum lote ainda.</td></tr>}
              {by_batch.map((b) => (
                <tr key={b.id}><td className="py-2"><span className="font-medium text-fg">{b.label}</span><span className="block text-[12px] text-fg-3">{d(b.created_at)}{b.partner_name ? ` · ${b.partner_name}` : ""}</span></td>
                  <td className="text-right tabular">{b.tags}</td><td className="text-right tabular">{b.activated}</td>
                  <td className="text-right"><span className="inline-flex items-center gap-2"><span className="hidden h-1.5 w-16 overflow-hidden rounded-full bg-sunken sm:inline-block"><span className="block h-full bg-secondary" style={{ width: `${b.activation_percent ?? 0}%` }} /></span><b className="tabular">{pct(b.activation_percent)}</b></span></td>
                  <td className="text-right tabular">{b.subscribers}</td></tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
