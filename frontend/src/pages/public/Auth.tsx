import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { REFERRAL_KEY, salesWhatsAppUrl } from "../../lib/contact";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { Bell, CheckCircle2, MailCheck, MapPin, Nfc, ShieldCheck, XCircle } from "lucide-react";
import { api } from "../../lib/api";
import { homeFor, useAuth, type Me } from "../../lib/auth";
import { Alert, Button, Input, Logo, useForm } from "../../ds";

const safeNext = (n: string | null) => (n && n.startsWith("/") && !n.startsWith("//") ? n : null);

function AuthShell({ title, subtitle, children }: { title: string; subtitle?: ReactNode; children: ReactNode }) {
  return (
    <div className="grid min-h-dvh lg:grid-cols-[1fr_minmax(480px,560px)]">
      <aside className="relative hidden overflow-hidden bg-navy p-12 text-white lg:flex lg:flex-col">
        <div className="pointer-events-none absolute -right-32 -top-32 h-96 w-96 rounded-full bg-coral/60 blur-3xl" aria-hidden />
        <div className="pointer-events-none absolute -bottom-40 -left-20 h-96 w-96 rounded-full bg-peach/10 blur-3xl" aria-hidden />
        <Link to="/" className="relative"><Logo light /></Link>
        <div className="relative mt-auto max-w-md">
          <p className="type-label text-peach">Identificação · Localização · Reencontro</p>
          <h2 className="mt-3 text-[34px] font-bold leading-tight tracking-tight">Quem encontra seu pet consegue avisar você em segundos.</h2>
          <ul className="mt-8 space-y-4 text-[15px] text-white/80">
            {[[Nfc, "Tag NFC e QR Code com endereço exclusivo"], [MapPin, "Localização compartilhada só com permissão"], [Bell, "Alerta imediato por e-mail e WhatsApp"], [ShieldCheck, "Seus dados protegidos — nada público sem você querer"]].map(([I, t]) => {
              const Icon = I as typeof Nfc;
              return <li key={t as string} className="flex items-center gap-3"><span className="flex h-9 w-9 items-center justify-center rounded-xl bg-white/8 text-peach"><Icon className="h-4.5 w-4.5" /></span>{t as string}</li>;
            })}
          </ul>
        </div>
      </aside>
      <main className="flex flex-col bg-bg px-5 py-8 sm:px-10">
        <Link to="/" className="lg:hidden"><Logo /></Link>
        <div className="mx-auto my-auto w-full max-w-[400px] py-10 animate-rise">
          <h1 className="type-h1 text-fg">{title}</h1>
          {subtitle && <div className="mt-2 text-[14.5px] text-fg-3">{subtitle}</div>}
          <div className="mt-8">{children}</div>
        </div>
        <p className="text-center text-[12px] text-fg-3"><Link to="/termos" className="hover:underline">Termos</Link> · <Link to="/privacidade" className="hover:underline">Privacidade</Link></p>
      </main>
    </div>
  );
}

const linkCls = "font-semibold text-secondary underline-offset-2 hover:underline dark:text-peach";

export function Login() {
  const f = useForm({ email: "", password: "" });
  const { setMe } = useAuth();
  const nav = useNavigate();
  const [sp] = useSearchParams();
  const next = safeNext(sp.get("next"));
  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    f.submit(async () => { const me = await api.post<Me>("/auth/login", f.values); setMe(me); nav(next ?? homeFor(me), { replace: true }); });
  };
  return (
    <AuthShell title="Entrar na sua conta" subtitle={<>Ainda não tem conta? Ela é criada na compra da tag. <Link className={linkCls} to="/cadastro">Saiba como</Link></>}>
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

/** O autocadastro foi desativado: a conta é criada por quem vende a tag (equipe PETGPS ou parceiro). */
export function Register() {
  const [sp] = useSearchParams();
  const code = (sp.get("indicacao") ?? "").toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 12);
  // guarda o código do amigo: a assinatura usa depois, quando a conta já existir
  useEffect(() => { if (code) try { localStorage.setItem(REFERRAL_KEY, code); } catch { /* modo privado */ } }, [code]);
  const msg = code ? `Olá! Fui indicado(a) por um amigo (código ${code}) e quero a tag PETGPS.` : undefined;
  return (
    <AuthShell title="Sua conta nasce com a tag" subtitle="Não há cadastro pelo site. A conta é criada no momento da compra.">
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
