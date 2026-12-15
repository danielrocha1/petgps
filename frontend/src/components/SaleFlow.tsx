// Fluxo de venda no balcão, usado pela venda direta (admin) e pelos parceiros:
// cadastrar o tutor → cadastrar o animal → ativar uma tag do estoque → o tutor define a senha.
import { useState, type ReactNode } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { Check, ChevronLeft, ChevronRight, Circle, KeyRound, Mail, Nfc, PawPrint, Plus, RefreshCw, ShieldCheck, Trash2, UserPlus, Users } from "lucide-react";
import { ApiError, api } from "../lib/api";
import { useFetch } from "../lib/hooks";
import { brl, d, label, phoneBR } from "../lib/format";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, Checkbox, DataTable, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, RadioCards, StatusBadge, cx, useConfirm, useForm, useToast,
} from "../ds";
import { shrinkPhoto } from "../lib/image";
import { PetPhotoPicker, PetTriageFields, PetWizardForm, emptyPet, petToApi, usePetPhoto, type PetInput } from "./PetForm";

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
  const tag = sp.get("tag") ?? ""; // tag lida no celular: segue preenchida até a ativação
  const dropTag = () => { sp.delete("tag"); setSp(sp, { replace: true }); };
  const [key, setKey] = useState(0);
  const openNew = () => { sp.set("novo", "1"); setSp(sp); };
  const close = () => { sp.delete("novo"); setSp(sp, { replace: true }); };
  return (
    <>
      <PageHeader title={title} description={description}
        actions={<Button icon={<UserPlus className="h-4 w-4" />} onClick={openNew}>Nova venda</Button>} />
      {extra}
      {tag && !open && (
        <Alert tone="info" className="mb-4" title={`Ativar a tag ${tag}`} action={<Button size="sm" variant="outline" onClick={dropTag}>Cancelar</Button>}>
          Toque no cliente que vai receber a tag, ou use "Nova venda" se ele ainda não tem cadastro.
        </Alert>
      )}
      <DataTable<Customer>
        path={`${c.api}/customers`} reloadKey={key} searchPlaceholder="Buscar por nome ou e-mail" caption="Clientes" onRowClick={(r) => nav(`${c.app}/${r.id}${tag ? `?tag=${encodeURIComponent(tag)}` : ""}`)}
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
      <NewSaleWizard key={tag} initialTag={tag} channel={channel} open={open} onClose={close} onDone={(id, msg) => { close(); setKey((k) => k + 1); toast.success("Venda concluída", msg); nav(`${c.app}/${id}`); }} />
    </>
  );
}

// ---------------------------------------------------------------- Assistente de venda (admin e parceiro)
// Mesma triagem de quem lê a tag sem cadastro: pet → dono → acesso. Tudo é gravado de uma vez no final; a foto sobe em seguida.

const SALE_STEPS = ["Pet", "Dono", "Acesso"] as const;
const WORDS = ["bola", "osso", "sol", "lua", "mar", "rio", "flor", "pata", "late", "miau", "nuvem", "trilha"];
const strongPw = (pw: string) => pw.length >= 10 && /[0-9]/.test(pw) && /[A-Za-zÀ-ÿ]/.test(pw);
function genPassword() {
  const r = new Uint32Array(3);
  crypto.getRandomValues(r);
  return `${WORDS[r[0] % WORDS.length]}-${String(1000 + (r[1] % 9000))}-${WORDS[r[2] % WORDS.length]}`;
}

type CouponOpt = { id: string; code: string; description: string; kind: string; value: number; active: boolean; valid_until: string | null };
const couponEffect = (c: CouponOpt) => c.description || (c.kind === "TRACKING" ? "sem desconto · origem do cliente" : c.kind === "FREE_MONTHS" ? `${c.value} ${c.value === 1 ? "mês grátis" : "meses grátis"}`
  : c.kind === "RECURRING_FIXED" ? `${brl(c.value)} por mês` : c.kind === "RECURRING_PERCENT" ? `${c.value}% na mensalidade`
  : c.kind === "SETUP_FIXED" ? `${brl(c.value)} na adesão` : `${c.value}% na adesão`);

function NewSaleWizard({ channel, initialTag, open, onClose, onDone }: { channel: SaleChannel; initialTag: string; open: boolean; onClose: () => void; onDone: (id: string, msg: string) => void }) {
  const [step, setStep] = useState(0);
  // venda direta: clínica de origem e cupons que ficam no cadastro do cliente
  const isAdmin = channel === "admin";
  const couponList = useFetch<{ items: CouponOpt[] }>(isAdmin && open ? "/admin/coupons" : null);
  const [couponCodes, setCouponCodes] = useState<string[]>([]);
  const toggleCoupon = (code: string) => setCouponCodes((cs) => cs.includes(code) ? cs.filter((x) => x !== code) : [...cs, code]);
  const activeCoupons = (couponList.data?.items ?? []).filter((c) => c.active && (!c.valid_until || new Date(c.valid_until) > new Date()));
  const pet = useForm<PetInput>(emptyPet);
  const pic = usePetPhoto();
  const f = useForm({ tag_code: initialTag, name: "", email: "", phone: "", consent_declared: false, access: "INVITE", password: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const reset = () => { setCouponCodes([]); setStep(0); pic.reset(); pet.setValues(emptyPet); pet.setErrors({}); f.setValues({ tag_code: initialTag, name: "", email: "", phone: "", consent_declared: false, access: "INVITE", password: "" }); f.setErrors({}); setError(null); };
  const close = () => { reset(); onClose(); };

  // validação de cada etapa antes de avançar
  const check = (i: number) => {
    const e: Record<string, string> = {};
    if (i === 0) {
      const pe: Record<string, string> = {};
      if (!pet.values.name.trim()) pe.name = "informe o nome do animal";
      pet.setErrors(pe);
      return Object.keys(pe).length === 0;
    }
    if (i === 1) {
      if (f.values.name.trim().length < 2) e.name = "informe o nome do dono";
      if (f.values.phone.replace(/\D/g, "").length < 10) e.phone = "informe DDD + número";
      if (!/^\S+@\S+\.\S+$/.test(f.values.email.trim())) e.email = "informe um e-mail válido";
      if (!f.values.consent_declared) e.consent_declared = "confirme a autorização do dono";
    }
    if (i === 2 && f.values.access === "PASSWORD" && !strongPw(f.values.password)) e.password = "mínimo de 10 caracteres, com letras e números";
    f.setErrors(e);
    return Object.keys(e).length === 0;
  };
  const next = () => {
    if (!check(step)) return;
    setStep((s) => s + 1);
  };

  const finish = async () => {
    if (!check(2) || busy) return;
    setBusy(true); setError(null);
    try {
      const v = f.values;
      const r = await api.post<{ customer_id: string; pet_id: string; tag_display_code: string }>(`${CH[channel].api}/sales`, {
        // o celular do dono é também o contato de quem encontrar o pet
        pet: petToApi({ ...pet.values, contact_phone: v.phone, show_whatsapp: true }),
        customer: { name: v.name, email: v.email, phone: v.phone, consent_declared: v.consent_declared },
        tag_code: v.tag_code.trim(), access: v.access, password: v.access === "PASSWORD" ? v.password : "",
        ...(isAdmin ? { coupon_codes: couponCodes } : {}),
      });
      const tag = r.tag_display_code ? `Tag ${r.tag_display_code} ativada. ` : "";
      let photoMsg = "";
      if (pic.photo) {
        try { const fd = new FormData(); fd.append("photo", await shrinkPhoto(pic.photo)); await api.upload(`${CH[channel].api}/pets/${r.pet_id}/photo`, fd); }
        catch { photoMsg = " A foto não foi enviada: o dono pode adicioná-la pelo painel."; }
      }
      const msg = (v.access === "PASSWORD" ? `${tag}${v.name.split(" ")[0]} já pode entrar com o e-mail e a senha.` : `${tag}Convite enviado para ${v.email}.`) + photoMsg;
      reset();
      onDone(r.customer_id, msg);
    } catch (e) {
      if (e instanceof ApiError) {
        const pe: Record<string, string> = {}, ce: Record<string, string> = {};
        for (const [k, m] of Object.entries(e.fields ?? {})) {
          if (k === "pet.profile.contact_phone") ce.phone = m;
          else if (k.startsWith("pet.")) pe[k.slice(4)] = m;
          else ce[k.startsWith("customer.") ? k.slice(9) : k] = m;
        }
        pet.setErrors(pe); f.setErrors(ce);
        if (Object.keys(pe).length || ce.tag_code) setStep(0);
        else if (ce.name || ce.email || ce.phone || ce.consent_declared) setStep(1);
        setError(e.message);
      } else setError((e as Error).message);
    } finally { setBusy(false); }
  };

  const v = f.values;
  return (
    <Modal open={open} onClose={close} size="lg" title="Nova venda" description="Comece pelo pet, depois o dono, e escolha como ele vai acessar o painel."
      footer={<>
        {step > 0 ? <Button variant="outline" icon={<ChevronLeft className="h-4 w-4" />} onClick={() => setStep((s) => s - 1)}>Voltar</Button> : <Button variant="outline" onClick={close}>Cancelar</Button>}
        {step < 2 ? <Button onClick={next}>Continuar<ChevronRight className="h-4 w-4" /></Button>
          : <Button variant="secondary" loading={busy} icon={<Check className="h-4 w-4" />} onClick={finish}>Concluir venda</Button>}
      </>}>
      <ol className="mb-5 grid grid-cols-3 gap-2" aria-label="Etapas da venda">
        {SALE_STEPS.map((t, i) => (
          <li key={t} className={cx("flex items-center gap-2 rounded-lg border px-3 py-2 text-[13px] font-semibold",
            i === step ? "border-transparent bg-navy text-white" : i < step ? "border-line bg-success-soft text-fg" : "border-line text-fg-3")} aria-current={i === step ? "step" : undefined}>
            <span className={cx("flex h-5 w-5 items-center justify-center rounded-full text-[11px]", i === step ? "bg-peach text-navy" : i < step ? "bg-success text-white" : "bg-sunken")}>
              {i < step ? <Check className="h-3 w-3" strokeWidth={3} /> : i + 1}
            </span>{t}
          </li>
        ))}
      </ol>
      {error && <Alert tone="danger" className="mb-4">{error}</Alert>}

      {step === 0 && (
        <div className="space-y-4">
          {initialTag && !f.errors.tag_code
            ? <p className="rounded-xl bg-surface-2 px-4 py-3 text-sm text-fg-2">Tag <b className="font-mono text-fg">{initialTag}</b></p>
            : <Input label="Código da tag" optional placeholder="abcde-fghjk" autoComplete="off" autoCapitalize="none" className="font-mono tracking-wider"
                hint={`A tag que você vai entregar, do ${CH[channel].stock}. Em branco, você ativa depois.`} {...f.bind("tag_code")} />}
          <PetTriageFields f={pet} />
          <PetPhotoPicker p={pic} />
        </div>
      )}

      {step === 1 && (
        <div className="space-y-4">
          <Input label="Nome do dono" required autoComplete="off" data-autofocus {...f.bind("name")} />
          <Input label="WhatsApp do dono, com DDD" type="tel" required autoComplete="off" placeholder="(11) 98888-7777" hint={`Quem encontrar ${pet.values.name.trim() || "o pet"} e ler a tag pode falar com ele por aqui.`} {...f.bind("phone")} />
          <Input label="E-mail" type="email" required autoComplete="off" hint="É o login dele no painel." {...f.bind("email")} />
          <Checkbox error={f.errors.consent_declared} checked={v.consent_declared} onChange={(e) => f.set("consent_declared", e.target.checked)}
            label="O dono autorizou este cadastro" description="E foi informado sobre os Termos de Uso e a Política de Privacidade." />
        </div>
      )}

      {step === 2 && (
        <div className="space-y-4">
          <RadioCards legend="Como o dono vai entrar no painel?" name="access" value={v.access} onChange={(x) => f.set("access", x)} options={[
            { value: "INVITE", label: "Enviar e-mail", icon: <Mail className="h-4 w-4" />, description: "Ele recebe um link e cria a própria senha. O link vale 48 horas." },
            { value: "PASSWORD", label: "Criar a senha agora", icon: <KeyRound className="h-4 w-4" />, description: "Vocês definem a senha juntos e ele já sai com o acesso." },
          ]} />
          {v.access === "PASSWORD" && (
            <div className="space-y-2 rounded-xl border border-line bg-surface-2 p-4">
              <div className="flex items-end gap-2">
                <Input label="Senha do dono" required autoComplete="new-password" wrapperClassName="flex-1" className="font-mono" hint="Mínimo de 10 caracteres, com letras e números." {...f.bind("password")} />
                <Button variant="outline" icon={<RefreshCw className="h-4 w-4" />} onClick={() => f.set("password", genPassword())} className="mb-[22px]">Gerar</Button>
              </div>
              <p className="text-[12.5px] text-fg-3">Mostre a senha para o dono anotar. Ela não é enviada por e-mail, e ele pode trocá-la depois em Perfil e segurança.</p>
            </div>
          )}
          {isAdmin && (
            <div className="rounded-xl border border-line p-4">
              <fieldset>
                <legend className="text-[13px] font-semibold text-fg">Cupons <span className="font-normal text-fg-3">(opcional)</span></legend>
                <p className="mt-0.5 text-[12.5px] text-fg-3">Marque o cupom da clínica de onde o cliente veio (ex.: VET0001) e, se quiser, cupons de desconto. Ficam no cadastro dele e entram sozinhos quando ele assinar.</p>
                {f.errors.coupon_codes && <p className="mt-1 text-[12.5px] text-danger">{f.errors.coupon_codes}</p>}
                <div className="mt-2 grid gap-1.5 sm:grid-cols-2">
                  {activeCoupons.length === 0 && <p className="text-[13px] text-fg-3">{couponList.loading ? "Carregando cupons…" : "Nenhum cupom ativo. Crie em Crescimento › Cupons."}</p>}
                  {activeCoupons.map((c) => (
                    <Checkbox key={c.id} checked={couponCodes.includes(c.code)} onChange={() => toggleCoupon(c.code)} label={c.code} description={couponEffect(c)} />
                  ))}
                </div>
              </fieldset>
            </div>
          )}
          <div className="rounded-xl border border-line p-4 text-sm">
            <p className="type-label text-fg-3">Resumo</p>
            <ul className="mt-2 space-y-1.5 text-fg-2">
              <li><b className="text-fg">{pet.values.name || "—"}</b> · {label("species", pet.values.species)}{pet.values.breed ? ` · ${pet.values.breed}` : ""}</li>
              <li>Dono: <b className="text-fg">{v.name || "—"}</b> · {v.email || "—"}</li>
              <li>{v.tag_code.trim() ? <>Tag <span className="font-mono text-fg">{v.tag_code.trim()}</span> será ativada, com 1 mês grátis para o dono</> : "Sem tag agora: ative depois, na página da venda"}</li>
              <li>{v.access === "PASSWORD" ? "Acesso com a senha definida agora" : "Convite por e-mail para criar a senha"}</li>
              {isAdmin && couponCodes.length > 0 && <li>Cupons: <b className="text-fg">{couponCodes.join(", ")}</b></li>}
            </ul>
          </div>
        </div>
      )}
    </Modal>
  );
}

type Detail = {
  customer: { id: string; name: string; email: string; phone: string | null; email_verified: boolean; has_logged_in: boolean };
  pets: { id: string; name: string; species: string; breed: string | null; photo_url: string | null; active_codes: string | null }[];
  subscriptions: { status: string; plan_name: string; started_at: string | null; created_at: string }[];
};

export function SaleCustomerDetail({ channel }: { channel: SaleChannel }) {
  const c = CH[channel];
  const { id = "" } = useParams();
  const toast = useToast();
  const confirm = useConfirm();
  const nav = useNavigate();
  const q = useFetch<Detail>(`${c.api}/customers/${id}`);
  const [sp, setSp] = useSearchParams();
  const tag = sp.get("tag") ?? "";
  const [newPet, setNewPet] = useState(false);
  const [activate, setActivate] = useState<{ id: string; name: string } | null>(null);
  const [resending, setResending] = useState(false);
  if (q.error) return <ErrorState message={q.error} onRetry={q.reload} />;
  if (!q.data) return <LoadingState variant="page" />;
  const { customer, pets, subscriptions } = q.data;
  const accessed = customer.email_verified || customer.has_logged_in;
  const hasPet = pets.length > 0, hasTag = pets.some((p) => p.active_codes), subscribed = subscriptions.some((s) => s.status === "AUTHORIZED");
  const done = (code: string) => {
    setActivate(null);
    if (tag) setSp({}, { replace: true });
    toast.success(`Tag ${code} ativada`, "O tutor recebeu um e-mail de confirmação.");
    q.reload();
  };
  const resend = async () => {
    setResending(true);
    try { await api.post(`${c.api}/customers/${id}/invite`); toast.success("Convite reenviado", `Novo link enviado para ${customer.email}.`); }
    catch (e) { toast.error("Não foi possível reenviar", (e as Error).message); }
    finally { setResending(false); }
  };
  const remove = async () => {
    const ok = await confirm({ title: `Excluir ${customer.name}?`, danger: true, confirmLabel: "Excluir cliente",
      description: "A conta é encerrada, a assinatura é cancelada no Mercado Pago, as tags são desativadas e os dados pessoais e fotos são apagados. Não dá para desfazer." });
    if (!ok) return;
    try { await api.del(`${c.api}/customers/${id}`); toast.success("Cliente excluído"); nav(c.app); }
    catch (e) { toast.error("Não foi possível excluir", (e as Error).message); }
  };
  const steps: { done: boolean; title: string; text: string; action?: ReactNode }[] = [
    { done: true, title: "Cliente cadastrado", text: "Conta criada para o dono." },
    { done: hasPet, title: "Animal cadastrado", text: "Foto, contato e o que mostrar a quem encontrar.", action: !hasPet && <Button size="sm" onClick={() => setNewPet(true)}>Cadastrar</Button> },
    { done: hasTag, title: "Tag entregue e ativada", text: `Use uma tag do ${c.stock}.`, action: hasPet && !hasTag && <Button size="sm" variant="secondary" onClick={() => setActivate({ id: pets[0].id, name: pets[0].name })}>Ativar</Button> },
    { done: accessed, title: "Tutor acessou o painel", text: accessed ? "Já entrou com e-mail e senha." : "Pelo link do e-mail ou com a senha criada na venda.", action: !accessed && <Button size="sm" variant="outline" loading={resending} icon={<Mail className="h-3.5 w-3.5" />} onClick={resend}>Reenviar</Button> },
    { done: subscribed, title: "Assinatura ativa", text: "O tutor escolhe o plano e paga no Mercado Pago, pelo painel dele." },
  ];
  return (
    <>
      <PageHeader eyebrow={channel === "admin" ? "Venda direta" : "Cliente"} title={customer.name} description={`${customer.email}${customer.phone ? ` · ${phoneBR(customer.phone)}` : ""}`}
        actions={<>{channel === "admin" && <Button variant="outline" icon={<Trash2 className="h-4 w-4" />} onClick={remove}>Excluir cliente</Button>}<Button icon={<Plus className="h-4 w-4" />} onClick={() => setNewPet(true)}>Cadastrar animal</Button></>} />
      {tag && (
        <Alert tone="info" className="mb-4" title={`Ativar a tag ${tag}`} action={<Button size="sm" variant="outline" onClick={() => setSp({}, { replace: true })}>Cancelar</Button>}>
          {hasPet ? "Escolha o animal que vai usar a tag." : "Cadastre o animal que vai usar a tag."}
        </Alert>
      )}
      <div className="grid gap-4 lg:grid-cols-3">
        <Card padded={false} className="lg:col-span-2">
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Animais" description={`Ative uma tag do ${c.stock} para cada animal.`} /></div>
          {pets.length === 0 ? (
            <EmptyState compact icon={<PawPrint className="h-5 w-5" />} title="Nenhum animal cadastrado" action={<Button size="sm" onClick={() => setNewPet(true)}>Cadastrar animal</Button>} />
          ) : (
            <ul className="divide-y divide-line">
              {pets.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center gap-3 px-5 py-3.5 sm:px-6">
                  <Avatar name={p.name} src={p.photo_url} size={40} square />
                  <span className="min-w-0 flex-1">
                    <span className="block font-medium text-fg">{p.name}</span>
                    <span className="text-[12.5px] text-fg-3">{label("species", p.species)}{p.breed ? ` · ${p.breed}` : ""}</span>
                  </span>
                  {p.active_codes && <Badge tone="success" icon={<ShieldCheck />}>Identificação ativa</Badge>}
                  {(!p.active_codes || tag) && <Button size="sm" variant="secondary" icon={<Nfc className="h-3.5 w-3.5" />} onClick={() => setActivate({ id: p.id, name: p.name })}>{tag && p.active_codes ? "Adicionar tag" : "Ativar tag"}</Button>}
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
          const r = await api.post<{ id: string }>(`${c.api}/customers/${id}/pets`, body);
          setNewPet(false);
          if (tag) setActivate({ id: r.id, name: body.name }); // tag já lida: segue direto para a ativação
          toast.success("Animal cadastrado", `Agora ative uma tag do ${c.stock}.`);
          q.reload();
        }} />
      </Modal>
      <ActivateForPet key={tag} initialTag={tag} channel={channel} pet={activate} onClose={() => setActivate(null)} onDone={done} />
    </>
  );
}

function ActivateForPet({ channel, initialTag, pet, onClose, onDone }: { channel: SaleChannel; initialTag: string; pet: { id: string; name: string } | null; onClose: () => void; onDone: (c: string) => void }) {
  const f = useForm({ code: initialTag });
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
