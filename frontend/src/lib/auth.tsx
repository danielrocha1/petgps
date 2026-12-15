import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, ApiError } from "./api";

export type Me = {
  id: string;
  name: string;
  email: string;
  phone: string | null;
  role: "SUPER_ADMIN" | "ADMIN" | "PARTNER_ADMIN" | "PARTNER_OPERATOR" | "CUSTOMER";
  email_verified: boolean;
  partner_id: string | null;
  partner_name: string | null;
  permissions: string[];
  /** Tutor com assinatura ativa ou no mês grátis (sempre true para os demais papéis). */
  full_access: boolean;
  /** Fim do mês grátis da primeira tag; null se nunca teve. Pode já ter passado. */
  trial_ends_at?: string | null;
};

export const trialActive = (me: Me | null) => !!me?.trial_ends_at && Date.parse(me.trial_ends_at) > Date.now();

type Ctx = { me: Me | null; loading: boolean; error: string | null; refresh: () => Promise<void>; logout: () => Promise<void>; setMe: (m: Me | null) => void };
const AuthCtx = createContext<Ctx>(null!);

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

export function AuthProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  // Só um 401 significa "não logado". Falha de rede ou servidor acordando/atualizando (502/503/504)
  // não pode derrubar a sessão: tenta de novo por ~1 minuto antes de mostrar erro.
  const refresh = useCallback(async () => {
    setError(null);
    for (let i = 0; ; i++) {
      try {
        setMe(await api.get<Me>("/me"));
        break;
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) { setMe(null); break; }
        if (i >= 7) {
          console.error(e);
          setError(e instanceof Error ? e.message : "Não foi possível falar com o servidor.");
          break;
        }
        await wait(Math.min(1000 * 2 ** i, 15000));
      }
    }
    setLoading(false);
  }, []);
  const logout = useCallback(async () => {
    await api.post("/auth/logout");
    setMe(null);
  }, []);
  useEffect(() => {
    refresh();
  }, [refresh]);
  return <AuthCtx.Provider value={{ me, loading, error, refresh, logout, setMe }}>{children}</AuthCtx.Provider>;
}

export const useAuth = () => useContext(AuthCtx);
export const can = (me: Me | null, perm: string) => !!me?.permissions.includes(perm);

export function homeFor(me: Me | null) {
  if (!me) return "/entrar";
  if (me.role === "SUPER_ADMIN" || me.role === "ADMIN") return "/admin";
  if (me.role === "PARTNER_ADMIN" || me.role === "PARTNER_OPERATOR") return "/parceiro";
  return "/app";
}
