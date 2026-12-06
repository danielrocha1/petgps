import { useId, useState, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes, type TextareaHTMLAttributes } from "react";
import { AlertCircle, ChevronDown, Search, X } from "lucide-react";
import { ApiError } from "../lib/api";
import { cx } from "./cx";

// ---------------------------------------------------------------- Campo

type FieldProps = { label?: ReactNode; hint?: ReactNode; error?: string; required?: boolean; optional?: boolean; id: string; children: ReactNode; className?: string };

export function Field({ label, hint, error, required, optional, id, children, className }: FieldProps) {
  return (
    <div className={cx("space-y-1.5", className)}>
      {label && (
        <label htmlFor={id} className="flex items-baseline gap-1 text-[13px] font-semibold text-fg">
          {label}
          {required && <span className="text-danger" aria-hidden>*</span>}
          {optional && <span className="font-normal text-fg-3">(opcional)</span>}
        </label>
      )}
      {children}
      {error ? (
        <p id={`${id}-err`} className="flex items-center gap-1 text-[12.5px] font-medium text-danger animate-fade-in">
          <AlertCircle className="h-3.5 w-3.5 shrink-0" aria-hidden /> {error}
        </p>
      ) : hint ? (
        <p id={`${id}-hint`} className="text-[12.5px] text-fg-3">{hint}</p>
      ) : null}
    </div>
  );
}

const control = (err?: string) =>
  cx(
    "w-full rounded-lg border bg-surface px-3 text-[14.5px] text-fg placeholder:text-fg-3/80 shadow-xs transition-[border,box-shadow] duration-150",
    "focus:outline-none focus:ring-4 focus:ring-focus/15 focus:border-focus disabled:cursor-not-allowed disabled:bg-sunken disabled:text-fg-3",
    err ? "border-danger focus:border-danger focus:ring-danger/15" : "border-line-strong hover:border-fg-3/50"
  );

type Common = { label?: ReactNode; hint?: ReactNode; error?: string; optional?: boolean; wrapperClassName?: string };

function describedBy(id: string, error?: string, hint?: ReactNode) {
  return error ? `${id}-err` : hint ? `${id}-hint` : undefined;
}

export function Input({ label, hint, error, optional, wrapperClassName, className, ...p }: InputHTMLAttributes<HTMLInputElement> & Common) {
  const auto = useId();
  const id = p.id ?? auto;
  return (
    <Field label={label} hint={hint} error={error} required={p.required} optional={optional} id={id} className={wrapperClassName}>
      <input id={id} {...p} aria-invalid={!!error || undefined} aria-describedby={describedBy(id, error, hint)} className={cx(control(error), "h-10", className)} />
    </Field>
  );
}

export function Textarea({ label, hint, error, optional, wrapperClassName, ...p }: TextareaHTMLAttributes<HTMLTextAreaElement> & Common) {
  const auto = useId();
  const id = p.id ?? auto;
  return (
    <Field label={label} hint={hint} error={error} required={p.required} optional={optional} id={id} className={wrapperClassName}>
      <textarea id={id} rows={3} {...p} aria-invalid={!!error || undefined} aria-describedby={describedBy(id, error, hint)} className={cx(control(error), "py-2.5 leading-relaxed")} />
    </Field>
  );
}

export function Select({ label, hint, error, optional, options, wrapperClassName, className, ...p }: SelectHTMLAttributes<HTMLSelectElement> & Common & { options: [string, string][] }) {
  const auto = useId();
  const id = p.id ?? auto;
  return (
    <Field label={label} hint={hint} error={error} required={p.required} optional={optional} id={id} className={wrapperClassName}>
      <div className="relative">
        <select id={id} {...p} aria-invalid={!!error || undefined} aria-describedby={describedBy(id, error, hint)} className={cx(control(error), "h-10 appearance-none pr-9", className)}>
          {options.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
        </select>
        <ChevronDown className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 text-fg-3" aria-hidden />
      </div>
    </Field>
  );
}

export function Checkbox({ label, description, error, className, ...p }: Omit<InputHTMLAttributes<HTMLInputElement>, "type"> & { label: ReactNode; description?: ReactNode; error?: string }) {
  const auto = useId();
  const id = p.id ?? auto;
  return (
    <div className={className}>
      <label htmlFor={id} className={cx("flex items-start gap-3", p.disabled ? "opacity-70" : "cursor-pointer")}>
        <input id={id} type="checkbox" {...p} className="mt-0.5 h-[18px] w-[18px] shrink-0 rounded border-line-strong accent-[var(--secondary)]" />
        <span className="text-sm leading-snug text-fg">
          {label}
          {description && <span className="mt-0.5 block text-[12.5px] text-fg-3">{description}</span>}
        </span>
      </label>
      {error && <p className="mt-1 flex items-center gap-1 pl-8 text-[12.5px] font-medium text-danger"><AlertCircle className="h-3.5 w-3.5" aria-hidden />{error}</p>}
    </div>
  );
}

/** Interruptor acessível (role=switch). */
export function Switch({ checked, onChange, label, description, disabled }: { checked: boolean; onChange: (v: boolean) => void; label: ReactNode; description?: ReactNode; disabled?: boolean }) {
  const id = useId();
  return (
    <div className="flex items-start justify-between gap-4">
      <label htmlFor={id} className="text-sm text-fg">
        <span id={`${id}-l`} className="font-medium">{label}</span>
        {description && <span id={`${id}-d`} className="mt-0.5 block text-[12.5px] text-fg-3">{description}</span>}
      </label>
      <button
        id={id}
        type="button"
        role="switch"
        aria-labelledby={`${id}-l`}
        aria-describedby={description ? `${id}-d` : undefined}
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={cx("relative mt-0.5 inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors duration-200 disabled:opacity-50", checked ? "bg-secondary" : "bg-line-strong")}
      >
        <span className={cx("inline-block h-5 w-5 rounded-full bg-white shadow-sm transition-transform duration-200", checked ? "translate-x-[22px]" : "translate-x-0.5")} />
      </button>
    </div>
  );
}

/** Grupo de opções em cartões (radio). */
export function RadioCards<T extends string>({ name, value, onChange, options, columns = 2, legend }: {
  name: string; value: T; onChange: (v: T) => void; options: { value: T; label: ReactNode; description?: ReactNode; icon?: ReactNode }[]; columns?: 2 | 3; legend?: string;
}) {
  return (
    <fieldset>
      {legend && <legend className="mb-1.5 text-[13px] font-semibold text-fg">{legend}</legend>}
      <div className={cx("grid gap-2", columns === 3 ? "grid-cols-3" : "grid-cols-2")}>
        {options.map((o) => (
          <label key={o.value} className={cx(
            "flex cursor-pointer flex-col gap-1 rounded-xl border p-3 transition-[border,background,box-shadow] duration-150",
            value === o.value ? "border-secondary bg-accent-soft ring-2 ring-secondary/20" : "border-line bg-surface hover:border-line-strong"
          )}>
            <input type="radio" name={name} value={o.value} checked={value === o.value} onChange={() => onChange(o.value)} className="sr-only" />
            <span className="flex items-center gap-2 text-sm font-semibold text-fg">{o.icon}{o.label}</span>
            {o.description && <span className="text-[12.5px] text-fg-3">{o.description}</span>}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

export function SearchInput({ value, onChange, onSubmit, placeholder = "Buscar…", className, label = "Buscar" }: {
  value: string; onChange: (v: string) => void; onSubmit?: (v: string) => void; placeholder?: string; className?: string; label?: string;
}) {
  return (
    <form role="search" onSubmit={(e) => { e.preventDefault(); onSubmit?.(value.trim()); }} className={cx("relative", className)}>
      <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-fg-3" aria-hidden />
      <input
        type="search"
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="h-10 w-full rounded-lg border border-line-strong bg-surface pl-9 pr-9 text-sm text-fg shadow-xs placeholder:text-fg-3/80 focus:border-focus focus:outline-none focus:ring-4 focus:ring-focus/15 [&::-webkit-search-cancel-button]:hidden"
      />
      {value && (
        <button type="button" aria-label="Limpar busca" onClick={() => { onChange(""); onSubmit?.(""); }} className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1 text-fg-3 hover:bg-sunken hover:text-fg">
          <X className="h-4 w-4" />
        </button>
      )}
    </form>
  );
}

/** Período: atalhos + intervalo personalizado. Valor em dias (atalhos) — a API agrega por dias. */
export function PeriodPicker({ value, onChange, options = [7, 30, 90, 365] }: { value: number; onChange: (d: number) => void; options?: number[] }) {
  const labels: Record<number, string> = { 7: "7 dias", 30: "30 dias", 90: "90 dias", 365: "12 meses" };
  return (
    <div role="radiogroup" aria-label="Período" className="inline-flex rounded-lg border border-line bg-surface p-0.5 shadow-xs">
      {options.map((d) => (
        <button key={d} role="radio" aria-checked={value === d} onClick={() => onChange(d)}
          className={cx("h-8 rounded-md px-3 text-[13px] font-semibold transition-colors duration-150", value === d ? "bg-primary text-on-primary" : "text-fg-2 hover:bg-sunken hover:text-fg")}>
          {labels[d] ?? `${d} dias`}
        </button>
      ))}
    </div>
  );
}

/** DateRangePicker: intervalo de datas (ISO yyyy-mm-dd). */
export function DateRangePicker({ from, to, onChange, label = "Período" }: { from: string; to: string; onChange: (from: string, to: string) => void; label?: string }) {
  return (
    <fieldset className="flex items-end gap-2">
      <legend className="sr-only">{label}</legend>
      <Input aria-label="Data inicial" type="date" value={from} max={to || undefined} onChange={(e) => onChange(e.target.value, to)} wrapperClassName="w-40" />
      <span className="pb-2.5 text-fg-3">–</span>
      <Input aria-label="Data final" type="date" value={to} min={from || undefined} onChange={(e) => onChange(from, e.target.value)} wrapperClassName="w-40" />
    </fieldset>
  );
}

// ---------------------------------------------------------------- Estado de formulário

/** useForm: valores, envio único (busy), erros por campo vindos da API. */
export function useForm<T extends Record<string, unknown>>(initial: T) {
  const [values, setValues] = useState<T>(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof T>(k: K, v: T[K]) => {
    setValues((s) => ({ ...s, [k]: v }));
    setErrors((e) => (e[k as string] ? { ...e, [k as string]: "" } : e));
  };
  const bind = (k: keyof T & string) => ({
    value: (values[k] ?? "") as string,
    onChange: (e: { target: { value: string } }) => set(k, e.target.value as T[typeof k]),
    error: errors[k] || undefined,
    name: k,
  });
  const submit = async (fn: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setErrors({});
    try {
      await fn();
    } catch (e) {
      if (e instanceof ApiError) {
        setErrors(e.fields);
        setError(e.message);
      } else setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return { values, setValues, set, bind, errors, setErrors, error, setError, busy, submit };
}

export function FormSection({ title, description, children }: { title: string; description?: ReactNode; children: ReactNode }) {
  return (
    <section className="grid gap-x-8 gap-y-4 border-t border-line pt-6 first:border-0 first:pt-0 md:grid-cols-[220px_1fr]">
      <div>
        <h3 className="type-h4 text-fg">{title}</h3>
        {description && <p className="mt-1 text-[13px] text-fg-3">{description}</p>}
      </div>
      <div className="space-y-4">{children}</div>
    </section>
  );
}
