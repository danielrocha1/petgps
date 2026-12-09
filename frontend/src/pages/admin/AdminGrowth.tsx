import { useState } from "react";
import { Pencil, Plus, TicketPercent } from "lucide-react";
import { api } from "../../lib/api";
import { useFetch } from "../../lib/hooks";
import { brl, d } from "../../lib/format";
import { Alert, Badge, Button, Card, Checkbox, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, Select, Switch, Tabs, useForm, useToast } from "../../ds";
import { FunnelView } from "../../components/Funnel";
import { PayoutsPage } from "../../components/Payouts";

export function AdminPayouts() { return <PayoutsPage mode="admin" />; }

export function AdminFunnel() {
  return (
    <>
      <PageHeader title="Funil e churn" description="Da tag produzida ao assinante ativo, cancelamentos por mês e ativação por lote e por parceiro." />
      <FunnelView path="/admin/funnel" />
    </>
  );
}

// ---------------------------------------------------------------- Cupons e indicações

type Coupon = { id: string; code: string; description: string; kind: string; value: number; max_redemptions: number | null; valid_from: string | null; valid_until: string | null; active: boolean; redemptions: number; customers?: number };
const KINDS: [string, string][] = [["TRACKING", "Só identificação (sem desconto)"], ["FREE_MONTHS", "Meses grátis"], ["SETUP_PERCENT", "Desconto % na adesão"], ["SETUP_FIXED", "Desconto em R$ na adesão"], ["RECURRING_PERCENT", "Desconto % na mensalidade"], ["RECURRING_FIXED", "Desconto em R$ por mês"]];
const effect = (c: Pick<Coupon, "kind" | "value">) =>
  c.kind === "TRACKING" ? "sem desconto" : c.kind === "FREE_MONTHS" ? (c.value === 1 ? "1 mês grátis" : `${c.value} meses grátis`)
  : c.kind === "SETUP_PERCENT" ? `${c.value}% na adesão` : c.kind === "SETUP_FIXED" ? `${brl(c.value)} na adesão` : c.kind === "RECURRING_FIXED" ? `${brl(c.value)} por mês` : `${c.value}% na mensalidade`;

export function AdminCoupons() {
  const [tab, setTab] = useState<"cupons" | "indicacoes">("cupons");
  return (
    <>
      <PageHeader title="Cupons e indicações" description="Cupons valem na assinatura (um uso por cliente). Na indicação, o amigo ganha o 1º mês grátis e quem indicou ganha 1 mês quando o amigo paga." />
      <Tabs className="mb-5" value={tab} onChange={setTab} items={[{ value: "cupons", label: "Cupons" }, { value: "indicacoes", label: "Indique um amigo" }]} />
      {tab === "cupons" ? <CouponList /> : <ReferralList />}
    </>
  );
}

function CouponList() {
  const list = useFetch<{ items: Coupon[] }>("/admin/coupons");
  const [edit, setEdit] = useState<Coupon | "new" | null>(null);
  if (list.error) return <ErrorState message={list.error} onRetry={list.reload} />;
  if (!list.data) return <LoadingState rows={4} />;
  return (
    <Card padded={false}>
      <div className="flex items-center justify-between p-5 pb-3 sm:p-6 sm:pb-3">
        <p className="text-sm text-fg-3">{list.data.items.length} cupom(ns)</p>
        <Button size="sm" icon={<Plus className="h-3.5 w-3.5" />} onClick={() => setEdit("new")}>Novo cupom</Button>
      </div>
      {list.data.items.length === 0 ? <EmptyState compact icon={<TicketPercent className="h-5 w-5" />} title="Nenhum cupom criado" /> : (
        <ul className="divide-y divide-line">
          {list.data.items.map((c) => (
            <li key={c.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:px-6">
              <span className="min-w-0">
                <span className="flex flex-wrap items-center gap-2"><b className="font-mono text-fg">{c.code}</b><Badge tone="accent">{effect(c)}</Badge>{!c.active && <Badge>Inativo</Badge>}
                  {c.valid_until && new Date(c.valid_until) < new Date() && <Badge tone="warning">Vencido</Badge>}</span>
                <span className="mt-0.5 block text-[12.5px] text-fg-3">{c.description || "Sem descrição"} · <b className="text-fg-2">{c.customers ?? c.redemptions} cliente(s)</b> · {c.redemptions}{c.max_redemptions ? ` de ${c.max_redemptions}` : ""} assinatura(s){c.valid_until ? ` · até ${d(c.valid_until)}` : ""}</span>
              </span>
              <Button size="sm" variant="ghost" aria-label="Editar" onClick={() => setEdit(c)}><Pencil className="h-4 w-4" /></Button>
            </li>
          ))}
        </ul>
      )}
      <CouponModal coupon={edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); list.reload(); }} />
    </Card>
  );
}

function CouponModal({ coupon, onClose, onDone }: { coupon: Coupon | "new" | null; onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const c = coupon && coupon !== "new" ? coupon : null;
  const used = (c?.redemptions ?? 0) > 0;
  const f = useForm({ code: "", description: "", kind: "FREE_MONTHS", value: "1", max: "", until: "", active: true, limited: false });
  const [loaded, setLoaded] = useState<string | null>(null);
  const key = coupon === "new" ? "new" : c?.id ?? null;
  if (key && key !== loaded) {
    setLoaded(key);
    f.setValues(c ? { code: c.code, description: c.description, kind: c.kind, value: c.kind === "SETUP_FIXED" || c.kind === "RECURRING_FIXED" ? (c.value / 100).toFixed(2) : String(c.value),
      max: c.max_redemptions ? String(c.max_redemptions) : "", until: c.valid_until ? c.valid_until.slice(0, 10) : "", active: c.active, limited: !!c.max_redemptions }
      : { code: "", description: "", kind: "FREE_MONTHS", value: "1", max: "", until: "", active: true, limited: false });
  }
  const save = () => f.submit(async () => {
    const v = f.values;
    const value = v.kind === "TRACKING" ? 0 : v.kind === "SETUP_FIXED" || v.kind === "RECURRING_FIXED" ? Math.round(Number(v.value.replace(",", ".")) * 100) : Number(v.value);
    const body = { code: v.code, description: v.description, kind: v.kind, value, max_redemptions: v.limited && v.max ? Number(v.max) : null,
      valid_until: v.until ? new Date(v.until + "T23:59:59").toISOString() : null, active: v.active };
    if (c) await api.put(`/admin/coupons/${c.id}`, body); else await api.post("/admin/coupons", body);
    toast.success(c ? "Cupom atualizado" : "Cupom criado");
    onDone();
  });
  const unit = f.values.kind === "FREE_MONTHS" ? "meses (1 a 12)" : f.values.kind === "SETUP_FIXED" ? "R$" : f.values.kind === "RECURRING_FIXED" ? "R$ por mês" : "% (mensalidade: até 90%)";
  return (
    <Modal open={coupon !== null} onClose={() => { setLoaded(null); onClose(); }} title={c ? `Cupom ${c.code}` : "Novo cupom"}
      footer={<><Button variant="ghost" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={save}>Salvar</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        {used && <Alert tone="info">Este cupom já foi usado: código, tipo e valor não podem mudar.</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Código" required disabled={used} value={f.values.code} onChange={(e) => f.set("code", e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ""))} error={f.errors.code} placeholder="BEMVINDO" />
          <Select label="Tipo" disabled={used} options={KINDS} {...f.bind("kind")} />
        </div>
        {f.values.kind === "TRACKING"
          ? <p className="text-[12.5px] text-fg-3">Não dá desconto: serve só para saber de onde o cliente veio (ex.: VET0001 para uma clínica). A contagem de clientes aparece na lista de cupons.</p>
          : <Input label={`Valor · ${unit}`} required disabled={used} inputMode="decimal" {...f.bind("value")} />}
        {f.values.kind === "RECURRING_PERCENT" && <p className="text-[12.5px] text-fg-3">O desconto vale durante toda a assinatura (o valor fica fixo no Mercado Pago). A comissão do parceiro é calculada sobre o valor pago.</p>}
        {f.values.kind === "RECURRING_FIXED" && <p className="text-[12.5px] text-fg-3">Desconto por mês, durante toda a assinatura: no trimestral a cobrança cai 3× esse valor; no anual, cada mensalidade cai esse valor. A cobrança nunca fica abaixo de R$ 1,00.</p>}
        {f.values.kind === "FREE_MONTHS" && <p className="text-[12.5px] text-fg-3">A primeira mensalidade só é cobrada depois desses meses. A adesão continua sendo cobrada normalmente.</p>}
        <Input label="Descrição" optional placeholder="Aparece para o cliente no lugar do texto automático" {...f.bind("description")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Válido até" optional type="date" {...f.bind("until")} />
          <div className="space-y-2">
            <Checkbox checked={f.values.limited} onChange={(e) => f.set("limited", e.target.checked)} label="Limitar quantidade de usos" />
            {f.values.limited && <Input aria-label="Máximo de usos" type="number" min={1} {...f.bind("max")} error={f.errors.max_redemptions} />}
          </div>
        </div>
        <Switch checked={f.values.active} onChange={(v) => f.set("active", v)} label="Ativo" description="Cupons inativos não podem ser usados em novas assinaturas." />
      </div>
    </Modal>
  );
}

type RefRow = { id: string; status: string; created_at: string; applied_at: string | null; applied_how: string | null; applied_cycle_at: string | null;
  referrer_name: string; referrer_email: string; friend_name: string; referrer_subscription: string | null };

function ReferralList() {
  const list = useFetch<{ items: RefRow[]; invited: number; auto_apply: boolean }>("/admin/referrals");
  const toast = useToast();
  if (list.error) return <ErrorState message={list.error} onRetry={list.reload} />;
  if (!list.data) return <LoadingState rows={4} />;
  const markUsed = async (r: RefRow) => {
    try { await api.post(`/admin/referrals/${r.id}/apply`); toast.success("Prêmio marcado como usado"); list.reload(); }
    catch (e) { toast.error("Não foi possível marcar", (e as Error).message); }
  };
  const toggleAuto = async (on: boolean) => {
    try { await api.put("/admin/settings/referrals", { auto_apply: on }); toast.success(on ? "Aplicação automática ligada" : "Aplicação automática desligada"); list.reload(); }
    catch (e) { toast.error("Não foi possível alterar", (e as Error).message); }
  };
  const how = (r: RefRow) => r.status === "EARNED" ? "Aguardando próxima cobrança" : r.applied_how === "PAUSED_CYCLE" ? `Cobrança de ${d(r.applied_cycle_at)} pulada`
    : r.applied_how === "NEW_SUBSCRIPTION" ? "Usado como mês grátis na assinatura" : r.applied_how === "MANUAL" ? "Marcado manualmente" : "Cancelado";
  return (
    <div className="space-y-4">
      <Card>
        <Switch checked={list.data.auto_apply} onChange={toggleAuto} label="Aplicar o mês grátis automaticamente"
          description="A assinatura de quem indicou é pausada no Mercado Pago pouco antes da próxima cobrança e reativada 2 dias depois, então aquela mensalidade não é cobrada. Desligado, os prêmios ficam aqui para você resolver e marcar como usados." />
      </Card>
      <Card padded={false}>
        <div className="p-5 pb-2 text-sm text-fg-3 sm:p-6 sm:pb-2">{list.data.invited} cliente(s) chegaram por indicação · {list.data.items.length} prêmio(s) gerado(s)</div>
        {list.data.items.length === 0 ? <EmptyState compact title="Nenhum prêmio ainda" /> : (
          <ul className="divide-y divide-line">
            {list.data.items.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 sm:px-6">
                <span className="min-w-0"><span className="block text-sm font-medium text-fg">{r.referrer_name} indicou {r.friend_name}</span>
                  <span className="text-[12.5px] text-fg-3">{r.referrer_email} · {d(r.created_at)} · {how(r)}</span></span>
                <span className="flex items-center gap-2">
                  <Badge tone={r.status === "EARNED" ? "success" : "neutral"}>{r.status === "EARNED" ? "Disponível" : r.status === "APPLIED" ? "Usado" : "Cancelado"}</Badge>
                  {r.status === "EARNED" && <Button size="sm" variant="outline" onClick={() => markUsed(r)}>Marcar como usado</Button>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
