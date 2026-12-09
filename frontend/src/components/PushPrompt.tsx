// Pede para ativar as notificações logo no primeiro acesso do tutor (uma vez por aparelho).
// A permissão do navegador só é pedida no clique em "Ativar", como os navegadores exigem.
import { useEffect, useState } from "react";
import { BellRing } from "lucide-react";
import { Button, Modal, useToast } from "../ds";
import { enablePush, needsInstallForPush, pushState, pushSupported } from "../lib/push";

const KEY = "petgps.pushPrompt";
const ASK_AGAIN_MS = 7 * 24 * 60 * 60 * 1000;

export function PushPrompt() {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [install, setInstall] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!pushSupported() || Notification.permission === "denied") return;
    let later = 0;
    try { later = Number(localStorage.getItem(KEY) || 0); } catch { /* modo privado */ }
    if (later && Date.now() - later < ASK_AGAIN_MS) return;
    let alive = true;
    pushState().then((s) => {
      if (!alive || s !== "off") return;
      setInstall(needsInstallForPush());
      setOpen(true);
    }).catch(() => undefined);
    return () => { alive = false; };
  }, []);

  const dismiss = () => {
    try { localStorage.setItem(KEY, String(Date.now())); } catch { /* modo privado */ }
    setOpen(false);
  };
  const activate = async () => {
    setBusy(true);
    try {
      const s = await enablePush();
      if (s === "on") { toast.success("Notificações ativadas", "Você será avisado na hora quando alguém ler a tag."); setOpen(false); }
      else if (s === "denied") { toast.error("Notificações bloqueadas", "Libere nas configurações do navegador para receber os alertas."); dismiss(); }
      else dismiss();
    } catch (e) { toast.error("Não foi possível ativar", (e as Error).message); }
    finally { setBusy(false); }
  };

  return (
    <Modal open={open} onClose={dismiss} title="Ative as notificações"
      description="Quando alguém encontrar seu pet e ler a tag, você recebe o alerta na hora, mesmo com o PETGPS fechado."
      footer={install
        ? <Button onClick={dismiss}>Entendi</Button>
        : <><Button variant="outline" onClick={dismiss}>Agora não</Button><Button icon={<BellRing className="h-4 w-4" />} loading={busy} onClick={activate} data-autofocus>Ativar notificações</Button></>}>
      {install
        ? <p className="text-sm text-fg-2">No iPhone, toque em Compartilhar › <b>Adicionar à Tela de Início</b> e abra o PETGPS pelo ícone. Depois ative as notificações em Minha conta.</p>
        : <p className="text-sm text-fg-2">O navegador vai pedir sua permissão: toque em <b>Permitir</b>. Você pode desligar quando quiser em Minha conta.</p>}
    </Modal>
  );
}
