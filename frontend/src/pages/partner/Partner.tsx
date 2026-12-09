import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Boxes, CreditCard, Nfc, TrendingUp, UserMinus, UserPlus, Wallet } from "lucide-react";
import { api } from "../../lib/api";
import { FunnelView } from "../../components/Funnel";
import { useFetch } from "../../lib/hooks";
import { ago, brl, d, dt, label } from "../../lib/format";
import { can, useAuth } from "../../lib/auth";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, ChartCard, DataTable, EmptyState, ErrorState, Input, Legend, LoadingState, Modal, PageHeader, Select, StatCard, StatusBadge,
  TimeChart, useConfirm, useForm, useToast, fmtBRL,
} from "../../ds";
import { SaleCustomerDetail, SaleCustomerList } from "../../components/SaleFlow";

type Dash = {
  partner_name: string; referral_code: string; customers: number; pets: number; tags_available: number; tags_active: number;
  subscriptions_active: number; sales_month_cents: number; commissions_open_cents: number;
  daily: { day: string; activations: number; customers: number; sales_cents: number }[];
  recent_activations: { display_code: string; activated_at: string; pet_name: string | null; owner_name: string }[];
};

export function PartnerDashboard() {
  const nav = useNavigate();
  const dash = useFetch<Dash>("/partner/dashboard");
  if (dash.error) return <ErrorState message={dash.error} onRetry={dash.reload} />;
  if (!dash.data) return <LoadingState variant="page" />;
  const x = dash.data;
  const activations30 = x.daily.reduce((a, b) => a + b.activations, 0);
  const customers30 = x.daily.reduce((a, b) => a + b.customers, 0);
  const lowStock = x.tags_available < 5;
  return (
    <div className="space-y-6">
      <PageHeader eyebrow="Painel do parceiro" title={x.partner_name} description="Vendas, ativações e estoque da sua unidade."
        actions={<>
          <Button variant="outline" icon={<Nfc className="h-4 w-4" />} onClick={() => nav("/parceiro/clientes")}>Ativar tag</Button>
          <Button icon={<UserPlus className="h-4 w-4" />} onClick={() => nav("/parceiro/clientes?novo=1")}>Nova venda</Button>
        </>} />

      <section aria-label="Resultados" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard emphasis label="Vendas no mês" value={fmtBRL(x.sales_month_cents)} hint="Pagamentos confirmados pelo Mercado Pago" icon={<TrendingUp />} to="/parceiro/vendas" />
        <StatCard label="Comissões a receber" value={fmtBRL(x.commissions_open_cents)} hint="Pendentes e aprovadas" icon={<Wallet />} to="/parceiro/vendas" />
        <StatCard label="Ativações (30 dias)" value={activations30} hint={`${x.tags_active} tags ativas no total`} icon={<Nfc />} to="/parceiro/tags" />
        <StatCard label="Tags em estoque" value={x.tags_available} icon={<Boxes />} to="/parceiro/tags"
          hint={lowStock ? undefined : "Disponíveis para venda"} delta={lowStock ? <Badge tone="warning">Estoque baixo — solicite reposição</Badge> : undefined} />
      </section>

      <div className="grid gap-4 xl:grid-cols-3">
        <ChartCard className="xl:col-span-2" title="Ativações e vendas" description="Últimos 30 dias" empty={!activations30 && !x.daily.some((d) => d.sales_cents)}
          emptyText="As ativações aparecem aqui assim que a primeira tag do seu estoque for vinculada a um animal."
          legend={<Legend items={[{ label: "Ativações", color: "var(--chart-1)", value: activations30 }, { label: "Novos clientes", color: "var(--chart-4)", value: customers30 }]} />}>
          <TimeChart data={x.daily} x="day" kind="bar" series={[{ key: "activations", label: "Ativações", color: "var(--chart-1)" }, { key: "customers", label: "Novos clientes", color: "var(--chart-4)" }]} />
        </ChartCard>
        <Card>
          <CardHeader title="Venda no balcão" description="Cadastre o tutor, o animal e ative uma tag do seu estoque. O tutor recebe um e-mail para definir a senha." />
          <Link to="/parceiro/clientes?novo=1"><Button block icon={<UserPlus className="h-4 w-4" />}>Nova venda</Button></Link>
          <p className="mt-3 text-[12.5px] text-fg-3">Código da unidade: <span className="font-mono font-semibold text-fg-2">{x.referral_code}</span></p>
          <div className="mt-5 grid grid-cols-3 gap-2 border-t border-line pt-4 text-center">
            {[["Clientes", x.customers], ["Animais", x.pets], ["Assinantes", x.subscriptions_active]].map(([l, v]) => (
              <div key={l as string}><p className="text-lg font-bold tabular text-fg">{v}</p><p className="text-[12px] text-fg-3">{l}</p></div>
            ))}
          </div>
        </Card>
      </div>

      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Últimas ativações" action={<Link to="/parceiro/tags" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Ver estoque</Link>} /></div>
        {x.recent_activations.length === 0 ? (
          <EmptyState compact icon={<Nfc className="h-5 w-5" />} title="Nenhuma ativação ainda" action={<Button size="sm" onClick={() => nav("/parceiro/clientes?novo=1")}>Cadastrar primeiro cliente</Button>}>Cadastre o tutor, o animal e ative uma tag do seu estoque no balcão.</EmptyState>
        ) : (
          <ul className="divide-y divide-line">
            {x.recent_activations.map((a) => (
              <li key={a.display_code} className="flex items-center gap-3 px-5 py-3 sm:px-6">
                <Avatar name={a.pet_name ?? "?"} size={34} square />
                <span className="min-w-0 flex-1"><span className="block truncate text-sm font-medium text-fg">{a.pet_name} <span className="font-normal text-fg-3">· {a.owner_name}</span></span><span className="font-mono text-[12px] text-fg-3">{a.display_code}</span></span>
                <span className="text-[12.5px] text-fg-3">{ago(a.activated_at)}</span>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <section aria-labelledby="funil-parceiro">
        <h2 id="funil-parceiro" className="mb-3 type-h2 text-fg">Funil e cancelamentos</h2>
        <FunnelView path="/partner/funnel" />
      </section>
    </div>
  );
}

export function PartnerCustomers() {
  return <SaleCustomerList channel="partner" title="Clientes" description="Tutores atendidos pela sua unidade. Clique para cadastrar animais e ativar tags." />;
}

export function PartnerCustomerDetail() {
  return <SaleCustomerDetail channel="partner" />;
}

type PTag = { id: string; serial: number; display_code: string; status: string; activated_at: string | null; pet_name: string | null; owner_name: string | null };

export function PartnerTags() {
  const [status, setStatus] = useState("");
  return (
    <>
      <PageHeader title="Estoque de tags" description="Tags enviadas para a sua unidade. Tags disponíveis podem ser ativadas no balcão." />
      <DataTable<PTag>
        path={`/partner/tags${status ? `?status=${status}` : ""}`} caption="Estoque de tags" empty={{ title: "Nenhuma tag no filtro", icon: <Boxes className="h-5 w-5" /> }}
        filters={<Select aria-label="Situação" value={status} onChange={(e) => setStatus(e.target.value)} wrapperClassName="w-full sm:w-auto sm:min-w-[180px]" options={[["", "Todas as situações"], ["AVAILABLE", "Disponíveis"], ["ACTIVE", "Ativas"], ["BLOCKED", "Bloqueadas"]]} />}
        columns={[
          { key: "display_code", label: "Código", primary: true, sortValue: (r) => r.serial, render: (r) => <span><span className="block font-mono text-[13.5px] font-semibold">{r.display_code}</span><span className="text-[12px] text-fg-3">PG{String(r.serial).padStart(7, "0")}</span></span> },
          { key: "status", label: "Situação", render: (r) => <StatusBadge status={r.status}>{label("tagStatus", r.status)}</StatusBadge> },
          { key: "pet", label: "Animal / tutor", render: (r) => r.pet_name ? `${r.pet_name} · ${r.owner_name}` : <span className="text-fg-3">—</span> },
          { key: "activated_at", label: "Ativada em", hideOnMobile: true, sortValue: (r) => r.activated_at ?? "", render: (r) => <span className="text-fg-2">{d(r.activated_at)}</span> },
        ]}
      />
    </>
  );
}

export function PartnerSales() {
  const comm = useFetch<{ items: { period: string; status: string; sales: number; amount_cents: number }[] }>("/partner/commissions");
  const byPeriod = Object.entries((comm.data?.items ?? []).reduce<Record<string, { total: number; paid: number; open: number; sales: number }>>((acc, c) => {
    const p = (acc[c.period] ??= { total: 0, paid: 0, open: 0, sales: 0 });
    if (c.status !== "CANCELLED") { p.total += c.amount_cents; p.sales += c.sales; }
    if (c.status === "PAID") p.paid += c.amount_cents;
    if (c.status === "PENDING" || c.status === "APPROVED") p.open += c.amount_cents;
    return acc;
  }, {})).slice(0, 6);
  return (
    <>
      <PageHeader title="Vendas e comissões" description="Vendas aparecem quando o Mercado Pago confirma o pagamento. Estornos cancelam a comissão correspondente." />
      <section aria-label="Comissões por mês" className="mb-6">
        {!comm.data ? <LoadingState variant="cards" rows={3} /> : byPeriod.length === 0 ? null : (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {byPeriod.map(([period, v]) => (
              <Card key={period}>
                <p className="type-label text-fg-3">{new Date(period + "-15").toLocaleDateString("pt-BR", { month: "long", year: "numeric" })}</p>
                <p className="mt-2 type-metric text-fg">{brl(v.total)}</p>
                <p className="mt-1 text-[12.5px] text-fg-3">{v.sales} venda(s) comissionada(s)</p>
                <div className="mt-4 flex gap-2"><Badge tone="success">Pago {brl(v.paid)}</Badge>{v.open > 0 && <Badge tone="warning">A receber {brl(v.open)}</Badge>}</div>
              </Card>
            ))}
          </div>
        )}
      </section>
      <DataTable<{ id: string; kind: string; amount_cents: number; created_at: string; customer_name: string | null; commission_cents: number | null; commission_status: string | null }>
        path="/partner/sales" caption="Vendas" empty={{ title: "Nenhuma venda confirmada ainda", icon: <CreditCard className="h-5 w-5" /> }}
        columns={[
          { key: "customer_name", label: "Cliente", primary: true, render: (r) => <span><span className="block font-medium">{r.customer_name ?? "—"}</span><span className="text-[12.5px] text-fg-3">{dt(r.created_at)}</span></span> },
          { key: "kind", label: "Tipo", render: (r) => label("payKind", r.kind) },
          { key: "amount_cents", label: "Valor", align: "right", sortValue: (r) => r.amount_cents, render: (r) => <span className="tabular">{brl(r.amount_cents)}</span> },
          { key: "commission", label: "Comissão", render: (r) => r.commission_cents !== null ? <span className="flex flex-wrap items-center gap-1.5"><b className="tabular">{brl(r.commission_cents)}</b><StatusBadge status={r.commission_status!}>{label("commission", r.commission_status)}</StatusBadge></span> : <span className="text-fg-3">—</span> },
        ]}
      />
    </>
  );
}

export function PartnerTeam() {
  const { me } = useAuth();
  const toast = useToast();
  const confirm = useConfirm();
  const team = useFetch<{ items: { id: string; name: string; email: string; role: string; status: string; created_at: string }[] }>("/partner/users");
  const f = useForm({ name: "", email: "", role: "PARTNER_OPERATOR" });
  const [open, setOpen] = useState(false);
  if (!can(me, "partner.users")) return <Alert tone="info">Somente o administrador da unidade gerencia a equipe.</Alert>;
  return (
    <>
      <PageHeader title="Equipe" description="Pessoas da sua unidade com acesso ao painel." actions={<Button icon={<UserPlus className="h-4 w-4" />} onClick={() => setOpen(true)}>Convidar pessoa</Button>} />
      <Card padded={false}>
        {team.error ? <ErrorState compact message={team.error} onRetry={team.reload} /> : !team.data ? <div className="p-6"><LoadingState rows={3} /></div> : (
          <ul className="divide-y divide-line">
            {team.data.items.map((u) => (
              <li key={u.id} className="flex flex-wrap items-center gap-3 px-5 py-3.5 sm:px-6">
                <Avatar name={u.name} />
                <span className="min-w-0 flex-1"><span className="block font-medium text-fg">{u.name}{u.id === me?.id && <span className="ml-1.5 text-[12px] font-normal text-fg-3">(você)</span>}</span><span className="text-[12.5px] text-fg-3">{u.email}</span></span>
                <Badge tone="accent">{label("role", u.role)}</Badge>
                {u.status !== "ACTIVE" ? <Badge>Desativado</Badge> : u.id !== me?.id && (
                  <Button size="sm" variant="ghost" className="text-danger" icon={<UserMinus className="h-3.5 w-3.5" />} onClick={async () => {
                    if (await confirm({ title: `Remover acesso de ${u.name}?`, description: "A pessoa perde o acesso imediatamente.", confirmLabel: "Remover acesso", danger: true })) {
                      await api.del(`/partner/users/${u.id}`); toast.success("Acesso removido"); team.reload();
                    }
                  }}>Remover</Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Modal open={open} onClose={() => setOpen(false)} title="Convidar pessoa" description="Ela recebe um e-mail para definir a senha."
        footer={<><Button variant="outline" onClick={() => setOpen(false)}>Cancelar</Button><Button loading={f.busy} onClick={() => f.submit(async () => { await api.post("/partner/users", f.values); setOpen(false); f.setValues({ name: "", email: "", role: "PARTNER_OPERATOR" }); toast.success("Convite enviado"); team.reload(); })}>Enviar convite</Button></>}>
        <div className="space-y-4">
          {f.error && <Alert tone="danger">{f.error}</Alert>}
          <Input label="Nome" required {...f.bind("name")} />
          <Input label="E-mail" type="email" required {...f.bind("email")} />
          <Select label="Papel" options={[["PARTNER_OPERATOR", "Operador — atendimento no balcão"], ["PARTNER_ADMIN", "Administrador — equipe e financeiro"]]} {...f.bind("role")} />
        </div>
      </Modal>
    </>
  );
}

