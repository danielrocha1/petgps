// Web Push: inscreve este navegador para receber os alertas do PETGPS mesmo com o app fechado.
import { api } from "./api";

export type PushState = "unsupported" | "denied" | "off" | "on";

export const pushSupported = () =>
  typeof window !== "undefined" && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

/** iPhone/iPad só recebe push com o PETGPS instalado na tela de início. */
export const needsInstallForPush = () =>
  /iphone|ipad|ipod/i.test(navigator.userAgent) && !(window.matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone);

async function registration() {
  return (await navigator.serviceWorker.getRegistration("/")) ?? navigator.serviceWorker.register("/sw.js");
}

function keyBytes(b64url: string) {
  const pad = "=".repeat((4 - (b64url.length % 4)) % 4);
  const raw = atob((b64url + pad).replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

export async function pushState(): Promise<PushState> {
  if (!pushSupported()) return "unsupported";
  if (Notification.permission === "denied") return "denied";
  const reg = await navigator.serviceWorker.getRegistration("/");
  const sub = await reg?.pushManager.getSubscription();
  if (!sub || Notification.permission !== "granted") return "off";
  // o navegador pode estar inscrito sem o servidor saber (outra conta, chave trocada, falha no envio):
  // reenvia a inscrição para este usuário, sem pedir permissão de novo
  try { return await enablePush(); } catch { return "off"; }
}

export async function enablePush(): Promise<PushState> {
  if (!pushSupported()) return "unsupported";
  const perm = await Notification.requestPermission();
  if (perm !== "granted") return perm === "denied" ? "denied" : "off";
  const { public_key } = await api.get<{ public_key: string }>("/me/push");
  const reg = await registration();
  await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (sub) {
    // chave do servidor mudou: refaz a inscrição
    const cur = sub.options.applicationServerKey;
    const want = keyBytes(public_key);
    if (!cur || new Uint8Array(cur).toString() !== want.toString()) { await sub.unsubscribe(); sub = null; }
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(public_key) });
  const j = sub.toJSON();
  await api.post("/me/push/subscriptions", { endpoint: j.endpoint, keys: j.keys });
  return "on";
}

export async function disablePush(): Promise<PushState> {
  const reg = await navigator.serviceWorker.getRegistration("/");
  const sub = await reg?.pushManager.getSubscription();
  if (sub) {
    await api.del("/me/push/subscriptions", { endpoint: sub.endpoint });
    await sub.unsubscribe();
  }
  return "off";
}
