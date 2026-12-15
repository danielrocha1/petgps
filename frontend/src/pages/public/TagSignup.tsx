// Triagem de quem leu uma tag nova e ainda não tem cadastro: primeiro o pet, depois o dono.
// Conta, animal e ativação são gravados de uma vez no final; a foto sobe em seguida.
import { useEffect, useState, type FormEvent } from "react";
import { Link, Navigate } from "react-router-dom";
import { CheckCircle2, ChevronLeft, ChevronRight } from "lucide-react";
import { ApiError, api } from "../../lib/api";
import { homeFor, trialActive, useAuth } from "../../lib/auth";
import { d } from "../../lib/format";
import { salesWhatsAppUrl } from "../../lib/contact";
import { shrinkPhoto } from "../../lib/image";
import { Alert, Button, Checkbox, Input, cx, useForm } from "../../ds";
import { PetPhotoPicker, PetTriageFields, emptyPet, petToApi, usePetPhoto, type PetInput } from "../../components/PetForm";
import { AuthShell, linkCls } from "../../components/AuthShell";

const STEPS = ["Seu pet", "Seus dados"] as const;

export default function TagSignup({ initialCode }: { initialCode: string }) {
  const { me, refresh } = useAuth();
  const pet = useForm<PetInput>(emptyPet);
  const f = useForm({ tag_code: initialCode, name: "", phone: "", email: "", password: "", accept_terms: false });
  const [step, setStep] = useState(0);
  const pic = usePetPhoto();
  const { photo, preview } = pic;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [emailTaken, setEmailTaken] = useState(false);
  const [done, setDone] = useState<{ petId: string; code: string; photoErr: string | null } | null>(null);
  useEffect(() => { window.scrollTo(0, 0); }, [step, done]);

  const code = f.values.tag_code.trim();
  const activate = `/app/ativar${code ? `?code=${encodeURIComponent(code)}` : ""}`;
  const login = `/entrar?next=${encodeURIComponent(activate)}`;
  // já estava logado ao abrir a página: segue o caminho de quem tem conta
  if (me && !busy && !done) return <Navigate to={me.role === "CUSTOMER" ? activate : initialCode ? `/p/${encodeURIComponent(initialCode)}` : homeFor(me)} replace />;

  const next = (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const noName = !pet.values.name.trim(), noCode = !code;
    pet.setErrors(noName ? { name: "Informe o nome do animal" } : {});
    f.setErrors(noCode ? { tag_code: "Informe o código da tag" } : {});
    if (!noName && !noCode) setStep(1);
  };

  const finish = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const v = f.values;
    const errs: Record<string, string> = {};
    if (v.name.trim().length < 2) errs.name = "Informe seu nome";
    if (v.phone.replace(/\D/g, "").length < 10) errs.phone = "Informe DDD + número";
    if (!/^\S+@\S+\.\S+$/.test(v.email.trim())) errs.email = "Informe um e-mail válido";
    if (v.password.length < 10 || !/\d/.test(v.password) || !/\p{L}/u.test(v.password)) errs.password = "Mínimo de 10 caracteres, com letras e números";
    if (!v.accept_terms) errs.accept_terms = "É necessário aceitar para continuar";
    f.setErrors(errs);
    setError(null); setEmailTaken(false);
    if (Object.keys(errs).length) return;
    setBusy(true);
    try {
      const r = await api.post<{ pet_id: string; tag_display_code: string }>("/auth/register", {
        ...v, tag_code: code, pet: petToApi({ ...pet.values, contact_phone: v.phone, show_whatsapp: true }),
      });
      let failed: string | null = null;
      if (photo) {
        try { const fd = new FormData(); fd.append("photo", await shrinkPhoto(photo)); await api.upload(`/customer/pets/${r.pet_id}/photo`, fd); }
        catch (x) { failed = (x as Error).message; }
      }
      setDone({ petId: r.pet_id, code: r.tag_display_code, photoErr: failed });
      await refresh();
    } catch (x) {
      setError((x as Error).message);
      if (x instanceof ApiError) {
        setEmailTaken(x.code === "email_taken");
        const pe: Record<string, string> = {}, oe: Record<string, string> = {};
        for (const [k, m] of Object.entries(x.fields)) {
          if (k === "pet.profile.contact_phone") oe.phone = m;
          else if (k.startsWith("pet.")) pe[k.slice(4)] = m;
          else oe[k] = m;
        }
        pet.setErrors(pe); f.setErrors(oe);
        if (Object.keys(pe).length || oe.tag_code) setStep(0);
      }
    } finally { setBusy(false); }
  };

  const name = pet.values.name.trim();
  if (done) return (
    <AuthShell title="Tudo pronto!">
      <div className="text-center">
        {preview && !done.photoErr ? <img src={preview} alt={`Foto de ${name}`} className="mx-auto h-28 w-28 rounded-full object-cover" /> : <CheckCircle2 className="mx-auto h-12 w-12 text-success" />}
        <p className="mt-4 text-fg-2">A tag <b className="whitespace-nowrap font-mono text-fg">{done.code}</b> está ativa e agora identifica <b className="text-fg">{name}</b>.</p>
        {trialActive(me) && <p className="mt-3 rounded-xl bg-success-soft px-4 py-3 text-sm text-fg">Você ganhou <b>1 mês grátis</b>: tudo liberado até {d(me!.trial_ends_at!)}, sem cartão.</p>}
        <p className="mt-2 text-[13.5px] text-fg-3">Enviamos um e-mail para {f.values.email.trim()}. Confirme para garantir o recebimento dos alertas.</p>
        {done.photoErr && <Alert tone="warning" title="A foto não foi enviada" className="mt-4 text-left">{done.photoErr} Você pode enviá-la na página do animal.</Alert>}
        <Link to="/app" className="mt-6 block"><Button size="lg" block>Ir para o meu painel</Button></Link>
        <Link to={`/app/animais/${done.petId}`} className="mt-2.5 block"><Button size="lg" variant="outline" block>Completar o perfil de {name}</Button></Link>
      </div>
    </AuthShell>
  );

  return (
    <AuthShell title={step === 0 ? "Quem vai usar a tag?" : `Agora, os dados do dono`}
      subtitle={step === 0 ? "Comece pelo seu pet. Leva cerca de 2 minutos e você ganha 1 mês grátis, sem cartão." : `Para avisarmos você quando alguém encontrar ${name}.`}>
      <ol className="mb-5 grid grid-cols-2 gap-2" aria-label="Etapas do cadastro">
        {STEPS.map((t, i) => (
          <li key={t} aria-current={i === step ? "step" : undefined} className={cx("rounded-lg border px-3 py-2 text-[13px] font-semibold",
            i === step ? "border-transparent bg-navy text-white" : i < step ? "border-line bg-success-soft text-fg" : "border-line text-fg-3")}>{i + 1}. {t}</li>
        ))}
      </ol>
      {error && <Alert tone="danger" className="mb-4">{error}{emailTaken && <> <Link to={login} className={linkCls}>Entrar com este e-mail</Link></>}</Alert>}

      {step === 0 ? (
        <form key="pet" onSubmit={next} className="space-y-4" noValidate>
          {initialCode && !f.errors.tag_code
            ? <p className="rounded-xl bg-surface-2 px-4 py-3 text-sm text-fg-2">Tag <b className="font-mono text-fg">{initialCode}</b></p>
            : <Input label="Código da tag" required autoComplete="off" autoCapitalize="none" placeholder="abcde-fghjk" className="font-mono tracking-wider" {...f.bind("tag_code")} />}
          <PetTriageFields f={pet} />
          <PetPhotoPicker p={pic} />
          <Button type="submit" size="lg" block>Continuar<ChevronRight className="h-4 w-4" /></Button>
          <p className="text-center text-[13px] text-fg-3">Já tem conta? <Link className={linkCls} to={login}>Entrar</Link></p>
        </form>
      ) : (
        <form key="dono" onSubmit={finish} className="space-y-4" noValidate>
          <Input label="Seu nome" autoComplete="name" required autoFocus {...f.bind("name")} />
          <Input label="Seu WhatsApp, com DDD" type="tel" autoComplete="tel" required placeholder="(11) 98888-7777" hint={`Quem encontrar ${name} e ler a tag pode falar com você por ele.`} {...f.bind("phone")} />
          <Input label="E-mail" type="email" autoComplete="email" required hint="É o seu login e onde chegam os alertas." {...f.bind("email")} />
          <Input label="Crie uma senha" type="password" autoComplete="new-password" required hint="Mínimo de 10 caracteres, com letras e números." {...f.bind("password")} />
          <Checkbox checked={f.values.accept_terms} onChange={(e) => f.set("accept_terms", e.target.checked)} error={f.errors.accept_terms}
            label={<>Li e aceito os <a href="/termos" target="_blank" rel="noreferrer" className={linkCls}>Termos</a> e a <a href="/privacidade" target="_blank" rel="noreferrer" className={linkCls}>Política de Privacidade</a></>} />
          <Button type="submit" size="lg" block loading={busy}>Concluir e ativar a tag</Button>
          <Button size="lg" variant="ghost" block disabled={busy} icon={<ChevronLeft className="h-4 w-4" />} onClick={() => { setError(null); setStep(0); }}>Voltar para o pet</Button>
        </form>
      )}
      <p className="mt-4 text-center text-[13px] text-fg-3">Precisa de ajuda? <a className={linkCls} href={salesWhatsAppUrl(`Olá! Tenho a tag PETGPS ${code} e preciso de ajuda para ativar.`)} target="_blank" rel="noopener noreferrer">Fale com a PETGPS</a></p>
    </AuthShell>
  );
}
