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
  /** Tutor com assinatura ativa (sempre true para os demais papéis). */
  full_access: boolean;
};

type Ctx = { me: Me | null; loading: boolean; refresh: () => Promise<void>; logout: () => Promise<void>; setMe: (m: Me | null) => void };
const AuthCtx = createContext<Ctx>(null!);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    try {
      setMe(await api.get<Me>("/me/"));
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 401) console.error(e);
      setMe(null);
    } finally {
      setLoading(false);
    }
  }, []);
  const logout = useCallback(async () => {
    await api.post("/auth/logout");
    setMe(null);
  }, []);
  useEffect(() => {
    refresh();
  }, [refresh]);
  return <AuthCtx.Provider value={{ me, loading, refresh, logout, setMe }}>{children}</AuthCtx.Provider>;
}

export const useAuth = () => useContext(AuthCtx);
export const can = (me: Me | null, perm: string) => !!me?.permissions.includes(perm);

export function homeFor(me: Me | null) {
  if (!me) return "/entrar";
  if (me.role === "SUPER_ADMIN" || me.role === "ADMIN") return "/admin";
  if (me.role === "PARTNER_ADMIN" || me.role === "PARTNER_OPERATOR") return "/parceiro";
  return "/app";
}
