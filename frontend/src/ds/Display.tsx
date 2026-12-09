import { useId, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  AlertTriangle, ArrowDownRight, ArrowUpRight, Ban, CheckCircle2, ChevronLeft, ChevronRight, CircleDashed, CircleDot, Clock, MapPin, MinusCircle, PauseCircle, XCircle,
} from "lucide-react";
import { cx } from "./cx";

// ---------------------------------------------------------------- Cards

export function Card({ children, className, padded = true, as: As = "section" }: { children: ReactNode; className?: string; padded?: boolean; as?: "section" | "div" | "article" }) {
  return <As className={cx("rounded-2xl border border-line bg-surface shadow-xs", padded && "p-5 sm:p-6", className)}>{children}</As>;
}

export function CardHeader({ title, description, action, className }: { title: ReactNode; description?: ReactNode; action?: ReactNode; className?: string }) {
  return (
    <div className={cx("mb-4 flex flex-wrap items-start justify-between gap-3", className)}>
      <div className="min-w-0">
        <h2 className="type-h3 text-fg">{title}</h2>
        {description && <p className="mt-0.5 text-[13px] text-fg-3">{description}</p>}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}

export function Delta({ current, previous, invert }: { current: number; previous: number; invert?: boolean }) {
  if (!previous && !current) return null;
  if (!previous) return <span className="inline-flex items-center gap-0.5 text-[12px] font-semibold text-success"><ArrowUpRight className="h-3.5 w-3.5" aria-hidden />novo</span>;
  const pct = ((current - previous) / previous) * 100;
  const up = pct >= 0;
  const good = invert ? !up : up;
  return (
    <span className={cx("inline-flex items-center gap-0.5 text-[12px] font-semibold tabular", good ? "text-success" : "text-danger")}>
      {up ? <ArrowUpRight className="h-3.5 w-3.5" aria-hidden /> : <ArrowDownRight className="h-3.5 w-3.5" aria-hidden />}
      {Math.abs(pct) >= 1000 ? `${(current / previous).toLocaleString("pt-BR", { maximumFractionDigits: 0 })}×` : `${Math.abs(pct).toLocaleString("pt-BR", { maximumFractionDigits: 0 })}%`}
      <span className="sr-only">{up ? "de aumento" : "de queda"} em relação ao período anterior</span>
    </span>
  );
}

/** Indicador. `emphasis` destaca indicadores estratégicos (receita, assinantes). */
export function StatCard({ label, value, hint, icon, delta, emphasis, footer, to }: {
  label: string; value: ReactNode; hint?: ReactNode; icon?: ReactNode; delta?: ReactNode; emphasis?: boolean; footer?: ReactNode; to?: string;
}) {
  const body = (
    <div className={cx(
      "group relative flex h-full flex-col rounded-2xl border p-5 transition-[box-shadow,border-color] duration-200",
      emphasis ? "border-transparent bg-primary text-on-primary shadow-md" : "border-line bg-surface shadow-xs",
      to && "hover:shadow-md hover:border-line-strong"
    )}>
      <div className="flex items-center justify-between gap-2">
        <p className={cx("text-[13px] font-medium", emphasis ? "text-on-primary/75" : "text-fg-3")}>{label}</p>
        {icon && <span className={cx("flex h-8 w-8 items-center justify-center rounded-lg [&>svg]:h-4 [&>svg]:w-4", emphasis ? "bg-white/10 text-peach dark:bg-black/15 dark:text-navy" : "bg-accent-soft text-on-accent-soft")}>{icon}</span>}
      </div>
      <p className={cx("mt-3 type-metric", emphasis ? "" : "text-fg")}>{value}</p>
      <div className={cx("mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[12.5px]", emphasis ? "text-on-primary/70" : "text-fg-3")}>
        {delta}{hint && <span>{hint}</span>}
      </div>
      {footer && <div className="mt-auto pt-4">{footer}</div>}
    </div>
  );
  return to ? <Link to={to} className="block h-full rounded-2xl">{body}</Link> : body;
}

// ---------------------------------------------------------------- Badges

type BadgeTone = "neutral" | "success" | "warning" | "danger" | "info" | "accent";
const badgeTone: Record<BadgeTone, string> = {
  neutral: "bg-sunken text-fg-2",
  success: "bg-success-soft text-success",
  warning: "bg-warning-soft text-warning",
  danger: "bg-danger-soft text-danger",
  info: "bg-info-soft text-info",
  accent: "bg-accent-soft text-on-accent-soft",
};
export function Badge({ children, tone = "neutral", icon, className }: { children: ReactNode; tone?: BadgeTone; icon?: ReactNode; className?: string }) {
  return (
    <span className={cx("inline-flex h-6 items-center gap-1 whitespace-nowrap rounded-full px-2.5 text-[12px] font-semibold [&>svg]:h-3.5 [&>svg]:w-3.5", badgeTone[tone], className)}>
      {icon}{children}
    </span>
  );
}

// Status → tom + ícone (status nunca comunicado apenas por cor)
const statusMap: Record<string, [BadgeTone, typeof CheckCircle2]> = {
  ACTIVE: ["success", CheckCircle2], AUTHORIZED: ["success", CheckCircle2], APPROVED: ["success", CheckCircle2], SENT: ["success", CheckCircle2],
  PAID: ["success", CheckCircle2], GRANTED: ["success", MapPin], FOUND: ["success", CheckCircle2], HIGH: ["success", CircleDot], PROCESSED: ["success", CheckCircle2],
  AVAILABLE: ["info", CircleDashed], IN_STOCK: ["neutral", CircleDashed], MANUAL: ["info", MapPin],
  PENDING: ["warning", Clock], IN_PROCESS: ["warning", Clock], PAUSED: ["warning", PauseCircle], MEDIUM: ["warning", CircleDot], ACTIVATION_PENDING: ["warning", Clock], RECEIVED: ["warning", Clock], SENDING: ["warning", Clock],
  LOST: ["danger", AlertTriangle], BLOCKED: ["danger", Ban], REJECTED: ["danger", XCircle], FAILED: ["danger", XCircle], LOW: ["danger", CircleDot], CHARGED_BACK: ["danger", XCircle],
  CANCELLED: ["neutral", MinusCircle], DENIED: ["neutral", MinusCircle], REFUNDED: ["neutral", MinusCircle], EXPIRED: ["neutral", MinusCircle], RETIRED: ["neutral", MinusCircle],
  REPLACED: ["neutral", MinusCircle], INACTIVE: ["neutral", MinusCircle], DISABLED: ["neutral", MinusCircle], IGNORED: ["neutral", MinusCircle],
  UNAVAILABLE: ["neutral", MinusCircle], TIMEOUT: ["neutral", Clock], ERROR: ["danger", XCircle], SUSPENDED: ["warning", PauseCircle],
};
export function StatusBadge({ status, children }: { status: string; children: ReactNode }) {
  const [tone, Icon] = statusMap[status] ?? ["neutral", CircleDot];
  return <Badge tone={tone} icon={<Icon aria-hidden />}>{children}</Badge>;
}

// ---------------------------------------------------------------- Avatar

export function Avatar({ name, src, size = 36, square }: { name?: string | null; src?: string | null; size?: number; square?: boolean }) {
  const initials = (name ?? "?").split(" ").filter(Boolean).slice(0, 2).map((s) => s[0]?.toUpperCase()).join("");
  return (
    <span className={cx("inline-flex shrink-0 items-center justify-center overflow-hidden bg-accent-soft font-semibold text-on-accent-soft", square ? "rounded-xl" : "rounded-full")}
      style={{ width: size, height: size, fontSize: Math.max(11, size * 0.36) }}>
      {src ? <img src={src} alt="" className="h-full w-full object-cover" loading="lazy" decoding="async" /> : <span aria-hidden>{initials}</span>}
    </span>
  );
}

// ---------------------------------------------------------------- Navegação

export function Tabs<T extends string>({ value, onChange, items, className }: { value: T; onChange: (v: T) => void; items: { value: T; label: ReactNode; count?: number }[]; className?: string }) {
  return (
    <div role="tablist" className={cx("flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line [scrollbar-width:none] [&::-webkit-scrollbar]:hidden", className)}>
      {items.map((t) => (
        <button key={t.value} role="tab" aria-selected={value === t.value} onClick={() => onChange(t.value)}
          className={cx("relative -mb-px flex h-10 shrink-0 items-center gap-2 px-3 text-sm font-semibold transition-colors",
            value === t.value ? "text-fg after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-full after:bg-secondary" : "text-fg-3 hover:text-fg")}>
          {t.label}
          {t.count !== undefined && <span className="rounded-full bg-sunken px-1.5 text-[11px] tabular text-fg-2">{t.count}</span>}
        </button>
      ))}
    </div>
  );
}

export function Breadcrumb({ items }: { items: { label: string; to?: string }[] }) {
  return (
    <nav aria-label="Trilha de navegação" className="min-w-0">
      <ol className="flex min-w-0 items-center gap-1 text-[13px] text-fg-3">
        {items.map((it, i) => (
          <li key={i} className="flex min-w-0 items-center gap-1">
            {i > 0 && <ChevronRight className="h-3.5 w-3.5 shrink-0" aria-hidden />}
            {it.to && i < items.length - 1 ? (
              <Link to={it.to} className="truncate hover:text-fg">{it.label}</Link>
            ) : (
              <span aria-current={i === items.length - 1 ? "page" : undefined} className={cx("truncate", i === items.length - 1 && "font-medium text-fg")}>{it.label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}

export function Pagination({ page, pages, total, onPage, hasNext, label = "registros" }: { page: number; pages?: number; total?: number; onPage: (p: number) => void; hasNext?: boolean; label?: string }) {
  return (
    <div className="flex items-center justify-between gap-3 text-[13px] text-fg-3">
      <span className="tabular">{total !== undefined ? `${total.toLocaleString("pt-BR")} ${label}` : ""}</span>
      <nav aria-label="Paginação" className="flex items-center gap-1">
        <button disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label="Página anterior" className="flex h-8 w-8 items-center justify-center rounded-lg hover:bg-sunken disabled:opacity-40"><ChevronLeft className="h-4 w-4" /></button>
        <span className="tabular px-2 text-fg-2">{page}{pages ? ` / ${pages}` : ""}</span>
        <button disabled={pages ? page >= pages : !hasNext} onClick={() => onPage(page + 1)} aria-label="Próxima página" className="flex h-8 w-8 items-center justify-center rounded-lg hover:bg-sunken disabled:opacity-40"><ChevronRight className="h-4 w-4" /></button>
      </nav>
    </div>
  );
}

// ---------------------------------------------------------------- Página

export function PageHeader({ title, description, actions, eyebrow }: { title: ReactNode; description?: ReactNode; actions?: ReactNode; eyebrow?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-x-6 gap-y-4 animate-fade-in">
      <div className="min-w-0">
        {eyebrow && <p className="mb-1 type-label text-fg-3">{eyebrow}</p>}
        <h1 className="type-h1 text-fg">{title}</h1>
        {description && <p className="mt-1.5 max-w-2xl text-[14.5px] text-fg-3">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

export function DescriptionList({ items, columns = 1 }: { items: { term: ReactNode; value: ReactNode }[]; columns?: 1 | 2 | 3 }) {
  return (
    <dl className={cx("grid gap-x-6 gap-y-3 text-sm", columns === 2 && "sm:grid-cols-2", columns === 3 && "sm:grid-cols-3")}>
      {items.map((it, i) => (
        <div key={i} className="min-w-0">
          <dt className="text-[12.5px] text-fg-3">{it.term}</dt>
          <dd className="mt-0.5 font-medium text-fg">{it.value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function Kbd({ children }: { children: ReactNode }) {
  return <kbd className="rounded border border-line bg-surface-2 px-1.5 py-0.5 font-sans text-[11px] font-semibold text-fg-3">{children}</kbd>;
}

// Marca PETGPS: pino de localização azul com a pata (o mesmo desenho de public/icon.svg).
export function LogoMark({ className }: { className?: string }) {
  const id = useId();
  return (
    <svg viewBox="14 6.5 72 86" className={className} aria-hidden>
      <defs>
        <linearGradient id={id} x1="0.8" y1="0" x2="0.35" y2="1">
          <stop offset="0" stopColor="#1196ff" /><stop offset="0.5" stopColor="#065fe8" /><stop offset="1" stopColor="#0a2a8f" />
        </linearGradient>
      </defs>
      <path d="M47.6 89.4L25.3 67.2A34.9 34.9 0 1 1 74.7 67.2L52.4 89.4Q50 91.8 47.6 89.4Z" fill={`url(#${id})`} />
      <ellipse cx="50.1" cy="41.8" rx="26.9" ry="25.8" fill="#fff" />
      <g fill="#061c54">
        <ellipse cx="43.2" cy="32.2" rx="5.8" ry="7.2" /><ellipse cx="57" cy="32.2" rx="5.8" ry="7.2" />
        <ellipse cx="33.4" cy="42" rx="5.6" ry="6.8" transform="rotate(-25 33.4 42)" /><ellipse cx="66.9" cy="42" rx="5.6" ry="6.8" transform="rotate(25 66.9 42)" />
        <path d="M50 41C46.5 41 44.5 42.6 42.5 44.6L38.5 48.6C36.8 50.3 35.8 52.2 35.8 55C35.8 58.2 38.4 60.4 41.5 60.4C44.5 60.4 46.5 58.8 50 58.8C53.5 58.8 55.5 60.4 58.5 60.4C61.6 60.4 64.2 58.2 64.2 55C64.2 52.2 63.2 50.3 61.5 48.6L57.5 44.6C55.5 42.6 53.5 41 50 41Z" />
      </g>
    </svg>
  );
}

export function Logo({ light, compact, className }: { light?: boolean; compact?: boolean; className?: string }) {
  return (
    <span className={cx("inline-flex items-center gap-2.5", className)}>
      <LogoMark className="h-9 w-[30px] shrink-0" />
      {!compact && (
        <span className={cx("text-[17px] font-bold tracking-[-0.02em]", light ? "text-white" : "text-fg")}>
          PET<span className={light ? "text-peach" : "text-secondary dark:text-peach"}>GPS</span>
        </span>
      )}
    </span>
  );
}
