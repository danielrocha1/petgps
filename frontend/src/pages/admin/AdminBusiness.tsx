import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Bell, Check, CheckCircle2, CreditCard, FileClock, Pencil, Receipt, RefreshCw, RotateCcw, Store, UserPlus, Wallet, X } from "lucide-react";
import { api } from "../../lib/api";
import { useFetch } from "../../lib/hooks";
import { brl, d, dt, freqLabel, label } from "../../lib/format";
import { can, useAuth } from "../../lib/auth";
import {
  Alert, Badge, Button, Card, CardHeader, DataTable, DescriptionList, ErrorState, Input, LoadingState, Modal, PageHeader, Select, StatusBadge, Switch, Tabs, Textarea, useConfirm, useForm, useToast,
} from "../../ds";

const FilterSelect = ({ value, onChange, options, label: l }: { value: string; onChange: (v: string) => void; options: [string, string][]; label: string }) => (
  <Select aria-label={l} value={value} onChange={(e) => onChange(e.target.value)} options={options} wrapperClassName="w-full sm:w-auto sm:min-w-[180px]" />
);

// ---------------------------------------------------------------- Assinaturas

type SubRow = { id: string; status: string; amount_cents: number; billing_frequency: number; billing_frequency_type: string; started_at: string | null; next_billing_at: string | null;
  created_at: string; customer_name: string; customer_email: string; plan_name: string; partner_name: string | null; mp_preapproval_id: string | null; setup_fee_paid_at: string | null; commitment_months: number; cancelled_at: string | null };

export function AdminSubscriptions() {
  const toast = useToast();
  const [status, setStatus] = useState("");
  const [key, setKey] = useState(0);
  const [detail, setDetail] = useState<SubRow | null>(null);
  const sync = async (r: SubRow) => {
    try { await api.post(`/admin/subscriptions/${r.id}/refresh`); toast.success("Assinatura sincronizada com o Mercado Pago"); setKey((k) => k + 1); }
    catch (e) { toast.error("Falha ao sincronizar", (e as Error).message); }
  };
  return (
    <>
      <PageHeader title="Assinaturas" description="O status é sempre confirmado pelo Mercado Pago (webhook + consulta à API)." />
      <DataTable<SubRow>
        path={`/admin/subscriptions${status ? `?status=${status}` : ""}`} reloadKey={key} searchPlaceholder="Nome ou e-mail do cliente" exportHref="/api/admin/export/subscriptions" caption="Assinaturas"
        empty={{ title: "Nenhuma assinatura encontrada", icon: <CreditCard className="h-5 w-5" /> }}
        onRowClick={setDetail}
        filters={<FilterSelect label="Status" value={status} onChange={setStatus} options={[["", "Todos os status"], ...Object.entries({ AUTHORIZED: "Ativas", PENDING: "Aguardando pagamento", PAUSED: "Pausadas", CANCELLED: "Canceladas", EXPIRED: "Expiradas" })]} />}
        columns={[
          { key: "customer", label: "Cliente", primary: true, sortValue: (r) => r.customer_name.toLowerCase(), render: (r) => <span><span className="block font-medium">{r.customer_name}</span><span className="text-[12.5px] text-fg-3">{r.customer_email}</span></span> },
          { key: "plan_name", label: "Plano", render: (r) => <span><span className="block">{r.plan_name}</span><span className="text-[12.5px] text-fg-3">{brl(r.amount_cents)} {freqLabel(r.billing_frequency, r.billing_frequency_type)}</span></span> },
          { key: "status", label: "Status", render: (r) => <StatusBadge status={r.status}>{label("subStatus", r.status)}</StatusBadge> },
          { key: "partner_name", label: "Origem", hideOnMobile: true, render: (r) => <span className="text-fg-2">{r.partner_name ?? "Direta"}</span> },
          { key: "next_billing_at", label: "Próxima cobrança", hideOnMobile: true, sortValue: (r) => r.next_billing_at ?? "", render: (r) => <span className="text-fg-2">{d(r.next_billing_at)}</span> },
        ]}
        rowActions={(r) => [
          { label: "Ver detalhes", icon: <Receipt />, onSelect: () => setDetail(r) },
          { label: "Sincronizar com Mercado Pago", icon: <RefreshCw />, disabled: !r.mp_preapproval_id, onSelect: () => sync(r) },
        ]}
      />
      <Modal open={!!detail} onClose={() => setDetail(null)} title={detail?.customer_name ?? ""} description={detail?.customer_email}
        footer={<><Button variant="outline" onClick={() => setDetail(null)}>Fechar</Button>{detail?.mp_preapproval_id && <Button icon={<RefreshCw className="h-4 w-4" />} onClick={() => { sync(detail); setDetail(null); }}>Sincronizar</Button>}</>}>
        {detail && <DescriptionList columns={2} items={[
          { term: "Plano", value: detail.plan_name },
          { term: "Status", value: <StatusBadge status={detail.status}>{label("subStatus", detail.status)}</StatusBadge> },
          { term: "Valor", value: `${brl(detail.amount_cents)} ${freqLabel(detail.billing_frequency, detail.billing_frequency_type)}` },
          { term: "Compromisso", value: detail.commitment_months ? `${detail.commitment_months} meses` : "Sem fidelidade" },
          { term: "Adesão", value: detail.setup_fee_paid_at ? `Paga em ${d(detail.setup_fee_paid_at)}` : "Não paga" },
          { term: "Origem comercial", value: detail.partner_name ?? "Venda direta" },
          { term: "Início", value: d(detail.started_at) },
          { term: "Próxima cobrança", value: d(detail.next_billing_at) },
          { term: "Cancelada em", value: d(detail.cancelled_at) },
          { term: "ID Mercado Pago", value: <span className="font-mono text-[12.5px]">{detail.mp_preapproval_id ?? "—"}</span> },
        ]} />}
      </Modal>
    </>
  );
}

// ---------------------------------------------------------------- Planos

type Plan = { id: string; code: string; name: string; description: string; billing_frequency: number; billing_frequency_type: string; amount_cents: number;
  commitment_months: number; setup_fee_cents: number; max_pets: number; active: boolean; sort_order: number; mp_preapproval_plan_id: string | null;
  active_subscriptions: number; monthly_equivalent_cents: number; commitment_total_cents: number | null };

export function AdminPlans() {
  const toast = useToast();
  const plans = useFetch<{ items: Plan[] }>("/admin/plans");
  const [edit, setEdit] = useState<Plan | "new" | null>(null);
  const sync = async (p: Plan) => {
    try { const r = await api.post<{ mp_preapproval_plan_id: string }>(`/admin/plans/${p.id}/sync`); toast.success("Plano registrado no Mercado Pago", r.mp_preapproval_plan_id); plans.reload(); }
    catch (e) { toast.error("Não foi possível registrar o plano", (e as Error).message); }
  };
  return (
    <>
      <PageHeader title="Planos" description="Preços e condições comerciais. Alterações valem para novas assinaturas; as existentes mantêm o que foi contratado."
        actions={<Button onClick={() => setEdit("new")}>Novo plano</Button>} />
      <Alert tone="info" title="Recorrência, compromisso e parcelamento são independentes" className="mb-6">
        Frequência de cobrança e duração contratual são configuráveis. Parcelamento permanece desativado até a validação da modalidade no checkout do Mercado Pago.
      </Alert>
      {plans.error ? <ErrorState message={plans.error} onRetry={plans.reload} /> : !plans.data ? <LoadingState variant="cards" rows={3} /> : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {plans.data.items.map((p) => (
            <Card key={p.id} className="flex flex-col">
              <div className="flex items-start justify-between gap-3">
                <div><p className="type-h3 text-fg">{p.name}</p><p className="font-mono text-[12px] text-fg-3">{p.code}</p></div>
                {p.active ? <Badge tone="success" icon={<CheckCircle2 />}>Ativo</Badge> : <Badge>Inativo</Badge>}
              </div>
              <p className="mt-4 text-[28px] font-bold tracking-tight tabular text-fg">{brl(p.amount_cents)}<span className="ml-1 text-sm font-medium text-fg-3">{freqLabel(p.billing_frequency, p.billing_frequency_type)}</span></p>
              <dl className="mt-4 space-y-2 border-t border-line pt-4 text-[13.5px]">
                {[
                  ["Equivalente mensal", brl(p.monthly_equivalent_cents)],
                  ["Compromisso", p.commitment_months ? `${p.commitment_months} meses · ${brl(p.commitment_total_cents)}` : "Sem fidelidade"],
                  ["Adesão", brl(p.setup_fee_cents)],
                  ["Animais por assinatura", String(p.max_pets)],
                  ["Parcelamento", "Indisponível"],
                  ["Assinaturas ativas", String(p.active_subscriptions)],
                ].map(([k, v]) => <div key={k} className="flex justify-between gap-3"><dt className="text-fg-3">{k}</dt><dd className="text-right font-medium tabular text-fg">{v}</dd></div>)}
              </dl>
              <div className="mt-auto flex items-center justify-between gap-2 pt-5">
                <span className="text-[12px] text-fg-3">{p.mp_preapproval_plan_id ? "Registrado no Mercado Pago" : "Não registrado no MP"}</span>
                <div className="flex gap-1.5">
                  {!p.mp_preapproval_plan_id && <Button size="sm" variant="ghost" onClick={() => sync(p)}>Registrar no MP</Button>}
                  <Button size="sm" variant="outline" icon={<Pencil className="h-3.5 w-3.5" />} onClick={() => setEdit(p)}>Editar</Button>
                </div>
              </div>
            </Card>
          ))}
        </div>
      )}
      {edit && <PlanModal plan={edit === "new" ? null : edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); plans.reload(); toast.success("Plano salvo"); }} />}
    </>
  );
}

function PlanModal({ plan, onClose, onDone }: { plan: Plan | null; onClose: () => void; onDone: () => void }) {
  const f = useForm({
    code: plan?.code ?? "", name: plan?.name ?? "", description: plan?.description ?? "", billing_frequency: String(plan?.billing_frequency ?? 1),
    billing_frequency_type: plan?.billing_frequency_type ?? "months", amount: plan ? (plan.amount_cents / 100).toFixed(2) : "", commitment_months: String(plan?.commitment_months ?? 0),
    setup_fee: plan ? (plan.setup_fee_cents / 100).toFixed(2) : "50.00", max_pets: String(plan?.max_pets ?? 1), active: plan?.active ?? true, sort_order: String(plan?.sort_order ?? 0),
  });
  const toCents = (s: string) => Math.round(Number(s.replace(",", ".")) * 100);
  const v = f.values;
  const monthly = toCents(v.amount) / (v.billing_frequency_type === "days" ? Number(v.billing_frequency) / 30 : Number(v.billing_frequency) || 1);
  const submit = () => f.submit(async () => {
    const body = { code: v.code, name: v.name, description: v.description, billing_frequency: Number(v.billing_frequency), billing_frequency_type: v.billing_frequency_type,
      amount_cents: toCents(v.amount), commitment_months: Number(v.commitment_months), setup_fee_cents: toCents(v.setup_fee), max_pets: Number(v.max_pets), active: v.active, sort_order: Number(v.sort_order) };
    if (plan) await api.put(`/admin/plans/${plan.id}`, body);
    else await api.post("/admin/plans", body);
    onDone();
  });
  return (
    <Modal open onClose={onClose} size="lg" title={plan ? `Editar plano ${plan.name}` : "Novo plano"}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={submit}>Salvar plano</Button></>}>
      <div className="space-y-5">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Nome" required {...f.bind("name")} />
          <Input label="Código" required hint="minúsculas, números e _" {...f.bind("code")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Input label="Valor por cobrança (R$)" inputMode="decimal" required {...f.bind("amount")} error={f.errors.amount_cents} />
          <Input label="Cobrar a cada" type="number" min={1} {...f.bind("billing_frequency")} />
          <Select label="Unidade" options={[["months", "meses"], ["days", "dias"]]} {...f.bind("billing_frequency_type")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Input label="Compromisso (meses)" type="number" min={0} hint="0 = sem fidelidade" {...f.bind("commitment_months")} />
          <Input label="Adesão (R$)" inputMode="decimal" {...f.bind("setup_fee")} error={f.errors.setup_fee_cents} />
          <Input label="Animais por assinatura" type="number" value="5" readOnly disabled hint="Regra fixa: até 5 animais por conta" />
        </div>
        {v.amount && Number.isFinite(monthly) && (
          <p className="rounded-lg bg-surface-2 px-3 py-2 text-[13px] text-fg-2">
            Equivale a <b className="text-fg">{brl(Math.round(monthly))}/mês</b>{Number(v.commitment_months) > 0 && <> · total do compromisso <b className="text-fg">{brl(Math.round(monthly * Number(v.commitment_months)))}</b></>}
          </p>
        )}
        <Textarea label="Descrição" optional {...f.bind("description")} />
        <div className="grid items-end gap-4 sm:grid-cols-2">
          <Input label="Ordem de exibição" type="number" {...f.bind("sort_order")} />
          <Switch checked={!!v.active} onChange={(x) => f.set("active", x)} label="Plano ativo" description="Disponível para novas assinaturas" />
        </div>
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- Financeiro

export function AdminFinance() {
  const [tab, setTab] = useState<"payments" | "events">("payments");
  const [status, setStatus] = useState("");
  const [sum, setSum] = useState<number | null>(null);
  useEffect(() => {
    api.get<{ approved_sum_cents: number }>(`/admin/payments?limit=1${status ? `&status=${status}` : ""}`).then((r) => setSum(r.approved_sum_cents)).catch(() => setSum(null));
  }, [status]);
  return (
    <>
      <PageHeader title="Financeiro" description="Pagamentos confirmados pelo backend via webhook assinado e consulta à API do Mercado Pago."
        actions={sum !== null ? <div className="rounded-xl border border-line bg-surface px-4 py-2 text-right shadow-xs"><p className="text-[12px] text-fg-3">Total aprovado</p><p className="text-lg font-bold tabular text-fg">{brl(sum)}</p></div> : null} />
      <Tabs className="mb-5" value={tab} onChange={setTab} items={[{ value: "payments", label: "Pagamentos" }, { value: "events", label: "Eventos do Mercado Pago" }]} />
      {tab === "payments" ? (
        <DataTable<{ id: string; kind: string; status: string; status_detail: string | null; amount_cents: number; provider_payment_id: string; paid_at: string | null; created_at: string; customer_email: string | null }>
          path={`/admin/payments${status ? `?status=${status}` : ""}`} exportHref="/api/admin/export/payments" caption="Pagamentos"
          empty={{ title: "Nenhum pagamento registrado", icon: <Receipt className="h-5 w-5" /> }}
          filters={<FilterSelect label="Status" value={status} onChange={setStatus} options={[["", "Todos os status"], ...Object.entries({ APPROVED: "Aprovados", PENDING: "Pendentes", IN_PROCESS: "Em análise", REJECTED: "Recusados", REFUNDED: "Estornados", CHARGED_BACK: "Contestados" })]} />}
          columns={[
            { key: "amount_cents", label: "Valor", primary: true, align: "right", sortValue: (r) => r.amount_cents, render: (r) => <span className="font-semibold tabular">{brl(r.amount_cents)}</span> },
            { key: "customer_email", label: "Cliente", render: (r) => r.customer_email ?? "—" },
            { key: "kind", label: "Tipo", render: (r) => label("payKind", r.kind) },
            { key: "status", label: "Status", render: (r) => <span><StatusBadge status={r.status}>{label("payStatus", r.status)}</StatusBadge>{r.status_detail && r.status !== "APPROVED" && <span className="mt-0.5 block text-[12px] text-fg-3">{r.status_detail}</span>}</span> },
            { key: "date", label: "Data", sortValue: (r) => r.paid_at ?? r.created_at, render: (r) => <span className="text-fg-2">{dt(r.paid_at ?? r.created_at)}</span> },
            { key: "provider_payment_id", label: "ID Mercado Pago", hideOnMobile: true, render: (r) => <span className="font-mono text-[12px] text-fg-3">{r.provider_payment_id}</span> },
          ]}
        />
      ) : (
        <DataTable<{ id: string; topic: string; action: string | null; resource_id: string; signature_valid: boolean; status: string; attempts: number; process_error: string | null; received_at: string }>
          path="/admin/payment-events" caption="Eventos de pagamento" empty={{ title: "Nenhum webhook recebido ainda" }}
          columns={[
            { key: "received_at", label: "Recebido", primary: true, render: (r) => <span className="font-medium">{dt(r.received_at)}</span> },
            { key: "topic", label: "Tópico", render: (r) => <span className="font-mono text-[12.5px]">{r.topic}{r.action ? ` · ${r.action}` : ""}</span> },
            { key: "resource_id", label: "Recurso", hideOnMobile: true, render: (r) => <span className="font-mono text-[12.5px] text-fg-3">{r.resource_id}</span> },
            { key: "signature_valid", label: "Assinatura", render: (r) => r.signature_valid ? <Badge tone="success" icon={<Check />}>Válida</Badge> : <Badge tone="danger" icon={<X />}>Inválida</Badge> },
            { key: "status", label: "Processamento", render: (r) => <span><StatusBadge status={r.status}>{({ PROCESSED: "Processado", IGNORED: "Ignorado", FAILED: "Falhou", RECEIVED: "Na fila" } as Record<string, string>)[r.status] ?? r.status}</StatusBadge><span className="ml-1.5 text-[12px] text-fg-3">{r.attempts}×</span>{r.process_error && <span className="mt-0.5 block max-w-xs truncate text-[12px] text-danger" title={r.process_error}>{r.process_error}</span>}</span> },
          ]}
        />
      )}
    </>
  );
}

// ---------------------------------------------------------------- Parceiros

type PartnerRow = { id: string; name: string; legal_name: string | null; document: string | null; kind: string; email: string | null; phone: string | null; city: string | null; state: string | null;
  referral_code: string; commission_setup_percent: number; commission_recurring_percent: number; commission_recurring_months: number; status: string; customers: number; tags_available: number; tags_active: number };
const KIND: Record<string, string> = { CLINIC: "Clínica veterinária", HOSPITAL: "Hospital veterinário", PETSHOP: "Pet shop", REPRESENTATIVE: "Representante comercial" };

export function AdminPartners() {
  const [sp, setSp] = useSearchParams();
  const toast = useToast();
  const [edit, setEdit] = useState<PartnerRow | "new" | null>(sp.get("acao") === "novo" ? "new" : null);
  const [userFor, setUserFor] = useState<PartnerRow | null>(null);
  const [key, setKey] = useState(0);
  const close = () => { setEdit(null); if (sp.get("acao")) { sp.delete("acao"); setSp(sp, { replace: true }); } };
  return (
    <>
      <PageHeader title="Parceiros" description="Clínicas, hospitais, pet shops e representantes — cada um com estoque, clientes e regra de comissão próprios."
        actions={<Button icon={<Store className="h-4 w-4" />} onClick={() => setEdit("new")}>Novo parceiro</Button>} />
      <DataTable<PartnerRow>
        path="/admin/partners" reloadKey={key} searchPlaceholder="Nome, código ou cidade" exportHref="/api/admin/export/partners" caption="Parceiros"
        empty={{ title: "Nenhum parceiro cadastrado", icon: <Store className="h-5 w-5" />, action: <Button size="sm" onClick={() => setEdit("new")}>Cadastrar parceiro</Button> }}
        onRowClick={setEdit}
        columns={[
          { key: "name", label: "Parceiro", primary: true, sortValue: (r) => r.name.toLowerCase(), render: (r) => <span><span className="block font-medium">{r.name}</span><span className="text-[12.5px] text-fg-3">{KIND[r.kind]}{r.city ? ` · ${r.city}/${r.state ?? ""}` : ""}</span></span> },
          { key: "referral_code", label: "Código", render: (r) => <span className="font-mono text-[13px]">{r.referral_code}</span> },
          { key: "commission", label: "Comissão", hideOnMobile: true, render: (r) => <span className="text-[13px] text-fg-2">{r.commission_setup_percent}% adesão<br />{r.commission_recurring_months ? `${r.commission_recurring_percent}% × ${r.commission_recurring_months} meses` : "sem recorrente"}</span> },
          { key: "customers", label: "Clientes", align: "right", sortValue: (r) => r.customers },
          { key: "tags", label: "Estoque / ativas", align: "right", sortValue: (r) => r.tags_active, render: (r) => <span className="tabular">{r.tags_available} / {r.tags_active}</span> },
          { key: "status", label: "Status", render: (r) => <StatusBadge status={r.status === "ACTIVE" ? "ACTIVE" : r.status}>{({ ACTIVE: "Ativo", SUSPENDED: "Suspenso", INACTIVE: "Inativo" } as Record<string, string>)[r.status]}</StatusBadge> },
        ]}
        rowActions={(r) => [
          { label: "Editar parceiro", icon: <Pencil />, onSelect: () => setEdit(r) },
          { label: "Convidar usuário", icon: <UserPlus />, onSelect: () => setUserFor(r) },
        ]}
      />
      {edit && <PartnerModal partner={edit === "new" ? null : edit} onClose={close} onDone={(m) => { close(); setKey((k) => k + 1); toast.success(m); }} />}
      {userFor && <PartnerUserModal partner={userFor} onClose={() => setUserFor(null)} onDone={() => { setUserFor(null); toast.success("Convite enviado por e-mail"); }} />}
    </>
  );
}

function PartnerModal({ partner, onClose, onDone }: { partner: PartnerRow | null; onClose: () => void; onDone: (msg: string) => void }) {
  const p = partner;
  const f = useForm({
    name: p?.name ?? "", legal_name: p?.legal_name ?? "", document: p?.document ?? "", kind: p?.kind ?? "CLINIC", email: p?.email ?? "", phone: p?.phone ?? "",
    city: p?.city ?? "", state: p?.state ?? "", referral_code: p?.referral_code ?? "", commission_setup_percent: String(p?.commission_setup_percent ?? 30),
    commission_recurring_percent: String(p?.commission_recurring_percent ?? 0), commission_recurring_months: String(p?.commission_recurring_months ?? 0), status: p?.status ?? "ACTIVE",
  });
  const submit = () => f.submit(async () => {
    const v = f.values;
    const n = (s: string) => (s.trim() ? s.trim() : null);
    const body = { ...v, legal_name: n(v.legal_name), document: n(v.document), phone: n(v.phone), city: n(v.city), state: n(v.state),
      commission_setup_percent: Number(v.commission_setup_percent), commission_recurring_percent: Number(v.commission_recurring_percent), commission_recurring_months: Number(v.commission_recurring_months) };
    if (p) await api.put(`/admin/partners/${p.id}`, body);
    else await api.post("/admin/partners", body);
    onDone(p ? "Parceiro atualizado" : "Parceiro cadastrado");
  });
  return (
    <Modal open onClose={onClose} size="lg" title={p ? p.name : "Novo parceiro"} description={p ? `Código de indicação ${p.referral_code}` : "O parceiro recebe um código de indicação exclusivo para rastrear a origem das vendas."}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={submit}>{p ? "Salvar alterações" : "Cadastrar parceiro"}</Button></>}>
      <div className="space-y-5">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Nome fantasia" required {...f.bind("name")} />
          <Select label="Tipo" options={Object.entries(KIND)} {...f.bind("kind")} />
          <Input label="Razão social" optional {...f.bind("legal_name")} />
          <Input label="CNPJ/CPF" optional {...f.bind("document")} />
          <Input label="E-mail" type="email" required {...f.bind("email")} />
          <Input label="Telefone" type="tel" optional {...f.bind("phone")} />
          <Input label="Cidade" optional {...f.bind("city")} />
          <Input label="UF" maxLength={2} optional {...f.bind("state")} />
          <Input label="Código de indicação" hint="Vazio = gerado automaticamente" {...f.bind("referral_code")} />
          <Select label="Status" options={[["ACTIVE", "Ativo"], ["SUSPENDED", "Suspenso"], ["INACTIVE", "Inativo"]]} {...f.bind("status")} />
        </div>
        <fieldset className="rounded-xl border border-line bg-surface-2 p-4">
          <legend className="px-1 text-[13px] font-semibold text-fg">Regra de comissão</legend>
          <div className="grid gap-4 sm:grid-cols-3">
            <Input label="% sobre a adesão" type="number" step="0.01" {...f.bind("commission_setup_percent")} />
            <Input label="% sobre mensalidades" type="number" step="0.01" {...f.bind("commission_recurring_percent")} />
            <Input label="Durante (meses)" type="number" hint="0 = sem recorrente" {...f.bind("commission_recurring_months")} />
          </div>
        </fieldset>
      </div>
    </Modal>
  );
}

function PartnerUserModal({ partner, onClose, onDone }: { partner: PartnerRow; onClose: () => void; onDone: () => void }) {
  const f = useForm({ name: "", email: "", role: "PARTNER_ADMIN" });
  return (
    <Modal open onClose={onClose} title={`Convidar usuário — ${partner.name}`} description="A pessoa recebe um e-mail para definir a própria senha."
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={() => f.submit(async () => { await api.post(`/admin/partners/${partner.id}/users`, f.values); onDone(); })}>Enviar convite</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="Nome" required {...f.bind("name")} />
        <Input label="E-mail" type="email" required {...f.bind("email")} />
        <Select label="Papel" options={[["PARTNER_ADMIN", "Administrador do parceiro"], ["PARTNER_OPERATOR", "Operador (atendimento)"]]} {...f.bind("role")} />
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- Comissões

type CommRow = { id: string; period: string; status: string; rate_percent: number; amount_cents: number; created_at: string; paid_at: string | null; partner_name: string; kind: string; sale_cents: number };

export function AdminCommissions() {
  const toast = useToast();
  const confirm = useConfirm();
  const [status, setStatus] = useState("");
  const [period, setPeriod] = useState("");
  const [key, setKey] = useState(0);
  const set = async (ids: string[], s: string, msg: string) => {
    let ok = 0;
    for (const id of ids) { try { await api.post(`/admin/commissions/${id}/status`, { status: s }); ok++; } catch { /* transição não permitida para este registro */ } }
    if (ok) toast.success(msg, ids.length > 1 ? `${ok} de ${ids.length} atualizada(s)` : undefined);
    else toast.error("Nenhuma comissão pôde ser atualizada", "Verifique o status atual.");
    setKey((k) => k + 1);
  };
  return (
    <>
      <PageHeader title="Comissões" description={<>Geradas automaticamente quando o Mercado Pago confirma uma venda de origem de parceiro. Estornos cancelam a comissão. O pagamento ao parceiro é feito pelo fechamento mensal em <a className="font-semibold text-secondary underline dark:text-peach" href="/admin/repasses">Repasses</a>.</>} />
      <DataTable<CommRow>
        path={`/admin/commissions?x=1${status ? `&status=${status}` : ""}${period ? `&period=${period}` : ""}`} reloadKey={key} exportHref="/api/admin/export/commissions" caption="Comissões"
        empty={{ title: "Nenhuma comissão no filtro", icon: <Wallet className="h-5 w-5" /> }}
        selectable bulkActions={(rows, clear) => <>
          <Button size="sm" variant="outline" onClick={() => { set(rows.map((r) => r.id), "APPROVED", "Comissões aprovadas"); clear(); }}>Aprovar</Button>
          <Button size="sm" variant="outline" onClick={() => { set(rows.map((r) => r.id), "PAID", "Comissões marcadas como pagas"); clear(); }}>Marcar como pagas</Button>
        </>}
        filters={<>
          <FilterSelect label="Status" value={status} onChange={setStatus} options={[["", "Todos os status"], ["PENDING", "Pendentes"], ["APPROVED", "Aprovadas"], ["PAID", "Pagas"], ["CANCELLED", "Canceladas"]]} />
          <Input aria-label="Mês de referência" type="month" value={period} onChange={(e) => setPeriod(e.target.value)} wrapperClassName="w-44" />
        </>}
        columns={[
          { key: "partner_name", label: "Parceiro", primary: true, sortValue: (r) => r.partner_name, render: (r) => <span><span className="block font-medium">{r.partner_name}</span><span className="text-[12.5px] text-fg-3">Ref. {r.period}</span></span> },
          { key: "kind", label: "Venda", render: (r) => <span>{label("payKind", r.kind)} <span className="text-fg-3">· {brl(r.sale_cents)}</span></span> },
          { key: "amount_cents", label: "Comissão", align: "right", sortValue: (r) => r.amount_cents, render: (r) => <span><b className="tabular">{brl(r.amount_cents)}</b><span className="block text-[12px] text-fg-3">{r.rate_percent}%</span></span> },
          { key: "status", label: "Status", render: (r) => <StatusBadge status={r.status}>{label("commission", r.status)}</StatusBadge> },
        ]}
        rowActions={(r) => [
          { label: "Aprovar", icon: <Check />, disabled: r.status !== "PENDING", onSelect: () => set([r.id], "APPROVED", "Comissão aprovada") },
          { label: "Marcar como paga", icon: <Wallet />, disabled: r.status !== "APPROVED", onSelect: () => set([r.id], "PAID", "Comissão marcada como paga") },
          "separator",
          { label: "Cancelar comissão", icon: <X />, danger: true, disabled: !["PENDING", "APPROVED"].includes(r.status), onSelect: async () => { if (await confirm({ title: "Cancelar comissão?", description: `${brl(r.amount_cents)} de ${r.partner_name}. Esta ação não pode ser desfeita.`, confirmLabel: "Cancelar comissão", danger: true })) set([r.id], "CANCELLED", "Comissão cancelada"); } },
        ]}
      />
    </>
  );
}

// ---------------------------------------------------------------- Notificações, auditoria, configurações

export function AdminNotifications() {
  const toast = useToast();
  const [status, setStatus] = useState("");
  const [key, setKey] = useState(0);
  return (
    <>
      <PageHeader title="Notificações" description="Fila de envio com tentativas automáticas, idempotência e registro de cada entrega." />
      <DataTable<{ id: string; channel: string; template: string; status: string; attempts: number; last_error: string | null; created_at: string; sent_at: string | null }>
        path={`/admin/notifications${status ? `?status=${status}` : ""}`} reloadKey={key} caption="Notificações"
        empty={{ title: "Nenhuma notificação", icon: <Bell className="h-5 w-5" /> }}
        filters={<FilterSelect label="Status" value={status} onChange={setStatus} options={[["", "Todos os status"], ["PENDING", "Na fila"], ["SENT", "Enviadas"], ["FAILED", "Com falha"], ["CANCELLED", "Canceladas"]]} />}
        columns={[
          { key: "template", label: "Evento", primary: true, render: (r) => <span><span className="block font-medium">{label("template", r.template)}</span><span className="text-[12.5px] text-fg-3">{dt(r.created_at)}</span></span> },
          { key: "channel", label: "Canal", render: (r) => r.channel === "EMAIL" ? "E-mail" : r.channel === "WHATSAPP" ? "WhatsApp" : r.channel },
          { key: "status", label: "Status", render: (r) => <span><StatusBadge status={r.status}>{label("notif", r.status)}</StatusBadge><span className="ml-1.5 text-[12px] text-fg-3">{r.attempts}×</span>{r.last_error && <span className="mt-0.5 block max-w-xs truncate text-[12px] text-danger" title={r.last_error}>{r.last_error}</span>}</span> },
          { key: "sent_at", label: "Entregue", hideOnMobile: true, render: (r) => <span className="text-fg-2">{dt(r.sent_at)}</span> },
        ]}
        rowActions={(r) => [{ label: "Reenviar", icon: <RotateCcw />, disabled: r.status !== "FAILED", onSelect: async () => { await api.post(`/admin/notifications/${r.id}/retry`); toast.success("Notificação reenfileirada"); setKey((k) => k + 1); } }]}
      />
    </>
  );
}

export function AdminAudit() {
  const [detail, setDetail] = useState<{ action: string; metadata: unknown } | null>(null);
  return (
    <>
      <PageHeader title="Auditoria" description="Registro imutável das ações sensíveis na plataforma." />
      <DataTable<{ id: number; created_at: string; action: string; entity_type: string; entity_id: string | null; actor_role: string | null; actor_email: string | null; metadata: unknown }>
        path="/admin/audit" searchPlaceholder="Ação, entidade ou ID" caption="Auditoria" empty={{ title: "Nenhum registro", icon: <FileClock className="h-5 w-5" /> }}
        onRowClick={(r) => setDetail(r)}
        columns={[
          { key: "action", label: "Ação", primary: true, render: (r) => <span><span className="block font-mono text-[13px]">{r.action}</span><span className="text-[12.5px] text-fg-3">{dt(r.created_at)}</span></span> },
          { key: "entity", label: "Entidade", render: (r) => <span className="text-[13px]">{r.entity_type} <span className="font-mono text-fg-3">{r.entity_id?.slice(0, 8)}</span></span> },
          { key: "actor", label: "Autor", render: (r) => r.actor_email ? <span><span className="block text-[13px]">{r.actor_email}</span><span className="text-[12px] text-fg-3">{label("role", r.actor_role)}</span></span> : <span className="text-fg-3">Sistema</span> },
        ]}
      />
      <Modal open={!!detail} onClose={() => setDetail(null)} title={detail?.action ?? ""} description="Metadados do registro">
        <pre className="overflow-x-auto rounded-lg bg-sunken p-3 text-[12.5px] text-fg-2">{JSON.stringify(detail?.metadata, null, 2)}</pre>
      </Modal>
    </>
  );
}

export function AdminSettings() {
  const { me } = useAuth();
  const toast = useToast();
  const s = useFetch<{ items: { key: string; value: Record<string, unknown>; updated_at: string }[]; integrations: Record<string, boolean | string> }>("/admin/settings");
  if (s.error) return <ErrorState message={s.error} onRetry={s.reload} />;
  if (!s.data) return <LoadingState variant="page" />;
  const get = (k: string) => s.data!.items.find((i) => i.key === k)?.value ?? {};
  const editable = can(me, "admin.settings");
  const save = async (key: string, value: Record<string, unknown>) => {
    try { await api.put(`/admin/settings/${key}`, value); toast.success("Configuração salva"); s.reload(); } catch (e) { toast.error("Não foi possível salvar", (e as Error).message); }
  };
  const ret = get("retention") as Record<string, number>;
  const bill = get("billing") as Record<string, boolean>;
  const rem = get("reminders") as Record<string, boolean>;
  const integ = s.data.integrations;
  return (
    <>
      <PageHeader title="Configurações" description="Integrações, privacidade e regras de alerta." />
      {!editable && <Alert tone="warning" className="mb-6">Somente super administradores alteram configurações.</Alert>}
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader title="Integrações" description="Credenciais ficam apenas nas variáveis de ambiente do servidor." />
          <ul className="divide-y divide-line">
            {[["mercadopago", "Mercado Pago", "Assinaturas e adesão"], ["email_smtp", "E-mail transacional", "Alertas e segurança"], ["whatsapp", "WhatsApp Business", "Alertas opcionais com opt-in"]].map(([k, l, desc]) => (
              <li key={k} className="flex items-center justify-between gap-3 py-3">
                <span><span className="block text-sm font-medium text-fg">{l}</span><span className="text-[12.5px] text-fg-3">{desc}</span></span>
                {integ[k] ? <Badge tone="success" icon={<CheckCircle2 />}>Configurado</Badge> : <Badge tone="warning">Não configurado</Badge>}
              </li>
            ))}
            <li className="flex items-center justify-between gap-3 py-3"><span className="text-sm font-medium text-fg">Armazenamento de fotos</span><Badge tone="info">{String(integ.storage)}</Badge></li>
          </ul>
        </Card>
        <RetentionCard key={JSON.stringify(ret)} value={ret} disabled={!editable} onSave={(v) => save("retention", v)} />
        <Card>
          <CardHeader title="Lembretes por e-mail" />
          <Switch disabled={!editable} checked={!!rem.subscribe_daily} onChange={(v) => save("reminders", { subscribe_daily: v })}
            label="Convite diário para assinar" description="Um e-mail por dia, a partir das 9h, para clientes com e-mail confirmado e sem assinatura. Não vai para quem está no mês grátis nem para quem pediu para parar. O aviso de fim do mês grátis (3 dias antes) é enviado sempre." />
        </Card>
        <Card>
          <CardHeader title="Alertas e assinatura" />
          <Switch disabled={!editable} checked={!!bill.require_subscription_for_alerts} onChange={(v) => save("billing", { require_subscription_for_alerts: v })}
            label="Alertas somente para assinantes" description="Leituras e localizações só geram notificações para tutores com assinatura ativa. A página pública da tag continua funcionando sempre, para não prejudicar o resgate." />
        </Card>
      </div>
    </>
  );
}

function RetentionCard({ value, disabled, onSave }: { value: Record<string, number>; disabled: boolean; onSave: (v: Record<string, number>) => void }) {
  const [v, setV] = useState({ location_days: String(value.location_days ?? 365), scan_ip_hash_days: String(value.scan_ip_hash_days ?? 90), notification_log_days: String(value.notification_log_days ?? 365) });
  return (
    <Card>
      <CardHeader title="Retenção de dados (LGPD)" description="Aplicada automaticamente a cada 6 horas." />
      <div className="space-y-4">
        <Input label="Localizações" type="number" disabled={disabled} hint="dias" value={v.location_days} onChange={(e) => setV({ ...v, location_days: e.target.value })} />
        <Input label="Hash de IP das leituras" type="number" disabled={disabled} hint="dias" value={v.scan_ip_hash_days} onChange={(e) => setV({ ...v, scan_ip_hash_days: e.target.value })} />
        <Input label="Histórico de notificações" type="number" disabled={disabled} hint="dias" value={v.notification_log_days} onChange={(e) => setV({ ...v, notification_log_days: e.target.value })} />
        <Button disabled={disabled} onClick={() => onSave({ location_days: Number(v.location_days), scan_ip_hash_days: Number(v.scan_ip_hash_days), notification_log_days: Number(v.notification_log_days) })}>Salvar retenção</Button>
      </div>
    </Card>
  );
}

