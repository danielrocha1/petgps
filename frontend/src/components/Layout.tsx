import { useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from "react";
import { Link, NavLink, Navigate, Outlet, useLocation, useNavigate } from "react-router-dom";
import { Bell, ChevronsLeft, ChevronsRight, Lock, LogOut, Menu as MenuIcon, Moon, Search, Sun, UserRound } from "lucide-react";
import { api } from "../lib/api";
import { homeFor, useAuth, type Me } from "../lib/auth";
import { useTheme } from "../lib/theme";
import { ago, label } from "../lib/format";
import { PushPrompt } from "./PushPrompt";
import { Avatar, Breadcrumb, Drawer, ErrorBoundary, ErrorState, IconButton, Kbd, LoadingState, Logo, Menu, Tooltip, cx } from "../ds";

export type NavItem = { to: string; label: string; icon: ComponentType<{ className?: string }>; perm?: string; end?: boolean; paid?: boolean };
export type NavGroup = { title?: string; items: NavItem[] };
export type Alert = { id: string; title: string; description?: string; to?: string; tone: "danger" | "warning" | "info"; when?: string; unread?: boolean };
/** Fonte do sino: carrega os alertas e, se souber, marca como vistos no servidor (senão fica neste aparelho). */
export type AlertSource = { load: () => Promise<Alert[]>; markSeen?: () => Promise<unknown> };

export function RequireRole({ roles }: { roles: Me["role"][] }) {
  const { me, loading, error, refresh } = useAuth();
  const loc = useLocation();
  if (loading) return <div className="mx-auto max-w-6xl p-8"><LoadingState variant="page" /></div>;
  // servidor fora do ar não é "deslogado": mostra o erro e deixa tentar de novo, sem mandar para o login
  if (!me && error) return <div className="mx-auto max-w-6xl p-8"><ErrorState message={error} onRetry={refresh} /></div>;
  if (!me) return <Navigate to={`/entrar?next=${encodeURIComponent(loc.pathname + loc.search)}`} replace />;
  // equipe que leu uma tag nova e fez login: volta à página da tag, que mostra o caminho da venda
  const tag = loc.pathname === "/app/ativar" ? new URLSearchParams(loc.search).get("code") : null;
  if (tag && me.role !== "CUSTOMER") return <Navigate to={`/p/${encodeURIComponent(tag)}`} replace />;
  if (!roles.includes(me.role)) return <Navigate to={homeFor(me)} replace />;
  return <Outlet />;
}

type ShellProps = {
  area: string;
  home: string;
  groups: NavGroup[];
  bottomNav?: NavItem[];
  search?: { placeholder: string; go: (q: string) => string };
  loadAlerts?: (() => Promise<Alert[]>) | AlertSource;
  profilePath: string;
  width?: "wide" | "narrow";
};

export function PanelLayout({ area, home, groups, bottomNav, search, loadAlerts, profilePath, width = "wide" }: ShellProps) {
  const { me } = useAuth();
  const loc = useLocation();
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem("petgps.sidebar") === "collapsed");
  const [drawer, setDrawer] = useState(false);
  useEffect(() => { localStorage.setItem("petgps.sidebar", collapsed ? "collapsed" : "open"); }, [collapsed]);
  useEffect(() => { setDrawer(false); }, [loc.pathname]);
  const themeCtl = useTheme(); // tema salvo vale enquanto o painel estiver aberto

  const visible = useMemo(() => groups.map((g) => ({ ...g, items: g.items.filter((i) => !i.perm || me?.permissions.includes(i.perm)) })).filter((g) => g.items.length), [groups, me]);
  const all = visible.flatMap((g) => g.items);
  const current = [...all].sort((a, b) => b.to.length - a.to.length).find((i) => loc.pathname === i.to || loc.pathname.startsWith(i.to + "/"));
  const crumbs = [{ label: area, to: home }];
  if (current && current.to !== home) crumbs.push({ label: current.label, to: current.to });
  if (current && loc.pathname.length > current.to.length + 1) crumbs.push({ label: loc.pathname.endsWith("/novo") ? "Novo" : "Detalhes", to: "" });

  const nav = (compact: boolean) => (
    <nav aria-label={`Navegação — ${area}`} className="scroll-stick flex-1 space-y-5 overflow-y-auto px-3 py-2">
      {visible.map((g, gi) => (
        <div key={gi}>
          {g.title && !compact && <p className="mb-1.5 px-2.5 type-label text-sidebar-fg/55">{g.title}</p>}
          {g.title && compact && gi > 0 && <div className="mx-2 mb-2 h-px bg-white/10" />}
          <ul className="space-y-0.5">
            {g.items.map((i) => (
              <li key={i.to}>
                <Tooltip content={i.label} side="right" disabled={!compact}>
                  <NavLink to={i.to} end={i.end}
                    className={({ isActive }) => cx(
                      "relative flex h-9 items-center gap-3 rounded-lg text-[13.5px] font-medium transition-colors duration-150",
                      compact ? "w-10 justify-center" : "px-2.5",
                      isActive ? "bg-sidebar-active text-sidebar-fg-active before:absolute before:-left-3 before:top-1.5 before:h-6 before:w-[3px] before:rounded-r-full before:bg-peach" : "text-sidebar-fg hover:bg-sidebar-hover hover:text-sidebar-fg-active"
                    )}>
                    <i.icon className="h-[18px] w-[18px] shrink-0" />
                    {!compact && <span className="truncate">{i.label}</span>}
                    {!compact && i.paid && me?.role === "CUSTOMER" && !me.full_access && <Lock aria-label="requer assinatura" className="ml-auto h-3.5 w-3.5 shrink-0 opacity-60" />}
                    {compact && <span className="sr-only">{i.label}</span>}
                  </NavLink>
                </Tooltip>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );

  return (
    <div className="min-h-dvh lg:flex">
      <a href="#conteudo" className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-[2000] focus:rounded-lg focus:bg-surface focus:px-3 focus:py-2 focus:shadow-lg">Pular para o conteúdo</a>

      {/* Sidebar desktop */}
      <aside className={cx("sticky top-0 hidden h-dvh shrink-0 flex-col bg-sidebar transition-[width] duration-200 lg:flex", collapsed ? "w-[68px]" : "w-[248px]")}>
        <div className={cx("flex h-16 items-center", collapsed ? "justify-center" : "px-5")}>
          <Link to={home} aria-label="PETGPS — início"><Logo light compact={collapsed} /></Link>
        </div>
        {!collapsed && <p className="px-5 pb-2 text-[12px] font-medium text-sidebar-fg/60">{area}</p>}
        {nav(collapsed)}
        <div className={cx("border-t border-white/10 p-3", collapsed && "flex flex-col items-center gap-2")}>
          <button onClick={() => setCollapsed((c) => !c)} aria-label={collapsed ? "Expandir menu" : "Recolher menu"} title={collapsed ? "Expandir menu" : "Recolher menu"}
            className={cx("flex h-9 items-center gap-3 rounded-lg text-[13px] text-sidebar-fg hover:bg-sidebar-hover hover:text-white", collapsed ? "w-10 justify-center" : "w-full px-2.5")}>
            {collapsed ? <ChevronsRight className="h-[18px] w-[18px]" /> : <><ChevronsLeft className="h-[18px] w-[18px]" /> Recolher</>}
          </button>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <Header crumbs={crumbs} search={search} loadAlerts={loadAlerts} profilePath={profilePath} onMenu={() => setDrawer(true)} theme={themeCtl.theme} toggleTheme={themeCtl.toggle} />
        <main id="conteudo" tabIndex={-1} className={cx("w-full flex-1 px-4 pb-28 pt-6 focus:outline-none sm:px-6 lg:px-8 lg:pb-12", width === "wide" ? "mx-auto max-w-[1440px]" : "mx-auto max-w-5xl")}>
          <ErrorBoundary resetKey={loc.pathname}><Outlet /></ErrorBoundary>
          {me?.role === "CUSTOMER" && <PushPrompt />}
        </main>
      </div>

      {/* Menu completo no mobile/tablet */}
      <Drawer open={drawer} onClose={() => setDrawer(false)} title={area} side="left" width="max-w-[300px]" dark>
        {nav(false)}
      </Drawer>

      {/* Navegação inferior (tutor) */}
      {bottomNav && (
        <nav aria-label="Atalhos" className="fixed inset-x-0 bottom-0 z-40 grid border-t border-line bg-surface pb-[env(safe-area-inset-bottom)] lg:hidden" style={{ gridTemplateColumns: `repeat(${bottomNav.length}, 1fr)` }}>
          {bottomNav.map((i) => (
            <NavLink key={i.to} to={i.to} end={i.end} className={({ isActive }) => cx("flex min-h-[56px] flex-col items-center justify-center gap-1 text-[11px] font-semibold transition-colors", isActive ? "text-secondary dark:text-peach" : "text-fg-3")}>
              {({ isActive }) => (<><span className={cx("flex h-7 w-12 items-center justify-center rounded-full transition-colors", isActive && "bg-accent-soft")}><i.icon className="h-5 w-5" /></span>{i.label}</>)}
            </NavLink>
          ))}
        </nav>
      )}
    </div>
  );
}

function Header({ crumbs, search, loadAlerts, profilePath, onMenu, theme, toggleTheme: toggle }: { crumbs: { label: string; to?: string }[]; search?: ShellProps["search"]; loadAlerts?: ShellProps["loadAlerts"]; profilePath: string; onMenu: () => void; theme: string; toggleTheme: () => void }) {
  const { me, logout } = useAuth();
  const nav = useNavigate();
  const [q, setQ] = useState("");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.key === "/" && !["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName)) { e.preventDefault(); input.current?.focus(); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  return (
    <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-line bg-bg px-4 sm:px-6 lg:px-8">
      <IconButton label="Abrir menu" onClick={onMenu} className="-ml-2 lg:hidden"><MenuIcon className="h-5 w-5" /></IconButton>
      <Link to={crumbs[0].to ?? "/"} aria-label="Início" className="shrink-0"><Logo compact /></Link>
      <span className="hidden h-6 w-px bg-line lg:block" aria-hidden />
      <div className="hidden min-w-0 flex-1 lg:block"><Breadcrumb items={crumbs} /></div>
      <div className="flex-1 lg:hidden" />
      {search && (
        <form role="search" className="relative hidden md:block" onSubmit={(e) => { e.preventDefault(); if (q.trim()) { nav(search.go(q.trim())); setQ(""); input.current?.blur(); } }}>
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-fg-3" aria-hidden />
          <input ref={input} value={q} onChange={(e) => setQ(e.target.value)} placeholder={search.placeholder} aria-label="Busca global"
            className="h-9 w-64 rounded-lg border border-line bg-surface pl-9 pr-10 text-sm text-fg shadow-xs placeholder:text-fg-3 focus:w-80 focus:border-focus focus:outline-none focus:ring-4 focus:ring-focus/15 transition-[width] duration-200 xl:w-72" />
          <span className="absolute right-2.5 top-1/2 -translate-y-1/2"><Kbd>/</Kbd></span>
        </form>
      )}
      {loadAlerts && <Notifications source={typeof loadAlerts === "function" ? { load: loadAlerts } : loadAlerts} />}
      <Menu label="Conta" items={[
        { label: "Meu perfil e segurança", icon: <UserRound />, onSelect: () => nav(profilePath) },
        { label: theme === "light" ? "Tema escuro" : "Tema claro", icon: theme === "light" ? <Moon /> : <Sun />, onSelect: toggle },
        "separator",
        { label: "Sair", icon: <LogOut />, danger: true, onSelect: async () => { await logout(); nav("/entrar"); } },
      ]} trigger={(p) => (
        <button {...p} aria-label="Menu da conta" className="flex items-center gap-2.5 rounded-full p-0.5 pr-0.5 transition-colors hover:bg-sunken sm:rounded-xl sm:pr-2.5">
          <Avatar name={me?.name} size={34} />
          <span className="hidden text-left sm:block">
            <span className="block max-w-[140px] truncate text-[13px] font-semibold text-fg">{me?.name}</span>
            <span className="block max-w-[140px] truncate text-[11.5px] text-fg-3">{me?.partner_name ?? label("role", me?.role)}</span>
          </span>
        </button>
      )} />
    </header>
  );
}

const SEEN_KEY = "petgps.alerts.seen";
const seenLocal = (): string[] => { try { return JSON.parse(localStorage.getItem(SEEN_KEY) || "[]"); } catch { return []; } };

function Notifications({ source }: { source: AlertSource }) {
  const { load, markSeen } = source;
  const [items, setItems] = useState<Alert[] | null>(null);
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let alive = true;
    const run = () => load().then((r) => alive && setItems(r)).catch(() => alive && setItems((cur) => cur ?? []));
    run();
    const t = setInterval(run, 60_000); // alertas novos aparecem sem recarregar a página
    return () => { alive = false; clearInterval(t); };
  }, [load]);
  useEffect(() => {
    if (!open) return;
    const h = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    const k = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", h);
    document.addEventListener("keydown", k);
    return () => { document.removeEventListener("mousedown", h); document.removeEventListener("keydown", k); };
  }, [open]);
  // Não lido: o servidor diz (unread) ou, sem isso, o alerta ainda não foi visto neste aparelho.
  const local = seenLocal();
  const isNew = (a: Alert) => (a.unread ?? !local.includes(a.id)) && (a.unread !== undefined || a.tone !== "info");
  const urgent = (items ?? []).filter(isNew).length;
  const [fresh, setFresh] = useState<Set<string>>(new Set()); // destacados enquanto a lista está aberta
  const toggle = () => {
    const next = !open;
    setOpen(next);
    if (!next || !items) return;
    setFresh(new Set(items.filter(isNew).map((a) => a.id)));
    if (urgent > 0) {
      if (markSeen) markSeen().catch(() => {});
      localStorage.setItem(SEEN_KEY, JSON.stringify(items.map((a) => a.id).slice(0, 50)));
      setItems(items.map((a) => (a.unread === undefined ? a : { ...a, unread: false })));
    }
  };
  return (
    <div ref={ref} className="relative">
      <IconButton label={`Notificações${urgent ? ` (${urgent} novas)` : ""}`} onClick={toggle} aria-expanded={open}>
        <Bell className="h-5 w-5" />
        {urgent > 0 && <span className="absolute right-2 top-2 h-2 w-2 rounded-full bg-danger ring-2 ring-bg" aria-hidden />}
      </IconButton>
      {open && (
        <div role="dialog" aria-label="Notificações" className="fixed inset-x-3 top-[4.25rem] z-50 overflow-hidden rounded-xl border border-line bg-elevated shadow-lg animate-rise sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-2 sm:w-[360px]">
          <p className="border-b border-line px-4 py-3 type-h4 text-fg">Notificações</p>
          {items === null ? <div className="p-4"><LoadingState rows={2} /></div> : items.length === 0 ? (
            <p className="px-4 py-8 text-center text-sm text-fg-3">Tudo em ordem por aqui.</p>
          ) : (
            <ul className="max-h-[min(60vh,calc(100dvh-10rem))] divide-y divide-line overflow-y-auto overscroll-contain">
              {items.map((a) => {
                const body = (
                  <div className={cx("flex gap-3 px-4 py-3 hover:bg-surface-2", fresh.has(a.id) && "bg-surface-2/60")}>
                    <span className={cx("mt-1.5 h-2 w-2 shrink-0 rounded-full", a.tone === "danger" ? "bg-danger" : a.tone === "warning" ? "bg-warning" : "bg-info")} aria-hidden />
                    <div className="min-w-0">
                      <p className={cx("text-sm text-fg", fresh.has(a.id) ? "font-semibold" : "font-medium")}>{a.title}</p>
                      {a.description && <p className="mt-0.5 text-[12.5px] text-fg-3">{a.description}</p>}
                      {a.when && <p className="mt-0.5 text-[11.5px] text-fg-3">{ago(a.when)}</p>}
                    </div>
                  </div>
                );
                return <li key={a.id}>{a.to ? <Link to={a.to} onClick={() => setOpen(false)}>{body}</Link> : body}</li>;
              })}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}

// Fontes de notificações por área
export const myNotifications: AlertSource = {
  load: async () => {
    const r = await api.get<{ items: { id: string; template: string; status: string; created_at: string }[]; seen_at?: string | null }>("/me/notifications?limit=20");
    const seen = r.seen_at ? Date.parse(r.seen_at) : 0;
    // o mesmo aviso sai por e-mail e push: no sino aparece uma vez só
    const once = new Set<string>();
    return r.items.filter((n) => { const k = n.template + "|" + n.created_at.slice(0, 16); if (once.has(k)) return false; once.add(k); return true; }).slice(0, 8)
      .map((n) => ({ id: n.id, title: label("template", n.template), tone: n.template === "location_shared" || n.template === "payment_rejected" ? "warning" : "info", when: n.created_at,
        unread: Date.parse(n.created_at) > seen,
        to: n.template === "location_shared" ? "/app/mapa" : n.template === "health_reminder" ? "/app/animais" : n.template.startsWith("subscription") || n.template === "trial_ending" || n.template === "payment_rejected" ? "/app/assinatura" : undefined }));
  },
  markSeen: () => api.post("/me/notifications/seen"),
};

export function PageSection({ children }: { children: ReactNode }) {
  return <div className="space-y-6">{children}</div>;
}
