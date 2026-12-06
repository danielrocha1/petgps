import { useEffect, useState } from "react";

// Tema claro/escuro dos painéis. A página pública da tag é sempre clara (legibilidade ao sol).
export type Theme = "light" | "dark";
const KEY = "petgps.theme";

export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
}

export function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => (localStorage.getItem(KEY) as Theme) || "light");
  useEffect(() => {
    applyTheme(theme);
    localStorage.setItem(KEY, theme);
    return () => applyTheme("light");
  }, [theme]);
  return { theme, toggle: () => setTheme((t) => (t === "light" ? "dark" : "light")) };
}
