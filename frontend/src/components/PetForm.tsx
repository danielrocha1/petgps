import { useEffect, useRef, useState, type ReactNode } from "react";
import { Camera, Cat, Check, ChevronLeft, ChevronRight, Dog, ImagePlus, PawPrint, Trash2 } from "lucide-react";
import { ApiError } from "../lib/api";
import { label } from "../lib/format";
import { Alert, Button, Checkbox, FormSection, Input, RadioCards, Select, Switch, Textarea, cx, useForm } from "../ds";

export type PetInput = {
  name: string; species: string; breed: string; sex: string; birth_date: string; size: string; color: string;
  physical_traits: string; behavior: string; medical_info: string; medical_info_public: boolean; medical_critical: boolean;
  notes: string; public_message: string; contact_phone: string; show_whatsapp: boolean; show_call: boolean;
};

export const emptyPet: PetInput = {
  name: "", species: "DOG", breed: "", sex: "UNKNOWN", birth_date: "", size: "", color: "", physical_traits: "", behavior: "",
  medical_info: "", medical_info_public: false, medical_critical: false, notes: "", public_message: "", contact_phone: "", show_whatsapp: true, show_call: false,
};

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function petFromApi(p: any): PetInput {
  return {
    name: p.name ?? "", species: p.species ?? "DOG", breed: p.breed ?? "", sex: p.sex ?? "UNKNOWN", birth_date: p.birth_date ?? "",
    size: p.size ?? "", color: p.color ?? "", physical_traits: p.physical_traits ?? "", behavior: p.behavior ?? "",
    medical_info: p.medical_info ?? "", medical_info_public: !!p.medical_info_public, medical_critical: !!p.medical_critical,
    notes: p.notes ?? "", public_message: p.public_message ?? "", contact_phone: p.contact_phone ?? "",
    show_whatsapp: !!p.show_whatsapp, show_call: !!p.show_call,
  };
}

export function petToApi(v: PetInput) {
  const n = (s: string) => (s.trim() ? s.trim() : null);
  return {
    name: v.name, species: v.species, breed: n(v.breed), sex: v.sex, birth_date: n(v.birth_date), size: n(v.size), color: n(v.color),
    profile: {
      physical_traits: v.physical_traits, behavior: v.behavior, medical_info: v.medical_info, medical_info_public: v.medical_info_public,
      medical_critical: v.medical_info_public && v.medical_critical, notes: v.notes, public_message: v.public_message, contact_phone: n(v.contact_phone),
      show_whatsapp: v.show_whatsapp, show_call: v.show_call,
    },
  };
}

type F = ReturnType<typeof useForm<PetInput>>;
const err = (f: F, k: string) => f.errors[k] || f.errors[`profile.${k}`] || undefined;
const b = (f: F, k: keyof PetInput & string) => ({ ...f.bind(k), error: err(f, k) });

// ---------------------------------------------------------------- Blocos de campos (reutilizados pelo assistente e pela edição)

function BasicFields({ f }: { f: F }) {
  return (
    <div className="space-y-4">
      <Input label="Nome do animal" required autoComplete="off" placeholder="Ex.: Thor" {...b(f, "name")} />
      <RadioCards legend="Espécie" name="species" value={f.values.species} onChange={(v) => f.set("species", v)} columns={3} options={[
        { value: "DOG", label: "Cão", icon: <Dog className="h-4 w-4" /> }, { value: "CAT", label: "Gato", icon: <Cat className="h-4 w-4" /> }, { value: "OTHER", label: "Outro", icon: <PawPrint className="h-4 w-4" /> },
      ]} />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select label="Sexo" options={[["UNKNOWN", "Não informado"], ["MALE", "Macho"], ["FEMALE", "Fêmea"]]} {...b(f, "sex")} />
        <Input label="Data de nascimento" type="date" optional hint="Aproximada, se não souber ao certo" {...b(f, "birth_date")} />
      </div>
    </div>
  );
}

function TraitsFields({ f }: { f: F }) {
  return (
    <div className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-3">
        <Input label="Raça" optional placeholder="Ex.: SRD" {...b(f, "breed")} />
        <Select label="Porte" options={[["", "Não informado"], ["SMALL", "Pequeno"], ["MEDIUM", "Médio"], ["LARGE", "Grande"], ["GIANT", "Gigante"]]} {...b(f, "size")} />
        <Input label="Cor / pelagem" optional placeholder="Ex.: caramelo" {...b(f, "color")} />
      </div>
      <Textarea label="Características físicas" optional hint="Aparece na página pública — ajuda a confirmar que é o animal certo." placeholder="Ex.: mancha branca no peito, coleira azul" {...b(f, "physical_traits")} />
      <Textarea label="Comportamento" optional hint="Aparece na página pública." placeholder="Ex.: dócil, mas assustado com barulho" {...b(f, "behavior")} />
    </div>
  );
}

function ImportantFields({ f }: { f: F }) {
  const v = f.values;
  return (
    <div className="space-y-5">
      <div className="space-y-4 rounded-xl border border-line bg-surface-2 p-4">
        <p className="type-h4 text-fg">Contato de quem encontrar</p>
        <Input label="Telefone (WhatsApp)" type="tel" required={v.show_whatsapp || v.show_call} placeholder="(11) 98888-7777" hint="Só é revelado quando alguém lê a tag e toca em contato." {...b(f, "contact_phone")} />
        <Switch checked={v.show_whatsapp} onChange={(x) => f.set("show_whatsapp", x)} label="Botão de WhatsApp" description="Quem encontrar fala com você em um toque." />
        <Switch checked={v.show_call} onChange={(x) => f.set("show_call", x)} label="Botão de ligação" />
        <Textarea label="Mensagem para quem encontrar" optional placeholder="Ex.: Estou perdido? Minha família quer me encontrar!" {...b(f, "public_message")} />
      </div>
      <div className="space-y-3">
        <Textarea label="Informações de saúde" optional placeholder="Alergias, medicamentos, condições especiais…" {...b(f, "medical_info")} />
        <Checkbox checked={v.medical_info_public} onChange={(e) => f.set("medical_info_public", e.target.checked)} label="Mostrar na página pública" description="Útil no resgate (ex.: “não dar frango”). Fica privado se desmarcado." />
        {v.medical_info_public && <Checkbox checked={v.medical_critical} onChange={(e) => f.set("medical_critical", e.target.checked)} label="Destacar como informação importante" />}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------- Assistente de cadastro (tutor)

export type WizardResult = { body: ReturnType<typeof petToApi>; photo: File | null; tag: { code: string } | null };

const STEPS = ["Dados", "Foto", "Características", "Informações importantes", "Tag PETGPS", "Revisão"] as const;

export function PetWizard({ initialTag, onFinish, conclusion }: {
  initialTag?: string;
  /** Executa os envios. Deve lançar ApiError com `fields` para que o assistente volte à etapa certa. */
  onFinish: (r: WizardResult) => Promise<void>;
  conclusion: ReactNode | null;
}) {
  const f = useForm<PetInput>(emptyPet);
  const [step, setStep] = useState(0);
  const [photo, setPhoto] = useState<File | null>(null);
  const [preview, setPreview] = useState<string | null>(null);
  const [tag, setTag] = useState({ code: initialTag ?? "", enabled: true });
  const [localErr, setLocalErr] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const top = useRef<HTMLDivElement>(null);
  useEffect(() => {
    return () => { if (preview) URL.revokeObjectURL(preview); };
  }, [preview]);
  useEffect(() => {
    top.current?.scrollIntoView({ block: "nearest" });
  }, [step]);

  const pick = (file: File | undefined) => {
    setLocalErr(null);
    if (!file) return;
    if (!["image/jpeg", "image/png", "image/webp"].includes(file.type)) return setLocalErr("Use uma foto JPG, PNG ou WEBP.");
    if (file.size > 5 * 1024 * 1024) return setLocalErr("A foto deve ter no máximo 5 MB.");
    if (preview) URL.revokeObjectURL(preview);
    setPhoto(file);
    setPreview(URL.createObjectURL(file));
  };

  const validate = (s: number): boolean => {
    const v = f.values;
    const e: Record<string, string> = {};
    if (s === 0 && !v.name.trim()) e.name = "Informe o nome do animal";
    if (s === 3 && (v.show_whatsapp || v.show_call) && v.contact_phone.replace(/\D/g, "").length < 10) e.contact_phone = "Informe DDD + número para os botões de contato";
    f.setErrors(e);
    return Object.keys(e).length === 0;
  };
  const next = () => { setLocalErr(null); if (validate(step)) setStep((s) => Math.min(s + 1, STEPS.length - 1)); };

  const finish = () => f.submit(async () => {
    try {
      await onFinish({ body: petToApi(f.values), photo, tag: tag.enabled && tag.code.trim() ? { code: tag.code.trim() } : null });
    } catch (e) {
      if (e instanceof ApiError && Object.keys(e.fields).length) {
        const keys = Object.keys(e.fields).map((k) => k.replace("profile.", ""));
        if (keys.some((k) => ["name", "species", "sex", "birth_date"].includes(k))) setStep(0);
        else if (keys.some((k) => ["breed", "size", "color", "physical_traits", "behavior"].includes(k))) setStep(2);
        else setStep(3);
      }
      throw e;
    }
  });

  if (conclusion) return <>{conclusion}</>;
  const v = f.values;
  return (
    <div ref={top} className="scroll-mt-24">
      {/* Progresso */}
      <nav aria-label="Etapas do cadastro" className="mb-6">
        <p className="mb-2 text-[13px] text-fg-3 sm:hidden">Etapa {step + 1} de {STEPS.length} · <b className="text-fg">{STEPS[step]}</b></p>
        <div className="h-1.5 overflow-hidden rounded-full bg-sunken sm:hidden"><div className="h-full rounded-full bg-secondary transition-[width] duration-300" style={{ width: `${((step + 1) / STEPS.length) * 100}%` }} /></div>
        <ol className="hidden items-center gap-2 sm:flex">
          {STEPS.map((s, i) => (
            <li key={s} className="flex flex-1 items-center gap-2">
              <button type="button" onClick={() => i < step && setStep(i)} disabled={i > step} aria-current={i === step ? "step" : undefined}
                className={cx("flex items-center gap-2 text-[12.5px] font-semibold transition-colors", i === step ? "text-fg" : i < step ? "text-secondary hover:underline dark:text-peach" : "text-fg-3")}>
                <span className={cx("flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] tabular transition-colors", i < step ? "bg-secondary text-on-secondary" : i === step ? "bg-primary text-on-primary" : "bg-sunken text-fg-3")}>
                  {i < step ? <Check className="h-3.5 w-3.5" /> : i + 1}
                </span>
                <span className="hidden lg:inline">{s}</span>
              </button>
              {i < STEPS.length - 1 && <span className={cx("h-px flex-1", i < step ? "bg-secondary" : "bg-line")} />}
            </li>
          ))}
        </ol>
      </nav>

      <div key={step} className="animate-rise">
        <h2 className="type-h2 text-fg">{["Vamos começar pelo básico", "Uma foto ajuda muito no reencontro", "Como reconhecer seu pet", "O que quem encontrar precisa saber", "Vincule a tag PETGPS", "Confira antes de salvar"][step]}</h2>
        <p className="mb-5 mt-1 text-[14px] text-fg-3">{[
          "Nome, espécie e sexo do animal.",
          "A foto aparece na página da tag. Prefira uma imagem nítida, de frente.",
          "Detalhes que ajudam a confirmar que é o seu animal.",
          "Contato e informações de saúde. Você decide o que fica público.",
          "Use o código que aparece ao ler o QR Code da tag. Você também pode fazer isso depois.",
          "Você pode voltar a qualquer etapa para corrigir.",
        ][step]}</p>

        {(f.error || localErr) && <Alert tone="danger" className="mb-4">{localErr ?? f.error}</Alert>}

        {step === 0 && <BasicFields f={f} />}
        {step === 1 && (
          <div className="flex flex-col items-center gap-4 sm:flex-row sm:items-start">
            <button type="button" onClick={() => fileRef.current?.click()} aria-label={preview ? "Trocar foto" : "Escolher foto"}
              className="group relative flex aspect-square w-full max-w-[260px] items-center justify-center overflow-hidden rounded-2xl border-2 border-dashed border-line-strong bg-surface-2 transition-colors hover:border-secondary">
              {preview ? <img src={preview} alt={`Prévia da foto de ${v.name || "seu pet"}`} className="h-full w-full object-cover" /> : (
                <span className="flex flex-col items-center gap-2 p-6 text-center text-fg-3"><ImagePlus className="h-8 w-8" /><span className="text-sm font-semibold text-fg">Escolher foto</span><span className="text-[12px]">JPG, PNG ou WEBP · até 5 MB</span></span>
              )}
            </button>
            <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/webp" capture="environment" className="sr-only" onChange={(e) => pick(e.target.files?.[0])} />
            <div className="space-y-2 text-sm text-fg-2">
              <p>Dicas para uma boa foto:</p>
              <ul className="list-inside list-disc space-y-1 text-[13px] text-fg-3"><li>Boa iluminação, sem contraluz</li><li>Rosto e corpo visíveis</li><li>Marcas características aparecendo</li></ul>
              {preview && <div className="flex gap-2 pt-2"><Button size="sm" variant="outline" icon={<Camera className="h-3.5 w-3.5" />} onClick={() => fileRef.current?.click()}>Trocar</Button><Button size="sm" variant="ghost" icon={<Trash2 className="h-3.5 w-3.5" />} onClick={() => { setPhoto(null); setPreview(null); }}>Remover</Button></div>}
            </div>
          </div>
        )}
        {step === 2 && <TraitsFields f={f} />}
        {step === 3 && <ImportantFields f={f} />}
        {step === 4 && (
          <div className="space-y-4">
            <Switch checked={tag.enabled} onChange={(x) => setTag((t) => ({ ...t, enabled: x }))} label="Vincular uma tag agora" description="Sem tag, o cadastro fica salvo e você ativa quando a tag chegar." />
            {tag.enabled && (
              <div>
                <Input label="Código da tag" placeholder="abcde-fghjk" autoComplete="off" autoCapitalize="none" className="font-mono tracking-wider" value={tag.code} onChange={(e) => setTag((t) => ({ ...t, code: e.target.value }))} hint="Aparece ao ler o QR Code da tag com o celular" />
              </div>
            )}
          </div>
        )}
        {step === 5 && (
          <div className="grid gap-4 sm:grid-cols-[160px_1fr]">
            <div className="flex aspect-square items-center justify-center overflow-hidden rounded-2xl bg-accent-soft">
              {preview ? <img src={preview} alt="" className="h-full w-full object-cover" /> : <PawPrint className="h-10 w-10 text-on-accent-soft" />}
            </div>
            <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
              {[
                ["Nome", v.name || "—", 0], ["Espécie e sexo", `${label("species", v.species)} · ${label("sex", v.sex)}`, 0],
                ["Raça / porte / cor", [v.breed, v.size && label("size", v.size), v.color].filter(Boolean).join(" · ") || "—", 2],
                ["Contato", v.contact_phone ? `${v.contact_phone}${v.show_whatsapp ? " · WhatsApp" : ""}${v.show_call ? " · ligação" : ""}` : "Sem botões de contato", 3],
                ["Saúde", v.medical_info ? (v.medical_info_public ? "Visível na página pública" : "Privada") : "—", 3],
                ["Tag", tag.enabled && tag.code ? tag.code : "Ativar depois", 4],
              ].map(([k, val, s]) => (
                <div key={k as string} className="min-w-0">
                  <dt className="flex items-center justify-between text-[12.5px] text-fg-3">{k}<button type="button" onClick={() => setStep(s as number)} className="text-[12px] font-semibold text-secondary hover:underline dark:text-peach">editar</button></dt>
                  <dd className="mt-0.5 break-words font-medium text-fg">{val}</dd>
                </div>
              ))}
            </dl>
          </div>
        )}
      </div>

      <div className="mt-8 flex items-center justify-between gap-3 border-t border-line pt-5">
        <Button variant="ghost" icon={<ChevronLeft className="h-4 w-4" />} onClick={() => setStep((s) => s - 1)} disabled={step === 0 || f.busy}>Voltar</Button>
        {step < STEPS.length - 1 ? (
          <Button onClick={next}>{step === 1 && !photo ? "Pular por enquanto" : step === 4 && !tag.enabled ? "Continuar sem tag" : "Continuar"}<ChevronRight className="h-4 w-4" /></Button>
        ) : (
          <Button variant="secondary" loading={f.busy} onClick={finish} icon={<Check className="h-4 w-4" />}>Salvar cadastro</Button>
        )}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------- Triagem (cliente que leu a tag e venda no balcão)

/** Foto escolhida na triagem, com prévia. O envio acontece depois que o animal é criado. */
export function usePetPhoto() {
  const [photo, setPhoto] = useState<File | null>(null);
  const [preview, setPreview] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview); }, [preview]);
  const pick = (file: File | undefined) => {
    setError(null);
    if (!file) return;
    if (!["image/jpeg", "image/png", "image/webp"].includes(file.type)) return setError("Use uma foto JPG, PNG ou WEBP.");
    setPhoto(file);
    setPreview(URL.createObjectURL(file));
  };
  const reset = () => { setPhoto(null); setPreview(null); setError(null); };
  return { photo, preview, error, pick, reset };
}

export function PetPhotoPicker({ p }: { p: ReturnType<typeof usePetPhoto> }) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <div>
      <p className="mb-1.5 text-[13px] font-semibold text-fg">Foto <span className="font-normal text-fg-3">(opcional)</span></p>
      <button type="button" onClick={() => ref.current?.click()} className="flex w-full items-center gap-3 rounded-xl border border-dashed border-line-strong bg-surface p-3 text-left hover:border-secondary">
        {p.preview ? <img src={p.preview} alt="" className="h-14 w-14 rounded-lg object-cover" /> : <span className="flex h-14 w-14 items-center justify-center rounded-lg bg-sunken text-fg-3"><ImagePlus className="h-5 w-5" /></span>}
        <span className="text-sm"><span className="block font-semibold text-fg">{p.preview ? "Trocar foto" : "Adicionar foto"}</span><span className="text-[12.5px] text-fg-3">Ajuda quem encontrar a reconhecer o pet</span></span>
      </button>
      <input ref={ref} type="file" accept="image/jpeg,image/png,image/webp" className="sr-only" aria-label="Foto do animal" onChange={(e) => p.pick(e.target.files?.[0])} />
      {p.error && <p className="mt-1 text-[12.5px] font-medium text-danger">{p.error}</p>}
    </div>
  );
}

/** Primeira etapa da triagem: o contato vem depois, com os dados do dono. */
export function PetTriageFields({ f }: { f: F }) {
  return (
    <div className="space-y-4">
      <BasicFields f={f} />
      <Input label="Raça" optional placeholder="Ex.: SRD" {...b(f, "breed")} />
    </div>
  );
}

// ---------------------------------------------------------------- Formulário compacto (parceiro no balcão)

export function PetWizardForm({ onSubmit, submitLabel = "Salvar", compact }: { onSubmit: (body: ReturnType<typeof petToApi>) => Promise<void>; submitLabel?: string; compact?: boolean }) {
  const f = useForm<PetInput>(emptyPet);
  return (
    <form onSubmit={(e) => { e.preventDefault(); f.submit(() => onSubmit(petToApi(f.values))); }} className="space-y-5">
      {f.error && <Alert tone="danger">{f.error}</Alert>}
      <BasicFields f={f} />
      {!compact && <TraitsFields f={f} />}
      <div className="grid gap-4 sm:grid-cols-2">
        <Input label="Raça" optional {...b(f, "breed")} />
        <Input label="Telefone de contato (WhatsApp)" type="tel" required hint="Do tutor, para o botão de WhatsApp da tag" {...b(f, "contact_phone")} />
      </div>
      <p className="text-[12.5px] text-fg-3">O tutor completa foto, saúde e características pelo próprio painel.</p>
      <div className="flex justify-end border-t border-line pt-4"><Button type="submit" loading={f.busy}>{submitLabel}</Button></div>
    </form>
  );
}

// ---------------------------------------------------------------- Edição em seções (tutor)

export function PetEditForm({ initial, onSubmit }: { initial: PetInput; onSubmit: (v: PetInput) => Promise<void> }) {
  const f = useForm<PetInput>(initial);
  return (
    <form onSubmit={(e) => { e.preventDefault(); f.submit(() => onSubmit(f.values)); }} className="space-y-6">
      {f.error && <Alert tone="danger">{f.error}</Alert>}
      <FormSection title="Dados básicos" description="Como o animal é identificado."><BasicFields f={f} /></FormSection>
      <FormSection title="Características" description="Ajudam quem encontrar a confirmar que é o seu pet."><TraitsFields f={f} /></FormSection>
      <FormSection title="Página pública" description="Contato e informações exibidas a quem ler a tag."><ImportantFields f={f} /></FormSection>
      <FormSection title="Observações privadas" description="Visíveis apenas para você."><Textarea label="Observações" optional {...b(f, "notes")} /></FormSection>
      <div className="flex justify-end border-t border-line pt-4 lg:sticky lg:bottom-4 lg:z-10 lg:rounded-xl lg:border lg:bg-surface lg:p-3 lg:shadow-md">
        <Button type="submit" loading={f.busy}>Salvar alterações</Button>
      </div>
    </form>
  );
}
