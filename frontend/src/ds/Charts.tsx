import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { BarChart3 } from "lucide-react";
import { Card, CardHeader } from "./Display";
import { EmptyState, Skeleton } from "./Feedback";
import { cx } from "./cx";

// Gráficos SVG leves (sem dependência externa), responsivos, com tooltip,
// eixos localizados e tabela alternativa para leitores de tela.

export type Series = { key: string; label: string; color: string; format?: (v: number) => string };
type Point = Record<string, number | string>;

const nf = (v: number) => v.toLocaleString("pt-BR");
export const fmtBRL = (cents: number) => (cents / 100).toLocaleString("pt-BR", { style: "currency", currency: "BRL", maximumFractionDigits: cents % 100 ? 2 : 0 });
export const fmtBRLShort = (cents: number) => {
  const v = cents / 100;
  if (Math.abs(v) >= 1000) return "R$ " + (v / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mil";
  return "R$ " + v.toLocaleString("pt-BR", { maximumFractionDigits: 0 });
};
const dayLabel = (iso: string, long = false) => {
  const d = new Date(iso.length === 10 ? iso + "T12:00:00" : iso);
  return long ? d.toLocaleDateString("pt-BR", { weekday: "short", day: "2-digit", month: "short" }) : d.toLocaleDateString("pt-BR", { day: "2-digit", month: "short" }).replace(".", "");
};

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    if (!ref.current) return;
    const ro = new ResizeObserver(([e]) => setW(e.contentRect.width));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

function niceMax(v: number) {
  if (v <= 0) return 4;
  const p = Math.pow(10, Math.floor(Math.log10(v)));
  const n = v / p;
  const step = n <= 1 ? 1 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10;
  return step * p;
}

/** Linha/área temporal. `x` é a chave da data (ISO). */
export function TimeChart({ data, x, series, height = 220, area = true, yFormat = nf, kind = "line" }: {
  data: Point[]; x: string; series: Series[]; height?: number; area?: boolean; yFormat?: (v: number) => string; kind?: "line" | "bar";
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const gid = useId().replace(/:/g, "");
  const pad = { l: 52, r: 12, t: 12, b: 26 };
  const w = Math.max(width, 200), h = height;
  const iw = w - pad.l - pad.r, ih = h - pad.t - pad.b;
  const rawMax = Math.max(0, ...data.flatMap((d) => series.map((s) => Number(d[s.key]) || 0)));
  // contagens: ticks sempre inteiros (0, 1, 2…), nunca "3,75 leituras"
  const integers = data.every((d) => series.every((s) => Number.isInteger(Number(d[s.key]) || 0))) && yFormat === nf;
  // 4 intervalos "redondos" no eixo (ex.: R$ 100, 200, 300, 400 — nunca R$ 63 ou 3,75 leituras)
  const step = integers ? Math.max(1, niceMax(rawMax / 4)) : niceMax(rawMax / 4);
  const max = step * 4;
  const n = data.length;
  const xAt = (i: number) => pad.l + (kind === "bar" ? (iw / n) * (i + 0.5) : n <= 1 ? iw / 2 : (iw / (n - 1)) * i);
  const yAt = (v: number) => pad.t + ih - (v / max) * ih;
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => max * f);
  const labelEvery = Math.max(1, Math.ceil(n / Math.max(2, Math.floor(iw / 64))));

  const paths = useMemo(() => series.map((s) => {
    const pts = data.map((d, i) => [xAt(i), yAt(Number(d[s.key]) || 0)] as const);
    const line = pts.map(([px, py], i) => `${i ? "L" : "M"}${px.toFixed(1)},${py.toFixed(1)}`).join("");
    const fill = pts.length ? `${line}L${pts[pts.length - 1][0].toFixed(1)},${pad.t + ih}L${pts[0][0].toFixed(1)},${pad.t + ih}Z` : "";
    return { s, line, fill };
  }), [data, series, w, max]); // eslint-disable-line react-hooks/exhaustive-deps

  const onMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    const px = e.clientX - r.left - pad.l;
    const i = kind === "bar" ? Math.floor(px / (iw / n)) : Math.round(px / (iw / Math.max(1, n - 1)));
    setHover(i >= 0 && i < n ? i : null);
  };
  const barW = Math.max(2, Math.min(28, (iw / n) * 0.62 / series.length));

  return (
    <div ref={ref} className="relative w-full select-none">
      {width > 0 && (
        <svg width={w} height={h} role="img" aria-label={`Gráfico: ${series.map((s) => s.label).join(", ")}`} onPointerMove={onMove} onPointerLeave={() => setHover(null)} className="block touch-pan-y">
          <defs>
            {series.map((s, i) => (
              <linearGradient key={s.key} id={`${gid}-${i}`} x1="0" x2="0" y1="0" y2="1">
                <stop offset="0%" stopColor={s.color} stopOpacity={0.22} />
                <stop offset="100%" stopColor={s.color} stopOpacity={0} />
              </linearGradient>
            ))}
          </defs>
          {ticks.map((t, i) => (
            <g key={i}>
              <line x1={pad.l} x2={w - pad.r} y1={yAt(t)} y2={yAt(t)} stroke="var(--chart-grid)" strokeDasharray={i ? "3 4" : undefined} />
              <text x={pad.l - 8} y={yAt(t)} dy="0.32em" textAnchor="end" className="fill-fg-3 text-[11px] tabular">{yFormat(t)}</text>
            </g>
          ))}
          {data.map((d, i) => i % labelEvery === 0 && (
            <text key={i} x={xAt(i)} y={h - 6} textAnchor="middle" className="fill-fg-3 text-[11px]">{dayLabel(String(d[x]))}</text>
          ))}
          {kind === "bar" ? data.map((d, i) => series.map((s, si) => {
            const v = Number(d[s.key]) || 0;
            const bx = xAt(i) - (barW * series.length) / 2 + si * barW;
            return <rect key={`${i}-${s.key}`} x={bx} y={yAt(v)} width={barW - 1} height={Math.max(0, pad.t + ih - yAt(v))} rx={Math.min(4, barW / 3)} fill={s.color} opacity={hover === null || hover === i ? 1 : 0.45} />;
          })) : paths.map(({ s, line, fill }, i) => (
            <g key={s.key}>
              {area && i === 0 && <path d={fill} fill={`url(#${gid}-${i})`} />}
              <path d={line} fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
            </g>
          ))}
          {hover !== null && kind === "line" && (
            <g>
              <line x1={xAt(hover)} x2={xAt(hover)} y1={pad.t} y2={pad.t + ih} stroke="var(--border-strong)" />
              {series.map((s) => <circle key={s.key} cx={xAt(hover)} cy={yAt(Number(data[hover][s.key]) || 0)} r={4} fill="var(--surface)" stroke={s.color} strokeWidth={2} />)}
            </g>
          )}
        </svg>
      )}
      {hover !== null && width > 0 && (
        <div className="pointer-events-none absolute top-1 z-10 min-w-[150px] rounded-lg border border-line bg-elevated px-3 py-2 text-xs shadow-md"
          style={{ left: Math.min(Math.max(0, xAt(hover) - 75), w - 160) }}>
          <p className="mb-1 font-semibold capitalize text-fg">{dayLabel(String(data[hover][x]), true)}</p>
          {series.map((s) => (
            <p key={s.key} className="flex items-center justify-between gap-3 text-fg-2">
              <span className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full" style={{ background: s.color }} />{s.label}</span>
              <span className="font-semibold tabular text-fg">{(s.format ?? nf)(Number(data[hover][s.key]) || 0)}</span>
            </p>
          ))}
        </div>
      )}
      <div className="sr-only"><table>
        <caption>{series.map((s) => s.label).join(", ")} por dia</caption>
        <thead><tr><th>Dia</th>{series.map((s) => <th key={s.key}>{s.label}</th>)}</tr></thead>
        <tbody>{data.map((d, i) => <tr key={i}><td>{dayLabel(String(d[x]), true)}</td>{series.map((s) => <td key={s.key}>{(s.format ?? nf)(Number(d[s.key]) || 0)}</td>)}</tr>)}</tbody>
      </table></div>
    </div>
  );
}

export function Legend({ items }: { items: { label: string; color: string; value?: ReactNode }[] }) {
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-[12.5px] text-fg-2">
      {items.map((i) => (
        <li key={i.label} className="flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-[3px]" style={{ background: i.color }} aria-hidden />{i.label}{i.value !== undefined && <span className="font-semibold tabular text-fg">{i.value}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Rosca para distribuição (ex.: assinaturas por plano). */
export function Donut({ items, size = 148, center }: { items: { label: string; value: number; color: string }[]; size?: number; center?: ReactNode }) {
  const total = items.reduce((a, b) => a + b.value, 0) || 1;
  const r = size / 2 - 10, c = 2 * Math.PI * r;
  let off = 0;
  return (
    <div className="relative shrink-0" style={{ width: size, height: size }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} role="img" aria-label={items.map((i) => `${i.label}: ${i.value}`).join("; ")} className="-rotate-90">
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--surface-sunken)" strokeWidth={16} />
        {items.map((i) => {
          const len = (i.value / total) * c;
          const el = <circle key={i.label} cx={size / 2} cy={size / 2} r={r} fill="none" stroke={i.color} strokeWidth={16} strokeDasharray={`${Math.max(0, len - 2)} ${c}`} strokeDashoffset={-off} strokeLinecap="butt" />;
          off += len;
          return el;
        })}
      </svg>
      {center && <div className="absolute inset-0 flex flex-col items-center justify-center text-center">{center}</div>}
    </div>
  );
}

/** Barras horizontais de ranking (ex.: desempenho de parceiros). */
export function RankBars({ items, format = nf }: { items: { label: ReactNode; value: number; sub?: ReactNode; key: string }[]; format?: (v: number) => string }) {
  const max = Math.max(1, ...items.map((i) => i.value));
  return (
    <ol className="space-y-3.5">
      {items.map((i, idx) => (
        <li key={i.key}>
          <div className="mb-1.5 flex items-baseline justify-between gap-3 text-sm">
            <span className="flex min-w-0 items-baseline gap-2"><span className="w-4 shrink-0 text-[12px] font-semibold tabular text-fg-3">{idx + 1}</span><span className="truncate font-medium text-fg">{i.label}</span></span>
            <span className="shrink-0 font-semibold tabular text-fg">{format(i.value)}</span>
          </div>
          <div className="ml-6 h-1.5 rounded-full bg-sunken"><div className="h-full rounded-full bg-secondary transition-[width] duration-500" style={{ width: `${(i.value / max) * 100}%` }} /></div>
          {i.sub && <p className="ml-6 mt-1 text-[12px] text-fg-3">{i.sub}</p>}
        </li>
      ))}
    </ol>
  );
}

export function ChartCard({ title, description, action, legend, loading, empty, emptyText, children, className }: {
  title: string; description?: ReactNode; action?: ReactNode; legend?: ReactNode; loading?: boolean; empty?: boolean; emptyText?: string; children: ReactNode; className?: string;
}) {
  return (
    <Card className={cx("flex flex-col", className)}>
      <CardHeader title={title} description={description} action={action} className="mb-3" />
      {legend && <div className="mb-3">{legend}</div>}
      <div className="flex-1">
        {loading ? <Skeleton className="h-[220px] w-full rounded-xl" /> : empty ? (
          <EmptyState compact icon={<BarChart3 className="h-5 w-5" />} title="Ainda sem dados no período">{emptyText}</EmptyState>
        ) : children}
      </div>
    </Card>
  );
}
