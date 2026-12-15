import { lazy, useEffect, useState, type FormEvent } from "react";
import { REFERRAL_KEY, salesWhatsAppUrl } from "../../lib/contact";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { CheckCircle2, MailCheck, XCircle } from "lucide-react";
import { api } from "../../lib/api";
import { homeFor, useAuth, type Me } from "../../lib/auth";
import { Alert, Button, Input, useForm } from "../../ds";
import { AuthShell, linkCls } from "../../components/AuthShell";

const TagSignup = lazy(() => import("./TagSignup"));

const safeNext = (n: string | null) => (n && n.startsWith("/") && !n.startsWith("//") ? n : null);

/** Código da tag quando o destino depois do login é a ativação (/app/ativar?code=...). */
const tagFromNext = (next: string | null) => (next?.startsWith("/app/ativar?") ? new URLSearchParams(next.split("?")[1]).get("code") : null);

export function Login() {
  const f = useForm({ email: "", password: "" });
  const { setMe } = useAuth();
  const nav = useNavigate();
  const [sp] = useSearchParams();
  const next = safeNext(sp.get("next"));
  const tag = tagFromNext(next);
  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    f.submit(async () => { const me = await api.post<Me>("/auth/login", f.values); setMe(me); nav(next ?? homeFor(me), { replace: true }); });
  };
  return (
    <AuthShell title="Entrar na sua conta" subtitle={tag
      ? <>Entre para ativar a tag <span className="font-mono">{tag}</span>. Ainda não tem conta? <Link className={linkCls} to={`/cadastro?tag=${encodeURIComponent(tag)}`}>Cadastre seu pet</Link></>
      : <>Ainda não tem conta? <Link className={linkCls} to="/cadastro">Saiba como criar</Link></>}>
      <form onSubmit={onSubmit} className="space-y-4" noValidate>
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="E-mail" type="email" autoComplete="email" required autoFocus {...f.bind("email")} />
        <Input label="Senha" type="password" autoComplete="current-password" required {...f.bind("password")} />
        <div className="flex justify-end"><Link to="/esqueci-senha" className={`text-[13px] ${linkCls}`}>Esqueci minha senha</Link></div>
        <Button type="submit" size="lg" block loading={f.busy}>Entrar</Button>
      </form>
    </AuthShell>
  );
}

/** Sem tag não há autocadastro: a página explica como conseguir uma. Com a tag (?tag=código) abre o cadastro. */
export function Register() {
  const [sp] = useSearchParams();
  const tag = sp.get("tag");
  return tag !== null ? <TagSignup key={tag} initialCode={tag.trim()} /> : <RegisterInfo />;
}

function RegisterInfo() {
  const [sp] = useSearchParams();
  const code = (sp.get("indicacao") ?? "").toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 12);
  // guarda o código do amigo: a assinatura usa depois, quando a conta já existir
  useEffect(() => { if (code) try { localStorage.setItem(REFERRAL_KEY, code); } catch { /* modo privado */ } }, [code]);
  const msg = code ? `Olá! Fui indicado(a) por um amigo (código ${code}) e quero a tag PETGPS.` : undefined;
  return (
    <AuthShell title="Sua conta nasce com a tag" subtitle="Ela é criada na compra ou por você, ao ler a tag.">
      {code && (
        <Alert tone="success" title="Você foi indicado(a) por um amigo" className="mb-5">
          Use o código <b>{code}</b> ao escolher o plano e ganhe o 1º mês grátis. Ele já fica salvo neste aparelho.
        </Alert>
      )}
      <ol className="space-y-4">
        {[
          ["Compre a tag", "Com a equipe PETGPS ou numa clínica ou pet shop parceiro."],
          ["Cadastramos você e seu animal", "E ativamos a tag na hora, já vinculada ao seu pet."],
          ["Defina sua senha", "Você recebe um e-mail com o link. Depois é só entrar e escolher o plano."],
        ].map(([t, d], i) => (
          <li key={t} className="flex gap-3">
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-accent-soft text-[13px] font-bold text-on-accent-soft">{i + 1}</span>
            <span><span className="block text-sm font-semibold text-fg">{t}</span><span className="block text-[13px] text-fg-3">{d}</span></span>
          </li>
        ))}
      </ol>
      <div className="mt-7 space-y-2.5">
        <Link to="/cadastro?tag=" className="block"><Button size="lg" block>Já tenho a tag</Button></Link>
        <a href={salesWhatsAppUrl(msg)} target="_blank" rel="noopener noreferrer" className="block"><Button size="lg" variant="secondary" block>Falar com a PETGPS</Button></a>
        <Link to="/entrar" className="block"><Button size="lg" variant="outline" block>Já recebi o convite: entrar</Button></Link>
      </div>
      <p className="mt-5 text-center text-[12.5px] text-fg-3">O convite expirou? Use <Link className={linkCls} to="/esqueci-senha">Esqueci minha senha</Link> com o mesmo e-mail.</p>
    </AuthShell>
  );
}

export function ForgotPassword() {
  const f = useForm({ email: "" });
  const [done, setDone] = useState(false);
  return (
    <AuthShell title="Recuperar acesso" subtitle="Enviaremos um link seguro para você criar uma nova senha.">
      {done ? (
        <div className="text-center">
          <MailCheck className="mx-auto h-10 w-10 text-success" />
          <p className="mt-3 text-fg-2">Se o e-mail estiver cadastrado, o link chega em instantes. Confira também o spam.</p>
          <Link to="/entrar"><Button variant="outline" block className="mt-6">Voltar ao login</Button></Link>
        </div>
      ) : (
        <form onSubmit={(e) => { e.preventDefault(); f.submit(async () => { await api.post("/auth/forgot-password", f.values); setDone(true); }); }} className="space-y-4">
          {f.error && <Alert tone="danger">{f.error}</Alert>}
          <Input label="E-mail" type="email" autoComplete="email" required autoFocus {...f.bind("email")} />
          <Button type="submit" size="lg" block loading={f.busy}>Enviar link</Button>
          <p className="text-center text-[13px]"><Link to="/entrar" className={linkCls}>Voltar ao login</Link></p>
        </form>
      )}
    </AuthShell>
  );
}

export function ResetPassword() {
  const [sp] = useSearchParams();
  const invite = sp.get("convite") === "1";
  const f = useForm({ password: "", confirm: "" });
  const [done, setDone] = useState(false);
  return (
    <AuthShell title={invite ? "Crie sua senha" : "Nova senha"} subtitle={invite ? "Último passo para acessar o PETGPS." : undefined}>
      {done ? (
        <div className="text-center">
          <CheckCircle2 className="mx-auto h-10 w-10 text-success" />
          <p className="mt-3 text-fg-2">Senha definida com sucesso.</p>
          <Link to="/entrar"><Button size="lg" block className="mt-6">Entrar</Button></Link>
        </div>
      ) : (
        <form onSubmit={(e) => { e.preventDefault(); f.submit(async () => {
          if (f.values.password !== f.values.confirm) { f.setErrors({ confirm: "As senhas não conferem" }); throw new Error("Confira os campos."); }
          await api.post("/auth/reset-password", { token: sp.get("token") ?? "", password: f.values.password });
          setDone(true);
        }); }} className="space-y-4">
          {f.error && <Alert tone="danger">{f.error}</Alert>}
          <Input label="Nova senha" type="password" autoComplete="new-password" required hint="Mínimo de 10 caracteres, com letras e números." {...f.bind("password")} />
          <Input label="Confirme a senha" type="password" autoComplete="new-password" required {...f.bind("confirm")} />
          <Button type="submit" size="lg" block loading={f.busy}>Salvar senha</Button>
        </form>
      )}
    </AuthShell>
  );
}

/** Link "Parar de receber" dos lembretes para assinar. Pede um toque: só abrir o link não cancela nada. */
export function StopReminders() {
  const [sp] = useSearchParams();
  const [state, setState] = useState<"ask" | "busy" | "done">("ask");
  const [err, setErr] = useState<string | null>(null);
  const stop = async () => {
    setState("busy"); setErr(null);
    try { await api.post(`/public/reminders/stop?u=${encodeURIComponent(sp.get("u") ?? "")}&t=${encodeURIComponent(sp.get("t") ?? "")}`); setState("done"); }
    catch (e) { setErr((e as Error).message); setState("ask"); }
  };
  return state === "done" ? (
    <AuthShell title="Lembretes desligados" subtitle="Você não vai mais receber os convites para assinar. Os alertas da tag continuam chegando normalmente.">
      <Link to="/"><Button size="lg" variant="outline" block>Ir para o início</Button></Link>
    </AuthShell>
  ) : (
    <AuthShell title="Parar os lembretes?" subtitle="Você deixa de receber os convites para assinar um plano. Os alertas da tag e os avisos da conta continuam chegando.">
      {err && <Alert tone="danger" className="mb-4">{err}</Alert>}
      <Button size="lg" block loading={state === "busy"} onClick={stop}>Parar de receber</Button>
    </AuthShell>
  );
}

export function VerifyEmail() {
  const [sp] = useSearchParams();
  const { refresh, me } = useAuth();
  const [state, setState] = useState<"loading" | "ok" | "error">("loading");
  useEffect(() => {
    api.post("/auth/verify-email", { token: sp.get("token") ?? "" }).then(() => { setState("ok"); refresh(); }).catch(() => setState("error"));
  }, [sp, refresh]);
  return (
    <AuthShell title="Confirmação de e-mail">
      {state === "loading" && <p role="status" className="text-fg-3">Confirmando…</p>}
      {state === "ok" && (
        <div className="text-center">
          <CheckCircle2 className="mx-auto h-10 w-10 text-success" />
          <p className="mt-3 text-fg-2">E-mail confirmado! Os alertas de localização estão liberados.</p>
          <Link to={homeFor(me)}><Button size="lg" block className="mt-6">Continuar</Button></Link>
        </div>
      )}
      {state === "error" && (
        <div className="text-center">
          <XCircle className="mx-auto h-10 w-10 text-danger" />
          <p className="mt-3 text-fg-2">Link inválido ou expirado. Entre na sua conta e peça um novo link no painel.</p>
          <Link to="/entrar"><Button variant="outline" block className="mt-6">Entrar</Button></Link>
        </div>
      )}
    </AuthShell>
  );
}
