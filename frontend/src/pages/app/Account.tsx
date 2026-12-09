import { useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import {
  Check, CheckCircle2, Clock, CreditCard, Download, Laptop, Lock, Mail, MessageCircle, Smartphone, PauseCircle, Pencil, Phone, Plus, RefreshCw, Trash2, XCircle,
} from "lucide-react";
import { api, ApiError } from "../../lib/api";
import { REFERRAL_KEY } from "../../lib/contact";
import { useFetch } from "../../lib/hooks";
import { ago, brl, d, dt, freqLabel, label } from "../../lib/format";
import { useAuth } from "../../lib/auth";
import { disablePush, enablePush, needsInstallForPush, pushState, type PushState } from "../../lib/push";
import {
  Alert, Badge, Button, Card, CardHeader, Checkbox, DescriptionList, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, Select, StatusBadge, Switch, Tabs, cx, useConfirm, useForm, useToast,
} from "../../ds";

type Plan = { id: string; name: string; description: string; amount_cents: number; billing_frequency: number; billing_frequency_type: string;
  commitment_months: number; setup_fee_cents: number; commitment_total_cents: number | null; monthly_equivalent_cents: number; max_pets: number };
type Sub = { id: string; status: string; plan_name: string; amount_cents: number; billing_frequency: number; billing_frequency_type: string; commitment_months: number;
  commitment_ends_at: string | null; setup_fee_cents: number; setup_fee_paid_at: string | null; init_point: string | null; started_at: string | null; next_billing_at: string | null; cancelled_at: string | null; max_pets: number;
  list_amount_cents: number | null; free_months: number; first_charge_at: string | null; credit_resume_at: string | null; coupon_code: string | null; pix?: boolean };
type Pix = { id: string; amount_cents: number; qr_code: string; qr_code_base64: string; ticket_url: string };
type Offer = { list_amount_cents: number; amount_cents: number; setup_fee_cents: number; free_months: number; coupon_months: number; friend_month: boolean; credit_months: number; coupon_code: string | null; coupon_text: string | null };
type SubResp = { subscription: Sub | null; billing_enabled: boolean; last_payment: { status: string; reason?: string; amount_cents: number; created_at: string } | null };

// ---------------------------------------------------------------- Assinatura

export function SubscriptionPage() {
  const [sp, setSp] = useSearchParams();
  const { me } = useAuth();
  const toast = useToast();
  const confirm = useConfirm();
  const sub = useFetch<SubResp>("/customer/subscription");
  const plans = useFetch<{ items: Plan[] }>("/public/plans");
  const pays = useFetch<{ items: { id: string; kind: string; status: string; amount_cents: number; created_at: string; paid_at: string | null }[] }>("/customer/payments");
  const [busy, setBusy] = useState<string | null>(null);
  const [checking, setChecking] = useState(false);
  const [pix, setPix] = useState<Pix | null>(null);
  // cupom e código de amigo (o código também pode vir do link de indicação)
  const [coupon, setCoupon] = useState(sp.get("cupom") ?? "");
  const [friend, setFriend] = useState(() => { try { return sp.get("indicacao") ?? localStorage.getItem(REFERRAL_KEY) ?? ""; } catch { return sp.get("indicacao") ?? ""; } });
  const [offers, setOffers] = useState<Record<string, Offer>>({});
  const [codeErr, setCodeErr] = useState<{ coupon?: string; friend?: string }>({});
  const [applying, setApplying] = useState(false);
  const applyCodes = async () => {
    if (!plans.data) return;
    setApplying(true); setCodeErr({});
    try {
      const q = (id: string) => `/customer/coupons/check?plan_id=${id}&code=${encodeURIComponent(coupon.trim())}&referral_code=${encodeURIComponent(friend.trim())}`;
      const res = await Promise.all(plans.data.items.map(async (p) => [p.id, await api.get<Offer>(q(p.id))] as const));
      setOffers(Object.fromEntries(res));
      if (coupon.trim() || friend.trim()) toast.success("Códigos aplicados", "Veja os valores atualizados nos planos.");
    } catch (e) {
      const err = e as ApiError;
      setOffers({});
      setCodeErr({ coupon: err.fields?.coupon_code, friend: err.fields?.referral_code ?? (!err.fields?.coupon_code ? err.message : undefined) });
    } finally { setApplying(false); }
  };
  useEffect(() => { if (plans.data) applyCodes(); }, [plans.data]); // eslint-disable-line react-hooks/exhaustive-deps

  const refresh = async (quiet = false) => {
    setChecking(true);
    try { sub.setData(await api.post<SubResp>("/customer/subscription/refresh")); pays.reload(); if (!quiet) toast.info("Status atualizado com o Mercado Pago"); }
    catch (e) { if (!quiet) toast.error("Não foi possível consultar o Mercado Pago", (e as Error).message); }
    finally { setChecking(false); }
  };
  // Retorno do checkout: o status é confirmado consultando o Mercado Pago pelo backend (o redirecionamento não aprova nada).
  useEffect(() => { if (sp.get("retorno")) { refresh(true); sp.delete("retorno"); setSp(sp, { replace: true }); } }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    try { await fn(); } catch (e) { toast.error("Não foi possível concluir", (e as Error).message); } finally { setBusy(null); }
  };
  const subscribe = (planId: string) => run(planId, async () => { window.location.href = (await api.post<{ init_point: string }>("/customer/subscription", { plan_id: planId, coupon_code: coupon.trim(), referral_code: friend.trim() })).init_point; });
  const payPix = (planId: string) => run("pix:" + planId, async () => { setPix(await api.post<Pix>("/customer/subscription/pix", { plan_id: planId })); sub.reload(); });
  const copyPix = async () => { if (!pix) return; try { await navigator.clipboard.writeText(pix.qr_code); toast.success("Código Pix copiado", "Cole no app do seu banco."); } catch { toast.error("Não foi possível copiar", "Selecione o código e copie manualmente."); } };
  const pixPaid = async () => { const r = await api.get<SubResp>("/customer/subscription"); sub.setData(r); pays.reload(); if (r.subscription?.status === "AUTHORIZED") { setPix(null); toast.success("Pagamento confirmado", "Sua assinatura está ativa."); } else toast.info("Ainda aguardando o Pix", "A confirmação chega em poucos segundos depois do pagamento."); };
  const change = async (what: "cancel" | "pause" | "reactivate") => {
    const s = sub.data?.subscription;
    if (what === "cancel" && !(await confirm({
      title: "Cancelar assinatura?", danger: true, confirmLabel: "Cancelar assinatura",
      description: <>Os alertas de leitura serão desativados. As tags continuam vinculadas e a página pública continua funcionando.{s?.commitment_months ? <> Seu plano tem compromisso até <b>{d(s.commitment_ends_at)}</b> — consulte as condições de cancelamento antecipado nos Termos.</> : null}</>,
    }))) return;
    if (what === "pause" && !(await confirm({ title: "Pausar assinatura?", description: "As cobranças ficam suspensas e os alertas desativados até você reativar.", confirmLabel: "Pausar" }))) return;
    run(what, async () => { sub.setData(await api.post<SubResp>(`/customer/subscription/${what}`)); toast.success(what === "cancel" ? "Assinatura cancelada" : what === "pause" ? "Assinatura pausada" : "Assinatura reativada"); pays.reload(); });
  };

  if (sub.error) return <ErrorState message={sub.error} onRetry={sub.reload} />;
  if (!sub.data || !plans.data) return <LoadingState variant="page" />;
  const s = sub.data.subscription;
  const live = s && (s.status === "AUTHORIZED" || s.status === "PAUSED");
  const lastRejected = sub.data.last_payment?.status === "REJECTED";
  const canBuy = sub.data.billing_enabled && !!me?.email_verified;

  return (
    <div className="space-y-6">
      <PageHeader title="Assinatura" description="Cobrança recorrente no cartão, processada com segurança pelo Mercado Pago." />
      <Modal open={!!pix} onClose={() => setPix(null)} title="Pague com Pix" description={pix ? <>Valor: <b>{brl(pix.amount_cents)}</b>. O código vale por 24 horas.</> : undefined}
        footer={<><Button variant="ghost" onClick={() => setPix(null)}>Fechar</Button><Button onClick={pixPaid}>Já paguei</Button></>}>
        {pix && (
          <div className="space-y-4 text-center">
            {pix.qr_code_base64 && <img src={`data:image/png;base64,${pix.qr_code_base64}`} alt="QR Code Pix" className="mx-auto h-56 w-56 rounded-lg border border-line bg-white p-2" />}
            <p className="text-[13px] text-fg-2">Abra o app do seu banco, escolha Pix e leia o QR Code — ou copie o código abaixo.</p>
            <textarea readOnly value={pix.qr_code} className="h-20 w-full resize-none rounded-lg border border-line bg-surface-2 p-2 font-mono text-[11px] text-fg-2" onFocus={(e) => e.currentTarget.select()} />
            <div className="flex flex-wrap justify-center gap-2">
              <Button variant="secondary" onClick={copyPix}>Copiar código Pix</Button>
              {pix.ticket_url && <a href={pix.ticket_url} target="_blank" rel="noreferrer"><Button variant="outline">Abrir no Mercado Pago</Button></a>}
            </div>
          </div>
        )}
      </Modal>
      {checking && <Alert tone="info" title="Confirmando com o Mercado Pago…">Isso leva só alguns segundos.</Alert>}
      {!sub.data.billing_enabled && <Alert tone="warning" title="Pagamentos temporariamente indisponíveis">Tente novamente mais tarde. Nenhuma cobrança foi feita.</Alert>}
      {!me?.email_verified && <Alert tone="warning" title="Confirme seu e-mail para assinar">Enviamos um link para {me?.email}.</Alert>}

      {s && s.status !== "EXPIRED" && (
        <Card>
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <p className="type-label text-fg-3">Seu plano</p>
              <p className="mt-1 type-h1 text-fg">{s.plan_name}</p>
              <p className="mt-1 text-fg-2"><b className="tabular text-fg">{brl(s.amount_cents)}</b> {freqLabel(s.billing_frequency, s.billing_frequency_type)}{s.commitment_months ? ` · compromisso de ${s.commitment_months} meses` : " · sem fidelidade"}</p>
            </div>
            <StatusBadge status={s.status}>{label("subStatus", s.status)}</StatusBadge>
          </div>

          {s.status === "PENDING" && (
            <div className="mt-5 rounded-xl border border-warning/25 bg-warning-soft p-4">
              <p className="flex items-center gap-2 font-semibold text-fg"><Clock className="h-4 w-4 text-warning" /> Pagamento pendente</p>
              <p className="mt-1 text-sm text-fg-2">A assinatura só fica ativa quando o Mercado Pago confirmar o pagamento. Se você já pagou, verifique o status. Se ainda não pagou, pode também escolher um plano abaixo para começar de novo, com os preços atuais.</p>
              <div className="mt-3 flex flex-wrap gap-2">
                {s.init_point && <a href={s.init_point}><Button variant="secondary" icon={<CreditCard className="h-4 w-4" />}>Concluir pagamento no Mercado Pago</Button></a>}
                <Button variant="outline" icon={<RefreshCw className="h-4 w-4" />} loading={checking} onClick={() => refresh()}>Verificar status</Button>
              </div>
            </div>
          )}
          {lastRejected && s.status === "AUTHORIZED" && (
            <div className="mt-5 rounded-xl border border-danger/20 bg-danger-soft p-4">
              <p className="flex items-center gap-2 font-semibold text-fg"><XCircle className="h-4 w-4 text-danger" /> Último pagamento recusado</p>
              <p className="mt-1 text-sm text-fg-2">A cobrança de {brl(sub.data.last_payment!.amount_cents)} em {d(sub.data.last_payment!.created_at)} foi recusada ({sub.data.last_payment!.reason}). O Mercado Pago tentará novamente; atualize o cartão na sua conta Mercado Pago para manter a proteção.</p>
            </div>
          )}
          {s.status === "PAUSED" && (s.credit_resume_at
            ? <Alert tone="success" title="Mês grátis por indicação" className="mt-5">Esta mensalidade não será cobrada. A assinatura volta sozinha em {d(s.credit_resume_at)} e sua proteção continua ativa.</Alert>
            : <Alert tone="warning" title="Assinatura pausada" className="mt-5">Sem cobranças e sem alertas até você reativar.</Alert>)}
          {(s.free_months > 0 || s.coupon_code) && s.status !== "CANCELLED" && (
            <p className="mt-4 flex flex-wrap items-center gap-2 text-[13px] text-fg-2">
              {s.coupon_code && <Badge tone="accent">Cupom {s.coupon_code}</Badge>}
              {s.list_amount_cents && s.list_amount_cents !== s.amount_cents ? <span>Preço do plano {brl(s.list_amount_cents)}, você paga {brl(s.amount_cents)}.</span> : null}
              {s.free_months > 0 && <span>{s.free_months === 1 ? "1 mês grátis" : `${s.free_months} meses grátis`}{s.first_charge_at ? ` · 1ª mensalidade em ${d(s.first_charge_at)}` : ""}.</span>}
            </p>
          )}
          {s.status === "CANCELLED" && <Alert tone="info" title={`Cancelada em ${d(s.cancelled_at)}`} className="mt-5">Escolha um plano abaixo para reativar a proteção.</Alert>}

          {s.status !== "CANCELLED" && (
            <div className="mt-6 border-t border-line pt-5">
              <DescriptionList columns={3} items={[
                { term: "Início", value: d(s.started_at) },
                { term: "Próxima cobrança", value: s.status === "AUTHORIZED" ? d(s.next_billing_at) : s.credit_resume_at ? `Depois de ${d(s.credit_resume_at)}` : "—" },
                { term: "Renovação", value: s.commitment_months ? `Compromisso até ${s.commitment_ends_at ? d(s.commitment_ends_at) : "12 meses após a ativação"}; depois renova automaticamente` : "Automática, até você cancelar" },
                { term: "Forma de pagamento", value: "Cartão via Mercado Pago" },
                { term: "Animais cobertos", value: `até ${s.max_pets}` },
                { term: "Adesão", value: s.setup_fee_cents ? (s.setup_fee_paid_at ? `Paga em ${d(s.setup_fee_paid_at)}` : `${brl(s.setup_fee_cents)}, paga na entrega da tag`) : "Não se aplica" },
              ]} />
            </div>
          )}

          {live && (
            <div className="mt-6 flex flex-wrap gap-2 border-t border-line pt-5">
              {s.status === "AUTHORIZED" && !s.pix && <Button variant="outline" icon={<PauseCircle className="h-4 w-4" />} loading={busy === "pause"} onClick={() => change("pause")}>Pausar</Button>}
              {s.status === "PAUSED" && <Button variant="secondary" loading={busy === "reactivate"} onClick={() => change("reactivate")}>Reativar assinatura</Button>}
              <Button variant="ghost" className="text-danger" loading={busy === "cancel"} onClick={() => change("cancel")}>Cancelar assinatura</Button>
              <Button variant="ghost" className="ml-auto" icon={<RefreshCw className="h-4 w-4" />} loading={checking} onClick={() => refresh()}>Atualizar status</Button>
            </div>
          )}
        </Card>
      )}

      {!live && (
        <section aria-labelledby="planos">
          <h2 id="planos" className="type-h2 text-fg">Escolha seu plano</h2>
          <p className="mt-1 text-[14px] text-fg-3">Todos incluem página de identificação, alertas por e-mail com localização, histórico de leituras e mapa.</p>
          <Card className="mt-4">
            <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
              <Input label="Cupom de desconto" optional value={coupon} onChange={(e) => setCoupon(e.target.value.toUpperCase())} error={codeErr.coupon} placeholder="Ex.: BEMVINDO" />
              <Input label="Código de um amigo" optional value={friend} onChange={(e) => setFriend(e.target.value.toUpperCase())} error={codeErr.friend} hint="Quem foi indicado ganha o 1º mês grátis" />
              <Button variant="outline" loading={applying} onClick={applyCodes} className="sm:mb-[22px]">Aplicar</Button>
            </div>
          </Card>
          <div className="mt-5 grid gap-4 md:grid-cols-3">
            {plans.data.items.map((p) => {
              const featured = p.commitment_months > 0;
              const o = offers[p.id];
              return (
                <Card key={p.id} className={cx("relative flex flex-col", featured && "border-secondary ring-2 ring-secondary/15")}>
                  {featured && <span className="absolute -top-3 left-5"><Badge tone="accent" className="bg-peach text-navy">Melhor custo-benefício</Badge></span>}
                  <p className="type-h3 text-fg">{p.name}</p>
                  <p className="mt-3">
                    {o && o.amount_cents !== p.amount_cents && <span className="mr-2 text-sm text-fg-3 line-through tabular">{brl(p.amount_cents)}</span>}
                    <span className="text-[32px] font-bold tracking-tight tabular text-fg">{brl(o?.amount_cents ?? p.amount_cents)}</span><span className="ml-1 text-sm text-fg-3">{freqLabel(p.billing_frequency, p.billing_frequency_type)}</span>
                  </p>
                  {o && (o.free_months > 0 || o.coupon_text) && (
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {o.free_months > 0 && <Badge tone="success">{o.free_months === 1 ? "1º mês grátis" : `${o.free_months} meses grátis`}</Badge>}
                      {o.coupon_text && <Badge tone="accent">{o.coupon_text}</Badge>}
                      {o.coupon_code && o.setup_fee_cents !== p.setup_fee_cents && <Badge tone="accent">Adesão {o.setup_fee_cents ? brl(o.setup_fee_cents) : "grátis"}</Badge>}
                    </div>
                  )}
                  <ul className="mt-4 space-y-2 text-[13.5px] text-fg-2">
                    <li className="flex gap-2"><Check className="mt-0.5 h-4 w-4 shrink-0 text-success" />{p.billing_frequency === 1 && p.billing_frequency_type === "months" ? "Cobrança mensal automática" : `Cobrança automática ${freqLabel(p.billing_frequency, p.billing_frequency_type)}`}</li>
                    <li className="flex gap-2"><Check className="mt-0.5 h-4 w-4 shrink-0 text-success" />{p.commitment_months ? `Compromisso de ${p.commitment_months} meses · ${brl(p.commitment_total_cents)} no período` : "Sem fidelidade — cancele quando quiser"}</li>
                    <li className="flex gap-2"><Check className="mt-0.5 h-4 w-4 shrink-0 text-success" />Equivale a {brl(p.monthly_equivalent_cents)}/mês</li>
                    <li className="flex gap-2"><Check className="mt-0.5 h-4 w-4 shrink-0 text-success" />Até {p.max_pets} animal{p.max_pets > 1 ? "is" : ""}</li>
                  </ul>
                  <div className="mt-auto pt-6">
                    <Button block variant={featured ? "secondary" : "primary"} disabled={!canBuy} loading={busy === p.id} onClick={() => subscribe(p.id)}>Assinar {p.name}</Button>
                    <Button block variant="outline" className="mt-2" disabled={!canBuy} loading={busy === "pix:" + p.id} onClick={() => payPix(p.id)}>Pagar com Pix</Button>
                    <p className="mt-2 text-center text-[12px] text-fg-3">Cartão: cobrança automática no Mercado Pago. Pix: paga só este período, sem renovação automática.</p>
                  </div>
                </Card>
              );
            })}
          </div>
          <Card className="mt-4 bg-surface-2">
            <h3 className="type-h4 text-fg">Condições importantes</h3>
            <ul className="mt-2 grid gap-x-8 gap-y-1.5 text-[13px] text-fg-2 md:grid-cols-2">
              <li>• Adesão de {brl(plans.data.items[0]?.setup_fee_cents ?? 0)} paga uma única vez, direto na entrega da tag (tag física + ativação).</li>
              <li>• Cobrança recorrente no cartão de crédito, pelo Mercado Pago. Não armazenamos dados do cartão.</li>
              <li>• Parcelamento não está disponível.</li>
              <li>• Renovação automática; cancele quando quiser pelo painel. Planos com compromisso seguem as regras dos Termos de Uso.</li>
            </ul>
          </Card>
        </section>
      )}

      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Histórico financeiro" /></div>
        {!pays.data ? <div className="p-6"><LoadingState rows={2} /></div> : pays.data.items.length === 0 ? <EmptyState compact icon={<CreditCard className="h-5 w-5" />} title="Nenhum pagamento registrado" /> : (
          <ul className="divide-y divide-line">
            {pays.data.items.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 sm:px-6">
                <span><span className="block text-sm font-medium text-fg">{label("payKind", p.kind)}</span><span className="text-[12.5px] text-fg-3">{dt(p.paid_at ?? p.created_at)}</span></span>
                <span className="flex items-center gap-3"><b className="tabular text-fg">{brl(p.amount_cents)}</b><StatusBadge status={p.status}>{label("payStatus", p.status)}</StatusBadge></span>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}

// ---------------------------------------------------------------- Contatos de emergência

type Contact = { id: string; pet_id: string | null; name: string; phone: string; relationship: string; show_public: boolean };

export function ContactsPage() {
  const toast = useToast();
  const confirm = useConfirm();
  const list = useFetch<{ items: Contact[] }>("/customer/contacts");
  const pets = useFetch<{ items: { id: string; name: string }[] }>("/customer/pets");
  const [edit, setEdit] = useState<Contact | "new" | null>(null);
  return (
    <>
      <PageHeader title="Contatos de emergência" description="Pessoas que podem ajudar se você não atender. Você decide quem aparece na página pública."
        actions={<Button icon={<Plus className="h-4 w-4" />} onClick={() => setEdit("new")}>Adicionar contato</Button>} />
      {list.error ? <ErrorState message={list.error} onRetry={list.reload} /> : !list.data ? <LoadingState rows={2} /> : list.data.items.length === 0 ? (
        <EmptyState icon={<Phone className="h-5 w-5" />} title="Nenhum contato cadastrado" action={<Button onClick={() => setEdit("new")}>Adicionar contato</Button>}>Um familiar ou vizinho de confiança aumenta as chances de um reencontro rápido.</EmptyState>
      ) : (
        <ul className="grid gap-4 md:grid-cols-2">
          {list.data.items.map((c) => (
            <li key={c.id}><Card className="h-full">
              <div className="flex items-start justify-between gap-3">
                <div><p className="type-h3 text-fg">{c.name}</p><p className="text-[13px] text-fg-3">{c.relationship || "Contato"} · +{c.phone}</p></div>
                {c.show_public ? <Badge tone="info">Na página pública</Badge> : <Badge>Privado</Badge>}
              </div>
              <div className="mt-4 flex gap-2 border-t border-line pt-4">
                <Button size="sm" variant="outline" icon={<Pencil className="h-3.5 w-3.5" />} onClick={() => setEdit(c)}>Editar</Button>
                <Button size="sm" variant="ghost" className="text-danger" icon={<Trash2 className="h-3.5 w-3.5" />} onClick={async () => {
                  if (await confirm({ title: `Remover ${c.name}?`, confirmLabel: "Remover", danger: true })) { await api.del(`/customer/contacts/${c.id}`); toast.success("Contato removido"); list.reload(); }
                }}>Remover</Button>
              </div>
            </Card></li>
          ))}
        </ul>
      )}
      {edit && <ContactModal contact={edit === "new" ? null : edit} pets={pets.data?.items ?? []} onClose={() => setEdit(null)} onDone={() => { setEdit(null); toast.success("Contato salvo"); list.reload(); }} />}
    </>
  );
}

function ContactModal({ contact, pets, onClose, onDone }: { contact: Contact | null; pets: { id: string; name: string }[]; onClose: () => void; onDone: () => void }) {
  const f = useForm({ name: contact?.name ?? "", phone: contact?.phone ?? "", relationship: contact?.relationship ?? "", pet_id: contact?.pet_id ?? "", show_public: contact?.show_public ?? false });
  const submit = () => f.submit(async () => {
    const body = { ...f.values, pet_id: f.values.pet_id || null };
    if (contact) await api.put(`/customer/contacts/${contact.id}`, body); else await api.post("/customer/contacts", body);
    onDone();
  });
  return (
    <Modal open onClose={onClose} title={contact ? "Editar contato" : "Novo contato"}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={submit}>Salvar contato</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="Nome" required {...f.bind("name")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Telefone" type="tel" required {...f.bind("phone")} />
          <Input label="Relação" optional placeholder="Ex.: irmã, vizinho" {...f.bind("relationship")} />
        </div>
        <Select label="Para qual animal" options={[["", "Todos os animais"], ...pets.map((p) => [p.id, p.name] as [string, string])]} {...f.bind("pet_id")} />
        <Switch checked={!!f.values.show_public} onChange={(v) => f.set("show_public", v)} label="Mostrar na página pública da tag" description="Quem encontrar o animal poderá ligar para este contato." />
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- Notificações

/** Liga/desliga as notificações push neste aparelho (cada navegador se inscreve separadamente). */
function PushCard() {
  const toast = useToast();
  const [state, setState] = useState<PushState | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => { pushState().then(setState).catch(() => setState("unsupported")); }, []);
  const toggle = async (on: boolean) => {
    setBusy(true);
    try {
      const s = on ? await enablePush() : await disablePush();
      setState(s);
      if (on && s === "on") toast.success("Notificações ativadas neste aparelho");
      if (on && s === "denied") toast.error("Notificações bloqueadas", "Libere as notificações do site nas configurações do navegador.");
    } catch (e) { toast.error("Não foi possível alterar", (e as Error).message); }
    finally { setBusy(false); }
  };
  const test = async () => {
    try { await api.post("/me/push/test"); toast.success("Teste enviado", "A notificação chega em alguns segundos."); }
    catch (e) { toast.error("Não foi possível enviar", (e as Error).message); }
  };
  const install = state !== "on" && needsInstallForPush();
  return (
    <div className="space-y-3 rounded-xl border border-line p-4">
      <Switch checked={state === "on"} disabled={busy || state === null || state === "unsupported" || state === "denied" || install} onChange={toggle}
        label={<span className="inline-flex items-center gap-1.5"><Smartphone className="h-4 w-4" />Notificações neste aparelho</span>}
        description="Alerta na hora, mesmo com o PETGPS fechado. Ative em cada celular ou computador que você usa." />
      {state === "unsupported" && <p className="text-[12.5px] text-fg-3">Este navegador não aceita notificações push.</p>}
      {state === "denied" && <p className="text-[12.5px] text-fg-3">As notificações deste site estão bloqueadas. Libere nas configurações do navegador e recarregue a página.</p>}
      {install && <p className="text-[12.5px] text-fg-3">No iPhone, toque em Compartilhar › <b>Adicionar à Tela de Início</b> e abra o PETGPS por lá para ativar.</p>}
      {state === "on" && <Button size="sm" variant="outline" onClick={test}>Enviar notificação de teste</Button>}
    </div>
  );
}

export function NotificationsPage() {
  const toast = useToast();
  const prefs = useFetch<{ email_enabled: boolean; whatsapp_enabled: boolean; whatsapp_phone: string | null; notify_scan_without_location: boolean; whatsapp_available?: boolean }>("/me/notification-preferences");
  const waAvailable = !!prefs.data?.whatsapp_available;
  const hist = useFetch<{ locked?: boolean; items: { id: string; channel: string; template: string; status: string; created_at: string; sent_at: string | null }[] }>("/me/notifications");
  const f = useForm({ whatsapp_enabled: false, whatsapp_phone: "", whatsapp_opt_in: false, notify_scan_without_location: true });
  useEffect(() => {
    if (prefs.data) f.setValues({ whatsapp_enabled: prefs.data.whatsapp_enabled, whatsapp_phone: prefs.data.whatsapp_phone ?? "", whatsapp_opt_in: prefs.data.whatsapp_enabled, notify_scan_without_location: prefs.data.notify_scan_without_location });
  }, [prefs.data]); // eslint-disable-line react-hooks/exhaustive-deps
  const save = () => f.submit(async () => { await api.put("/me/notification-preferences", { ...f.values, whatsapp_phone: f.values.whatsapp_phone || null }); toast.success("Preferências salvas"); });
  return (
    <>
      <PageHeader title="Notificações" description="Como e quando avisamos você." />
      <div className="grid gap-4 lg:grid-cols-[1fr_1.1fr]">
        <Card>
          <CardHeader title="Preferências" />
          {!prefs.data ? <LoadingState rows={3} /> : (
            <div className="space-y-5">
              {f.error && <Alert tone="danger">{f.error}</Alert>}
              <div className="flex items-start gap-3 rounded-xl bg-surface-2 p-3.5"><Mail className="mt-0.5 h-5 w-5 shrink-0 text-fg-3" /><span className="text-sm"><b className="text-fg">E-mail — sempre ativo</b><span className="block text-[12.5px] text-fg-3">Alertas de localização e de segurança da conta chegam sempre por e-mail.</span></span></div>
              <Switch checked={f.values.notify_scan_without_location} onChange={(v) => f.set("notify_scan_without_location", v)} label="Avisar leituras sem localização" description="Quando alguém abre a página da tag mas não compartilha onde está." />
              <PushCard />
              {waAvailable && <div className="space-y-4 rounded-xl border border-line p-4">
                <Switch checked={f.values.whatsapp_enabled} onChange={(v) => f.set("whatsapp_enabled", v)} label={<span className="inline-flex items-center gap-1.5"><MessageCircle className="h-4 w-4" />Alertas por WhatsApp</span>} description="Receba a localização também no WhatsApp." />
                {f.values.whatsapp_enabled && (
                  <div className="space-y-3 animate-fade-in">
                    <Input label="Número do WhatsApp" type="tel" required {...f.bind("whatsapp_phone")} />
                    <Checkbox error={f.errors.whatsapp_opt_in} checked={f.values.whatsapp_opt_in} onChange={(e) => f.set("whatsapp_opt_in", e.target.checked)}
                      label="Autorizo receber alertas da PETGPS pelo WhatsApp" description="Você pode cancelar a qualquer momento desativando esta opção." />
                  </div>
                )}
              </div>}
              <Button loading={f.busy} onClick={save}>Salvar preferências</Button>
            </div>
          )}
        </Card>
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Histórico" description="Últimos avisos enviados" /></div>
          {!hist.data ? <div className="p-6"><LoadingState rows={3} /></div> : hist.data.locked ? (
            <EmptyState compact icon={<Lock className="h-5 w-5" />} title="Histórico disponível com a assinatura" action={<Link to="/app/assinatura"><Button size="sm" variant="outline">Ver planos</Button></Link>}>
              Os alertas continuam chegando por {waAvailable ? "e-mail e WhatsApp" : "e-mail e push"}.
            </EmptyState>
          ) : hist.data.items.length === 0 ? <EmptyState compact title="Nenhuma notificação ainda" /> : (
            <ul className="divide-y divide-line">
              {hist.data.items.map((n) => (
                <li key={n.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:px-6">
                  <span className="min-w-0"><span className="block truncate text-sm font-medium text-fg">{label("template", n.template)}</span><span className="text-[12.5px] text-fg-3">{n.channel === "EMAIL" ? "E-mail" : n.channel === "PUSH" ? "Push" : "WhatsApp"} · {ago(n.created_at)}</span></span>
                  <StatusBadge status={n.status}>{label("notif", n.status)}</StatusBadge>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}

// ---------------------------------------------------------------- Perfil e segurança

export function ProfilePage() {
  const { me, refresh, setMe } = useAuth();
  const nav = useNavigate();
  const toast = useToast();
  const [tab, setTab] = useState<"perfil" | "seguranca" | "privacidade">("perfil");
  const prof = useForm({ name: me?.name ?? "", phone: me?.phone ?? "" });
  const pw = useForm({ current_password: "", new_password: "" });
  const sessions = useFetch<{ items: { id: string; user_agent: string; created_at: string; last_seen_at: string; current: boolean }[] }>("/me/sessions");
  const [del, setDel] = useState(false);
  const delForm = useForm({ password: "", confirm: "" });
  const device = (ua: string) => /iphone|android|mobile/i.test(ua) ? "Celular" : "Computador";
  const browser = (ua: string) => /edg/i.test(ua) ? "Edge" : /chrome/i.test(ua) ? "Chrome" : /safari/i.test(ua) ? "Safari" : /firefox/i.test(ua) ? "Firefox" : "Navegador";
  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader title="Perfil e segurança" description={me?.email} />
      <Tabs className="mb-6" value={tab} onChange={setTab} items={[{ value: "perfil", label: "Perfil" }, { value: "seguranca", label: "Segurança" }, { value: "privacidade", label: "Privacidade" }]} />
      {tab === "perfil" && (
        <Card>
          <CardHeader title="Dados pessoais" description="Usados para contato e avisos sobre a conta." />
          <form onSubmit={(e) => { e.preventDefault(); prof.submit(async () => { await api.patch("/me/", { name: prof.values.name, phone: prof.values.phone || null }); await refresh(); toast.success("Dados atualizados"); }); }} className="space-y-4">
            {prof.error && <Alert tone="danger">{prof.error}</Alert>}
            <Input label="E-mail" value={me?.email ?? ""} disabled hint={me?.email_verified ? "Confirmado" : "Ainda não confirmado"} />
            <Input label="Nome completo" required {...prof.bind("name")} />
            <Input label="Celular" type="tel" optional {...prof.bind("phone")} />
            <div className="flex justify-end"><Button type="submit" loading={prof.busy}>Salvar</Button></div>
          </form>
        </Card>
      )}
      {tab === "seguranca" && (
        <div className="space-y-4">
          <Card>
            <CardHeader title="Alterar senha" description="As outras sessões são encerradas automaticamente." />
            <form onSubmit={(e) => { e.preventDefault(); pw.submit(async () => { await api.post("/me/password", pw.values); pw.setValues({ current_password: "", new_password: "" }); toast.success("Senha alterada", "As outras sessões foram encerradas."); sessions.reload(); }); }} className="space-y-4">
              {pw.error && <Alert tone="danger">{pw.error}</Alert>}
              <Input label="Senha atual" type="password" autoComplete="current-password" required {...pw.bind("current_password")} />
              <Input label="Nova senha" type="password" autoComplete="new-password" required hint="Mínimo de 10 caracteres, com letras e números." {...pw.bind("new_password")} />
              <div className="flex justify-end"><Button type="submit" icon={<Lock className="h-4 w-4" />} loading={pw.busy}>Alterar senha</Button></div>
            </form>
          </Card>
          <Card padded={false}>
            <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Sessões ativas" description="Dispositivos conectados à sua conta" action={<Button size="sm" variant="outline" onClick={async () => { const r = await api.post<{ revoked: number }>("/me/sessions/revoke-others"); toast.success(`${r.revoked} sessão(ões) encerrada(s)`); sessions.reload(); }}>Encerrar as outras</Button>} /></div>
            {!sessions.data ? <div className="p-6"><LoadingState rows={2} /></div> : (
              <ul className="divide-y divide-line">
                {sessions.data.items.map((s) => (
                  <li key={s.id} className="flex items-center gap-3 px-5 py-3 sm:px-6">
                    <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-sunken text-fg-3">{device(s.user_agent) === "Celular" ? <Phone className="h-4 w-4" /> : <Laptop className="h-4 w-4" />}</span>
                    <span className="min-w-0 flex-1"><span className="block text-sm font-medium text-fg">{browser(s.user_agent)} · {device(s.user_agent)}</span><span className="text-[12.5px] text-fg-3">Último acesso {ago(s.last_seen_at)}</span></span>
                    {s.current ? <Badge tone="success" icon={<CheckCircle2 />}>Esta sessão</Badge> : <Button size="sm" variant="ghost" onClick={async () => { await api.del(`/me/sessions/${s.id}`); toast.success("Sessão encerrada"); sessions.reload(); }}>Encerrar</Button>}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      )}
      {tab === "privacidade" && (
        <div className="space-y-4">
          <Card>
            <CardHeader title="Seus dados (LGPD)" description="Baixe uma cópia completa de tudo o que guardamos sobre você." />
            <a href="/api/me/export"><Button variant="outline" icon={<Download className="h-4 w-4" />}>Exportar meus dados (JSON)</Button></a>
          </Card>
          {me?.role === "CUSTOMER" && (
            <Card className="border-danger/25">
              <CardHeader title="Excluir conta" description="Cancela a assinatura, desativa as tags e apaga localizações, animais e contatos. Não pode ser desfeito." />
              <Button variant="danger" icon={<Trash2 className="h-4 w-4" />} onClick={() => setDel(true)}>Excluir minha conta</Button>
            </Card>
          )}
        </div>
      )}
      <Modal open={del} onClose={() => setDel(false)} title="Excluir conta definitivamente"
        footer={<><Button variant="outline" onClick={() => setDel(false)}>Cancelar</Button><Button variant="danger" loading={delForm.busy} disabled={delForm.values.confirm.trim().toUpperCase() !== "EXCLUIR"} onClick={() => delForm.submit(async () => { await api.post("/me/delete-account", delForm.values); setMe(null); nav("/"); })}>Excluir definitivamente</Button></>}>
        <div className="space-y-4">
          <Alert tone="warning" title="Esta ação não pode ser desfeita">A assinatura será cancelada no Mercado Pago, as tags deixarão de funcionar e seus dados serão apagados. Pagamentos ficam anonimizados por obrigação fiscal.</Alert>
          {delForm.error && <Alert tone="danger">{delForm.error}</Alert>}
          <Input label="Sua senha" type="password" autoComplete="current-password" {...delForm.bind("password")} />
          <Input label='Digite EXCLUIR para confirmar' autoComplete="off" {...delForm.bind("confirm")} />
        </div>
      </Modal>
    </div>
  );
}



// ---------------------------------------------------------------- Indique um amigo

type Referral = { code: string; link: string; invited: number; subscribed: number; credits_available: number; credits_used: number; referred_by: string | null;
  history: { id: string; status: string; created_at: string; applied_at: string | null; applied_how: string | null; applied_cycle_at: string | null; friend: string }[] };

export function ReferralPage() {
  const r = useFetch<Referral>("/customer/referral");
  const toast = useToast();
  if (r.error) return <ErrorState message={r.error} onRetry={r.reload} />;
  if (!r.data) return <LoadingState variant="page" />;
  const x = r.data;
  const text = `Uso a PETGPS para proteger meu pet: se ele se perder, quem encontrar lê a tag e me avisa na hora. Com meu código ${x.code} você ganha o 1º mês grátis: ${x.link}`;
  const copy = async (v: string, what: string) => { try { await navigator.clipboard.writeText(v); toast.success(`${what} copiado`); } catch { toast.error("Não foi possível copiar"); } };
  const share = async () => {
    if (navigator.share) { try { await navigator.share({ title: "PETGPS", text, url: x.link }); } catch { /* cancelado */ } }
    else window.open(`https://wa.me/?text=${encodeURIComponent(text)}`, "_blank", "noopener");
  };
  const how = (h: Referral["history"][number]) =>
    h.status === "EARNED" ? "Disponível" : h.applied_how === "PAUSED_CYCLE" ? `Usado: mensalidade de ${d(h.applied_cycle_at)} não cobrada` : h.applied_how === "NEW_SUBSCRIPTION" ? "Usado na sua assinatura" : h.status === "APPLIED" ? "Usado" : "Cancelado";
  return (
    <div className="space-y-6">
      <PageHeader title="Indique e ganhe" description="Cada amigo que assinar com o seu código ganha o 1º mês grátis, e você ganha 1 mês grátis quando ele pagar a primeira mensalidade." />
      <Card className="bg-navy text-white">
        <p className="text-[13px] text-white/70">Seu código</p>
        <p className="mt-1 font-mono text-[32px] font-bold tracking-[0.2em]">{x.code}</p>
        <div className="mt-4 flex flex-wrap gap-2">
          <Button variant="secondary" onClick={share}>Compartilhar</Button>
          <Button variant="outline" className="border-white/30 text-white hover:bg-white/10" onClick={() => copy(x.link, "Link")}>Copiar link</Button>
          <Button variant="ghost" className="text-white hover:bg-white/10" onClick={() => copy(x.code, "Código")}>Copiar código</Button>
        </div>
      </Card>
      <div className="grid gap-4 sm:grid-cols-3">
        {[["Amigos indicados", x.invited], ["Assinaram", x.subscribed], ["Meses grátis disponíveis", x.credits_available]].map(([l, v]) => (
          <Card key={l as string}><p className="text-[13px] text-fg-3">{l}</p><p className="mt-1 text-2xl font-bold tabular text-fg">{v}</p></Card>
        ))}
      </div>
      {x.credits_available > 0 && <Alert tone="success" title={`Você tem ${x.credits_available === 1 ? "1 mês grátis" : `${x.credits_available} meses grátis`}`}>Se você já assina, a próxima mensalidade não será cobrada (sem estorno, a cobrança simplesmente não acontece). Se ainda não assina, o crédito entra quando você escolher um plano.</Alert>}
      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Meses ganhos" /></div>
        {x.history.length === 0 ? <EmptyState compact title="Nenhum amigo assinou ainda">Compartilhe seu código. O mês grátis aparece aqui quando o amigo pagar a primeira mensalidade.</EmptyState> : (
          <ul className="divide-y divide-line">
            {x.history.map((h) => (
              <li key={h.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:px-6">
                <span><span className="block text-sm font-medium text-fg">{h.friend} assinou</span><span className="text-[12.5px] text-fg-3">{d(h.created_at)}</span></span>
                <Badge tone={h.status === "EARNED" ? "success" : "neutral"}>{how(h)}</Badge>
              </li>
            ))}
          </ul>
        )}
      </Card>
      {x.referred_by && <p className="text-center text-[13px] text-fg-3">Você chegou pela indicação de {x.referred_by}.</p>}
    </div>
  );
}
