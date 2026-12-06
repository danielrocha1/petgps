import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import {
  Ban, CheckCircle2, ExternalLink, HelpCircle, KeyRound, Lock, MapPin, Nfc, Plus, RefreshCw, ShieldCheck, ShieldX, Unlock, XCircle,
} from "lucide-react";
import { api, ApiError } from "../../lib/api";
import { useFetch } from "../../lib/hooks";
import { ago, d, dt, label } from "../../lib/format";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, DataTable, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, PeriodPicker, Select, StatusBadge, cx, useConfirm, useForm, useToast,
} from "../../ds";
import type { MapPoint } from "../../components/Map";

const MapView = lazy(() => import("../../components/Map").then((m) => ({ default: m.MapView })));

type Tag = { id: string; display_code: string; public_url: string; status: string; activated_at: string | null; pet_id: string | null; pet_name: string | null; pet_photo_url: string | null; last_scan_at: string | null; scans: number };
type PetOpt = { id: string; name: string; photo_url: string | null; species: string; active_tags: number };

// ---------------------------------------------------------------- Minhas tags

export function TagsPage() {
  const [sp] = useSearchParams();
  const nav = useNavigate();
  const toast = useToast();
  const confirm = useConfirm();
  const tags = useFetch<{ items: Tag[] }>("/customer/tags");
  const [replace, setReplace] = useState<Tag | null>(null);
  // compatibilidade com links antigos (?ativar=código)
  if (sp.get("ativar")) { nav(`/app/ativar?code=${encodeURIComponent(sp.get("ativar")!)}`, { replace: true }); return null; }
  const petFilter = sp.get("pet");
  const items = (tags.data?.items ?? []).filter((t) => !petFilter || t.pet_id === petFilter);

  const action = async (t: Tag, what: "block" | "unblock") => {
    if (what === "block" && !(await confirm({ title: `Bloquear a tag ${t.display_code}?`, description: "Quem ler a tag não verá mais o perfil do animal. Use se a tag foi perdida ou roubada. Você pode desbloquear depois.", confirmLabel: "Bloquear tag", danger: true }))) return;
    try { await api.post(`/customer/tags/${t.id}/${what}`); toast.success(what === "block" ? "Tag bloqueada" : "Tag desbloqueada"); tags.reload(); }
    catch (e) { toast.error("Não foi possível alterar a tag", (e as Error).message); }
  };

  return (
    <>
      <PageHeader title="Minhas tags" description="Cada tag tem um endereço exclusivo gravado no NFC e no QR Code."
        actions={<Link to={`/app/ativar${petFilter ? `?pet=${petFilter}` : ""}`}><Button icon={<Nfc className="h-4 w-4" />}>Ativar tag</Button></Link>} />
      {tags.error ? <ErrorState message={tags.error} onRetry={tags.reload} /> : !tags.data ? <LoadingState variant="cards" rows={2} /> : items.length === 0 ? (
        <EmptyState icon={<Nfc className="h-5 w-5" />} title="Nenhuma tag ativada" action={<Link to="/app/ativar"><Button variant="secondary">Ativar minha primeira tag</Button></Link>}>
          Você vai precisar do código impresso na tag e do PIN que veio na embalagem.
        </EmptyState>
      ) : (
        <ul className="grid gap-4 md:grid-cols-2">
          {items.map((t) => (
            <li key={t.id}>
              <Card className="h-full">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <span className={cx("flex h-11 w-11 items-center justify-center rounded-xl", t.status === "ACTIVE" ? "bg-success-soft text-success" : "bg-sunken text-fg-3")}><Nfc className="h-5 w-5" /></span>
                    <div><p className="font-mono text-lg font-bold tracking-wide text-fg">{t.display_code}</p><p className="flex items-center gap-1.5 text-[13px] text-fg-3">{t.pet_name && <Avatar name={t.pet_name} src={t.pet_photo_url} size={20} />}{t.pet_name ?? "—"} · desde {d(t.activated_at)}</p></div>
                  </div>
                  <StatusBadge status={t.status}>{label("tagStatus", t.status)}</StatusBadge>
                </div>
                <p className="mt-4 text-[13px] text-fg-2">{t.scans} leitura(s) · última {ago(t.last_scan_at)}</p>
                <div className="mt-4 flex flex-wrap gap-2 border-t border-line pt-4">
                  <a href={t.public_url} target="_blank" rel="noreferrer"><Button size="sm" variant="outline" icon={<ExternalLink className="h-3.5 w-3.5" />}>Página pública</Button></a>
                  {t.status === "ACTIVE" && <Button size="sm" variant="ghost" icon={<Lock className="h-3.5 w-3.5" />} onClick={() => action(t, "block")}>Bloquear</Button>}
                  {t.status === "BLOCKED" && <Button size="sm" variant="secondary" icon={<Unlock className="h-3.5 w-3.5" />} onClick={() => action(t, "unblock")}>Desbloquear</Button>}
                  {["ACTIVE", "BLOCKED"].includes(t.status) && <Button size="sm" variant="ghost" icon={<RefreshCw className="h-3.5 w-3.5" />} onClick={() => setReplace(t)}>Substituir</Button>}
                </div>
              </Card>
            </li>
          ))}
        </ul>
      )}
      <ReplaceModal tag={replace} onClose={() => setReplace(null)} onDone={(c) => { setReplace(null); toast.success(`Tag substituída pela ${c}`, "A tag antiga deixou de funcionar."); tags.reload(); }} />
    </>
  );
}

function ReplaceModal({ tag, onClose, onDone }: { tag: Tag | null; onClose: () => void; onDone: (code: string) => void }) {
  const f = useForm({ code: "", pin: "" });
  const submit = () => f.submit(async () => { const r = await api.post<{ display_code: string }>(`/customer/tags/${tag!.id}/replace`, f.values); f.setValues({ code: "", pin: "" }); onDone(r.display_code); });
  return (
    <Modal open={!!tag} onClose={onClose} title={`Substituir a tag ${tag?.display_code ?? ""}`} description="Use quando a tag foi perdida ou danificada. A antiga para de funcionar e a nova fica vinculada ao mesmo animal."
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button variant="secondary" loading={f.busy} onClick={submit}>Substituir tag</Button></>}>
      <form onSubmit={(e) => { e.preventDefault(); submit(); }} className="grid gap-4 sm:grid-cols-2">
        {f.error && <Alert tone="danger" className="sm:col-span-2">{f.error}</Alert>}
        <Input label="Código da nova tag" required className="font-mono" {...f.bind("code")} />
        <Input label="PIN da nova tag" inputMode="numeric" required {...f.bind("pin")} />
      </form>
    </Modal>
  );
}

// ---------------------------------------------------------------- Ativação guiada

type Check = { state: "available" | "mine_active" | "mine_blocked" | "taken" | "unavailable" | "invalid"; display_code?: string; tag_id?: string; pet_name?: string | null };

export function ActivatePage() {
  const [sp] = useSearchParams();
  const toast = useToast();
  const [code, setCode] = useState(sp.get("code") ?? "");
  const [check, setCheck] = useState<Check | null>(null);
  const [checking, setChecking] = useState(false);
  const [petId, setPetId] = useState(sp.get("pet") ?? "");
  const [pin, setPin] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [done, setDone] = useState<{ code: string; pet: string } | null>(null);
  const pets = useFetch<{ items: PetOpt[] }>("/customer/pets");

  const verify = async (c = code) => {
    if (!c.trim()) return;
    setChecking(true); setErr(null);
    try { setCheck(await api.get<Check>(`/customer/tags/check?code=${encodeURIComponent(c.trim())}`)); }
    catch (e) { setErr((e as Error).message); }
    finally { setChecking(false); }
  };
  useEffect(() => { if (sp.get("code")) verify(sp.get("code")!); }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const activate = async () => {
    setBusy(true); setErr(null);
    try {
      const r = await api.post<{ display_code: string }>("/customer/tags/activate", { code, pin: pin.trim(), pet_id: petId });
      setDone({ code: r.display_code, pet: pets.data?.items.find((p) => p.id === petId)?.name ?? "" });
    } catch (e) {
      setErr(e instanceof ApiError && e.code === "tag_unavailable" ? "O PIN não confere com esta tag. Confira o cartão da embalagem e tente novamente." : (e as Error).message);
    } finally { setBusy(false); }
  };

  const unblock = async () => {
    try { await api.post(`/customer/tags/${check!.tag_id}/unblock`); toast.success("Tag desbloqueada"); verify(); } catch (e) { toast.error("Não foi possível desbloquear", (e as Error).message); }
  };

  const Screen = ({ icon, tone, title, children, actions }: { icon: React.ReactNode; tone: "success" | "warning" | "danger" | "neutral"; title: string; children: React.ReactNode; actions?: React.ReactNode }) => (
    <div className="py-4 text-center animate-rise">
      <span className={cx("mx-auto flex h-14 w-14 items-center justify-center rounded-2xl", { success: "bg-success-soft text-success", warning: "bg-warning-soft text-warning", danger: "bg-danger-soft text-danger", neutral: "bg-sunken text-fg-3" }[tone])}>{icon}</span>
      <h2 className="mt-4 type-h2 text-fg">{title}</h2>
      <div className="mx-auto mt-2 max-w-md text-[14.5px] text-fg-2">{children}</div>
      {actions && <div className="mt-6 flex flex-wrap justify-center gap-2">{actions}</div>}
    </div>
  );
  const again = <Button variant="outline" onClick={() => { setCheck(null); setCode(""); setPin(""); }}>Usar outro código</Button>;

  let body: React.ReactNode;
  if (done) {
    body = <Screen tone="success" icon={<CheckCircle2 className="h-7 w-7 animate-pop" />} title="Identificação ativa!"
      actions={<><Link to="/app"><Button>Ir para o início</Button></Link><Link to="/app/tags"><Button variant="outline">Minhas tags</Button></Link></>}>
      A tag <b className="font-mono">{done.code}</b> agora identifica <b>{done.pet}</b>. Quando alguém ler a tag, você recebe um alerta na hora. Faça um teste aproximando seu celular.
    </Screen>;
  } else if (!check) {
    body = (
      <form onSubmit={(e) => { e.preventDefault(); verify(); }} className="space-y-4">
        <div className="flex items-center gap-3 rounded-xl bg-surface-2 p-4 text-[13.5px] text-fg-2"><HelpCircle className="h-5 w-5 shrink-0 text-fg-3" />O código está impresso na tag, abaixo do QR Code (ex.: <span className="font-mono">abcde-fghjk</span>). Se você abriu esta página pela própria tag, ele já vem preenchido.</div>
        {err && <Alert tone="danger">{err}</Alert>}
        <Input label="Código da tag" required autoFocus autoComplete="off" autoCapitalize="none" placeholder="abcde-fghjk" className="h-12 font-mono text-lg tracking-widest" value={code} onChange={(e) => setCode(e.target.value)} />
        <Button type="submit" size="lg" block loading={checking}>Verificar tag</Button>
      </form>
    );
  } else if (check.state === "invalid") {
    body = <Screen tone="danger" icon={<XCircle className="h-7 w-7" />} title="Código inválido" actions={again}>O código tem 10 letras e números (ex.: <span className="font-mono">abcde-fghjk</span>). Confira o que está impresso na tag.</Screen>;
  } else if (check.state === "unavailable") {
    body = <Screen tone="danger" icon={<Ban className="h-7 w-7" />} title="Tag indisponível" actions={again}>A tag <b className="font-mono">{check.display_code}</b> não existe ou está bloqueada/desativada. Se você comprou em uma clínica parceira, fale com ela.</Screen>;
  } else if (check.state === "taken") {
    body = <Screen tone="warning" icon={<ShieldX className="h-7 w-7" />} title="Esta tag já está em uso" actions={again}>A tag <b className="font-mono">{check.display_code}</b> já identifica outro animal. Por segurança, ela não pode ser vinculada à sua conta.</Screen>;
  } else if (check.state === "mine_active") {
    body = <Screen tone="success" icon={<ShieldCheck className="h-7 w-7" />} title="Esta tag já é sua" actions={<><Link to="/app/tags"><Button>Minhas tags</Button></Link>{again}</>}>
      <b className="font-mono">{check.display_code}</b> já está ativa e identifica <b>{check.pet_name}</b>.
    </Screen>;
  } else if (check.state === "mine_blocked") {
    body = <Screen tone="warning" icon={<Lock className="h-7 w-7" />} title="Esta tag está bloqueada" actions={<><Button variant="secondary" icon={<Unlock className="h-4 w-4" />} onClick={unblock}>Desbloquear</Button>{again}</>}>
      <b className="font-mono">{check.display_code}</b> é sua ({check.pet_name}), mas foi bloqueada. Desbloqueie para voltar a exibir o perfil.
    </Screen>;
  } else {
    const list = pets.data?.items ?? [];
    body = (
      <div className="space-y-6 animate-rise">
        <div className="flex items-center gap-3 rounded-xl border border-success/25 bg-success-soft p-4"><CheckCircle2 className="h-5 w-5 shrink-0 text-success" /><p className="text-sm text-fg"><b className="font-mono">{check.display_code}</b> está disponível para ativação.</p></div>
        <fieldset>
          <legend className="mb-2 type-h4 text-fg">1. Qual animal esta tag vai identificar?</legend>
          {!pets.data ? <LoadingState rows={2} /> : (
            <div className="grid gap-2 sm:grid-cols-2">
              {list.map((p) => (
                <label key={p.id} className={cx("flex cursor-pointer items-center gap-3 rounded-xl border p-3 transition-colors", petId === p.id ? "border-secondary bg-accent-soft ring-2 ring-secondary/20" : "border-line hover:border-line-strong")}>
                  <input type="radio" name="pet" value={p.id} checked={petId === p.id} onChange={() => setPetId(p.id)} className="sr-only" />
                  <Avatar name={p.name} src={p.photo_url} size={40} square />
                  <span className="min-w-0 flex-1"><span className="block font-medium text-fg">{p.name}</span><span className="text-[12.5px] text-fg-3">{p.active_tags ? `${p.active_tags} tag ativa — esta será adicional` : "Sem tag ativa"}</span></span>
                  {petId === p.id && <CheckCircle2 className="h-5 w-5 text-secondary dark:text-peach" />}
                </label>
              ))}
              <Link to={`/app/animais/novo?tag=${encodeURIComponent(code)}`} className="flex items-center gap-3 rounded-xl border border-dashed border-line-strong p-3 text-sm font-semibold text-fg-2 hover:border-secondary hover:text-fg">
                <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-sunken"><Plus className="h-5 w-5" /></span>Cadastrar novo animal
              </Link>
            </div>
          )}
        </fieldset>
        <div>
          <p className="mb-2 type-h4 text-fg">2. Confirme com o PIN</p>
          {err && <Alert tone="danger" className="mb-3">{err}</Alert>}
          <Input label="PIN de ativação" inputMode="numeric" autoComplete="off" hint="Está no cartão que veio na embalagem da tag." className="h-12 font-mono text-lg tracking-[0.3em]" value={pin} onChange={(e) => setPin(e.target.value)} />
        </div>
        <div className="flex flex-col-reverse gap-2 border-t border-line pt-5 sm:flex-row sm:justify-between">
          {again}
          <Button variant="secondary" size="lg" icon={<KeyRound className="h-4 w-4" />} loading={busy} disabled={!petId || !pin.trim()} onClick={activate}>Ativar identificação</Button>
        </div>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl">
      <PageHeader title="Ativar tag PETGPS" description="Vincule a identificação ao seu animal em menos de um minuto." />
      <Card>{body}</Card>
    </div>
  );
}

// ---------------------------------------------------------------- Leituras

type ScanRow = { id: string; created_at: string; source: string; location_status: string; suspicious: boolean; pet_name: string | null; display_code: string;
  location_id: string | null; latitude: number | null; longitude: number | null; accuracy_m: number | null; precision_level: string | null };

export function ScansPage() {
  const [sp] = useSearchParams();
  const nav = useNavigate();
  const pet = sp.get("pet");
  return (
    <>
      <PageHeader title="Leituras" description="Cada vez que alguém abriu a página de uma das suas tags, em ordem cronológica." />
      <DataTable<ScanRow>
        path={`/customer/scans${pet ? `?pet_id=${pet}` : ""}`} caption="Leituras das tags"
        empty={{ title: "Nenhuma leitura ainda", description: "Quando alguém ler a tag do seu pet, a leitura aparece aqui e você recebe um alerta.", icon: <Nfc className="h-5 w-5" /> }}
        onRowClick={(r) => r.location_id && nav(`/app/mapa?loc=${r.location_id}`)}
        columns={[
          { key: "created_at", label: "Quando", primary: true, sortValue: (r) => r.created_at, render: (r) => <span><span className="block font-medium">{dt(r.created_at)}</span><span className="text-[12.5px] text-fg-3">{r.pet_name ?? "—"} · {ago(r.created_at)}</span></span> },
          { key: "source", label: "Origem", render: (r) => label("source", r.source) },
          { key: "location_status", label: "Localização", render: (r) => <StatusBadge status={r.location_status}>{label("locStatus", r.location_status)}</StatusBadge> },
          { key: "precision", label: "Precisão", render: (r) => r.precision_level ? <span>{label("precision", r.precision_level)}{r.accuracy_m ? <span className="text-fg-3"> · ±{Math.round(r.accuracy_m)} m</span> : ""}</span> : <span className="text-fg-3">—</span> },
          { key: "map", label: "", hideOnMobile: false, render: (r) => r.location_id ? <span className="inline-flex items-center gap-1 text-[13px] font-semibold text-secondary dark:text-peach"><MapPin className="h-3.5 w-3.5" />Ver no mapa</span> : null },
        ]}
      />
    </>
  );
}

// ---------------------------------------------------------------- Mapa

type Loc = { id: string; latitude: number; longitude: number; accuracy_m: number | null; method: string; precision_level: string; created_at: string; pet_name: string | null; pet_id: string | null };
const precisionColor: Record<string, string> = { HIGH: "var(--success)", MEDIUM: "var(--warning)", LOW: "var(--danger)", MANUAL: "var(--info)" };

export function MapPage() {
  const [sp, setSp] = useSearchParams();
  const pet = sp.get("pet") ?? "";
  const [days, setDays] = useState(90);
  const pets = useFetch<{ items: PetOpt[] }>("/customer/pets");
  const locs = useFetch<{ items: Loc[] }>(`/customer/locations?days=${days}${pet ? `&pet_id=${pet}` : ""}`);
  const [focus, setFocus] = useState<string | null>(sp.get("loc"));
  const points: MapPoint[] = useMemo(() => (locs.data?.items ?? []).map((l) => ({
    id: l.id, lat: l.latitude, lng: l.longitude, accuracy: l.method === "GPS" ? l.accuracy_m : null, color: precisionColor[l.precision_level],
    label: (
      <div className="text-sm">
        <b>{l.pet_name}</b><br />{dt(l.created_at)}<br />
        Precisão {label("precision", l.precision_level).toLowerCase()}{l.accuracy_m ? ` (±${Math.round(l.accuracy_m)} m)` : ""}<br />
        <a target="_blank" rel="noreferrer" href={`https://www.google.com/maps/search/?api=1&query=${l.latitude},${l.longitude}`}>Abrir rota no Google Maps</a>
      </div>
    ),
  })), [locs.data]);
  const items = locs.data?.items ?? [];
  return (
    <>
      <PageHeader title="Mapa de localizações" description="Pontos compartilhados por quem encontrou seus animais. Visíveis somente para você."
        actions={<>
          <Select aria-label="Animal" value={pet} wrapperClassName="w-full sm:w-auto sm:min-w-[180px]" onChange={(e) => { const n = new URLSearchParams(sp); if (e.target.value) n.set("pet", e.target.value); else n.delete("pet"); setSp(n); }}
            options={[["", "Todos os animais"], ...(pets.data?.items ?? []).map((p) => [p.id, p.name] as [string, string])]} />
          <PeriodPicker value={days} onChange={setDays} />
        </>} />
      {locs.error ? <ErrorState message={locs.error} onRetry={locs.reload} /> : (
        <div className="grid gap-4 xl:grid-cols-[1fr_340px]">
          <Card padded={false} className="overflow-hidden p-2">
            <Suspense fallback={<div className="h-[520px] animate-shimmer rounded-xl bg-sunken" />}>
              {!locs.data ? <div className="h-[520px] animate-shimmer rounded-xl bg-sunken" /> : <MapView points={points} focus={focus} height={520} />}
            </Suspense>
            <div className="flex flex-wrap gap-x-4 gap-y-1 px-3 pb-2 pt-3 text-[12.5px] text-fg-2">
              {Object.entries(precisionColor).map(([k, c]) => <span key={k} className="flex items-center gap-1.5"><span className="h-2.5 w-2.5 rounded-full" style={{ background: c }} />{label("precision", k)}</span>)}
              <span className="text-fg-3">· O círculo indica a margem de erro do GPS</span>
            </div>
          </Card>
          <Card padded={false}>
            <div className="p-5 pb-2"><CardHeader className="mb-0" title="Ocorrências" description={`${items.length} no período`} /></div>
            {!locs.data ? <div className="p-5"><LoadingState rows={3} /></div> : items.length === 0 ? (
              <EmptyState compact icon={<MapPin className="h-5 w-5" />} title="Nenhuma localização no período">Quando alguém compartilhar a localização ao ler a tag, o ponto aparece aqui.</EmptyState>
            ) : (
              <ul className="max-h-[520px] divide-y divide-line overflow-y-auto">
                {items.map((l) => (
                  <li key={l.id}>
                    <button onClick={() => setFocus(l.id)} className={cx("flex w-full items-start gap-3 px-5 py-3 text-left transition-colors hover:bg-surface-2", focus === l.id && "bg-accent-soft")}>
                      <span className="mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: precisionColor[l.precision_level] }} aria-hidden />
                      <span className="min-w-0 flex-1">
                        <span className="block text-sm font-medium text-fg">{l.pet_name}</span>
                        <span className="text-[12.5px] text-fg-3">{dt(l.created_at)} · {l.method === "MANUAL" ? "ponto marcado no mapa" : `GPS ±${Math.round(l.accuracy_m ?? 0)} m`}</span>
                      </span>
                      <Badge tone={l.precision_level === "HIGH" ? "success" : l.precision_level === "LOW" ? "danger" : l.precision_level === "MANUAL" ? "info" : "warning"}>{label("precision", l.precision_level)}</Badge>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      )}
    </>
  );
}

