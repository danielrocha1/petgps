// Gera petgps-filme.html com as capturas embutidas (data: URIs). Uso: node filme/build.mjs
import { readFileSync, writeFileSync } from "node:fs";
const here = (p) => new URL(p, import.meta.url);
const uri = (f) => "data:image/webp;base64," + readFileSync(here("shots/" + f)).toString("base64");
const html = readFileSync(here("filme.src.html"), "utf8")
  .replace("__PERFIL__", uri("perfil.webp")).replace("__LOCAL__", uri("local.webp")).replace("__RETRATO__", uri("retrato.webp"));
writeFileSync(here("petgps-filme.html"), html);
console.log("petgps-filme.html", (html.length / 1024).toFixed(0) + " KB");
