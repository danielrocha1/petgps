import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { AlertTriangle, CheckCircle2, Heart, Loader2, LocateFixed, Lock, MessageCircle, Phone, PawPrint, RefreshCw, ShieldCheck, WifiOff } from "lucide-react";
import { api, ApiError } from "../../lib/api";
import { can, homeFor, useAuth, type Me } from "../../lib/auth";
import { salesWhatsAppUrl } from "../../lib/contact";
import { g, label } from "../../lib/format";
import { Button, Logo, cx } from "../../ds";


type PublicPet = {
  name: string; species: string; breed: string | null; sex: string; age_years: number | null; size: string | null; color: string | null;
  photo_url: string | null; photos?: string[]; status: string; lost_since: string | null; lost_report?: string; physical_traits: string; behavior: string; public_message: string;
  medical_info?: string; medical_critical: boolean; has_whatsapp: boolean; has_call: boolean;
  emergency_contacts: { name: string; relationship: string; phone: string }[];
};
type TagResp = { state: "active"; scan_id: string; scan_token: string; pet: PublicPet } | { state: "not_activated"; code: string };
type LocState = "idle" | "requesting" | "obtained" | "registered" | "denied" | "unavailable" | "timeout" | "network" | "insecure";

export default function PetPublic() {
  const { code = "" } = useParams();
  const [sp] = useSearchParams();
  const [data, setData] = useState<TagResp | null>(null);
  const [loadErr, setLoadErr] = useState<"unavailable" | "network" | null>(null);
  const [loc, setLoc] = useState<LocState>("idle");
  const [precision, setPrecision] = useState<{ level: string; acc?: number } | null>(null);
  const asked = useRef(false);
  const [contactBusy, setContactBusy] = useState<string | null>(null);
  const [contactErr, setContactErr] = useState<string | null>(null);

  const load = () => {
    setLoadErr(null);
    api.get<TagResp>(`/public/tags/${encodeURIComponent(code)}${sp.get("s") ? `?s=${encodeURIComponent(sp.get("s")!)}` : ""}`)
      .then(setData)
      .catch((e: ApiError) => setLoadErr(e.status === 0 ? "network" : "unavailable"));
  };
  useEffect(() => { load(); }, [code]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { if (data?.state === "active") document.title = `${data.pet.name} — PETGPS`; }, [data]);

  // A localização vem do GPS do celular de quem leu a tag. O pedido é feito assim que a página abre;
  // o navegador mostra a janela "Permitir localização?" (nenhum site acessa o GPS sem essa autorização).
  const shareLocation = () => {
    if (data?.state !== "active") return;
    const { scan_id, scan_token } = data;
    const report = (status: string) => api.post(`/public/scans/${scan_id}/location-status`, { token: scan_token, status }).catch(() => undefined);
    if (!window.isSecureContext) return setLoc("insecure");
    if (!("geolocation" in navigator)) { setLoc("unavailable"); report("UNAVAILABLE"); return; }
    setLoc("requesting");
    navigator.geolocation.getCurrentPosition(
      async (pos) => {
        setLoc("obtained");
        try {
          const r = await api.post<{ precision_level: string }>(`/public/scans/${scan_id}/location`, {
            token: scan_token, latitude: pos.coords.latitude, longitude: pos.coords.longitude,
            accuracy: Number.isFinite(pos.coords.accuracy) ? pos.coords.accuracy : null, method: "GPS", consent: true, captured_at: Math.round(pos.timestamp),
          });
          setPrecision({ level: r.precision_level, acc: pos.coords.accuracy });
          setLoc("registered");
        } catch { setLoc("network"); }
      },
      (err) => {
        const st = err.code === err.PERMISSION_DENIED ? "denied" : err.code === err.TIMEOUT ? "timeout" : "unavailable";
        setLoc(st);
        report(st === "denied" ? "DENIED" : st === "timeout" ? "TIMEOUT" : "UNAVAILABLE");
      },
      { enableHighAccuracy: true, timeout: 20000, maximumAge: 0 }
    );
  };
  useEffect(() => {
    if (data?.state === "active" && !asked.current) { asked.current = true; shareLocation(); }
  }, [data]); // eslint-disable-line react-hooks/exhaustive-deps

  if (loadErr === "unavailable") return <Unavailable />;
  if (loadErr === "network") return (
    <Shell><Message icon={<WifiOff className="h-7 w-7" />} title="Sem conexão" action={<Button size="lg" icon={<RefreshCw className="h-4 w-4" />} onClick={load}>Tentar novamente</Button>}>
      Não conseguimos abrir a identificação. Verifique a internet do celular e tente de novo.
    </Message></Shell>
  );
  if (!data) return (
    <Shell>
      <div className="h-[44vh] min-h-[260px] animate-shimmer bg-navy/90" />
      <div className="-mt-6 space-y-3 rounded-t-[28px] bg-cream p-5"><div className="h-6 w-2/3 animate-shimmer rounded bg-n-150" /><div className="h-40 animate-shimmer rounded-2xl bg-white" /></div>
      <span className="sr-only" role="status">Abrindo identificação…</span>
    </Shell>
  );
  if (data.state === "not_activated") return <NotActivated code={data.code} />;

  const { pet, scan_id, scan_token } = data;
  const lost = pet.status === "LOST";
  const o = pet.sex === "FEMALE" ? "a" : "o";

  const contact = async (kind: "whatsapp" | "call") => {
    setContactBusy(kind); setContactErr(null);
    try { window.location.href = (await api.get<{ url: string }>(`/public/scans/${scan_id}/contact?kind=${kind}&token=${encodeURIComponent(scan_token)}`)).url; }
    catch (e) { setContactErr((e as ApiError).status === 410 ? "A página expirou. Recarregue para entrar em contato." : "Não foi possível abrir o contato agora. Tente novamente."); }
    finally { setContactBusy(null); }
  };

  const details = [pet.breed, label("sex", pet.sex), pet.age_years !== null ? `${pet.age_years} ${pet.age_years === 1 ? "ano" : "anos"}` : null].filter((x) => x && x !== "Não informado").join(" · ");

  return (
    <Shell>
      {/* Foto e identificação */}
      <header className="relative">
        <div className="h-[46vh] max-h-[440px] min-h-[290px] w-full bg-navy">
          {pet.photo_url ? <img src={pet.photo_url} alt={`Foto de ${pet.name}`} fetchPriority="high" decoding="async" className="h-full w-full object-cover" />
            : <div className="flex h-full items-center justify-center"><PawPrint className="h-24 w-24 text-peach/25" aria-hidden /></div>}
        </div>
        <div className="absolute inset-0 bg-gradient-to-t from-navy via-navy/25 to-transparent" />
        <div className="absolute inset-x-4 top-4 flex items-center justify-between">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white/92 py-1 pl-1.5 pr-3 text-[12px] font-semibold text-navy shadow-sm"><ShieldCheck className="h-4 w-4 text-coral" />Identificação PETGPS</span>
          {lost && <span className="rounded-full bg-[var(--danger)] px-3 py-1 text-[12px] font-bold uppercase tracking-wide text-white shadow">Animal perdido</span>}
        </div>
        <div className="absolute inset-x-5 bottom-10 text-white">
          <h1 className="text-[34px] font-bold leading-tight tracking-tight drop-shadow-sm">Olá! Eu sou {pet.name}</h1>
          {details && <p className="mt-1 text-[15px] text-white/85">{details}</p>}
        </div>
      </header>

      <main className="relative -mt-6 space-y-4 rounded-t-[28px] bg-cream px-4 pb-10 pt-6">
        <p className="px-2 text-center text-[17px] font-semibold leading-snug text-navy">
          {pet.public_message || (lost ? `Estou ${g(pet.sex, "perdido")}. Minha família está me procurando!` : `Obrigado por ajudar ${o} ${pet.name}!`)}
        </p>

        {pet.photos && pet.photos.length > 0 && <PhotoStrip photos={pet.photos} name={pet.name} />}

        {lost && pet.lost_report && (
          <section className="rounded-3xl bg-[var(--danger-soft)] p-5 ring-1 ring-[var(--danger)]/20">
            <h2 className="mb-2 flex items-center gap-2 text-[12px] font-bold uppercase tracking-wider text-[var(--danger)]">
              <AlertTriangle className="h-4 w-4" aria-hidden /> Como {o} {pet.name} se perdeu
              {pet.lost_since && <span className="ml-auto font-semibold normal-case tracking-normal text-n-600">{new Date(pet.lost_since).toLocaleDateString("pt-BR")}</span>}
            </h2>
            <p className="whitespace-pre-line text-[15px] leading-relaxed text-navy">{pet.lost_report}</p>
          </section>
        )}

        <section aria-live="polite" className="rounded-3xl bg-white p-5 shadow-sm ring-1 ring-black/5">
          <LocationBlock state={loc} name={pet.name} o={o} precision={precision} onShare={shareLocation} />
        </section>

        {/* Contato — nunca bloqueado pela localização */}
        <div className="space-y-2.5">
          {pet.has_whatsapp && (
            <button onClick={() => contact("whatsapp")} disabled={contactBusy !== null}
              className="flex h-14 w-full items-center justify-center gap-2.5 rounded-2xl bg-navy text-[16px] font-semibold text-white shadow-md transition active:scale-[0.98] disabled:opacity-70">
              {contactBusy === "whatsapp" ? <Loader2 className="h-5 w-5 animate-spin" /> : <MessageCircle className="h-5 w-5" />} Falar com a família no WhatsApp
            </button>
          )}
          {pet.has_call && (
            <button onClick={() => contact("call")} disabled={contactBusy !== null}
              className="flex h-14 w-full items-center justify-center gap-2.5 rounded-2xl bg-white text-[16px] font-semibold text-navy ring-1 ring-black/10 transition active:scale-[0.98] disabled:opacity-70">
              {contactBusy === "call" ? <Loader2 className="h-5 w-5 animate-spin" /> : <Phone className="h-5 w-5" />} Ligar para a família
            </button>
          )}
          {contactErr && <p role="alert" className="text-center text-sm font-medium text-[var(--danger)]">{contactErr}</p>}
          <p className="flex items-center justify-center gap-1.5 text-[12.5px] text-n-600"><Lock className="h-3.5 w-3.5" aria-hidden />Seus dados vão somente para a família d{o} {pet.name}.</p>
        </div>

        {pet.medical_info && (
          <section className={cx("rounded-3xl p-5 ring-1", pet.medical_critical ? "bg-[var(--danger-soft)] ring-[var(--danger)]/20" : "bg-white ring-black/5")}>
            <h2 className="mb-2 flex items-center gap-2 text-[12px] font-bold uppercase tracking-wider text-n-600">
              <AlertTriangle className={cx("h-4 w-4", pet.medical_critical ? "text-[var(--danger)]" : "text-[var(--warning)]")} aria-hidden /> Informação de saúde
              {pet.medical_critical && <span className="ml-auto rounded-full bg-[var(--danger)] px-2 py-0.5 text-[10px] text-white">Importante</span>}
            </h2>
            <p className="whitespace-pre-line text-[15px] text-navy">{pet.medical_info}</p>
          </section>
        )}

        {(pet.behavior || pet.physical_traits || pet.color || pet.size) && (
          <section className="rounded-3xl bg-white p-5 shadow-sm ring-1 ring-black/5">
            <h2 className="mb-3 flex items-center gap-2 text-[12px] font-bold uppercase tracking-wider text-n-600"><Heart className="h-4 w-4 text-coral" aria-hidden /> Sobre mim</h2>
            <dl className="space-y-3 text-[15px]">
              {pet.behavior && <Info k="Comportamento" v={pet.behavior} />}
              {pet.physical_traits && <Info k="Como me reconhecer" v={pet.physical_traits} />}
              {(pet.color || pet.size) && <Info k="Aparência" v={[pet.color, pet.size && `porte ${label("size", pet.size).toLowerCase()}`].filter(Boolean).join(", ")} />}
            </dl>
          </section>
        )}

        {pet.emergency_contacts.length > 0 && (
          <section className="rounded-3xl bg-white p-5 shadow-sm ring-1 ring-black/5">
            <h2 className="mb-3 text-[12px] font-bold uppercase tracking-wider text-n-600">Outros contatos da família</h2>
            <ul className="space-y-2">
              {pet.emergency_contacts.map((c, i) => (
                <li key={i} className="flex items-center justify-between gap-2">
                  <span className="text-[15px] text-navy"><b>{c.name}</b>{c.relationship && <span className="text-n-600"> · {c.relationship}</span>}</span>
                  <a href={`tel:+${c.phone}`} className="inline-flex h-11 items-center gap-1.5 rounded-xl bg-[var(--peach-50)] px-4 text-sm font-semibold text-[var(--accent-fg)]"><Phone className="h-4 w-4" />Ligar</a>
                </li>
              ))}
            </ul>
          </section>
        )}

        <footer className="pt-4 text-center text-[12px] text-n-600">
          <Logo />
          <p className="mt-2">Identificação inteligente para animais · <Link className="underline" to="/privacidade">Privacidade</Link></p>
        </footer>
      </main>

    </Shell>
  );
}

function Info({ k, v }: { k: string; v: string }) {
  return <div><dt className="text-[13px] font-semibold text-n-600">{k}</dt><dd className="whitespace-pre-line text-navy">{v}</dd></div>;
}

function LocationBlock({ state, name, o, precision, onShare }: { state: LocState; name: string; o: string; precision: { level: string; acc?: number } | null; onShare: () => void }) {
  if (state === "registered") return (
    <div className="text-center">
      <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-[var(--success-soft)] text-[var(--success)] animate-pop"><CheckCircle2 className="h-8 w-8" /></span>
      <p className="mt-3 text-[19px] font-bold text-navy">Localização enviada!</p>
      <p className="mt-1 text-[15px] text-n-600">A família d{o} {name} já foi avisada. Se puder, fique por perto ou fale com eles pelo WhatsApp.</p>
      {precision?.level === "LOW" && (
        <div className="mt-4 rounded-2xl bg-[var(--warning-soft)] p-3 text-left text-[14px] text-navy">
          O sinal de GPS estava fraco{precision.acc ? ` (cerca de ${Math.round(precision.acc)} m)` : ""}. Se puder, vá para um local aberto e envie de novo.
          <button onClick={onShare} className="mt-2 flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-white font-semibold text-navy ring-1 ring-black/10"><RefreshCw className="h-4 w-4" />Enviar localização novamente</button>
        </div>
      )}
    </div>
  );

  const progress = (text: string) => <p className="flex items-center justify-center gap-2.5 py-3 text-[16px] font-semibold text-navy"><Loader2 className="h-5 w-5 animate-spin" />{text}</p>;
  if (state === "requesting") return (
    <div className="text-center">
      {progress("Buscando sua localização…")}
      <p className="text-[14px] text-n-600">Se o celular perguntar, toque em <b className="text-navy">Permitir</b>. A localização vai somente para a família d{o} {name}, para ajudar no reencontro.</p>
    </div>
  );
  if (state === "obtained") return progress("Localização obtida. Avisando a família…");

  const fallback: Partial<Record<LocState, [string, string]>> = {
    denied: ["A localização não foi permitida", "Para ajudar a família a encontrar o animal, ative a localização do celular e permita o acesso para este site nas configurações do navegador. Você também pode falar com a família pelo WhatsApp."],
    timeout: ["O GPS demorou para responder", "Tente de novo em um lugar aberto, com a localização do celular ativada."],
    unavailable: ["Não conseguimos acessar o GPS", "Verifique se a localização do celular está ativada e tente de novo."],
    network: ["A conexão falhou", "A localização não chegou. Verifique a internet e tente novamente."],
    insecure: ["Conexão não segura", "A localização só pode ser enviada em conexão segura. Use o WhatsApp abaixo."],
  };
  if (fallback[state]) {
    const [t, d] = fallback[state]!;
    return (
      <div>
        <p className="text-[17px] font-bold text-navy">{t}</p>
        <p className="mt-1 text-[15px] text-n-600">{d}</p>
        {state !== "insecure" && (
          <button onClick={onShare} className="mt-4 flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-coral font-semibold text-white"><RefreshCw className="h-4 w-4" />Tentar novamente</button>
        )}
      </div>
    );
  }
  return (
    <div>
      <div className="flex items-start gap-3">
        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-[var(--peach-50)] text-coral"><LocateFixed className="h-6 w-6" /></span>
        <div>
          <p className="text-[18px] font-bold leading-snug text-navy">Encontrou {o} {name}?</p>
          <p className="mt-1 text-[15px] leading-relaxed text-n-600">Sua localização será enviada ao responsável pelo animal para ajudar no reencontro. Ela não fica pública.</p>
        </div>
      </div>
      <button onClick={onShare} className="mt-4 flex h-14 w-full items-center justify-center gap-2.5 rounded-2xl bg-coral text-[16px] font-semibold text-white shadow-md transition active:scale-[0.98]">
        <LocateFixed className="h-5 w-5" /> Enviar minha localização
      </button>
      <p className="mt-1 flex items-center justify-center gap-1.5 text-[12.5px] text-n-600"><ShieldCheck className="h-3.5 w-3.5" aria-hidden />O navegador vai pedir sua permissão. Você pode recusar.</p>
    </div>
  );
}

function Shell({ children }: { children: ReactNode }) {
  return <div className="mx-auto min-h-dvh max-w-[480px] bg-cream sm:my-6 sm:min-h-0 sm:overflow-hidden sm:rounded-[32px] sm:shadow-lg">{children}</div>;
}

function Message({ icon, title, children, action }: { icon: ReactNode; title: string; children: ReactNode; action?: ReactNode }) {
  return (
    <div className="px-6 py-14 text-center">
      <Logo />
      <span className="mx-auto mt-10 flex h-16 w-16 items-center justify-center rounded-2xl bg-white text-navy shadow-sm ring-1 ring-black/5">{icon}</span>
      <h1 className="mt-5 text-[24px] font-bold tracking-tight text-navy">{title}</h1>
      <p className="mx-auto mt-2 max-w-sm text-[15px] leading-relaxed text-n-600">{children}</p>
      {action && <div className="mt-7">{action}</div>}
    </div>
  );
}

function Unavailable() {
  return <Shell><Message icon={<PawPrint className="h-7 w-7" />} title="Identificação indisponível">Esta identificação não está ativa no momento. Se você encontrou um animal, uma clínica veterinária próxima pode ajudar a localizar a família.</Message></Shell>;
}

const tagPrimary = "flex h-14 w-full items-center justify-center rounded-2xl bg-navy text-[16px] font-semibold text-white shadow-md";
const tagSecondary = "flex h-12 w-full items-center justify-center rounded-2xl bg-white text-[15px] font-semibold text-navy ring-1 ring-black/10";

/** Admin ou parceiro logado leu uma tag nova: leva direto à venda, com o código já preenchido. */
function StaffNotActivated({ code, me }: { code: string; me: Me }) {
  const admin = me.role === "SUPER_ADMIN" || me.role === "ADMIN";
  const allowed = admin ? can(me, "admin.users") && can(me, "admin.tags") : can(me, "partner.customers") && can(me, "partner.tags");
  const sale = admin ? "/admin/vendas" : "/parceiro/clientes";
  const q = `tag=${encodeURIComponent(code)}`;
  const [tag, setTag] = useState<{ state: "available" | "partner_stock" | "not_in_stock" | "unavailable"; partner_name?: string | null } | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const check = () => {
    setErr(null);
    api.get<NonNullable<typeof tag>>(`${admin ? "/admin" : "/partner"}/tags/check?code=${encodeURIComponent(code)}`).then(setTag).catch((e: ApiError) => setErr(e.message));
  };
  useEffect(() => { if (allowed) check(); }, [code, allowed]); // eslint-disable-line react-hooks/exhaustive-deps
  const name = <span className="whitespace-nowrap font-mono">{code}</span>;
  const panel = <Link to={homeFor(me)} className={tagSecondary}>Ir para o painel</Link>;
  const icon = <ShieldCheck className="h-7 w-7 text-coral" />;

  if (!allowed) return <Message icon={<Lock className="h-7 w-7" />} title="Tag nova" action={panel}>Seu acesso não permite ativar tags. Peça a quem administra a conta.</Message>;
  if (err) return <Message icon={<WifiOff className="h-7 w-7" />} title="Não foi possível conferir a tag" action={<button onClick={check} className={tagPrimary}>Tentar novamente</button>}>{err}</Message>;
  if (!tag) return <Message icon={icon} title="Conferindo a tag…" action={<div className="h-14 animate-shimmer rounded-2xl bg-n-150" role="status" aria-label="Carregando" />}>{name}</Message>;
  if (tag.state === "partner_stock") return (
    <Message icon={<AlertTriangle className="h-7 w-7" />} title="Tag do estoque de um parceiro" action={<div className="space-y-3"><Link to={`/admin/tags?q=${encodeURIComponent(code)}`} className={tagPrimary}>Ver no estoque</Link>{panel}</div>}>
      A tag {name} está com <b>{tag.partner_name ?? "um parceiro"}</b>. Quem ativa é o parceiro. Para vender direto, devolva a tag ao estoque central.
    </Message>
  );
  if (tag.state === "not_in_stock") return (
    <Message icon={<AlertTriangle className="h-7 w-7" />} title="Tag fora do seu estoque"
      action={<div className="space-y-3"><a href={salesWhatsAppUrl(`Olá! Sou parceiro (${me.partner_name ?? me.name}) e a tag ${code} não aparece no meu estoque.`)} target="_blank" rel="noopener noreferrer" className={tagPrimary}>Falar com a PETGPS</a><Link to="/parceiro/tags" className={tagSecondary}>Ver meu estoque</Link></div>}>
      A tag {name} não está no estoque da sua unidade, por isso não pode ser ativada por aqui.
    </Message>
  );
  if (tag.state === "unavailable") return <Message icon={<Lock className="h-7 w-7" />} title="Tag indisponível" action={panel}>A tag {name} não está mais disponível para ativação.</Message>;
  return (
    <Message icon={icon} title="Tag pronta para vender"
      action={<div className="space-y-3"><Link to={`${sale}?novo=1&${q}`} className={tagPrimary}>Ativar para cliente novo</Link><Link to={`${sale}?${q}`} className={tagSecondary}>Cliente já cadastrado</Link></div>}>
      A tag {name} está no {admin ? "estoque central" : "estoque da sua unidade"}. O código já vai preenchido.
    </Message>
  );
}

function NotActivated({ code }: { code: string }) {
  const { me, loading } = useAuth();
  const activate = `/app/ativar?code=${encodeURIComponent(code)}`;
  if (me && me.role !== "CUSTOMER") return <Shell><StaffNotActivated code={code} me={me} /></Shell>;
  const actions = loading ? <div className="h-14 animate-shimmer rounded-2xl bg-n-150" role="status" aria-label="Carregando" />
    : me ? <Link to={activate} className={tagPrimary}>Ativar esta tag</Link>
    : (
      <div className="space-y-3">
        <Link to={`/cadastro?tag=${encodeURIComponent(code)}`} className={tagPrimary}>Cadastrar meu pet</Link>
        <Link to={`/entrar?next=${encodeURIComponent(activate)}`} className={tagSecondary}>Já tenho conta</Link>
      </div>
    );
  return (
    <Shell>
      <Message icon={<ShieldCheck className="h-7 w-7 text-coral" />} title="Tag nova, pronta para ativar" action={actions}>
        A tag <span className="whitespace-nowrap font-mono">{code}</span> ainda não está vinculada a um animal.{" "}
        Se ela é sua, ative agora: leva poucos minutos.{!loading && !me && <> <b className="text-navy">A primeira tag vem com 1 mês grátis.</b></>}
      </Message>
      {!loading && !me && (
        <ol className="mx-6 mb-6 space-y-3 rounded-2xl bg-white p-5 text-[14.5px] text-navy ring-1 ring-black/5">
          {["Cadastre seu pet", "Informe seus dados", "Pronto: a tag já fica ativa"].map((t, i) => (
            <li key={t} className="flex items-center gap-3"><span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-cream text-[13px] font-bold">{i + 1}</span>{t}</li>
          ))}
        </ol>
      )}
      <div className="space-y-2 px-6 pb-10 text-center text-[13px] text-n-600">
        <p>Precisa de ajuda? <a href={salesWhatsAppUrl(`Olá! Tenho a tag PETGPS ${code} e preciso de ajuda para ativar.`)} target="_blank" rel="noopener noreferrer" className="font-semibold text-navy underline underline-offset-2">Fale com a PETGPS</a></p>
        <p>Encontrou um animal com esta tag? Ela ainda não tem um responsável cadastrado.</p>
      </div>
    </Shell>
  );
}

/** Fotos extras do animal: ajudam quem encontrou a confirmar que é ele. Toque para ampliar. */
function PhotoStrip({ photos, name }: { photos: string[]; name: string }) {
  const [open, setOpen] = useState<number | null>(null);
  return (
    <section aria-label={`Mais fotos de ${name}`}>
      <ul className="-mx-4 flex snap-x gap-2.5 overflow-x-auto px-4 pb-1">
        {photos.map((src, i) => (
          <li key={src} className="shrink-0 snap-start">
            <button onClick={() => setOpen(i)} className="block h-24 w-24 overflow-hidden rounded-2xl bg-navy/10 ring-1 ring-black/5" aria-label={`Ampliar foto ${i + 1} de ${name}`}>
              <img src={src} alt="" loading="lazy" decoding="async" className="h-full w-full object-cover" />
            </button>
          </li>
        ))}
      </ul>
      {open !== null && (
        <div role="dialog" aria-modal="true" aria-label={`Foto de ${name}`} className="fixed inset-0 z-50 flex items-center justify-center bg-black/90 p-4" onClick={() => setOpen(null)}>
          <img src={photos[open]} alt={`Foto de ${name}`} className="max-h-full max-w-full rounded-xl object-contain" />
          <button onClick={() => setOpen(null)} className="absolute right-4 top-4 h-11 rounded-full bg-white/15 px-4 text-[15px] font-semibold text-white">Fechar</button>
        </div>
      )}
    </section>
  );
}
