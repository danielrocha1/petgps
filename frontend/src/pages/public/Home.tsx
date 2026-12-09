import { Link } from "react-router-dom";
import { salesWhatsAppUrl } from "../../lib/contact";
import { Bell, Check, Lock, MapPin, MessageCircle, Nfc, QrCode, ShieldCheck, Stethoscope } from "lucide-react";
import { useFetch } from "../../lib/hooks";
import { brl, freqLabel } from "../../lib/format";
import { homeFor, useAuth } from "../../lib/auth";
import { Badge, Button, Logo, cx } from "../../ds";
import coragem from "../../assets/coragem.webp";

type Plan = { id: string; name: string; description: string; amount_cents: number; billing_frequency: number; billing_frequency_type: string;
  commitment_months: number; setup_fee_cents: number; monthly_equivalent_cents: number; commitment_total_cents: number | null };

export default function Home() {
  const { me } = useAuth();
  const plans = useFetch<{ items: Plan[] }>("/public/plans");
  const steps = [
    { icon: Nfc, t: "Tag na coleira", d: "NFC e QR Code com endereço exclusivo e impossível de adivinhar." },
    { icon: QrCode, t: "Alguém encontra", d: "Aproxima o celular ou lê o QR Code. Sem aplicativo, sem cadastro." },
    { icon: MapPin, t: "Localização com permissão", d: "A pessoa escolhe compartilhar onde está. Nada é coletado em silêncio." },
    { icon: Bell, t: "Você é avisado", d: "Alerta com mapa e precisão. Conversa direta pelo WhatsApp." },
  ];
  return (
    <div className="bg-bg">
      <header className="relative overflow-hidden bg-navy">
        <div className="pointer-events-none absolute -right-40 top-20 h-[520px] w-[520px] rounded-full bg-coral/50 blur-3xl" aria-hidden />
        <nav className="relative mx-auto flex max-w-6xl items-center justify-between px-5 py-5">
          <Logo light />
          <div className="flex items-center gap-2">
            {me ? <Link to={homeFor(me)}><Button variant="accent" size="sm">Meu painel</Button></Link> : (
              <>
                <Link to="/entrar" className="rounded-lg px-3 py-2 text-sm font-semibold text-white/85 hover:text-white">Entrar</Link>
                <a href={salesWhatsAppUrl("Olá! Quero comprar a tag PETGPS.")} target="_blank" rel="noopener noreferrer"><Button variant="accent" size="sm">Quero a tag</Button></a>
              </>
            )}
          </div>
        </nav>
        <section className="relative mx-auto grid max-w-6xl items-center gap-12 px-5 pb-24 pt-10 md:grid-cols-[1.15fr_1fr]">
          <div className="animate-rise">
            <p className="type-label text-peach">Identificação · Localização · Reencontro</p>
            <h1 className="mt-4 type-display text-white">E se alguém encontrar seu pet?</h1>
            <p className="mt-5 max-w-xl type-body-lg text-white/75">Com a PETGPS, quem encontrar seu animal abre o perfil dele no celular, compartilha a localização com permissão e fala com você pelo WhatsApp — em segundos.</p>
            <div className="mt-8 flex flex-wrap gap-3">
              <a href={salesWhatsAppUrl("Olá! Quero proteger meu pet com a tag PETGPS.")} target="_blank" rel="noopener noreferrer"><Button variant="accent" size="lg">Proteger meu pet</Button></a>
              <a href="#planos"><Button size="lg" className="bg-white/10 text-white hover:bg-white/15">Ver planos</Button></a>
            </div>
            <p className="mt-6 flex items-center gap-2 text-[13px] text-white/55"><ShieldCheck className="h-4 w-4" />Não é rastreador em tempo real: é uma rede de identificação que conecta quem encontrou a quem procura.</p>
          </div>
          {/* Prévia fiel da página pública, com o Coragem (cachorro real cadastrado na PETGPS) */}
          <div className="relative mx-auto w-full max-w-[300px]" aria-hidden>
            <div className="rotate-[1.5deg] rounded-[40px] border-[10px] border-black/40 bg-cream shadow-lg">
              <div className="relative h-72 overflow-hidden rounded-t-[30px] bg-navy">
                <img src={coragem} alt="" width={720} height={768} decoding="async" fetchPriority="high" className="h-full w-full object-cover object-[50%_30%]" />
                <div className="absolute inset-x-0 bottom-0 h-28 bg-gradient-to-t from-black/75 to-transparent" />
                <span className="absolute left-3 top-3 rounded-full bg-white/90 px-2 py-0.5 text-[10px] font-semibold text-navy">Identificação PETGPS</span>
                <span className="absolute right-3 top-3 rounded-full bg-[var(--danger)] px-2 py-0.5 text-[10px] font-bold uppercase text-white">Perdido</span>
                <p className="absolute bottom-7 left-4 text-xl font-bold text-white">Olá! Eu sou o Coragem</p>
              </div>
              <div className="-mt-4 space-y-2.5 rounded-t-3xl bg-cream p-4">
                <div className="rounded-2xl bg-white p-3 shadow-sm">
                  <p className="text-[12px] font-bold text-navy">Encontrou o Coragem?</p>
                  <div className="mt-2 rounded-xl bg-coral py-2.5 text-center text-[12px] font-semibold text-white">Compartilhar minha localização</div>
                </div>
                <div className="flex items-center justify-center gap-1.5 rounded-xl bg-navy py-2.5 text-[12px] font-semibold text-white"><MessageCircle className="h-3.5 w-3.5" />WhatsApp da família</div>
                <p className="flex items-center justify-center gap-1 text-[10px] text-n-600"><Lock className="h-3 w-3" />Dados enviados só à família</p>
              </div>
            </div>
            {/* Aviso que chega para a família quando alguém lê a tag */}
            <div className="absolute -bottom-9 -left-12 hidden w-56 animate-rise rounded-2xl bg-white p-3 shadow-lg sm:block">
              <div className="flex items-start gap-2.5">
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-coral text-white"><MapPin className="h-4 w-4" /></span>
                <div>
                  <p className="text-[12px] font-bold text-navy">Coragem foi encontrado!</p>
                  <p className="mt-0.5 text-[11px] text-n-600">Localização recebida · agora</p>
                </div>
              </div>
            </div>
          </div>
        </section>
      </header>

      <section className="mx-auto max-w-6xl px-5 py-20">
        <p className="text-center type-label text-fg-3">Como funciona</p>
        <h2 className="mt-2 text-center type-h1 text-fg">Do “achei um cachorro” ao reencontro</h2>
        <ol className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
          {steps.map((s, i) => (
            <li key={s.t} className="rounded-2xl border border-line bg-surface p-6 shadow-xs">
              <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-accent-soft text-on-accent-soft"><s.icon className="h-5 w-5" /></span>
              <p className="mt-5 type-caption font-semibold text-fg-3">Passo {i + 1}</p>
              <p className="mt-1 type-h3 text-fg">{s.t}</p>
              <p className="mt-1.5 text-[14px] text-fg-3">{s.d}</p>
            </li>
          ))}
        </ol>
      </section>

      <section id="planos" className="border-y border-line bg-surface py-20">
        <div className="mx-auto max-w-6xl px-5">
          <p className="text-center type-label text-fg-3">Planos</p>
          <h2 className="mt-2 text-center type-h1 text-fg">Proteção contínua, preço justo</h2>
          {plans.data?.items[0] && <p className="mt-3 text-center text-fg-3">Adesão única de {brl(plans.data.items[0].setup_fee_cents)} — tag NFC + QR Code e ativação, paga na entrega da tag.</p>}
          <div className="mt-12 grid gap-5 md:grid-cols-3">
            {plans.data?.items.map((p) => {
              const featured = p.commitment_months > 0;
              return (
                <div key={p.id} className={cx("relative flex flex-col rounded-2xl border p-7", featured ? "border-transparent bg-navy text-white shadow-lg" : "border-line bg-bg")}>
                  {featured && <span className="absolute -top-3 left-6"><Badge className="bg-peach text-navy">Mais escolhido</Badge></span>}
                  <p className="type-h3">{p.name}</p>
                  <p className="mt-4"><span className="text-[36px] font-bold tracking-tight tabular">{brl(p.amount_cents)}</span><span className={cx("ml-1 text-sm", featured ? "text-white/65" : "text-fg-3")}>{freqLabel(p.billing_frequency, p.billing_frequency_type)}</span></p>
                  <ul className={cx("mt-5 space-y-2 text-[14px]", featured ? "text-white/80" : "text-fg-2")}>
                    <li className="flex gap-2"><Check className={cx("mt-0.5 h-4 w-4 shrink-0", featured ? "text-peach" : "text-success")} />{p.commitment_months ? `Compromisso de ${p.commitment_months} meses (${brl(p.commitment_total_cents)})` : "Sem fidelidade"}</li>
                    <li className="flex gap-2"><Check className={cx("mt-0.5 h-4 w-4 shrink-0", featured ? "text-peach" : "text-success")} />Alertas com localização e mapa</li>
                    <li className="flex gap-2"><Check className={cx("mt-0.5 h-4 w-4 shrink-0", featured ? "text-peach" : "text-success")} />Histórico de leituras</li>
                  </ul>
                  <a href={salesWhatsAppUrl(`Olá! Quero o plano ${p.name} da PETGPS.`)} target="_blank" rel="noopener noreferrer" className="mt-auto pt-7"><Button block variant={featured ? "accent" : "primary"}>Quero este plano</Button></a>
                </div>
              );
            })}
          </div>
          <p className="mt-8 text-center text-[13px] text-fg-3">Cobrança recorrente no cartão via Mercado Pago. Sem parcelamento. Cancele pelo painel, conforme as condições do plano.</p>
        </div>
      </section>

      <section id="comprar" className="mx-auto max-w-6xl scroll-mt-6 px-5 pt-20">
        <div className="grid items-center gap-8 rounded-2xl bg-navy p-8 text-white md:grid-cols-[1.4fr_1fr] md:p-10">
          <div>
            <p className="type-label text-peach">Como adquirir</p>
            <h2 className="mt-2 type-h1">A tag é entregue por quem cuida do seu pet</h2>
            <p className="mt-3 text-white/75">Compre com a equipe PETGPS ou numa clínica ou pet shop parceiro. Na hora da compra criamos sua conta, cadastramos seu animal e ativamos a tag. Você recebe um e-mail para definir a senha e acompanhar tudo pelo celular.</p>
          </div>
          <div className="flex flex-col gap-3">
            <a href={salesWhatsAppUrl()} target="_blank" rel="noopener noreferrer"><Button variant="accent" size="lg" block>Falar com a PETGPS</Button></a>
            <Link to="/entrar"><Button size="lg" block className="bg-white/10 text-white hover:bg-white/15">Já recebi o convite</Button></Link>
          </div>
        </div>
      </section>

      <section className="mx-auto grid max-w-6xl gap-5 px-5 py-20 md:grid-cols-2">
        <div className="rounded-2xl bg-coral p-8 text-white">
          <Stethoscope className="h-8 w-8 text-peach" />
          <h3 className="mt-4 type-h2">Para clínicas e pet shops</h3>
          <p className="mt-2 text-white/90">Ofereça identificação inteligente aos seus clientes, ative tags no balcão e acompanhe vendas e comissões em um painel próprio.</p>
          <a href={salesWhatsAppUrl("Olá! Quero ser parceiro da PETGPS.")} target="_blank" rel="noopener noreferrer"><Button variant="accent" className="mt-6">Quero ser parceiro</Button></a>
        </div>
        <div className="rounded-2xl border border-line bg-surface p-8">
          <ShieldCheck className="h-8 w-8 text-secondary" />
          <h3 className="mt-4 type-h2 text-fg">Privacidade em primeiro lugar</h3>
          <p className="mt-2 text-fg-3">A localização só é compartilhada com autorização de quem encontrou, vai somente para você e nunca aparece publicamente. Seus dados pessoais não ficam expostos na página do pet.</p>
        </div>
      </section>

      <footer className="border-t border-line py-10 text-center text-[13px] text-fg-3">
        <Logo />
        <p className="mt-3"><Link to="/termos" className="hover:underline">Termos de Uso</Link> · <Link to="/privacidade" className="hover:underline">Política de Privacidade</Link></p>
      </footer>
    </div>
  );
}
