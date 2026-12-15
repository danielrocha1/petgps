import { useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  Activity, AlertTriangle, Boxes, CheckCircle2, CreditCard, Download, MapPin, Nfc, PawPrint, Plus, Store, TrendingUp, Users,
} from "lucide-react";
import { useFetch } from "../../lib/hooks";
import { ago, label } from "../../lib/format";
import { useAuth } from "../../lib/auth";
import type { Alert as ShellAlert } from "../../components/Layout";
import { api } from "../../lib/api";
import {
  Button, Card, CardHeader, ChartCard, Delta, Donut, EmptyState, ErrorState, Legend, LoadingState, Menu, PageHeader, PeriodPicker, RankBars, StatCard, StatusBadge, TimeChart, cx, fmtBRL, fmtBRLShort,
} from "../../ds";

type Pair = { current: number; previous: number };
export type DashData = {
  days: number;
  metrics: Record<string, number>;
  period: Record<"revenue_cents" | "signups" | "activations" | "new_subscriptions" | "scans" | "locations", Pair>;
  daily: { day: string; scans: number; locations: number; signups: number; activations: number; revenue_cents: number; subscribers: number }[];
  subscriptions_by_plan: { name: string; active: number; mrr_cents: number }[];
  top_partners: { id: string; name: string; city: string | null; state: string | null; customers: number; tags_active: number; tags_available: number; sales_cents: number }[];
  recent_scans: { id: string; created_at: string; source: string; location_status: string; suspicious: boolean; pet_name: string | null; display_code: string }[];
  recent_subscriptions: { id: string; status: string; amount_cents: number; created_at: string; customer_name: string; plan_name: string }[];
  recent_activity: { id: number; created_at: string; action: string; entity_type: string; actor_name: string | null }[];
};

const PLAN_COLORS = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)"];
const nf = (v: number) => v.toLocaleString("pt-BR");

const ACTIONS: Record<string, string> = {
  "tags.batch_created": "gerou um lote de tags", "tags.imported": "importou tags", "tags.assigned": "enviou tags a um parceiro", "tag.activated": "ativou uma tag", "pet.photo_added_by_staff": "enviou a foto de um pet",
  "partner.tag_activated": "ativou uma tag na clínica", "pet.created": "cadastrou um animal", "partner.customer_created": "cadastrou um cliente", "admin.customer_created": "fez uma venda direta", "admin.pet_created": "cadastrou um animal na venda direta", "admin.tag_activated": "ativou uma tag do estoque central",
  "subscription.status_synced": "assinatura atualizada pelo Mercado Pago", "subscription.checkout_started": "iniciou uma assinatura", "admin.partner_created": "cadastrou um parceiro",
  "plan.updated": "alterou um plano", "plan.created": "criou um plano", "tag.blocked": "bloqueou uma tag", "admin.export": "exportou dados", "lgpd.export": "exportou os próprios dados",
  "user.password_changed": "alterou a senha", "admin.setting_updated": "alterou configurações", "admin.user_updated": "alterou um usuário",
};

/** Alertas operacionais derivados de dados reais. Também alimentam a central de notificações. */
export function operationalAlerts(m: Record<string, number>): ShellAlert[] {
  const a: ShellAlert[] = [];
  if (m.payment_events_failed) a.push({ id: "pe", tone: "danger", title: `${m.payment_events_failed} webhook(s) do Mercado Pago com falha`, description: "Reprocessados automaticamente. Verifique se persistirem.", to: "/admin/financeiro" });
  if (m.notifications_failed_7d) a.push({ id: "nf", tone: "danger", title: `${m.notifications_failed_7d} notificação(ões) não entregues`, description: "Últimos 7 dias", to: "/admin/notificacoes" });
  if (m.payments_rejected_30d) a.push({ id: "pr", tone: "warning", title: `${m.payments_rejected_30d} pagamento(s) recusado(s)`, description: "Últimos 30 dias", to: "/admin/financeiro" });
  if (m.subscriptions_pending_stale) a.push({ id: "sp", tone: "warning", title: `${m.subscriptions_pending_stale} checkout(s) parados há mais de 2 dias`, to: "/admin/assinaturas" });
  if (m.pets_lost) a.push({ id: "pl", tone: "warning", title: `${m.pets_lost} animal(is) marcado(s) como perdido(s)`, to: "/admin/animais" });
  if (m.scans_suspicious_7d) a.push({ id: "ss", tone: "info", title: `${m.scans_suspicious_7d} leitura(s) suspeita(s) bloqueadas`, description: "Robôs ou volume anormal — sem notificação ao tutor.", to: "/admin/leituras" });
  if (m.tags_available < 20) a.push({ id: "st", tone: "info", title: "Estoque de tags baixo", description: `${m.tags_available} disponíveis`, to: "/admin/tags" });
  return a;
}
export const loadAdminAlerts = async () => operationalAlerts((await api.get<DashData>("/admin/dashboard?days=7")).metrics);

function greeting() {
  const h = new Date().getHours();
  return h < 12 ? "Bom dia" : h < 18 ? "Boa tarde" : "Boa noite";
}

export default function AdminDashboard() {
  const { me } = useAuth();
  const nav = useNavigate();
  const [days, setDays] = useState(30);
  const { data, error, reload, loading } = useFetch<DashData>(`/admin/dashboard?days=${days}`);
  const alerts = useMemo(() => (data ? operationalAlerts(data.metrics) : []), [data]);

  if (error) return <ErrorState message={error} onRetry={reload} />;
  if (!data) return <LoadingState variant="page" />;
  const m = data.metrics, p = data.period;
  const daily = data.daily;
  const periodLabel = days === 365 ? "12 meses" : `${days} dias`;
  const sum = (k: keyof DashData["daily"][number]) => daily.reduce((a, d) => a + (Number(d[k]) || 0), 0);
  const planTotal = data.subscriptions_by_plan.reduce((a, b) => a + b.active, 0);

  return (
    <div className={cx("space-y-6 transition-opacity", loading && "opacity-70")}>
      <PageHeader
        eyebrow={`${greeting()}, ${me?.name.split(" ")[0]}`}
        title="Visão geral da operação"
        description="Receita, crescimento e saúde da rede PETGPS — dados reais, atualizados a cada acesso."
        actions={<>
          <PeriodPicker value={days} onChange={setDays} />
          <Menu label="Ações rápidas" items={[
            { label: "Gerar lote de tags", icon: <Boxes />, onSelect: () => nav("/admin/tags?acao=lote") },
            { label: "Cadastrar parceiro", icon: <Store />, onSelect: () => nav("/admin/parceiros?acao=novo") },
            { label: "Exportar assinaturas (CSV)", icon: <Download />, onSelect: () => { location.href = "/api/admin/export/subscriptions"; } },
          ]} trigger={(t) => <Button {...t} icon={<Plus className="h-4 w-4" />}>Ação rápida</Button>} />
        </>}
      />

      {/* Indicadores estratégicos */}
      <section aria-label="Indicadores estratégicos" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard emphasis label="Receita recorrente mensal (MRR)" value={fmtBRL(m.mrr_cents)} hint={`ARR ${fmtBRL(m.arr_cents)}`} icon={<TrendingUp />} to="/admin/assinaturas" />
        <StatCard label="Assinaturas ativas" value={nf(m.subscriptions_active)} icon={<CreditCard />} to="/admin/assinaturas"
          delta={<Delta current={p.new_subscriptions.current} previous={p.new_subscriptions.previous} />} hint={`${nf(p.new_subscriptions.current)} novas em ${periodLabel}`} />
        <StatCard label={`Receita em ${periodLabel}`} value={fmtBRL(p.revenue_cents.current)} icon={<TrendingUp />} to="/admin/financeiro"
          delta={<Delta current={p.revenue_cents.current} previous={p.revenue_cents.previous} />} hint="vs. período anterior" />
        <StatCard label="Tags ativas" value={nf(m.tags_active)} icon={<Nfc />} to="/admin/tags"
          delta={<Delta current={p.activations.current} previous={p.activations.previous} />} hint={`${nf(p.activations.current)} ativações no período`} />
      </section>

      {/* Indicadores operacionais (peso visual menor) */}
      <section aria-label="Indicadores operacionais" className="grid grid-cols-2 overflow-hidden rounded-2xl border border-line bg-surface shadow-xs sm:grid-cols-3 2xl:grid-cols-6 [&>div]:border-line [&>div]:border-b [&>div]:border-r 2xl:[&>div]:border-b-0">
        {[
          { l: "Tutores", v: m.customers, d: p.signups, i: Users, to: "/admin/usuarios" },
          { l: "Animais ativos", v: m.pets_active, i: PawPrint, to: "/admin/animais" },
          { l: "Leituras", v: p.scans.current, d: p.scans, i: Activity, to: "/admin/leituras", s: periodLabel },
          { l: "Localizações", v: p.locations.current, d: p.locations, i: MapPin, to: "/admin/leituras", s: periodLabel },
          { l: "Parceiros ativos", v: m.partners_active, i: Store, to: "/admin/parceiros" },
          { l: "Tags em estoque", v: m.tags_available, i: Boxes, to: "/admin/tags" },
        ].map((x) => (
          <div key={x.l} className="p-4">
            <Link to={x.to} className="group block rounded-lg">
              <p className="flex items-center gap-1.5 truncate text-[12.5px] text-fg-3"><x.i className="h-3.5 w-3.5 shrink-0" aria-hidden />{x.l}</p>
              <p className="mt-1.5 text-xl font-bold tabular text-fg group-hover:text-secondary dark:group-hover:text-peach">{nf(x.v)}</p>
              <div className="mt-0.5 flex min-h-[18px] flex-wrap items-center gap-x-1.5 text-[11.5px] text-fg-3">{x.d && <Delta current={x.d.current} previous={x.d.previous} />}{x.s && <span className="whitespace-nowrap">em {x.s}</span>}</div>
            </Link>
          </div>
        ))}
      </section>

      <div className="grid gap-4 xl:grid-cols-3">
        <ChartCard className="xl:col-span-2" title="Evolução de receita" description={`Pagamentos aprovados por dia · ${fmtBRL(sum("revenue_cents"))} no período`}
          empty={!sum("revenue_cents")} emptyText="A receita aparece aqui assim que o Mercado Pago confirmar os primeiros pagamentos.">
          <TimeChart data={daily} x="day" kind="bar" yFormat={fmtBRLShort} series={[{ key: "revenue_cents", label: "Receita", color: "var(--chart-1)", format: fmtBRL }]} />
        </ChartCard>
        <ChartCard title="Distribuição de planos" description="Assinaturas ativas por plano" empty={!planTotal} emptyText="Nenhuma assinatura ativa ainda.">
          <div className="flex flex-col items-center gap-5 sm:flex-row xl:flex-col 2xl:flex-row">
            <Donut items={data.subscriptions_by_plan.map((pl, i) => ({ label: pl.name, value: pl.active, color: PLAN_COLORS[i % 5] }))}
              center={<><span className="text-2xl font-bold tabular text-fg">{planTotal}</span><span className="text-[11px] text-fg-3">ativas</span></>} />
            <ul className="w-full space-y-2.5 text-sm">
              {data.subscriptions_by_plan.map((pl, i) => (
                <li key={pl.name} className="flex items-center justify-between gap-3">
                  <span className="flex items-center gap-2 text-fg-2"><span className="h-2.5 w-2.5 rounded-[3px]" style={{ background: PLAN_COLORS[i % 5] }} />{pl.name}</span>
                  <span className="text-right"><b className="tabular text-fg">{pl.active}</b><span className="block text-[11.5px] text-fg-3">{fmtBRL(pl.mrr_cents)}/mês</span></span>
                </li>
              ))}
            </ul>
          </div>
        </ChartCard>
      </div>

      <div className="grid gap-4 xl:grid-cols-2">
        <ChartCard title="Crescimento de assinantes" description="Assinantes com assinatura vigente ao fim de cada dia" empty={!daily.some((d) => d.subscribers)}
          legend={<Legend items={[{ label: "Assinantes", color: "var(--chart-1)" }, { label: "Novos tutores", color: "var(--chart-4)" }]} />}>
          <TimeChart data={daily} x="day" series={[{ key: "subscribers", label: "Assinantes", color: "var(--chart-1)" }, { key: "signups", label: "Novos tutores", color: "var(--chart-4)" }]} />
        </ChartCard>
        <ChartCard title="Leituras e ativações" description="Uso das tags no período" empty={!sum("scans") && !sum("activations")}
          legend={<Legend items={[{ label: "Leituras", color: "var(--chart-1)", value: nf(sum("scans")) }, { label: "Com localização", color: "var(--chart-3)", value: nf(sum("locations")) }, { label: "Ativações", color: "var(--chart-5)", value: nf(sum("activations")) }]} />}>
          <TimeChart data={daily} x="day" series={[{ key: "scans", label: "Leituras", color: "var(--chart-1)" }, { key: "locations", label: "Com localização", color: "var(--chart-3)" }, { key: "activations", label: "Ativações", color: "var(--chart-5)" }]} />
        </ChartCard>
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <Card>
          <CardHeader title="Alertas operacionais" description="O que precisa de atenção agora" />
          {alerts.length === 0 ? (
            <EmptyState compact icon={<CheckCircle2 className="h-5 w-5" />} title="Operação saudável">Nenhum alerta no momento.</EmptyState>
          ) : (
            <ul className="space-y-2">
              {alerts.map((a) => (
                <li key={a.id}>
                  <Link to={a.to ?? "#"} className="flex gap-3 rounded-xl border border-line p-3 transition-colors hover:bg-surface-2">
                    <AlertTriangle className={cx("mt-0.5 h-4 w-4 shrink-0", a.tone === "danger" ? "text-danger" : a.tone === "warning" ? "text-warning" : "text-info")} aria-hidden />
                    <span><span className="block text-sm font-medium text-fg">{a.title}</span>{a.description && <span className="text-[12.5px] text-fg-3">{a.description}</span>}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card className="xl:col-span-2">
          <CardHeader title="Parceiros com melhor desempenho" description={`Vendas confirmadas em ${periodLabel}`} action={<Link to="/admin/parceiros" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Ver todos</Link>} />
          {data.top_partners.length === 0 ? <EmptyState compact icon={<Store className="h-5 w-5" />} title="Nenhum parceiro ativo" action={<Button size="sm" onClick={() => nav("/admin/parceiros?acao=novo")}>Cadastrar parceiro</Button>} /> : (
            <RankBars format={fmtBRL} items={data.top_partners.map((t) => ({
              key: t.id, label: t.name, value: t.sales_cents,
              sub: `${t.customers} clientes · ${t.tags_active} tags ativas · ${t.tags_available} em estoque${t.city ? ` · ${t.city}/${t.state ?? ""}` : ""}`,
            }))} />
          )}
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader title="Últimas leituras" className="mb-0" action={<Link to="/admin/leituras" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Ver todas</Link>} /></div>
          {data.recent_scans.length === 0 ? <EmptyState compact title="Nenhuma leitura ainda" /> : (
            <ul className="divide-y divide-line">
              {data.recent_scans.map((s) => (
                <li key={s.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:px-6">
                  <span className="min-w-0"><span className="block truncate text-sm font-medium text-fg">{s.pet_name ?? "—"} <span className="font-mono text-[12px] font-normal text-fg-3">{s.display_code}</span></span><span className="text-[12px] text-fg-3">{ago(s.created_at)} · {label("source", s.source)}</span></span>
                  <StatusBadge status={s.location_status}>{label("locStatus", s.location_status)}</StatusBadge>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader title="Assinaturas recentes" className="mb-0" action={<Link to="/admin/assinaturas" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Ver todas</Link>} /></div>
          {data.recent_subscriptions.length === 0 ? <EmptyState compact title="Nenhuma assinatura ainda" /> : (
            <ul className="divide-y divide-line">
              {data.recent_subscriptions.map((s) => (
                <li key={s.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:px-6">
                  <span className="min-w-0"><span className="block truncate text-sm font-medium text-fg">{s.customer_name}</span><span className="text-[12px] text-fg-3">{s.plan_name} · {fmtBRL(s.amount_cents)} · {ago(s.created_at)}</span></span>
                  <StatusBadge status={s.status}>{label("subStatus", s.status)}</StatusBadge>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader title="Atividade recente" className="mb-0" action={<Link to="/admin/auditoria" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Auditoria</Link>} /></div>
          {data.recent_activity.length === 0 ? <EmptyState compact title="Sem atividade registrada" /> : (
            <ol className="relative space-y-0 px-5 pb-4 sm:px-6">
              {data.recent_activity.map((a) => (
                <li key={a.id} className="relative border-l border-line py-2 pl-4">
                  <span className="absolute -left-[4.5px] top-3.5 h-2 w-2 rounded-full bg-secondary dark:bg-peach" aria-hidden />
                  <p className="text-[13px] text-fg"><b className="font-semibold">{a.actor_name ?? "Sistema"}</b> {ACTIONS[a.action] ?? a.action}</p>
                  <p className="text-[11.5px] text-fg-3">{ago(a.created_at)}</p>
                </li>
              ))}
            </ol>
          )}
        </Card>
      </div>
    </div>
  );
}
