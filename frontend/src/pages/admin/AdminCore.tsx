import { lazy, Suspense, useMemo, useState, type FormEvent } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { Ban, Boxes, Download, FileUp, MapPin, PawPrint, QrCode, Send, ShieldCheck, ShieldOff, Upload, UserCog, Users } from "lucide-react";
import { api } from "../../lib/api";
import { useFetch } from "../../lib/hooks";
import { d, dt, label, petStatusLabel } from "../../lib/format";
import { can, useAuth } from "../../lib/auth";
import {
  Alert, Avatar, Badge, Button, Card, CardHeader, DataTable, EmptyState, Input, LoadingState, Modal, PageHeader, PeriodPicker, Select, StatusBadge, useConfirm, useForm, useToast,
} from "../../ds";

const MapView = lazy(() => import("../../components/Map").then((m) => ({ default: m.MapView })));

const statusOpts = (map: Record<string, string>, all = "Todos os status"): [string, string][] => [["", all], ...Object.entries(map)];
const FilterSelect = ({ value, onChange, options, label: l }: { value: string; onChange: (v: string) => void; options: [string, string][]; label: string }) => (
  <Select aria-label={l} value={value} onChange={(e) => onChange(e.target.value)} options={options} wrapperClassName="w-full sm:w-auto sm:min-w-[180px]" />
);

// ---------------------------------------------------------------- Usuários

type UserRow = { id: string; name: string; email: string; role: string; status: string; created_at: string; email_verified: boolean; origin_partner: string | null; staff_partner: string | null; pets: number };

export function AdminUsers() {
  const { me } = useAuth();
  const nav = useNavigate();
  const toast = useToast();
  const confirm = useConfirm();
  const [role, setRole] = useState("");
  const [key, setKey] = useState(0);
  const update = async (u: UserRow, body: Record<string, string>, msg: string) => {
    try {
      await api.patch(`/admin/users/${u.id}`, body);
      toast.success(msg);
      setKey((k) => k + 1);
    } catch (e) {
      toast.error("Não foi possível alterar o usuário", (e as Error).message);
    }
  };
  return (
    <>
      <PageHeader title="Usuários" description="Tutores, equipes de parceiros e administradores da plataforma." />
      <DataTable<UserRow>
        path={`/admin/users${role ? `?role=${role}` : ""}`} reloadKey={key} searchPlaceholder="Buscar por nome ou e-mail" exportHref="/api/admin/export/users" caption="Usuários"
        onRowClick={(r) => { if (r.role === "CUSTOMER" && !r.origin_partner) nav(`/admin/vendas/${r.id}`); }}
        empty={{ title: "Nenhum usuário encontrado", icon: <Users className="h-5 w-5" /> }}
        filters={<FilterSelect label="Papel" value={role} onChange={setRole} options={statusOpts({ CUSTOMER: "Tutores", PARTNER_ADMIN: "Admin de parceiro", PARTNER_OPERATOR: "Operador de parceiro", ADMIN: "Administradores", SUPER_ADMIN: "Super admin" }, "Todos os papéis")} />}
        columns={[
          { key: "name", label: "Usuário", primary: true, sortValue: (r) => r.name.toLowerCase(), render: (r) => (
            <span className="flex items-center gap-3"><Avatar name={r.name} size={32} /><span className="min-w-0"><span className="block truncate font-medium">{r.name}</span><span className="block truncate text-[12.5px] text-fg-3">{r.email}</span></span></span>
          ) },
          { key: "role", label: "Papel", render: (r) => <Badge tone={r.role.includes("ADMIN") && !r.role.startsWith("PARTNER") ? "info" : r.role.startsWith("PARTNER") ? "accent" : "neutral"}>{label("role", r.role)}</Badge> },
          { key: "partner", label: "Parceiro", hideOnMobile: true, render: (r) => <span className="text-fg-2">{r.staff_partner ?? r.origin_partner ?? "—"}</span> },
          { key: "pets", label: "Animais", align: "right", sortValue: (r) => r.pets },
          { key: "status", label: "Status", render: (r) => <StatusBadge status={r.status === "ACTIVE" ? "ACTIVE" : "DISABLED"}>{r.status === "ACTIVE" ? "Ativo" : "Desativado"}</StatusBadge> },
          { key: "created_at", label: "Cadastro", hideOnMobile: true, sortValue: (r) => r.created_at, render: (r) => <span className="text-fg-2">{d(r.created_at)}</span> },
        ]}
        rowActions={(r) => r.id === me?.id ? [{ label: "Esta é a sua conta", onSelect: () => undefined, disabled: true }] : [
          r.status === "ACTIVE"
            ? { label: "Desativar acesso", icon: <ShieldOff />, danger: true, onSelect: async () => { if (await confirm({ title: `Desativar ${r.name}?`, description: "Todas as sessões serão encerradas e o acesso bloqueado até a reativação.", confirmLabel: "Desativar", danger: true })) update(r, { status: "DISABLED" }, "Acesso desativado"); } }
            : { label: "Reativar acesso", icon: <ShieldCheck />, onSelect: () => update(r, { status: "ACTIVE" }, "Acesso reativado") },
          ...(can(me, "admin.roles") && r.role === "CUSTOMER" ? [{ label: "Tornar administrador", icon: <UserCog />, onSelect: async () => { if (await confirm({ title: `Tornar ${r.name} administrador?`, description: "Administradores acessam dados de toda a operação.", confirmLabel: "Confirmar" })) update(r, { role: "ADMIN" }, "Papel alterado"); } }] : []),
          ...(can(me, "admin.roles") && r.role === "ADMIN" ? [{ label: "Remover papel de admin", icon: <UserCog />, onSelect: () => update(r, { role: "CUSTOMER" }, "Papel alterado") }] : []),
        ]}
      />
    </>
  );
}

// ---------------------------------------------------------------- Animais

export function AdminPets() {
  const [status, setStatus] = useState("");
  return (
    <>
      <PageHeader title="Animais" description="Todos os animais cadastrados na plataforma." />
      <DataTable<{ id: string; name: string; species: string; breed: string | null; sex: string; status: string; lost_since: string | null; lost_report: string | null; photo_url: string | null; created_at: string; owner_name: string; owner_email: string; partner_name: string | null; active_tags: number }>
        path={`/admin/pets${status ? `?status=${status}` : ""}`} searchPlaceholder="Nome do animal ou e-mail do tutor" exportHref="/api/admin/export/pets" caption="Animais"
        empty={{ title: "Nenhum animal encontrado", icon: <PawPrint className="h-5 w-5" /> }}
        filters={<FilterSelect label="Situação" value={status} onChange={setStatus} options={statusOpts({ ACTIVE: "Em casa", LOST: "Perdidos", FOUND: "Encontrados", INACTIVE: "Inativos" }, "Todas as situações")} />}
        columns={[
          { key: "name", label: "Animal", primary: true, sortValue: (r) => r.name.toLowerCase(), render: (r) => <span className="flex items-center gap-3"><Avatar name={r.name} src={r.photo_url} size={40} square /><span><span className="block font-medium">{r.name}</span><span className="text-[12.5px] text-fg-3">{label("species", r.species)}{r.breed ? ` · ${r.breed}` : ""}</span></span></span> },
          { key: "status", label: "Situação", render: (r) => <span className="block max-w-[280px]"><StatusBadge status={r.status}>{petStatusLabel(r.status, r.sex)}</StatusBadge>
            {r.status === "LOST" && <span className="mt-1 block text-[12.5px] text-fg-3">{r.lost_since ? `desde ${d(r.lost_since)}` : ""}{r.lost_report ? <span className="line-clamp-2 text-fg-2" title={r.lost_report}>{r.lost_report}</span> : <span className="block italic">sem relato</span>}</span>}</span> },
          { key: "owner", label: "Tutor", render: (r) => <span><span className="block">{r.owner_name}</span><span className="text-[12.5px] text-fg-3">{r.owner_email}</span></span> },
          { key: "partner_name", label: "Parceiro", hideOnMobile: true, render: (r) => <span className="text-fg-2">{r.partner_name ?? "—"}</span> },
          { key: "active_tags", label: "Tags ativas", align: "right", sortValue: (r) => r.active_tags },
          { key: "created_at", label: "Cadastro", hideOnMobile: true, sortValue: (r) => r.created_at, render: (r) => <span className="text-fg-2">{d(r.created_at)}</span> },
        ]}
      />
    </>
  );
}

// ---------------------------------------------------------------- Tags e estoque

type TagRow = { id: string; serial: number; display_code: string; public_url: string; status: string; activated_at: string | null; pet_name: string | null; pet_photo_url: string | null; owner_email: string | null; partner_name: string | null };
const serial = (n: number) => `PG${String(n).padStart(7, "0")}`;

export function AdminTags() {
  const [sp, setSp] = useSearchParams();
  const toast = useToast();
  const [status, setStatus] = useState("");
  const [key, setKey] = useState(0);
  const [modal, setModal] = useState<"batch" | "import" | "assign" | null>(sp.get("acao") === "lote" ? "batch" : null);
  const [statusFor, setStatusFor] = useState<TagRow | null>(null);
  const [assignIds, setAssignIds] = useState<string[]>([]);
  const batches = useFetch<{ items: { id: string; label: string; quantity: number; created_at: string; partner_name: string | null; active: number; in_stock: number }[] }>(`/admin/batches?k=${key}`);
  const partners = useFetch<{ items: { id: string; name: string }[] }>("/admin/partners?limit=200");
  const partnerOpts: [string, string][] = [["", "Estoque central"], ...(partners.data?.items ?? []).map((p) => [p.id, p.name] as [string, string])];
  const close = () => { setModal(null); setStatusFor(null); setAssignIds([]); if (sp.get("acao")) { sp.delete("acao"); setSp(sp, { replace: true }); } };
  const done = (msg: string) => { close(); setKey((k) => k + 1); toast.success(msg); };
  return (
    <>
      <PageHeader title="Tags e estoque" description="Fabricação, importação, distribuição a parceiros e situação de cada identificação."
        actions={<>
          <Button variant="outline" icon={<Upload className="h-4 w-4" />} onClick={() => setModal("import")}>Importar CSV</Button>
          <Button variant="outline" icon={<Send className="h-4 w-4" />} onClick={() => setModal("assign")}>Enviar lote</Button>
          <Button icon={<Boxes className="h-4 w-4" />} onClick={() => setModal("batch")}>Gerar lote</Button>
        </>} />

      <Card padded={false} className="mb-6">
        <div className="p-5 pb-3 sm:p-6 sm:pb-3"><CardHeader className="mb-0" title="Lotes" description="QR Codes: ZIP com uma imagem por tag (QR do link + código embaixo) para a gráfica. Etiquetas: CSV com série, código, URLs de NFC e QR e o PIN de ativação." /></div>
        {!batches.data ? <div className="p-6"><LoadingState rows={2} /></div> : batches.data.items.length === 0 ? (
          <EmptyState compact icon={<Boxes className="h-5 w-5" />} title="Nenhum lote criado" action={<Button size="sm" onClick={() => setModal("batch")}>Gerar primeiro lote</Button>} />
        ) : (
          <ul className="grid gap-px border-t border-line bg-line sm:grid-cols-2 xl:grid-cols-3">
            {batches.data.items.slice(0, 6).map((b) => (
              <li key={b.id} className="flex flex-col gap-3 bg-surface p-4">
                <span className="min-w-0">
                  <span className="block truncate text-sm font-semibold text-fg">{b.label}</span>
                  <span className="text-[12.5px] text-fg-3">{b.quantity} tags · {b.in_stock} em estoque · {b.active} ativas · {b.partner_name ?? "Central"} · {d(b.created_at)}</span>
                </span>
                <span className="flex flex-wrap gap-1.5">
                  <a href={`/api/admin/batches/${b.id}/qrcodes.zip`} title="ZIP com os QR Codes de todas as tags do lote, em qualquer situação" className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line px-2.5 text-[12.5px] font-semibold text-fg hover:bg-surface-2"><QrCode className="h-3.5 w-3.5" /> QR Codes</a>
                  {b.in_stock > 0 && b.in_stock < b.quantity && (
                    <a href={`/api/admin/batches/${b.id}/qrcodes.zip?so=estoque`} title="ZIP só com as tags ainda não ativadas (em estoque ou disponíveis no parceiro), para reimprimir sem repetir as vendidas" className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line px-2.5 text-[12.5px] font-semibold text-fg hover:bg-surface-2"><QrCode className="h-3.5 w-3.5" /> Só estoque ({b.in_stock})</a>
                  )}
                  {b.in_stock > 0 && (
                    <a href={`/api/admin/batches/${b.id}/qrcodes.zip?cores=metade`} title="ZIP com as folhas A3 redondas das tags disponíveis: metade rosa (fêmeas) e metade azul (machos), sem repetir código" className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line px-2.5 text-[12.5px] font-semibold text-fg hover:bg-surface-2">
                      <span aria-hidden className="h-3 w-3 rounded-full border-2" style={{ borderColor: "#d6186f" }} />{Math.ceil(b.in_stock / 2)} rosa
                      <span aria-hidden className="h-3 w-3 rounded-full border-2" style={{ borderColor: "#0243b8" }} />{Math.floor(b.in_stock / 2)} azul
                    </a>
                  )}
                  <a href={`/api/admin/batches/${b.id}/labels.csv`} className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line px-2.5 text-[12.5px] font-semibold text-fg hover:bg-surface-2"><Download className="h-3.5 w-3.5" /> Etiquetas</a>
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <DataTable<TagRow>
        path={`/admin/tags${status ? `?status=${status}` : ""}`} reloadKey={key} searchPlaceholder="Código da tag, animal ou e-mail" exportHref="/api/admin/export/tags" caption="Tags"
        selectable bulkActions={(rows) => <Button size="sm" variant="outline" icon={<Send className="h-3.5 w-3.5" />} onClick={() => { setAssignIds(rows.map((r) => r.id)); setModal("assign"); }}>Enviar a parceiro</Button>}
        empty={{ title: "Nenhuma tag encontrada", icon: <QrCode className="h-5 w-5" /> }}
        filters={<FilterSelect label="Situação" value={status} onChange={setStatus} options={statusOpts({ IN_STOCK: "Em estoque", AVAILABLE: "Disponível no parceiro", ACTIVE: "Ativa", BLOCKED: "Bloqueada", LOST: "Extraviada", REPLACED: "Substituída", RETIRED: "Desativada" })} />}
        columns={[
          { key: "display_code", label: "Código", primary: true, sortValue: (r) => r.serial, render: (r) => (
            <span><a className="font-mono text-[13.5px] font-semibold text-fg underline-offset-2 hover:underline" href={r.public_url} target="_blank" rel="noreferrer">{r.display_code}</a><span className="block text-[12px] text-fg-3">{serial(r.serial)}</span></span>
          ) },
          { key: "status", label: "Situação", render: (r) => <StatusBadge status={r.status}>{label("tagStatus", r.status)}</StatusBadge> },
          { key: "pet", label: "Animal / tutor", render: (r) => r.pet_name ? <span className="flex items-center gap-2.5"><Avatar name={r.pet_name} src={r.pet_photo_url} size={32} square /><span><span className="block">{r.pet_name}</span><span className="text-[12.5px] text-fg-3">{r.owner_email}</span></span></span> : <span className="text-fg-3">—</span> },
          { key: "partner_name", label: "Parceiro", hideOnMobile: true, render: (r) => <span className="text-fg-2">{r.partner_name ?? "Central"}</span> },
          { key: "activated_at", label: "Ativação", hideOnMobile: true, sortValue: (r) => r.activated_at ?? "", render: (r) => <span className="text-fg-2">{d(r.activated_at)}</span> },
        ]}
        rowActions={(r) => [
          { label: "Abrir QR Code", icon: <QrCode />, onSelect: () => window.open(`/api/admin/tags/${r.id}/qr.png`, "_blank") },
          { label: "Página pública", icon: <MapPin />, onSelect: () => window.open(r.public_url, "_blank") },
          "separator",
          { label: "Alterar situação…", icon: <Ban />, onSelect: () => setStatusFor(r) },
        ]}
      />
      <BatchModal open={modal === "batch"} partners={partnerOpts} onClose={close} onDone={(n) => done(`${n} tags geradas · baixando os QR Codes`)} />
      <ImportModal open={modal === "import"} partners={partnerOpts} onClose={close} onDone={(n) => done(`${n} tags importadas`)} />
      <AssignModal open={modal === "assign"} ids={assignIds} partners={partnerOpts} batches={batches.data?.items ?? []} onClose={close} onDone={(n) => done(`${n} tag(s) transferida(s)`)} />
      <TagStatusModal tag={statusFor} onClose={close} onDone={() => done("Situação da tag atualizada")} />
    </>
  );
}

// Baixa o ZIP de QR Codes do lote (um PNG por tag, com o link e o código) logo após gerá-lo.
function downloadBatchQRCodes(batchId: string) {
  const a = document.createElement("a");
  a.href = `/api/admin/batches/${batchId}/qrcodes.zip`;
  a.download = "";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

function BatchModal({ open, partners, onClose, onDone }: { open: boolean; partners: [string, string][]; onClose: () => void; onDone: (n: number) => void }) {
  const f = useForm({ label: "", quantity: "100", partner_id: "", manufactured_at: "" });
  const submit = (e?: FormEvent) => { e?.preventDefault(); f.submit(async () => {
    const r = await api.post<{ created: number; batch_id: string }>("/admin/tags/batch", { label: f.values.label, quantity: Number(f.values.quantity), partner_id: f.values.partner_id || null, manufactured_at: f.values.manufactured_at || null });
    downloadBatchQRCodes(r.batch_id);
    onDone(r.created);
  }); };
  return (
    <Modal open={open} onClose={onClose} title="Gerar lote de tags" description="Cada tag recebe um código aleatório de 10 caracteres (~50 bits) e um PIN de ativação. Ao gerar, o ZIP com os QR Codes do lote é baixado na hora."
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={() => submit()}>Gerar tags</Button></>}>
      <form onSubmit={submit} className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Input label="Identificação do lote" placeholder="Ex.: Lote dez/2026 — fornecedor X" required {...f.bind("label")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Quantidade" type="number" min={1} max={5000} required hint="Até 5.000 por lote" {...f.bind("quantity")} />
          <Input label="Data de fabricação" type="date" optional {...f.bind("manufactured_at")} />
        </div>
        <Select label="Destino" options={partners} hint="Tags enviadas a um parceiro ficam disponíveis no estoque dele." {...f.bind("partner_id")} />
        <button type="submit" hidden />
      </form>
    </Modal>
  );
}

function ImportModal({ open, partners, onClose, onDone }: { open: boolean; partners: [string, string][]; onClose: () => void; onDone: (n: number) => void }) {
  const [file, setFile] = useState<File | null>(null);
  const f = useForm({ label: "", partner_id: "" });
  const submit = () => f.submit(async () => {
    if (!file) throw new Error("Selecione o arquivo CSV.");
    const fd = new FormData();
    fd.append("file", file);
    fd.append("label", f.values.label);
    if (f.values.partner_id) fd.append("partner_id", f.values.partner_id);
    const r = await api.upload<{ created: number }>("/admin/tags/import", fd);
    setFile(null);
    onDone(r.created);
  });
  return (
    <Modal open={open} onClose={onClose} title="Importar tags (CSV)" description="Para tags já gravadas pelo fornecedor."
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} disabled={!file} onClick={submit}>Importar</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <label className="flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed border-line-strong bg-surface-2 px-4 py-8 text-center transition-colors hover:border-secondary">
          <FileUp className="h-6 w-6 text-fg-3" aria-hidden />
          <span className="text-sm font-semibold text-fg">{file ? file.name : "Selecionar arquivo CSV"}</span>
          <span className="text-[12.5px] text-fg-3">Colunas: <code>public_code</code> (obrigatória) e <code>pin</code> (opcional) · até 5.000 linhas</span>
          <input type="file" accept=".csv,text/csv" className="sr-only" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        </label>
        <Input label="Identificação do lote" optional {...f.bind("label")} />
        <Select label="Destino" options={partners} {...f.bind("partner_id")} />
      </div>
    </Modal>
  );
}

function AssignModal({ open, ids, partners, batches, onClose, onDone }: { open: boolean; ids: string[]; partners: [string, string][]; batches: { id: string; label: string }[]; onClose: () => void; onDone: (n: number) => void }) {
  const f = useForm({ batch_id: "", partner_id: "" });
  const submit = () => f.submit(async () => {
    if (!ids.length && !f.values.batch_id) throw new Error("Selecione um lote.");
    const r = await api.post<{ updated: number }>("/admin/tags/assign", { batch_id: ids.length ? null : f.values.batch_id || null, partner_id: f.values.partner_id || null, tag_ids: ids });
    onDone(r.updated);
  });
  return (
    <Modal open={open} onClose={onClose} title={ids.length ? `Enviar ${ids.length} tag(s)` : "Enviar lote a um parceiro"} description="Somente tags ainda não ativadas mudam de estoque."
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button loading={f.busy} onClick={submit}>Transferir</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        {!ids.length && <Select label="Lote" options={[["", "Selecione o lote"], ...batches.map((b) => [b.id, b.label] as [string, string])]} {...f.bind("batch_id")} />}
        <Select label="Destino" options={partners} {...f.bind("partner_id")} />
      </div>
    </Modal>
  );
}

function TagStatusModal({ tag, onClose, onDone }: { tag: TagRow | null; onClose: () => void; onDone: () => void }) {
  const f = useForm({ status: "BLOCKED", reason: "" });
  return (
    <Modal open={!!tag} onClose={onClose} title={`Situação da tag ${tag?.display_code ?? ""}`} description={tag ? `Atual: ${label("tagStatus", tag.status)}` : undefined}
      footer={<><Button variant="outline" onClick={onClose}>Cancelar</Button><Button variant={f.values.status === "RETIRED" ? "danger" : "primary"} loading={f.busy} onClick={() => f.submit(async () => { await api.post(`/admin/tags/${tag!.id}/status`, f.values); onDone(); })}>Aplicar</Button></>}>
      <div className="space-y-4">
        {f.error && <Alert tone="danger">{f.error}</Alert>}
        <Select label="Nova situação" options={[["BLOCKED", "Bloquear"], ["ACTIVE", "Desbloquear (reativar)"], ["LOST", "Extraviada"], ["ACTIVATION_PENDING", "Ativação pendente"], ["RETIRED", "Desativar definitivamente"]]} {...f.bind("status")} />
        <Input label="Motivo" hint="Fica registrado na auditoria." {...f.bind("reason")} />
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- Leituras e mapa agregado

export function AdminScans() {
  const [days, setDays] = useState(90);
  const [st, setSt] = useState("");
  const grid = useFetch<{ items: { lat: number; lng: number; count: number }[] }>(`/admin/scans/heatmap?days=${days}`);
  const points = useMemo(() => (grid.data?.items ?? []).map((g, i) => ({
    id: String(i), lat: g.lat, lng: g.lng, weight: Math.min(22, 6 + Math.log2(g.count + 1) * 4), color: "var(--chart-2)", label: `${g.count} localização(ões) nesta região`,
  })), [grid.data]);
  return (
    <>
      <PageHeader title="Leituras e ocorrências" description="Cada abertura da página pública de uma tag. Por privacidade, o mapa agrega localizações em regiões de ~1 km — coordenadas exatas só o tutor vê." />
      <Card className="mb-6">
        <CardHeader title="Mapa de ocorrências" description={`${(grid.data?.items ?? []).reduce((a, b) => a + b.count, 0)} localizações no período`} action={<PeriodPicker value={days} onChange={setDays} options={[30, 90, 365]} />} />
        <Suspense fallback={<LoadingState rows={2} />}>
          {grid.data && grid.data.items.length === 0 ? <EmptyState compact icon={<MapPin className="h-5 w-5" />} title="Nenhuma localização no período" /> : <MapView points={points} height={360} />}
        </Suspense>
      </Card>
      <DataTable<{ id: string; created_at: string; source: string; location_status: string; suspicious: boolean; display_code: string; pet_name: string | null; has_location: boolean }>
        path={`/admin/scans${st === "suspicious" ? "?suspicious=1" : st ? `?location_status=${st}` : ""}`} exportHref="/api/admin/export/scans" caption="Leituras"
        empty={{ title: "Nenhuma leitura encontrada", icon: <MapPin className="h-5 w-5" /> }}
        filters={<FilterSelect label="Filtro" value={st} onChange={setSt} options={[["", "Todas as leituras"], ["GRANTED", "Com GPS"], ["MANUAL", "Ponto manual"], ["DENIED", "Recusaram compartilhar"], ["PENDING", "Sem resposta"], ["suspicious", "Suspeitas"]]} />}
        columns={[
          { key: "created_at", label: "Data", primary: true, sortValue: (r) => r.created_at, render: (r) => <span className="font-medium">{dt(r.created_at)}</span> },
          { key: "display_code", label: "Tag", render: (r) => <span className="font-mono text-[13px]">{r.display_code}</span> },
          { key: "pet_name", label: "Animal", render: (r) => r.pet_name ?? "—" },
          { key: "source", label: "Origem", hideOnMobile: true, render: (r) => label("source", r.source) },
          { key: "location_status", label: "Localização", render: (r) => <span className="flex flex-wrap gap-1"><StatusBadge status={r.location_status}>{label("locStatus", r.location_status)}</StatusBadge>{r.suspicious && <Badge tone="danger">Suspeita</Badge>}</span> },
        ]}
      />
    </>
  );
}
