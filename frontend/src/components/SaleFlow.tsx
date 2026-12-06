// Fluxo de venda no balcão, usado pela venda direta (admin) e pelos parceiros:
// cadastrar o tutor → cadastrar o animal → ativar uma tag do estoque → o tutor define a senha.
import { useState, type ReactNode } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { Check, Circle, Mail, Nfc, PawPrint, Plus, ShieldCheck, UserPlus, Users } from "lucide-react";
import { api } from "../lib/api";
import { useFetch } from "../lib/hooks";
import { d, label, phoneBR } from "../lib/format";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, Checkbox, DataTable, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, StatusBadge, cx, useForm, useToast,
} from "../ds";
import { PetWizardForm } from "./PetForm";

export type SaleChannel = "admin" | "partner";

const CH = {
  admin: { api: "/admin", app: "/admin/vendas", stock: "estoque central", seller: "a equipe PETGPS" },
  partner: { api: "/partner", app: "/parceiro/clientes", stock: "estoque da sua unidade", seller: "a clínica" },
} as const;

type Customer = { id: string; name: string; email: string; phone: string | null; created_at: string; email_verified: boolean; pets: number; active_tags: number; subscription_status: string | null };

export function SaleCustomerList({ channel, title, description, extra }: { channel: SaleChannel; title: string; description: string; extra?: ReactNode }) {
  const c = CH[channel];
  const [sp, setSp] = useSearchParams();
  const nav = useNavigate();
  const toast = useToast();
  const open = sp.has("novo");
  const [key, setKey] = useState(0);
  const openNew = () => { sp.set("novo", "1"); setSp(sp); };
  const close = () => { sp.delete("novo"); setSp(sp, { replace: true }); };
  return (
    <>
      <PageHeader title={title} description={description}
        actions={<Button icon={<UserPlus className="h-4 w-4" />} onClick={openNew}>{channel === "admin" ? "Nova venda" : "Novo cliente"}</Button>} />
      {extra}
      <DataTable<Customer>
        path={`${c.api}/customers`} reloadKey={key} searchPlaceholder="Buscar por nome ou e-mail" caption="Clientes" onRowClick={(r) => nav(`${c.app}/${r.id}`)}
        empty={{ title: "Nenhum cliente ainda", description: "Cadastre o tutor no balcão: ele recebe um e-mail para definir a senha.", icon: <Users className="h-5 w-5" />, action: <Button size="sm" onClick={openNew}>Cadastrar cliente</Button> }}
        columns={[
          { key: "name", label: "Cliente", primary: true, sortValue: (r) => r.name.toLowerCase(), render: (r) => <span className="flex items-center gap-3"><Avatar name={r.name} size={32} /><span className="min-w-0"><span className="block truncate font-medium">{r.name}</span><span className="block truncate text-[12.5px] text-fg-3">{r.email}</span></span></span> },
          { key: "pets", label: "Animais", align: "right", sortValue: (r) => r.pets },
          { key: "active_tags", label: "Tags ativas", align: "right", hideOnMobile: true, sortValue: (r) => r.active_tags },
          { key: "email_verified", label: "Acesso", hideOnMobile: true, render: (r) => r.email_verified ? <Badge tone="success">Senha definida</Badge> : <Badge tone="warning">Convite enviado</Badge> },
          { key: "subscription_status", label: "Assinatura", render: (r) => r.subscription_status ? <StatusBadge status={r.subscription_status}>{label("subStatus", r.subscription_status)}</StatusBadge> : <span className="text-fg-3">Não assinou</span> },
          { key: "created_at", label: "Cadastro", hideOnMobile: true, sortValue: (r) => r.created_at, render: (r) => <span className="text-fg-2">{d(r.created_at)}</span> },
        ]}
      />
      <NewCustomerModal channel={channel} open={open} onClose={close}
        onDone={(id) => { close(); setKey((k) => k + 1); toast.success("Cliente cadastrado", "Convite enviado por e-mail."); nav(`${c.app}/${id}`); }} />
    </>
  );
}

function NewCustomerModal({ channel, open, onClose, onDone }: { channel: SaleChannel; open: boolean; onClose: () => void; onDone: (id: string) => void }) {
  const f = useForm({ name: "", email: "", phone: "", consent_declared: false });
  const submit = () => f.submit(async () => {
    const r = await api.post<{ id: string }>(`${CH[channel].api}/customers`, { ...f.values, phone: f.values.phone || null });
    f.setValues({ name: "", email: "", phone: "", consent_declared: false });
    onDone(r.id);
  });
  return (
    <Modal open={open} onClose={onClose} title="Cadastrar cliente" description={`O tutor recebe um e-mail para definir a própria senha e administrar tudo sem depender de ${CH[channel].seller}.`}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={submit}>Cadastrar e enviar convite</Button></>}>
      <form onSubmit={(e) => { e.preventDefault(); submit(); }} className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="Nome do tutor" required autoComplete="off" data-autofocus {...f.bind("name")} />
        <Input label="E-mail" type="email" required autoComplete="off" hint="É por ele que o tutor recebe o convite e entra no painel." {...f.bind("email")} />
        <Input label="Celular" type="tel" optional {...f.bind("phone")} />
        <Checkbox error={f.errors.consent_declared} checked={f.values.consent_declared} onChange={(e) => f.set("consent_declared", e.target.checked)}
          label="O tutor autorizou este cadastro" description="E foi informado sobre os Termos de Uso e a Política de Privacidade." />
      </form>
    </Modal>
  );
}

type Detail = {
  customer: { id: string; name: string; email: string; phone: string | null; email_verified: boolean };
  pets: { id: string; name: string; species: string; breed: string | null; active_codes: string | null }[];
  subscriptions: { status: string; plan_name: string; started_at: string | null; created_at: string }[];
};

export function SaleCustomerDetail({ channel }: { channel: SaleChannel }) {
  const c = CH[channel];
  const { id = "" } = useParams();
  const toast = useToast();
  const q = useFetch<Detail>(`${c.api}/customers/${id}`);
  const [newPet, setNewPet] = useState(false);
  const [activate, setActivate] = useState<{ id: string; name: string } | null>(null);
  const [resending, setResending] = useState(false);
  if (q.error) return <ErrorState message={q.error} onRetry={q.reload} />;
  if (!q.data) return <LoadingState variant="page" />;
  const { customer, pets, subscriptions } = q.data;
  const hasPet = pets.length > 0, hasTag = pets.some((p) => p.active_codes), subscribed = subscriptions.some((s) => s.status === "AUTHORIZED");
  const resend = async () => {
    setResending(true);
    try { await api.post(`${c.api}/customers/${id}/invite`); toast.success("Convite reenviado", `Novo link enviado para ${customer.email}.`); }
    catch (e) { toast.error("Não foi possível reenviar", (e as Error).message); }
    finally { setResending(false); }
  };
  const steps: { done: boolean; title: string; text: string; action?: ReactNode }[] = [
    { done: true, title: "Cliente cadastrado", text: "Conta criada e convite enviado por e-mail." },
    { done: hasPet, title: "Animal cadastrado", text: "Foto, contato e o que mostrar a quem encontrar.", action: !hasPet && <Button size="sm" onClick={() => setNewPet(true)}>Cadastrar</Button> },
    { done: hasTag, title: "Tag entregue e ativada", text: `Use uma tag do ${c.stock}.`, action: hasPet && !hasTag && <Button size="sm" variant="secondary" onClick={() => setActivate({ id: pets[0].id, name: pets[0].name })}>Ativar</Button> },
    { done: customer.email_verified, title: "Tutor acessou o painel", text: "Ele define a senha pelo link do e-mail.", action: !customer.email_verified && <Button size="sm" variant="outline" loading={resending} icon={<Mail className="h-3.5 w-3.5" />} onClick={resend}>Reenviar</Button> },
    { done: subscribed, title: "Assinatura ativa", text: "O tutor escolhe o plano e paga no Mercado Pago, pelo painel dele." },
  ];
  return (
    <>
      <PageHeader eyebrow={channel === "admin" ? "Venda direta" : "Cliente"} title={customer.name} description={`${customer.email}${customer.phone ? ` · ${phoneBR(customer.phone)}` : ""}`}
        actions={<Button icon={<Plus className="h-4 w-4" />} onClick={() => setNewPet(true)}>Cadastrar animal</Button>} />
      <div className="grid gap-4 lg:grid-cols-3">
        <Card padded={false} className="lg:col-span-2">
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Animais" description={`Ative uma tag do ${c.stock} para cada animal.`} /></div>
          {pets.length === 0 ? (
            <EmptyState compact icon={<PawPrint className="h-5 w-5" />} title="Nenhum animal cadastrado" action={<Button size="sm" onClick={() => setNewPet(true)}>Cadastrar animal</Button>} />
          ) : (
            <ul className="divide-y divide-line">
              {pets.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center gap-3 px-5 py-3.5 sm:px-6">
                  <Avatar name={p.name} size={40} square />
                  <span className="min-w-0 flex-1">
                    <span className="block font-medium text-fg">{p.name}</span>
                    <span className="text-[12.5px] text-fg-3">{label("species", p.species)}{p.breed ? ` · ${p.breed}` : ""}</span>
                  </span>
                  {p.active_codes ? <Badge tone="success" icon={<ShieldCheck />}>Identificação ativa</Badge> : <Button size="sm" variant="secondary" icon={<Nfc className="h-3.5 w-3.5" />} onClick={() => setActivate({ id: p.id, name: p.name })}>Ativar tag</Button>}
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card>
          <CardHeader title="Andamento da venda" />
          <ol className="space-y-3.5">
            {steps.map((s) => (
              <li key={s.title} className="flex items-start gap-3">
                <span className={cx("mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full", s.done ? "bg-success text-white" : "border border-line-strong text-fg-3")}>
                  {s.done ? <Check className="h-3.5 w-3.5" strokeWidth={3} /> : <Circle className="h-2 w-2 fill-current" />}
                </span>
                <span className="min-w-0 flex-1">
                  <span className={cx("block text-sm font-medium", s.done ? "text-fg" : "text-fg-2")}>{s.title}</span>
                  <span className="block text-[12.5px] text-fg-3">{s.text}</span>
                </span>
                {s.action}
              </li>
            ))}
          </ol>
          {subscriptions.length > 0 && (
            <ul className="mt-5 space-y-3 border-t border-line pt-4">
              {subscriptions.map((s, i) => (
                <li key={i} className="flex items-center justify-between gap-2"><span className="text-sm"><span className="block font-medium text-fg">{s.plan_name}</span><span className="text-[12.5px] text-fg-3">desde {d(s.started_at ?? s.created_at)}</span></span><StatusBadge status={s.status}>{label("subStatus", s.status)}</StatusBadge></li>
              ))}
            </ul>
          )}
          {channel === "partner" && <p className="mt-5 flex gap-2 border-t border-line pt-4 text-[12.5px] text-fg-3"><ShieldCheck className="h-4 w-4 shrink-0" aria-hidden />Por privacidade, localizações e informações médicas não são exibidas para a clínica.</p>}
        </Card>
      </div>
      <Modal open={newPet} onClose={() => setNewPet(false)} size="lg" title="Cadastrar animal" description={`Tutor: ${customer.name}`}>
        <PetWizardForm compact submitLabel="Cadastrar animal" onSubmit={async (body) => {
          await api.post(`${c.api}/customers/${id}/pets`, body);
          setNewPet(false);
          toast.success("Animal cadastrado", `Agora ative uma tag do ${c.stock}.`);
          q.reload();
        }} />
      </Modal>
      <ActivateForPet channel={channel} pet={activate} onClose={() => setActivate(null)}
        onDone={(code) => { setActivate(null); toast.success(`Tag ${code} ativada`, "O tutor recebeu um e-mail de confirmação."); q.reload(); }} />
    </>
  );
}

function ActivateForPet({ channel, pet, onClose, onDone }: { channel: SaleChannel; pet: { id: string; name: string } | null; onClose: () => void; onDone: (c: string) => void }) {
  const f = useForm({ code: "" });
  const submit = () => f.submit(async () => { const r = await api.post<{ display_code: string }>(`${CH[channel].api}/tags/activate`, { code: f.values.code, pet_id: pet!.id }); f.setValues({ code: "" }); onDone(r.display_code); });
  return (
    <Modal open={!!pet} onClose={onClose} title={`Ativar tag para ${pet?.name ?? ""}`} description={`Use uma tag do ${CH[channel].stock}. O código está impresso na tag (ex.: abcde-fghjk).`}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button variant="secondary" loading={f.busy} onClick={submit}>Ativar identificação</Button></>}>
      <form onSubmit={(e) => { e.preventDefault(); submit(); }} className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="Código da tag" placeholder="abcde-fghjk" autoComplete="off" autoCapitalize="none" required className="font-mono tracking-wider" data-autofocus {...f.bind("code")} />
      </form>
    </Modal>
  );
}
