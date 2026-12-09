import { useRef, useState } from "react";
import { ImagePlus, Star, Trash2, X } from "lucide-react";
import { api } from "../lib/api";
import { shrinkPhoto } from "../lib/image";
import { Button, Card, CardHeader, EmptyState, useConfirm, useToast } from "../ds";

export const GALLERY_LIMIT = 6;
type Photo = { id: string; url: string };

/** Galeria do animal: até 6 fotos extras, que também aparecem na página pública da tag. */
export function PetGallery({ petId, petName, mainUrl, photos, onChange }: { petId: string; petName: string; mainUrl: string | null; photos: Photo[]; onChange: () => void }) {
  const toast = useToast();
  const confirm = useConfirm();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [view, setView] = useState<string | null>(null);
  const free = GALLERY_LIMIT - photos.length;

  const add = async (files: FileList) => {
    const list = Array.from(files).slice(0, free);
    if (files.length > free) toast.error(`Só cabem mais ${free} foto${free === 1 ? "" : "s"}`, `A galeria aceita até ${GALLERY_LIMIT}.`);
    setBusy(true);
    let ok = 0;
    for (const f of list) {
      try { const fd = new FormData(); fd.append("photo", await shrinkPhoto(f)); await api.upload(`/customer/pets/${petId}/photos`, fd); ok++; }
      catch (e) { toast.error("Uma foto não foi enviada", (e as Error).message); }
    }
    setBusy(false);
    if (ok) { toast.success(ok === 1 ? "Foto adicionada" : `${ok} fotos adicionadas`); onChange(); }
  };
  const remove = async (p: Photo) => {
    if (!(await confirm({ title: "Excluir esta foto?", confirmLabel: "Excluir", danger: true }))) return;
    try { await api.del(`/customer/pets/${petId}/photos/${p.id}`); toast.success("Foto excluída"); onChange(); }
    catch (e) { toast.error("Não foi possível excluir", (e as Error).message); }
  };
  const makeMain = async (p: Photo) => {
    try { await api.post(`/customer/pets/${petId}/photos/${p.id}/main`); toast.success("Foto principal atualizada"); onChange(); }
    catch (e) { toast.error("Não foi possível trocar", (e as Error).message); }
  };

  return (
    <Card>
      <CardHeader title={`Fotos de ${petName}`} description={`Até ${GALLERY_LIMIT} fotos além da principal. Ângulos diferentes, manchas e marcas ajudam quem encontrar a reconhecer.`}
        action={<Button size="sm" icon={<ImagePlus className="h-3.5 w-3.5" />} loading={busy} disabled={free <= 0} onClick={() => input.current?.click()}>Adicionar</Button>} />
      <input ref={input} type="file" multiple accept="image/jpeg,image/png,image/webp" className="sr-only"
        onChange={(e) => { if (e.target.files?.length) add(e.target.files); e.target.value = ""; }} />
      {photos.length === 0 ? (
        <EmptyState compact icon={<ImagePlus className="h-5 w-5" />} title="Nenhuma foto na galeria"
          action={<Button size="sm" variant="secondary" onClick={() => input.current?.click()}>Adicionar fotos</Button>}>
          {mainUrl ? "A foto principal continua no topo do perfil." : "Adicione fotos de corpo inteiro e de perto."}
        </EmptyState>
      ) : (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {photos.map((p) => (
            <li key={p.id} className="group relative overflow-hidden rounded-xl border border-line bg-sunken">
              <button onClick={() => setView(p.url)} className="block aspect-square w-full" aria-label="Ampliar foto">
                <img src={p.url} alt={`Foto de ${petName}`} loading="lazy" className="h-full w-full object-cover" />
              </button>
              <div className="absolute inset-x-0 bottom-0 flex justify-end gap-1 bg-gradient-to-t from-black/60 to-transparent p-2">
                <button onClick={() => makeMain(p)} title="Usar como foto principal" aria-label="Usar como foto principal"
                  className="flex h-9 w-9 items-center justify-center rounded-full bg-white/90 text-navy hover:bg-white"><Star className="h-4 w-4" /></button>
                <button onClick={() => remove(p)} title="Excluir" aria-label="Excluir foto"
                  className="flex h-9 w-9 items-center justify-center rounded-full bg-white/90 text-danger hover:bg-white"><Trash2 className="h-4 w-4" /></button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <p className="mt-3 text-[12.5px] text-fg-3">{photos.length} de {GALLERY_LIMIT} · as fotos aparecem na página pública da tag.</p>
      {view && <Lightbox src={view} alt={`Foto de ${petName}`} onClose={() => setView(null)} />}
    </Card>
  );
}

export function Lightbox({ src, alt, onClose }: { src: string; alt: string; onClose: () => void }) {
  return (
    <div role="dialog" aria-modal="true" aria-label={alt} className="fixed inset-0 z-50 flex items-center justify-center bg-black/85 p-4" onClick={onClose}
      onKeyDown={(e) => e.key === "Escape" && onClose()} tabIndex={-1} ref={(el) => el?.focus()}>
      <img src={src} alt={alt} className="max-h-full max-w-full rounded-xl object-contain" />
      <button onClick={onClose} aria-label="Fechar" className="absolute right-4 top-4 flex h-11 w-11 items-center justify-center rounded-full bg-white/15 text-white hover:bg-white/25"><X className="h-5 w-5" /></button>
    </div>
  );
}
