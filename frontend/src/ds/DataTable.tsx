import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import { ArrowDown, ArrowUp, ArrowUpDown, Download, MoreHorizontal } from "lucide-react";
import { api } from "../lib/api";
import { Pagination } from "./Display";
import { EmptyState, ErrorState, Skeleton } from "./Feedback";
import { SearchInput } from "./Form";
import { Menu, type MenuItem } from "./Overlay";
import { cx } from "./cx";

export type Column<T> = {
  key: string;
  label: string;
  render?: (row: T) => ReactNode;
  /** Valor para ordenação (ordena os registros da página atual). */
  sortValue?: (row: T) => string | number | null | undefined;
  align?: "left" | "right";
  className?: string;
  /** Em telas pequenas a linha vira cartão: `primary` vai no topo, `hideOnMobile` some. */
  primary?: boolean;
  hideOnMobile?: boolean;
};

type Props<T> = {
  path: string;
  columns: Column<T>[];
  rowKey?: string;
  filters?: ReactNode;
  searchPlaceholder?: string;
  exportHref?: string;
  reloadKey?: unknown;
  empty?: { title: string; description?: ReactNode; icon?: ReactNode; action?: ReactNode };
  rowActions?: (row: T) => MenuItem[];
  selectable?: boolean;
  bulkActions?: (rows: T[], clear: () => void) => ReactNode;
  onRowClick?: (row: T) => void;
  pageSize?: number;
  caption?: string;
};

/** Tabela paginada no servidor, com busca, filtros, ordenação, seleção, ações por linha e modo cartão no mobile. */
export function DataTable<T extends Record<string, unknown>>({
  path, columns, rowKey = "id", filters, searchPlaceholder, exportHref, reloadKey, empty, rowActions, selectable, bulkActions, onRowClick, pageSize = 25, caption,
}: Props<T>) {
  const [params] = useSearchParams();
  const [page, setPage] = useState(1);
  const [qInput, setQInput] = useState(params.get("q") ?? "");
  const [q, setQ] = useState(params.get("q") ?? "");
  const [data, setData] = useState<{ items: T[]; total?: number } | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [sort, setSort] = useState<{ key: string; dir: 1 | -1 } | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [retry, setRetry] = useState(0);

  useEffect(() => { setPage(1); }, [path, q]);
  useEffect(() => {
    let alive = true;
    setLoading(true);
    const sep = path.includes("?") ? "&" : "?";
    api.get<{ items: T[]; total?: number }>(`${path}${sep}page=${page}&limit=${pageSize}${q ? `&q=${encodeURIComponent(q)}` : ""}`)
      .then((r) => { if (alive) { setData(r); setErr(null); setSelected(new Set()); } })
      .catch((e) => alive && setErr(e.message))
      .finally(() => alive && setLoading(false));
    return () => { alive = false; };
  }, [path, page, q, reloadKey, pageSize, retry]);

  const rows = useMemo(() => {
    const items = data?.items ?? [];
    if (!sort) return items;
    const col = columns.find((c) => c.key === sort.key);
    if (!col?.sortValue) return items;
    return [...items].sort((a, b) => {
      const va = col.sortValue!(a), vb = col.sortValue!(b);
      if (va == null) return 1;
      if (vb == null) return -1;
      return (va < vb ? -1 : va > vb ? 1 : 0) * sort.dir;
    });
  }, [data, sort, columns]);

  const id = (r: T) => String(r[rowKey]);
  const allSel = rows.length > 0 && rows.every((r) => selected.has(id(r)));
  const toggleAll = () => setSelected(allSel ? new Set() : new Set(rows.map(id)));
  const toggle = (r: T) => setSelected((s) => { const n = new Set(s); if (n.has(id(r))) n.delete(id(r)); else n.add(id(r)); return n; });
  const total = data?.total;
  const pages = total !== undefined ? Math.max(1, Math.ceil(total / pageSize)) : undefined;
  const selRows = rows.filter((r) => selected.has(id(r)));
  const mobileCols = columns.filter((c) => !c.hideOnMobile && !c.primary);
  const primary = columns.find((c) => c.primary) ?? columns[0];
  const cell = (c: Column<T>, r: T) => (c.render ? c.render(r) : (r[c.key] as ReactNode) ?? "—");

  const actionsMenu = (r: T) => rowActions && (
    <Menu label="Ações" items={rowActions(r)} trigger={(p) => (
      <button {...p} aria-label="Ações do registro" onClick={(e) => { e.stopPropagation(); p.onClick(); }} className="flex h-8 w-8 items-center justify-center rounded-lg text-fg-3 hover:bg-sunken hover:text-fg">
        <MoreHorizontal className="h-4 w-4" />
      </button>
    )} />
  );

  return (
    <div className="overflow-hidden rounded-2xl border border-line bg-surface shadow-xs">
      {(searchPlaceholder || filters || exportHref) && (
        <div className="flex flex-col gap-3 border-b border-line p-3 sm:flex-row sm:flex-wrap sm:items-center sm:p-4">
          {searchPlaceholder && <SearchInput value={qInput} onChange={setQInput} onSubmit={setQ} placeholder={searchPlaceholder} className="sm:min-w-[260px] sm:flex-1" />}
          {filters && <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto [&>*]:flex-1 sm:[&>*]:flex-none">{filters}</div>}
          {exportHref && (
            <a href={exportHref} className="inline-flex h-10 items-center justify-center gap-2 rounded-lg border border-line-strong bg-surface px-3.5 text-sm font-semibold text-fg hover:bg-surface-2 sm:ml-auto">
              <Download className="h-4 w-4" aria-hidden /> Exportar CSV
            </a>
          )}
        </div>
      )}

      {selectable && selRows.length > 0 && bulkActions && (
        <div className="flex flex-wrap items-center gap-3 border-b border-line bg-accent-soft px-4 py-2.5 text-sm animate-fade-in">
          <span className="font-semibold text-fg">{selRows.length} selecionado(s)</span>
          {bulkActions(selRows, () => setSelected(new Set()))}
          <button onClick={() => setSelected(new Set())} className="ml-auto text-[13px] font-medium text-fg-2 hover:text-fg">Limpar seleção</button>
        </div>
      )}

      {err ? <ErrorState compact message={err} onRetry={() => setRetry((r) => r + 1)} /> : (
        <>
          {/* Desktop/tablet: tabela */}
          <div className="hidden overflow-x-auto md:block">
            <table className="w-full text-left text-sm">
              {caption && <caption className="sr-only">{caption}</caption>}
              <thead className="border-b border-line bg-surface-2">
                <tr>
                  {selectable && <th className="w-10 px-4"><input type="checkbox" aria-label="Selecionar todos" checked={allSel} onChange={toggleAll} className="h-4 w-4 accent-[var(--secondary)]" /></th>}
                  {columns.map((c) => {
                    const active = sort?.key === c.key;
                    return (
                      <th key={c.key} scope="col" aria-sort={active ? (sort!.dir === 1 ? "ascending" : "descending") : undefined}
                        className={cx("h-10 px-4 type-label font-semibold text-fg-3", c.align === "right" && "text-right", c.className)}>
                        {c.sortValue ? (
                          <button onClick={() => setSort(active && sort!.dir === -1 ? null : { key: c.key, dir: active ? -1 : 1 })} className="-my-2 inline-flex items-center gap-1 py-2 uppercase hover:text-fg">
                            {c.label}{active ? (sort!.dir === 1 ? <ArrowUp className="h-3 w-3" /> : <ArrowDown className="h-3 w-3" />) : <ArrowUpDown className="h-3 w-3 opacity-50" />}
                          </button>
                        ) : c.label}
                      </th>
                    );
                  })}
                  {rowActions && <th className="w-12" aria-label="Ações" />}
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {loading && !data ? (
                  Array.from({ length: 5 }).map((_, i) => (
                    <tr key={i}>{selectable && <td className="px-4 py-3.5" />}{columns.map((c) => <td key={c.key} className="px-4 py-3.5"><Skeleton className="h-3.5 w-3/4" /></td>)}{rowActions && <td />}</tr>
                  ))
                ) : rows.length === 0 ? (
                  <tr><td colSpan={columns.length + (selectable ? 1 : 0) + (rowActions ? 1 : 0)}><EmptyState compact {...(empty ?? { title: "Nenhum registro encontrado" })} title={q ? "Nada encontrado para essa busca" : (empty?.title ?? "Nenhum registro encontrado")} /></td></tr>
                ) : rows.map((r) => (
                  <tr key={id(r)} onClick={onRowClick ? () => onRowClick(r) : undefined}
                    className={cx("transition-colors duration-100 hover:bg-surface-2", selected.has(id(r)) && "bg-accent-soft/60", onRowClick && "cursor-pointer", loading && "opacity-60")}>
                    {selectable && <td className="px-4" onClick={(e) => e.stopPropagation()}><input type="checkbox" aria-label="Selecionar registro" checked={selected.has(id(r))} onChange={() => toggle(r)} className="h-4 w-4 accent-[var(--secondary)]" /></td>}
                    {columns.map((c) => <td key={c.key} className={cx("px-4 py-3 align-middle text-fg", c.align === "right" && "text-right tabular", c.className)}>{cell(c, r)}</td>)}
                    {rowActions && <td className="px-2 text-right" onClick={(e) => e.stopPropagation()}>{actionsMenu(r)}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {/* Mobile: cartões (sem rolagem horizontal) */}
          <ul className="divide-y divide-line md:hidden">
            {loading && !data ? (
              Array.from({ length: 4 }).map((_, i) => <li key={i} className="space-y-2 p-4"><Skeleton className="h-4 w-1/2" /><Skeleton className="h-3 w-3/4" /></li>)
            ) : rows.length === 0 ? (
              <li><EmptyState compact {...(empty ?? { title: "Nenhum registro encontrado" })} title={q ? "Nada encontrado para essa busca" : (empty?.title ?? "Nenhum registro encontrado")} /></li>
            ) : rows.map((r) => (
              <li key={id(r)} onClick={onRowClick ? () => onRowClick(r) : undefined} className={cx("p-4", onRowClick && "cursor-pointer active:bg-surface-2", selected.has(id(r)) && "bg-accent-soft/60")}>
                <div className="flex items-start gap-3">
                  {selectable && <input type="checkbox" aria-label="Selecionar registro" checked={selected.has(id(r))} onClick={(e) => e.stopPropagation()} onChange={() => toggle(r)} className="mt-1 h-4 w-4 accent-[var(--secondary)]" />}
                  <div className="min-w-0 flex-1">{cell(primary, r)}</div>
                  {rowActions && <div onClick={(e) => e.stopPropagation()} className="-mr-2 -mt-1">{actionsMenu(r)}</div>}
                </div>
                <dl className="mt-2.5 grid grid-cols-2 gap-x-4 gap-y-2 text-[13px]">
                  {mobileCols.map((c) => (
                    <div key={c.key} className="min-w-0">
                      <dt className="type-caption text-fg-3">{c.label}</dt>
                      <dd className="mt-0.5 min-w-0 break-words text-fg">{cell(c, r)}</dd>
                    </div>
                  ))}
                </dl>
              </li>
            ))}
          </ul>
        </>
      )}

      <div className="border-t border-line px-4 py-2.5">
        <Pagination page={page} pages={pages} total={total} onPage={setPage} hasNext={(data?.items.length ?? 0) >= pageSize} />
      </div>
    </div>
  );
}
