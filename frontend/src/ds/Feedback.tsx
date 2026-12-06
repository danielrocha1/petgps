import { Component, createContext, useCallback, useContext, useRef, useState, type ErrorInfo, type ReactNode } from "react";
import { AlertTriangle, CheckCircle2, Info, Loader2, RefreshCw, X, XCircle } from "lucide-react";
import { Button } from "./Button";
import { cx } from "./cx";

type Tone = "info" | "success" | "warning" | "danger";
const toneCls: Record<Tone, string> = {
  info: "bg-info-soft text-info border-info/20",
  success: "bg-success-soft text-success border-success/20",
  warning: "bg-warning-soft text-warning border-warning/25",
  danger: "bg-danger-soft text-danger border-danger/20",
};
const toneIcon: Record<Tone, typeof Info> = { info: Info, success: CheckCircle2, warning: AlertTriangle, danger: XCircle };

export function Alert({ tone = "info", title, children, action, className }: { tone?: Tone; title?: ReactNode; children?: ReactNode; action?: ReactNode; className?: string }) {
  const Icon = toneIcon[tone];
  return (
    <div role={tone === "danger" ? "alert" : "status"} className={cx("flex gap-3 rounded-xl border px-4 py-3 text-sm animate-fade-in", toneCls[tone], className)}>
      <Icon className="mt-0.5 h-4.5 w-4.5 shrink-0" aria-hidden />
      <div className="min-w-0 flex-1 text-fg">
        {title && <p className="font-semibold">{title}</p>}
        {children && <div className={cx(title && "mt-0.5", "text-fg-2")}>{children}</div>}
      </div>
      {action && <div className="shrink-0 self-center">{action}</div>}
    </div>
  );
}

export function Spinner({ className }: { className?: string }) {
  return <Loader2 className={cx("h-5 w-5 animate-spin text-fg-3", className)} aria-hidden />;
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cx("rounded-md bg-sunken animate-shimmer", className)} />;
}

/** Estado de carregamento com skeleton (formas aproximadas do conteúdo). */
export function LoadingState({ rows = 4, variant = "list", label = "Carregando" }: { rows?: number; variant?: "list" | "cards" | "page"; label?: string }) {
  return (
    <div role="status" aria-label={label} className="animate-fade-in">
      <span className="sr-only">{label}…</span>
      {variant === "cards" ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: rows }).map((_, i) => <div key={i} className="rounded-2xl border border-line bg-surface p-5"><Skeleton className="h-3 w-24" /><Skeleton className="mt-4 h-7 w-20" /><Skeleton className="mt-3 h-3 w-32" /></div>)}
        </div>
      ) : variant === "page" ? (
        <div className="space-y-6">
          <Skeleton className="h-8 w-64" />
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-28 rounded-2xl" />)}</div>
          <Skeleton className="h-72 rounded-2xl" />
        </div>
      ) : (
        <div className="space-y-3 p-1">
          {Array.from({ length: rows }).map((_, i) => (
            <div key={i} className="flex items-center gap-3"><Skeleton className="h-9 w-9 rounded-full" /><div className="flex-1 space-y-2"><Skeleton className="h-3 w-1/3" /><Skeleton className="h-3 w-1/2" /></div></div>
          ))}
        </div>
      )}
    </div>
  );
}

export function EmptyState({ icon, title, children, action, compact }: { icon?: ReactNode; title: string; children?: ReactNode; action?: ReactNode; compact?: boolean }) {
  return (
    <div className={cx("flex flex-col items-center text-center animate-fade-in", compact ? "px-4 py-8" : "rounded-2xl border border-dashed border-line-strong bg-surface/60 px-6 py-12")}>
      {icon && <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-accent-soft text-on-accent-soft">{icon}</div>}
      <p className="type-h4 text-fg">{title}</p>
      {children && <p className="mt-1 max-w-sm text-[13.5px] text-fg-3">{children}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

export function ErrorState({ message, onRetry, compact }: { message?: string | null; onRetry?: () => void; compact?: boolean }) {
  return (
    <div role="alert" className={cx("flex flex-col items-center text-center", compact ? "px-4 py-8" : "rounded-2xl border border-danger/20 bg-danger-soft/50 px-6 py-10")}>
      <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-2xl bg-danger-soft text-danger"><XCircle className="h-5 w-5" aria-hidden /></div>
      <p className="type-h4 text-fg">Não foi possível carregar</p>
      <p className="mt-1 max-w-sm text-[13.5px] text-fg-3">{message || "Ocorreu um erro inesperado."}</p>
      {onRetry && <Button variant="outline" size="sm" className="mt-4" icon={<RefreshCw className="h-3.5 w-3.5" />} onClick={onRetry}>Tentar novamente</Button>}
    </div>
  );
}

// ---------------------------------------------------------------- Toasts

type Toast = { id: number; tone: Tone; title: string; description?: string };
type ToastApi = { success: (t: string, d?: string) => void; error: (t: string, d?: string) => void; info: (t: string, d?: string) => void };
const ToastCtx = createContext<ToastApi>(null!);

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Toast[]>([]);
  const seq = useRef(0);
  const dismiss = useCallback((id: number) => setItems((s) => s.filter((t) => t.id !== id)), []);
  const push = useCallback((tone: Tone, title: string, description?: string) => {
    const id = ++seq.current;
    setItems((s) => [...s.slice(-3), { id, tone, title, description }]);
    setTimeout(() => dismiss(id), tone === "danger" ? 7000 : 4500);
  }, [dismiss]);
  const api: ToastApi = {
    success: (t, d) => push("success", t, d),
    error: (t, d) => push("danger", t, d),
    info: (t, d) => push("info", t, d),
  };
  return (
    <ToastCtx.Provider value={api}>
      {children}
      <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-20 z-[1200] flex flex-col items-center gap-2 px-4 sm:bottom-auto sm:left-auto sm:right-4 sm:top-4 sm:items-end">
        {items.map((t) => {
          const Icon = toneIcon[t.tone];
          return (
            <div key={t.id} role={t.tone === "danger" ? "alert" : "status"} className="pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-xl border border-line bg-elevated p-3.5 shadow-lg animate-rise">
              <Icon className={cx("mt-0.5 h-5 w-5 shrink-0", t.tone === "success" ? "text-success" : t.tone === "danger" ? "text-danger" : "text-info")} aria-hidden />
              <div className="min-w-0 flex-1">
                <p className="text-sm font-semibold text-fg">{t.title}</p>
                {t.description && <p className="mt-0.5 text-[13px] text-fg-3">{t.description}</p>}
              </div>
              <button onClick={() => dismiss(t.id)} aria-label="Fechar aviso" className="rounded-md p-1 text-fg-3 hover:bg-sunken hover:text-fg"><X className="h-4 w-4" /></button>
            </div>
          );
        })}
      </div>
    </ToastCtx.Provider>
  );
}

export const useToast = () => useContext(ToastCtx);

/** Evita tela em branco: qualquer erro de renderização vira um estado de erro recuperável. */
export class ErrorBoundary extends Component<{ children: ReactNode; resetKey?: unknown }, { error: Error | null }> {
  state = { error: null as Error | null };
  static getDerivedStateFromError(error: Error) { return { error }; }
  componentDidCatch(error: Error, info: ErrorInfo) { console.error("Erro de interface", error, info.componentStack); }
  componentDidUpdate(prev: { resetKey?: unknown }) { if (prev.resetKey !== this.props.resetKey && this.state.error) this.setState({ error: null }); }
  render() {
    if (this.state.error) return <div className="mx-auto max-w-lg p-6"><ErrorState message="Algo deu errado ao exibir esta tela. Seus dados estão seguros." onRetry={() => this.setState({ error: null })} /></div>;
    return this.props.children;
  }
}
