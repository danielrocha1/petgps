import { useEffect, useState } from "react";
import { Bug, Pencil, Plus, Stethoscope, Syringe, Trash2, Pill, FlaskConical, ClipboardList } from "lucide-react";
import { api } from "../lib/api";
import { useFetch } from "../lib/hooks";
import { Alert, Badge, Button, Card, CardHeader, EmptyState, ErrorState, Input, LoadingState, Modal, Select, Textarea, cx, useConfirm, useForm, useToast } from "../ds";

export type HealthRecord = { id: string; kind: string; name: string; applied_on: string; next_due_on: string | null; vet_name: string; notes: string };
type Profile = { neutered: boolean | null; neutered_on: string | null; microchip: string; allergies: string; conditions: string; medications: string; weight_kg: number | null; vet_name: string; vet_phone: string | null };

export const HEALTH_KINDS: [string, string][] = [
  ["VACCINE", "Vacina"], ["DEWORMER", "Vermífugo"], ["ANTIPARASITIC", "Antipulgas e carrapatos"], ["EXAM", "Exame"], ["VISIT", "Consulta"], ["OTHER", "Outro"],
];
const kindLabel = (k: string) => HEALTH_KINDS.find(([v]) => v === k)?.[1] ?? k;
const kindIcon: Record<string, typeof Syringe> = { VACCINE: Syringe, DEWORMER: Pill, ANTIPARASITIC: Bug, EXAM: FlaskConical, VISIT: Stethoscope, OTHER: ClipboardList };

/** Datas sem hora (AAAA-MM-DD) exibidas sem conversão de fuso. */
export const dateBR = (v?: string | null) => (v ? v.slice(0, 10).split("-").reverse().join("/") : "—");
const today = () => { const n = new Date(); return new Date(n.getFullYear(), n.getMonth(), n.getDate()); };
export const daysUntil = (v: string) => { const [y, m, dd] = v.split("-").map(Number); return Math.round((new Date(y, m - 1, dd).getTime() - today().getTime()) / 86400000); };
const isoToday = () => { const t = today(); return `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, "0")}-${String(t.getDate()).padStart(2, "0")}`; };

export function DueBadge({ date }: { date: string }) {
  const n = daysUntil(date);
  if (n < 0) return <Badge tone="danger">Atrasada há {-n} dia{n === -1 ? "" : "s"}</Badge>;
  if (n === 0) return <Badge tone="warning">Vence hoje</Badge>;
  if (n <= 30) return <Badge tone="warning">Vence em {n} dia{n === 1 ? "" : "s"}</Badge>;
  return <Badge tone="neutral">Próxima: {dateBR(date)}</Badge>;
}

/** Só o registro mais recente de cada cuidado conta para a próxima dose. */
function latestByCare(records: HealthRecord[]) {
  const seen = new Set<string>();
  return records.filter((r) => { const k = r.kind + "|" + r.name.trim().toLowerCase(); if (seen.has(k)) return false; seen.add(k); return true; });
}

export function PetHealth({ petId, petName }: { petId: string; petName: string }) {
  const h = useFetch<{ profile: Profile; records: HealthRecord[] }>(`/customer/pets/${petId}/health`);
  const toast = useToast();
  const confirm = useConfirm();
  const [edit, setEdit] = useState<HealthRecord | "new" | null>(null);
  const [filter, setFilter] = useState("ALL");
  if (h.error) return <ErrorState message={h.error} onRetry={h.reload} />;
  if (!h.data) return <LoadingState rows={4} />;
  const { profile, records } = h.data;
  const current = new Set(latestByCare(records).map((r) => r.id));
  const due = latestByCare(records).filter((r) => r.next_due_on && daysUntil(r.next_due_on) <= 30).sort((a, b) => a.next_due_on!.localeCompare(b.next_due_on!));
  const list = filter === "ALL" ? records : records.filter((r) => r.kind === filter);
  const remove = async (r: HealthRecord) => {
    if (!(await confirm({ title: `Excluir "${r.name}"?`, description: "O registro sai da carteira de saúde e os lembretes dele param.", confirmLabel: "Excluir", danger: true }))) return;
    try { await api.del(`/customer/pets/${petId}/health/records/${r.id}`); toast.success("Registro excluído"); h.reload(); }
    catch (e) { toast.error("Não foi possível excluir", (e as Error).message); }
  };
  return (
    <div className="space-y-6">
      {due.length > 0 && (
        <Alert tone={due.some((r) => daysUntil(r.next_due_on!) < 0) ? "danger" : "warning"} title="Próximas doses">
          <ul className="mt-1 space-y-1">
            {due.map((r) => <li key={r.id} className="flex flex-wrap items-center gap-2"><b>{r.name}</b> <span className="text-fg-3">({kindLabel(r.kind)})</span> <DueBadge date={r.next_due_on!} /></li>)}
          </ul>
        </Alert>
      )}

      <Card padded={false}>
        <div className="p-5 pb-3 sm:p-6 sm:pb-3">
          <CardHeader className="mb-0" title="Vacinas, vermífugos e consultas" description="Informe a próxima dose para receber lembrete 7 dias antes e no dia."
            action={<Button size="sm" icon={<Plus className="h-3.5 w-3.5" />} onClick={() => setEdit("new")}>Registrar</Button>} />
          {records.length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1.5">
              {[["ALL", "Todos"], ...HEALTH_KINDS].map(([v, l]) => (
                <button key={v} onClick={() => setFilter(v)} className={cx("h-8 rounded-full px-3 text-[13px] font-medium", filter === v ? "bg-secondary text-white dark:text-navy" : "bg-sunken text-fg-2 hover:bg-surface-2")}>{l}</button>
              ))}
            </div>
          )}
        </div>
        {list.length === 0 ? (
          <EmptyState compact icon={<Syringe className="h-5 w-5" />} title={records.length ? "Nada nesta categoria" : "Carteira de saúde vazia"}
            action={!records.length && <Button size="sm" variant="secondary" onClick={() => setEdit("new")}>Registrar a primeira vacina</Button>}>
            {!records.length && `Registre vacinas, vermífugos e consultas de ${petName}. A gente lembra você quando estiver perto da próxima dose.`}
          </EmptyState>
        ) : (
          <ul className="divide-y divide-line">
            {list.map((r) => {
              const Icon = kindIcon[r.kind] ?? ClipboardList;
              return (
                <li key={r.id} className="flex items-start gap-3 px-5 py-3.5 sm:px-6">
                  <span className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-accent-soft text-on-accent-soft"><Icon className="h-4 w-4" /></span>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold text-fg">{r.name} <span className="font-normal text-fg-3">· {kindLabel(r.kind)}</span></p>
                    <p className="text-[12.5px] text-fg-3">Aplicado em {dateBR(r.applied_on)}{r.vet_name ? ` · ${r.vet_name}` : ""}</p>
                    {r.notes && <p className="mt-1 whitespace-pre-line text-[13px] text-fg-2">{r.notes}</p>}
                    {r.next_due_on && <div className="mt-1.5">{current.has(r.id) ? <DueBadge date={r.next_due_on} /> : <Badge tone="success">Renovada</Badge>}</div>}
                  </div>
                  <div className="flex shrink-0 gap-1">
                    <Button size="sm" variant="ghost" aria-label="Editar" onClick={() => setEdit(r)}><Pencil className="h-4 w-4" /></Button>
                    <Button size="sm" variant="ghost" aria-label="Excluir" className="text-danger" onClick={() => remove(r)}><Trash2 className="h-4 w-4" /></Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </Card>

      <HealthProfileCard petId={petId} profile={profile} onSaved={h.reload} />
      <RecordModal petId={petId} record={edit} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); h.reload(); }} />
    </div>
  );
}

function HealthProfileCard({ petId, profile, onSaved }: { petId: string; profile: Profile; onSaved: () => void }) {
  const toast = useToast();
  const init = () => ({
    neutered: profile.neutered === null ? "" : profile.neutered ? "yes" : "no", neutered_on: profile.neutered_on ?? "", microchip: profile.microchip,
    allergies: profile.allergies, conditions: profile.conditions, medications: profile.medications, weight_kg: profile.weight_kg?.toString().replace(".", ",") ?? "",
    vet_name: profile.vet_name, vet_phone: profile.vet_phone ?? "",
  });
  const f = useForm(init());
  useEffect(() => { f.setValues(init()); }, [profile]); // eslint-disable-line react-hooks/exhaustive-deps
  const save = () => f.submit(async () => {
    const w = f.values.weight_kg.trim().replace(",", ".");
    await api.put(`/customer/pets/${petId}/health`, {
      neutered: f.values.neutered === "" ? null : f.values.neutered === "yes", neutered_on: f.values.neutered === "yes" ? f.values.neutered_on || null : null,
      microchip: f.values.microchip, allergies: f.values.allergies, conditions: f.values.conditions, medications: f.values.medications,
      weight_kg: w ? Number(w) : null, vet_name: f.values.vet_name, vet_phone: f.values.vet_phone || null,
    });
    toast.success("Dados de saúde salvos");
    onSaved();
  });
  return (
    <Card>
      <CardHeader title="Dados de saúde" description="Ficam só no seu painel. Para mostrar algo na página da tag, use “Informações médicas” no perfil." />
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <div className="grid gap-4 sm:grid-cols-3">
          <Select label="Castrado(a)" options={[["", "Não informado"], ["yes", "Sim"], ["no", "Não"]]} {...f.bind("neutered")} />
          {f.values.neutered === "yes" && <Input label="Data da castração" type="date" optional max={isoToday()} {...f.bind("neutered_on")} />}
          <Input label="Peso (kg)" inputMode="decimal" optional placeholder="Ex.: 12,5" {...f.bind("weight_kg")} />
        </div>
        <Input label="Microchip" optional placeholder="Número de 15 dígitos" {...f.bind("microchip")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Textarea label="Alergias" optional rows={2} {...f.bind("allergies")} />
          <Textarea label="Doenças crônicas" optional rows={2} {...f.bind("conditions")} />
        </div>
        <Textarea label="Medicamentos de uso contínuo" optional rows={2} {...f.bind("medications")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Veterinário(a) / clínica" optional {...f.bind("vet_name")} />
          <Input label="Telefone do veterinário" type="tel" optional {...f.bind("vet_phone")} />
        </div>
        <Button loading={f.busy} onClick={save}>Salvar dados de saúde</Button>
      </div>
    </Card>
  );
}

function RecordModal({ petId, record, onClose, onSaved }: { petId: string; record: HealthRecord | "new" | null; onClose: () => void; onSaved: () => void }) {
  const toast = useToast();
  const empty = { kind: "VACCINE", name: "", applied_on: isoToday(), next_due_on: "", vet_name: "", notes: "" };
  const f = useForm(empty);
  useEffect(() => {
    if (record === "new") f.setValues(empty);
    else if (record) f.setValues({ kind: record.kind, name: record.name, applied_on: record.applied_on, next_due_on: record.next_due_on ?? "", vet_name: record.vet_name, notes: record.notes });
  }, [record]); // eslint-disable-line react-hooks/exhaustive-deps
  const addMonths = (m: number) => {
    const [y, mo, dd] = (f.values.applied_on || isoToday()).split("-").map(Number);
    const t = new Date(y, mo - 1 + m, dd);
    f.set("next_due_on", `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, "0")}-${String(t.getDate()).padStart(2, "0")}`);
  };
  const save = () => f.submit(async () => {
    const body = { ...f.values, next_due_on: f.values.next_due_on || null };
    if (record === "new") await api.post(`/customer/pets/${petId}/health/records`, body);
    else await api.put(`/customer/pets/${petId}/health/records/${(record as HealthRecord).id}`, body);
    toast.success(record === "new" ? "Registro adicionado" : "Registro atualizado");
    onSaved();
  });
  return (
    <Modal open={record !== null} onClose={onClose} title={record === "new" ? "Registrar cuidado" : "Editar registro"}
      footer={<><Button variant="ghost" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={save}>Salvar</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Select label="Tipo" options={HEALTH_KINDS} {...f.bind("kind")} />
          <Input label="Nome" required placeholder={f.values.kind === "VACCINE" ? "Ex.: V10, Raiva" : f.values.kind === "DEWORMER" ? "Ex.: Drontal" : ""} {...f.bind("name")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Data da aplicação" type="date" required max={isoToday()} {...f.bind("applied_on")} />
          <Input label="Próxima dose" type="date" optional min={f.values.applied_on} {...f.bind("next_due_on")} />
        </div>
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-fg-3">
          Próxima em:
          {[[1, "1 mês"], [3, "3 meses"], [6, "6 meses"], [12, "1 ano"]].map(([m, l]) => (
            <button key={m} type="button" onClick={() => addMonths(m as number)} className="h-8 rounded-full bg-sunken px-3 font-medium text-fg-2 hover:bg-surface-2">{l}</button>
          ))}
        </div>
        <Input label="Veterinário(a) / clínica" optional {...f.bind("vet_name")} />
        <Textarea label="Observações" optional rows={2} placeholder="Lote, reação, peso no dia…" {...f.bind("notes")} />
      </div>
    </Modal>
  );
}
