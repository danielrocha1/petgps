import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Em desenvolvimento a API roda em :8080; o proxy mantém tudo na mesma origem (cookies de sessão).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/media": "http://localhost:8080",
    },
  },
  build: { sourcemap: false, chunkSizeWarningLimit: 900 },
});
