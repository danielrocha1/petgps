// Moldura das telas de entrada (login, cadastro, senha).
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { Bell, MapPin, Nfc, ShieldCheck } from "lucide-react";
import { Logo } from "../ds";

export const linkCls = "font-semibold text-secondary underline-offset-2 hover:underline dark:text-peach";

export function AuthShell({ title, subtitle, children }: { title: string; subtitle?: ReactNode; children: ReactNode }) {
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
