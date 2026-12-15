import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  Activity, AlertTriangle, BellRing, Camera, CheckCircle2, ChevronRight, ExternalLink, Heart, MapPin, Nfc, PawPrint, Plus, ShieldAlert, ShieldCheck, Trash2,
} from "lucide-react";
import { api, ApiError } from "../../lib/api";
import { shrinkPhoto } from "../../lib/image";
import { useFetch } from "../../lib/hooks";
import { ago, d, dt, g, label, petStatusLabel } from "../../lib/format";
import { trialActive, useAuth } from "../../lib/auth";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, Checkbox, EmptyState, ErrorState, LoadingState, Modal, PageHeader, StatusBadge, Tabs, Textarea, cx, useConfirm, useToast,
} from "../../ds";
import { PetEditForm, PetWizard, petFromApi, petToApi } from "../../components/PetForm";
import { SubscriptionCard, useFullAccess } from "../../components/Paywall";
import { PetHealth, DueBadge } from "../../components/PetHealth";
import { PetGallery } from "../../components/PetGallery";

const PET_LIMIT = 5;

/** Botão de novo animal; desativado quando a conta já tem o máximo. */
function NewPetButton({ count, size, variant, label = "Novo animal" }: { count: number; size?: "sm"; variant?: "outline"; label?: string }) {
  const full = count >= PET_LIMIT;
  const btn = <Button size={size} variant={variant} disabled={full} title={full ? `Cada conta pode ter até ${PET_LIMIT} animais` : undefined} icon={<Plus className={size === "sm" ? "h-3.5 w-3.5" : "h-4 w-4"} />}>{label}</Button>;
  return full ? btn : <Link to="/app/animais/novo">{btn}</Link>;
}

type PetRow = { id: string; name: string; species: string; breed: string | null; sex: string; status: string; photo_url: string | null; active_tags: number; last_scan_at: string | null };
type Overview = { pets: number; pet_limit: number; full_access: boolean; active_tags: number; scans_30d: number; locations_30d: number; subscription_status: string | null; plan_name: string | null; email_verified: boolean;
  latest_locations: { id: string; pet_name: string; pet_photo_url: string | null; created_at: string; precision_level: string }[] };

function PetPhoto({ src, name, className }: { src: string | null; name: string; className?: string }) {
  return (
    <span className={cx("flex items-center justify-center overflow-hidden bg-accent-soft", className)}>
      {src ? <img src={src} alt={`Foto de ${name}`} loading="lazy" decoding="async" className="h-full w-full object-cover object-[center_28%]" /> : <PawPrint className="h-1/3 w-1/3 text-on-accent-soft" aria-hidden />}
    </span>
  );
}

export function Overview() {
  const { me, refresh } = useAuth();
  const toast = useToast();
  const [sp] = useSearchParams();
  const ov = useFetch<Overview>("/customer/overview");
  const pets = useFetch<{ items: PetRow[] }>("/customer/pets");
  const upcoming = useFetch<{ items: { id: string; pet_id: string; pet_name: string; kind: string; name: string; next_due_on: string }[] }>("/customer/health/upcoming");
  // A assinatura pode ter mudado desde o login: mantém o menu (cadeados) em dia.
  useEffect(() => { if (me && ov.data && me.full_access !== ov.data.full_access) refresh(); }, [ov.data]); // eslint-disable-line react-hooks/exhaustive-deps
  if (ov.error) return <ErrorState message={ov.error} onRetry={ov.reload} />;
  if (!ov.data || !pets.data) return <LoadingState variant="page" />;
  const o = ov.data;
  const onTrial = trialActive(me) && o.subscription_status !== "AUTHORIZED";
  const protectedOk = (o.subscription_status === "AUTHORIZED" || onTrial) && o.active_tags > 0 && me?.email_verified;
  const steps = [
    { done: !!me?.email_verified, label: "Confirmar e-mail", to: undefined as string | undefined, action: async () => { await api.post("/me/resend-verification"); toast.success("Link reenviado", "Confira sua caixa de entrada."); refresh(); } },
    { done: o.pets > 0, label: "Cadastrar seu pet", to: "/app/animais/novo" },
    { done: o.active_tags > 0, label: "Ativar a tag", to: "/app/ativar" },
    { done: o.subscription_status === "AUTHORIZED", label: "Escolher um plano", to: "/app/assinatura" },
  ];
  const lost = pets.data.items.filter((p) => p.status === "LOST");
  return (
    <div className="space-y-6">
      <PageHeader eyebrow={sp.get("bemvindo") ? "Conta criada" : "Seu espaço"} title={`Olá, ${me?.name.split(" ")[0]}!`} description="Tudo sobre a proteção dos seus animais em um só lugar." />

      {lost.length > 0 && (
        <Alert tone="danger" title={lost.length > 1 ? `${lost.map((p) => p.name).join(" e ")} estão marcados como perdidos` : `${lost[0].name} está ${g(lost[0].sex, "marcado")} como ${g(lost[0].sex, "perdido")}`} action={<Link to="/app/mapa"><Button size="sm" variant="outline">Ver localizações</Button></Link>}>
          Quando alguém ler a tag, você recebe um alerta imediato com a localização compartilhada.
        </Alert>
      )}

      {onTrial && (
        <Alert tone="success" title={`Mês grátis até ${d(me!.trial_ends_at!)}`} action={<Link to="/app/assinatura"><Button size="sm" variant="outline">Ver planos</Button></Link>}>
          Tudo liberado, sem cartão. Se você assinar antes, a 1ª mensalidade só é cobrada quando o mês grátis terminar.
        </Alert>
      )}

      {/* Status de proteção */}
      <Card className={cx(protectedOk && "border-transparent! bg-navy! text-white")}>
        {protectedOk ? (
          <div className="flex items-center gap-4">
            <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-peach/15 text-peach"><ShieldCheck className="h-6 w-6" /></span>
            <div><p className="type-h3">Proteção ativa</p><p className="text-sm text-white/75">{onTrial ? "Mês grátis" : `Plano ${o.plan_name}`} · {o.active_tags} identificação(ões) ativa(s). Você será avisado a cada leitura.</p></div>
          </div>
        ) : (
          <>
            <CardHeader title="Complete a proteção do seu pet" description={`${steps.filter((s) => s.done).length} de ${steps.length} etapas concluídas`} />
            <div className="mb-4 h-1.5 overflow-hidden rounded-full bg-sunken"><div className="h-full rounded-full bg-secondary transition-[width] duration-500" style={{ width: `${(steps.filter((s) => s.done).length / steps.length) * 100}%` }} /></div>
            <ol className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
              {steps.map((s, i) => {
                const inner = (
                  <span className={cx("flex h-full items-center gap-3 rounded-xl border p-3 text-sm transition-colors", s.done ? "border-transparent bg-success-soft text-fg" : "border-line hover:border-secondary hover:bg-surface-2")}>
                    <span className={cx("flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-[12px] font-bold", s.done ? "bg-success text-white dark:text-navy" : "bg-sunken text-fg-3")}>{s.done ? <CheckCircle2 className="h-4 w-4" /> : i + 1}</span>
                    <span className={cx("font-medium", s.done && "line-through decoration-fg-3/50")}>{s.label}</span>
                  </span>
                );
                return <li key={s.label}>{s.done ? inner : s.to ? <Link to={s.to} className="block h-full">{inner}</Link> : <button onClick={s.action} className="block h-full w-full text-left">{inner}</button>}</li>;
              })}
            </ol>
          </>
        )}
      </Card>

      <section aria-labelledby="meus-animais">
        <div className="mb-3 flex items-center justify-between">
          <h2 id="meus-animais" className="type-h2 text-fg">Meus animais</h2>
          <span className="flex items-center gap-3"><span className="text-[13px] text-fg-3 tabular">{o.pets} de {o.pet_limit}</span><NewPetButton count={o.pets} size="sm" variant="outline" label="Adicionar" /></span>
        </div>
        <PetGrid pets={pets.data.items} />
      </section>

      {upcoming.data && upcoming.data.items.length > 0 && (
        <Card padded={false}>
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Próximas doses" description="Vacinas e vermífugos da carteira de saúde" /></div>
          <ul className="divide-y divide-line">
            {upcoming.data.items.map((r) => (
              <li key={r.id}><Link to={`/app/animais/${r.pet_id}?aba=saude`} className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-surface-2 sm:px-6">
                <span className="min-w-0"><span className="block text-sm font-medium text-fg">{r.name}</span><span className="text-[12.5px] text-fg-3">{r.pet_name}</span></span>
                <span className="flex items-center gap-2"><DueBadge date={r.next_due_on} /><ChevronRight className="h-4 w-4 text-fg-3" /></span>
              </Link></li>
            ))}
          </ul>
        </Card>
      )}

      {!o.full_access ? <SubscriptionCard title="Leituras e localizações" /> : (<>
      <div className="grid grid-cols-3 gap-2 sm:gap-4">
        {[
          { l: "Leituras em 30 dias", s: "Leituras", v: o.scans_30d, i: Activity, to: "/app/leituras" },
          { l: "Localizações em 30 dias", s: "Localizações", v: o.locations_30d, i: MapPin, to: "/app/mapa" },
          { l: "Identificações ativas", s: "Tags ativas", v: o.active_tags, i: Nfc, to: "/app/tags" },
        ].map((x) => (
          <Link key={x.l} to={x.to} className="flex flex-col items-center gap-1.5 rounded-2xl border border-line bg-surface p-3 text-center shadow-xs transition-shadow hover:shadow-md sm:flex-row sm:gap-4 sm:p-4 sm:text-left">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-accent-soft text-on-accent-soft sm:h-10 sm:w-10"><x.i className="h-4 w-4 sm:h-5 sm:w-5" /></span>
            <span className="min-w-0"><span className="block text-xl font-bold tabular text-fg sm:text-2xl">{x.v}</span><span className="block text-[11.5px] leading-tight text-fg-3 sm:text-[13px]"><span className="sm:hidden">{x.s}</span><span className="hidden sm:inline">{x.l}</span></span></span>
          </Link>
        ))}
      </div>

      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Últimas localizações" description="Compartilhadas por quem leu a tag" action={<Link to="/app/mapa" className="inline-flex min-h-8 items-center text-[13px] font-semibold text-secondary hover:underline dark:text-peach">Abrir mapa</Link>} /></div>
        {o.latest_locations.length === 0 ? (
          <EmptyState compact icon={<MapPin className="h-5 w-5" />} title="Nenhuma localização recebida">Quando alguém ler a tag e autorizar, a localização aparece aqui e você recebe um alerta.</EmptyState>
        ) : (
          <ul className="divide-y divide-line">
            {o.latest_locations.map((l) => (
              <li key={l.id}><Link to={`/app/mapa?loc=${l.id}`} className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-surface-2 sm:px-6">
                <span className="flex min-w-0 items-center gap-3"><Avatar name={l.pet_name} src={l.pet_photo_url} size={36} square /><span className="min-w-0"><span className="block truncate text-sm font-medium text-fg">{l.pet_name}</span><span className="block truncate text-[12.5px] text-fg-3"><span className="hidden sm:inline">{dt(l.created_at)} · </span>{ago(l.created_at)}</span></span></span>
                <span className="flex shrink-0 items-center gap-2"><StatusBadge status={l.precision_level}><span className="hidden sm:inline">Precisão </span>{label("precision", l.precision_level).toLowerCase()}</StatusBadge><ChevronRight className="h-4 w-4 text-fg-3" /></span>
              </Link></li>
            ))}
          </ul>
        )}
      </Card>
      </>)}
    </div>
  );
}

function PetBadge({ p }: { p: PetRow }) {
  return p.status === "LOST" ? <Badge tone="danger" icon={<AlertTriangle />}>{g(p.sex, "Perdido")}</Badge>
    : p.active_tags > 0 ? <Badge tone="success" icon={<ShieldCheck />} className="bg-surface/90">{g(p.sex, "Protegido")}</Badge>
    : <Badge tone="warning" className="bg-surface/90">Sem tag ativa</Badge>;
}

function PetGrid({ pets }: { pets: PetRow[] }) {
  const full = useFullAccess();
  if (pets.length === 0) return (
    <EmptyState icon={<PawPrint className="h-5 w-5" />} title="Cadastre seu primeiro pet" action={<Link to="/app/animais/novo"><Button variant="secondary" icon={<Plus className="h-4 w-4" />}>Cadastrar pet</Button></Link>}>
      Leva cerca de 2 minutos. Depois é só vincular a tag PETGPS.
    </EmptyState>
  );
  return (
    <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {pets.map((p) => (
        <li key={p.id}>
          <Link to={`/app/animais/${p.id}`} className="group flex overflow-hidden rounded-2xl border border-line bg-surface shadow-xs transition-[box-shadow,transform] duration-200 hover:-translate-y-0.5 hover:shadow-md sm:block">
            <div className="relative w-24 shrink-0 sm:w-auto">
              <PetPhoto src={p.photo_url} name={p.name} className="h-full min-h-24 w-full sm:aspect-[16/10] sm:h-auto sm:min-h-0" />
              <span className="absolute left-3 top-3 hidden sm:block"><PetBadge p={p} /></span>
            </div>
            <div className="flex min-w-0 flex-1 items-center justify-between gap-3 p-4">
              <span className="min-w-0"><span className="mb-1 block sm:hidden"><PetBadge p={p} /></span><span className="block truncate type-h3 text-fg">{p.name}</span><span className="text-[13px] text-fg-3">{label("species", p.species)}{p.breed ? ` · ${p.breed}` : ""}{full ? ` · última leitura ${ago(p.last_scan_at)}` : ""}</span></span>
              <ChevronRight className="h-5 w-5 shrink-0 text-fg-3 transition-transform group-hover:translate-x-0.5" />
            </div>
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function PetsPage() {
  const pets = useFetch<{ items: PetRow[] }>("/customer/pets");
  return (
    <>
      <PageHeader title="Meus animais" description={`Perfis que aparecem quando alguém lê a tag. Até ${PET_LIMIT} animais por conta.`} actions={<NewPetButton count={pets.data?.items.length ?? 0} />} />
      {pets.error ? <ErrorState message={pets.error} onRetry={pets.reload} /> : !pets.data ? <LoadingState variant="cards" rows={3} /> : <PetGrid pets={pets.data.items} />}
    </>
  );
}

export function PetNew() {
  const [sp] = useSearchParams();
  const [done, setDone] = useState<{ id: string; name: string; sex: string; tag: string | null; tagErr: string | null; photoErr: string | null } | null>(null);
  return (
    <div className="mx-auto max-w-3xl">
      {!done && <PageHeader title="Cadastrar pet" description="Um passo de cada vez. Você pode voltar a qualquer etapa." />}
      <Card>
        <PetWizard
          initialTag={sp.get("tag") ?? undefined}
          onFinish={async ({ body, photo, tag }) => {
            const r = await api.post<{ id: string; name: string }>("/customer/pets", body);
            let photoErr: string | null = null, tagCode: string | null = null, tagErr: string | null = null;
            if (photo) {
              try { const fd = new FormData(); fd.append("photo", await shrinkPhoto(photo)); await api.upload(`/customer/pets/${r.id}/photo`, fd); }
              catch (e) { photoErr = (e as Error).message; }
            }
            if (tag) {
              try { tagCode = (await api.post<{ display_code: string }>("/customer/tags/activate", { ...tag, pet_id: r.id })).display_code; }
              catch (e) { tagErr = e instanceof ApiError ? e.message : "Não foi possível ativar a tag."; }
            }
            setDone({ id: r.id, name: body.name, sex: body.sex, tag: tagCode, tagErr, photoErr });
          }}
          conclusion={done && (
            <div className="py-6 text-center animate-rise">
              <span className="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-success-soft text-success animate-pop"><CheckCircle2 className="h-8 w-8" /></span>
              <h2 className="mt-4 type-h1 text-fg">{done.name} está {g(done.sex, "cadastrado")}!</h2>
              {done.tag ? (
                <p className="mx-auto mt-2 max-w-md text-fg-2">A identificação <b className="font-mono">{done.tag}</b> está <b className="text-success">ativa</b>. Teste aproximando o celular da tag.</p>
              ) : (
                <p className="mx-auto mt-2 max-w-md text-fg-2">Falta só vincular a tag PETGPS para ativar a proteção.</p>
              )}
              <div className="mx-auto mt-4 max-w-md space-y-2 text-left">
                {done.tagErr && <Alert tone="warning" title="A tag não foi vinculada">{done.tagErr} Confira o código e tente novamente.</Alert>}
                {done.photoErr && <Alert tone="warning" title="A foto não foi enviada">{done.photoErr} Você pode enviá-la na página do animal.</Alert>}
              </div>
              <div className="mt-6 flex flex-wrap justify-center gap-2">
                {!done.tag && <Link to={`/app/ativar?pet=${done.id}`}><Button variant="secondary" icon={<Nfc className="h-4 w-4" />}>Ativar tag agora</Button></Link>}
                <Link to={`/app/animais/${done.id}`}><Button variant="outline">Ver perfil de {done.name}</Button></Link>
              </div>
            </div>
          )}
        />
      </Card>
    </div>
  );
}

export function PetDetail() {
  const { id = "" } = useParams();
  const nav = useNavigate();
  const toast = useToast();
  const confirm = useConfirm();
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const pet = useFetch<any>(`/customer/pets/${id}`);
  const [sp, setSp] = useSearchParams();
  const tab = (["perfil", "saude", "fotos"].includes(sp.get("aba") ?? "") ? sp.get("aba") : "perfil") as "perfil" | "saude" | "fotos";
  const [uploading, setUploading] = useState(false);
  const [lostOpen, setLostOpen] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  if (pet.error) return <ErrorState message={pet.error} onRetry={pet.reload} />;
  if (!pet.data) return <LoadingState variant="page" />;
  const p = pet.data;
  const activeTags = p.tags.filter((t: { status: string }) => t.status === "ACTIVE");

  const upload = async (f: File) => {
    setUploading(true);
    try { const fd = new FormData(); fd.append("photo", await shrinkPhoto(f)); await api.upload(`/customer/pets/${id}/photo`, fd); toast.success("Foto atualizada"); await pet.reload(); }
    catch (e) { toast.error("Não foi possível enviar a foto", (e as Error).message); }
    finally { setUploading(false); }
  };
  const setStatus = async (status: string) => {
    if (status === "LOST") { setLostOpen(true); return; }
    await api.post(`/customer/pets/${id}/status`, { status });
    toast.success(status === "LOST" ? `${g(p.sex, "Marcado")} como ${g(p.sex, "perdido")}` : status === "FOUND" ? `Que bom que ${p.name} foi ${g(p.sex, "encontrado")}!` : "Situação atualizada");
    pet.reload();
  };
  const remove = async () => {
    if (!(await confirm({ title: `Remover ${p.name}?`, description: "As tags vinculadas serão desativadas e o perfil público deixará de existir. Esta ação não pode ser desfeita.", confirmLabel: "Remover", danger: true }))) return;
    await api.del(`/customer/pets/${id}`);
    toast.success("Animal removido");
    nav("/app/animais");
  };

  return (
    <>
      <div className="mb-6 overflow-hidden rounded-2xl border border-line bg-surface shadow-xs">
        <div className="flex flex-col gap-5 p-5 sm:flex-row sm:items-center sm:p-6">
          <div className="relative w-28 shrink-0 sm:w-32">
            <PetPhoto src={p.photo_url} name={p.name} className="aspect-square w-full rounded-2xl" />
            <input ref={file} type="file" accept="image/jpeg,image/png,image/webp" className="sr-only" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
            <button onClick={() => file.current?.click()} disabled={uploading} aria-label={p.photo_url ? "Trocar foto" : "Adicionar foto"}
              className="absolute -bottom-2 -right-2 flex h-9 w-9 items-center justify-center rounded-full border border-line bg-surface text-fg shadow-md hover:bg-surface-2 disabled:opacity-60">
              <Camera className={cx("h-4 w-4", uploading && "animate-pulse")} />
            </button>
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="type-h1 text-fg">{p.name}</h1>
              <StatusBadge status={p.status}>{petStatusLabel(p.status, p.sex)}</StatusBadge>
              {activeTags.length > 0 ? <Badge tone="success" icon={<ShieldCheck />}>Identificação ativa</Badge> : <Badge tone="warning">Sem tag ativa</Badge>}
            </div>
            <p className="mt-1 text-fg-3">{label("species", p.species)}{p.breed ? ` · ${p.breed}` : ""}{p.color ? ` · ${p.color}` : ""}</p>
            <div className="mt-4 flex flex-wrap gap-2">
              {p.status === "LOST" ? <Button variant="secondary" icon={<Heart className="h-4 w-4" />} onClick={() => setStatus("FOUND")}>Foi {g(p.sex, "encontrado")}</Button>
                : <Button variant="outline" className="text-danger" icon={<ShieldAlert className="h-4 w-4" />} onClick={() => setStatus("LOST")}>Marcar como {g(p.sex, "perdido")}</Button>}
              {p.status === "FOUND" && <Button variant="ghost" onClick={() => setStatus("ACTIVE")}>Voltar para “em casa”</Button>}
              {activeTags[0] && <a href={activeTags[0].public_url} target="_blank" rel="noreferrer"><Button variant="ghost" icon={<ExternalLink className="h-4 w-4" />}>Ver página pública</Button></a>}
            </div>
          </div>
        </div>
        <div className="grid grid-cols-3 divide-x divide-line border-t border-line text-center text-[13px]">
          <Link to={`/app/tags?pet=${id}`} className="p-3 hover:bg-surface-2"><Nfc className="mx-auto mb-1 h-4 w-4 text-fg-3" />Tags ({p.tags.length})</Link>
          <Link to={`/app/leituras?pet=${id}`} className="p-3 hover:bg-surface-2"><BellRing className="mx-auto mb-1 h-4 w-4 text-fg-3" />Leituras</Link>
          <Link to={`/app/mapa?pet=${id}`} className="p-3 hover:bg-surface-2"><MapPin className="mx-auto mb-1 h-4 w-4 text-fg-3" />Mapa</Link>
        </div>
      </div>

      {p.status === "LOST" && (
        <Card className="mb-6 border-danger/40!">
          <CardHeader title="Relato da perda" description={`${g(p.sex, "Perdido")} desde ${dt(p.lost_since)} · ${p.lost_report_public ? "aparece na página da tag" : "visível só para você"}`}
            action={<Button size="sm" variant="outline" onClick={() => setLostOpen(true)}>{p.lost_report ? "Editar relato" : "Escrever relato"}</Button>} />
          {p.lost_report ? <p className="whitespace-pre-line text-[14.5px] leading-relaxed text-fg-2">{p.lost_report}</p>
            : <p className="text-[14px] text-fg-3">Nenhum relato ainda. Contar como e onde {p.name} se perdeu ajuda quem encontrar a reconhecer e devolver.</p>}
        </Card>
      )}

      <LostReportModal open={lostOpen} onClose={() => setLostOpen(false)} pet={p} onSaved={(first) => {
        setLostOpen(false);
        toast.success(first ? `${g(p.sex, "Marcado")} como ${g(p.sex, "perdido")}` : "Relato atualizado");
        pet.reload();
      }} />

      {activeTags.length === 0 && (
        <Alert tone="warning" title="Ative uma tag para proteger" className="mb-6" action={<Link to={`/app/ativar?pet=${id}`}><Button size="sm" variant="secondary">Ativar tag</Button></Link>}>
          Sem uma identificação ativa, quem encontrar {p.name} não consegue avisar você.
        </Alert>
      )}

      <Tabs className="mb-5" value={tab} onChange={(t) => setSp((s) => { s.set("aba", t); return s; }, { replace: true })}
        items={[{ value: "perfil", label: "Perfil" }, { value: "saude", label: "Saúde" }, { value: "fotos", label: "Fotos", count: p.photos.length }]} />
      {tab === "perfil" && (
        <Card>
          <CardHeader title={`Perfil de ${p.name}`} description="As informações marcadas como públicas aparecem na página da tag." />
          <PetEditForm key={p.updated_at} initial={petFromApi(p)} onSubmit={async (v) => { await api.put(`/customer/pets/${id}`, petToApi(v)); toast.success("Alterações salvas"); pet.reload(); }} />
        </Card>
      )}
      {tab === "saude" && <PetHealth petId={id} petName={p.name} />}
      {tab === "fotos" && <PetGallery petId={id} petName={p.name} mainUrl={p.photo_url} photos={p.photos} onChange={pet.reload} />}
      <div className="mt-6 flex justify-center">
        <Button variant="ghost" className="text-danger" icon={<Trash2 className="h-4 w-4" />} onClick={remove}>Remover {p.name}</Button>
      </div>
    </>
  );
}


// Relato da perda: pedido ao marcar como perdido e editável enquanto o animal estiver perdido.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function LostReportModal({ open, onClose, pet, onSaved }: { open: boolean; onClose: () => void; pet: any; onSaved: (first: boolean) => void }) {
  const first = pet.status !== "LOST";
  const [report, setReport] = useState("");
  const [isPublic, setPublic] = useState(true);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [wasOpen, setWasOpen] = useState(false);
  if (open && !wasOpen) { setWasOpen(true); setReport(pet.lost_report ?? ""); setPublic(pet.lost_report_public ?? true); setError(undefined); }
  if (!open && wasOpen) setWasOpen(false);
  const submit = async () => {
    if (report.trim().length < 10) { setError("Conte em poucas palavras como aconteceu (mínimo de 10 caracteres)."); return; }
    setBusy(true);
    try { await api.post(`/customer/pets/${pet.id}/status`, { status: "LOST", lost_report: report, lost_report_public: isPublic }); onSaved(first); }
    catch (e) { setError((e as Error).message); }
    finally { setBusy(false); }
  };
  return (
    <Modal open={open} onClose={onClose} title={first ? `Marcar ${pet.name} como ${g(pet.sex, "perdido")}` : "Relato da perda"}
      description={first ? "A página da tag passa a mostrar o aviso de animal perdido para quem encontrar." : undefined}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button variant={first ? "danger" : "secondary"} loading={busy} onClick={submit}>{first ? `Marcar como ${g(pet.sex, "perdido")}` : "Salvar relato"}</Button></>}>
      <div className="space-y-4">
        <Textarea label="Como aconteceu?" required rows={5} maxLength={1000} value={report} error={error}
          onChange={(e) => { setReport(e.target.value); if (error) setError(undefined); }}
          placeholder={`Ex.: ${pet.sex === "FEMALE" ? "Ela" : "Ele"} fugiu assustado com fogos no sábado à noite, perto da praça. Estava com a coleira azul. É ${g(pet.sex, "medroso")} e não deixa estranhos se aproximarem.`}
          hint={`${report.length}/1000 · Onde e quando foi visto pela última vez, o que estava usando e como se aproximar.`} />
        <Checkbox checked={isPublic} onChange={(e) => setPublic(e.target.checked)} label="Mostrar na página da tag"
          description="Quem encontrar vê o relato junto com o aviso de perdido. Não coloque o endereço completo da sua casa." />
      </div>
    </Modal>
  );
}
