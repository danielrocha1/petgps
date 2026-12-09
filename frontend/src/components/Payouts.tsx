import { useState } from "react";
import { Download, FileCheck2, Lock, Undo2, Wallet } from "lucide-react";
import { api } from "../lib/api";
import { useFetch } from "../lib/hooks";
import { brl, dt, label } from "../lib/format";
import { Alert, Badge, Button, Card, CardHeader, EmptyState, ErrorState, Input, LoadingState, Modal, PageHeader, Textarea, useConfirm, useForm, useToast } from "../ds";

type Payout = { id: string; partner_id: string; partner_name: string; period: string; total_cents: number; commission_count: number; status: "OPEN" | "PAID" | "CANCELLED";
  paid_at: string | null; paid_on: string | null; payment_reference: string; notes: string; receipt_name: string | null; has_receipt: boolean; created_at: string };
type Pending = { partner_id: string; partner_name: string; period: string; commissions: number; amount_cents: number };
type Detail = Payout & { commissions: { id: string; created_at: string; kind: string; sale_cents: number; rate_percent: number; amount_cents: number; status: string; customer_name: string | null }[] };

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
export const periodLabel = (p: string) => cap(new Date(p + "-01T12:00:00").toLocaleDateString("pt-BR", { month: "long", year: "numeric" }));
const dateBR = (v?: string | null) => (v ? v.slice(0, 10).split("-").reverse().join("/") : "—");
const statusTone: Record<string, "warning" | "success" | "neutral"> = { OPEN: "warning", PAID: "success", CANCELLED: "neutral" };
const statusText: Record<string, string> = { OPEN: "A pagar", PAID: "Pago", CANCELLED: "Desfeito" };
const thisMonth = () => { const n = new Date(); return `${n.getFullYear()}-${String(n.getMonth() + 1).padStart(2, "0")}`; };

/** Repasses de comissão. Admin: fecha meses, paga com comprovante. Parceiro: extrato e comprovantes. */
export function PayoutsPage({ mode }: { mode: "admin" | "partner" }) {
  const base = mode === "admin" ? "/admin/payouts" : "/partner/payouts";
  const list = useFetch<{ items: Payout[]; pending: Pending[] }>(base);
  const toast = useToast();
  const confirm = useConfirm();
  const [open, setOpen] = useState<string | null>(null);
  const [closing, setClosing] = useState<string | null>(null);
  if (list.error) return <ErrorState message={list.error} onRetry={list.reload} />;
  if (!list.data) return <LoadingState variant="page" />;
  const { items, pending } = list.data;
  const periods = [...new Set(pending.map((p) => p.period))];
  const toPay = items.filter((p) => p.status === "OPEN").reduce((s, p) => s + p.total_cents, 0);
  const accruing = pending.reduce((s, p) => s + p.amount_cents, 0);

  const close = async (period: string) => {
    const rows = pending.filter((p) => p.period === period);
    if (!(await confirm({ title: `Fechar ${periodLabel(period)}?`, description: `Gera ${rows.length} repasse(s) com ${brl(rows.reduce((s, r) => s + r.amount_cents, 0))} em comissões. As comissões do mês passam a "aprovadas" e ficam presas ao repasse.`, confirmLabel: "Fechar mês" }))) return;
    setClosing(period);
    try { const r = await api.post<{ payouts: string[] }>("/admin/payouts/close", { period }); toast.success("Mês fechado", `${r.payouts.length} repasse(s) a pagar`); list.reload(); }
    catch (e) { toast.error("Não foi possível fechar", (e as Error).message); }
    finally { setClosing(null); }
  };

  return (
    <>
      <PageHeader title="Repasses" description={mode === "admin" ? "Feche o mês, pague cada parceiro e anexe o comprovante. O parceiro vê o extrato e o comprovante no painel dele." : "Fechamento mensal das suas comissões, com extrato e comprovante de pagamento."} />
      <div className="mb-6 grid gap-4 sm:grid-cols-2">
        <Card><p className="text-[13px] text-fg-3">{mode === "admin" ? "Repasses a pagar" : "A receber (mês fechado)"}</p><p className="mt-1 text-2xl font-bold tabular text-fg">{brl(toPay)}</p></Card>
        <Card><p className="text-[13px] text-fg-3">{mode === "admin" ? "Comissões ainda sem fechamento" : "Acumulando (mês em aberto)"}</p><p className="mt-1 text-2xl font-bold tabular text-fg">{brl(accruing)}</p></Card>
      </div>

      {periods.length > 0 && (
        <Card padded={false} className="mb-6">
          <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Comissões sem fechamento" description={mode === "admin" ? "Meses já encerrados podem ser fechados" : "Entram no repasse quando o mês for fechado pela PETGPS"} /></div>
          <ul className="divide-y divide-line">
            {periods.map((per) => {
              const rows = pending.filter((p) => p.period === per);
              const canClose = per < thisMonth();
              return (
                <li key={per} className="px-5 py-3 sm:px-6">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <span><b className="text-fg">{periodLabel(per)}</b> <span className="text-[13px] text-fg-3">· {rows.reduce((s, r) => s + r.commissions, 0)} comissões · {brl(rows.reduce((s, r) => s + r.amount_cents, 0))}</span></span>
                    {mode === "admin" && (canClose ? <Button size="sm" loading={closing === per} icon={<Lock className="h-3.5 w-3.5" />} onClick={() => close(per)}>Fechar mês</Button>
                      : <Badge>Mês em andamento</Badge>)}
                  </div>
                  {mode === "admin" && <p className="mt-1 text-[12.5px] text-fg-3">{rows.map((r) => `${r.partner_name} (${brl(r.amount_cents)})`).join(" · ")}</p>}
                </li>
              );
            })}
          </ul>
        </Card>
      )}

      <Card padded={false}>
        <div className="p-5 pb-2 sm:p-6 sm:pb-2"><CardHeader className="mb-0" title="Repasses" /></div>
        {items.length === 0 ? <EmptyState compact icon={<Wallet className="h-5 w-5" />} title="Nenhum repasse ainda">{mode === "admin" ? "Feche um mês para gerar os repasses." : "Quando a PETGPS fechar o mês, o repasse aparece aqui."}</EmptyState> : (
          <ul className="divide-y divide-line">
            {items.map((p) => (
              <li key={p.id}><button onClick={() => setOpen(p.id)} className="flex w-full items-center justify-between gap-3 px-5 py-3 text-left hover:bg-surface-2 sm:px-6">
                <span className="min-w-0"><span className="block font-medium text-fg">{periodLabel(p.period)}{mode === "admin" && <span className="text-fg-3"> · {p.partner_name}</span>}</span>
                  <span className="text-[12.5px] text-fg-3">{p.commission_count} comissões{p.paid_on ? ` · pago em ${dateBR(p.paid_on)}` : ""}</span></span>
                <span className="flex shrink-0 items-center gap-3"><b className="tabular">{brl(p.total_cents)}</b><Badge tone={statusTone[p.status]}>{statusText[p.status]}</Badge></span>
              </button></li>
            ))}
          </ul>
        )}
      </Card>
      <PayoutModal id={open} base={base} admin={mode === "admin"} onClose={() => setOpen(null)} onChanged={list.reload} />
    </>
  );
}

function PayoutModal({ id, base, admin, onClose, onChanged }: { id: string | null; base: string; admin: boolean; onClose: () => void; onChanged: () => void }) {
  const po = useFetch<Detail>(id ? `${base}/${id}` : null);
  const toast = useToast();
  const confirm = useConfirm();
  const [paying, setPaying] = useState(false);
  const p = po.data;
  const undo = async () => {
    if (!p || !(await confirm({ title: "Desfazer este repasse?", description: "As comissões voltam para “sem fechamento” e o mês pode ser fechado de novo.", confirmLabel: "Desfazer", danger: true }))) return;
    try { await api.post(`/admin/payouts/${p.id}/cancel`); toast.success("Repasse desfeito"); onChanged(); onClose(); }
    catch (e) { toast.error("Não foi possível desfazer", (e as Error).message); }
  };
  return (
    <Modal open={!!id} onClose={onClose} size="lg" title={p ? `Repasse de ${periodLabel(p.period)}` : "Repasse"} description={p && admin ? p.partner_name : undefined}
      footer={p && <>
        <a href={`/api${base}/${p.id}/statement.csv`}><Button variant="outline" icon={<Download className="h-4 w-4" />}>Extrato (CSV)</Button></a>
        {p.has_receipt && <a href={`/api${base}/${p.id}/receipt`}><Button variant="outline" icon={<FileCheck2 className="h-4 w-4" />}>Comprovante</Button></a>}
        {admin && p.status === "OPEN" && <><Button variant="ghost" className="text-danger" icon={<Undo2 className="h-4 w-4" />} onClick={undo}>Desfazer</Button><Button onClick={() => setPaying(true)}>Registrar pagamento</Button></>}
      </>}>
      {!p ? <LoadingState rows={4} /> : (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <span className="text-2xl font-bold tabular">{brl(p.total_cents)}</span><Badge tone={statusTone[p.status]}>{statusText[p.status]}</Badge>
            {p.status === "PAID" && <span className="text-[13px] text-fg-3">Pago em {dateBR(p.paid_on)}{p.payment_reference ? ` · ${p.payment_reference}` : ""}</span>}
          </div>
          {p.notes && <p className="whitespace-pre-line text-[13px] text-fg-2">{p.notes}</p>}
          <div className="max-h-[45vh] overflow-auto rounded-xl border border-line">
            <table className="w-full text-[13px]">
              <thead className="sticky top-0 bg-surface"><tr className="text-left text-fg-3"><th className="px-3 py-2 font-medium">Data</th><th className="font-medium">Cliente</th><th className="font-medium">Venda</th><th className="px-3 text-right font-medium">Comissão</th></tr></thead>
              <tbody className="divide-y divide-line">
                {p.commissions.map((c) => (
                  <tr key={c.id} className={c.status === "CANCELLED" ? "text-fg-3 line-through" : ""}>
                    <td className="px-3 py-2">{dt(c.created_at).slice(0, 10)}</td><td>{c.customer_name ?? "—"}</td>
                    <td>{label("payKind", c.kind)} · {brl(c.sale_cents)}</td><td className="px-3 text-right tabular">{brl(c.amount_cents)} <span className="text-fg-3">({c.rate_percent}%)</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {p.commissions.some((c) => c.status === "CANCELLED") && <p className="text-[12.5px] text-fg-3">Comissões riscadas foram canceladas (estorno) e não entram no total.</p>}
          {paying && <PayForm id={p.id} total={p.total_cents} onDone={() => { setPaying(false); po.reload(); onChanged(); }} onCancel={() => setPaying(false)} />}
        </div>
      )}
    </Modal>
  );
}

function PayForm({ id, total, onDone, onCancel }: { id: string; total: number; onDone: () => void; onCancel: () => void }) {
  const toast = useToast();
  const today = new Date().toISOString().slice(0, 10);
  const f = useForm({ paid_on: today, reference: "", notes: "" });
  const [file, setFile] = useState<File | null>(null);
  const save = () => f.submit(async () => {
    const fd = new FormData();
    fd.append("paid_on", f.values.paid_on); fd.append("reference", f.values.reference); fd.append("notes", f.values.notes);
    if (file) fd.append("receipt", file);
    await api.upload(`/admin/payouts/${id}/pay`, fd);
    toast.success("Repasse pago", "O parceiro foi avisado por e-mail.");
    onDone();
  });
  return (
    <div className="space-y-3 rounded-xl border border-secondary/40 bg-surface-2 p-4">
      <p className="font-semibold text-fg">Registrar pagamento de {brl(total)}</p>
      {f.error && <Alert tone="danger">{f.error}</Alert>}
      <div className="grid gap-3 sm:grid-cols-2">
        <Input label="Data do pagamento" type="date" required max={today} {...f.bind("paid_on")} />
        <Input label="Referência" optional placeholder="ID do PIX / TED" {...f.bind("reference")} />
      </div>
      <Input label="Comprovante" optional type="file" accept="application/pdf,image/jpeg,image/png,image/webp" error={f.errors.receipt}
        onChange={(e) => setFile(e.target.files?.[0] ?? null)} hint="PDF ou imagem, até 5 MB. Fica disponível só para a PETGPS e o parceiro." />
      <Textarea label="Observações" optional rows={2} {...f.bind("notes")} />
      <div className="flex justify-end gap-2"><Button variant="ghost" onClick={onCancel}>Cancelar</Button><Button loading={f.busy} onClick={save}>Confirmar pagamento</Button></div>
    </div>
  );
}
