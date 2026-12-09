// Gera petgps-reveillon.html com as capturas embutidas (data: URIs). Uso: node reveillon/build.mjs
import { readFileSync, writeFileSync } from "node:fs";
const here = (p) => new URL(p, import.meta.url);
const uri = (f) => "data:image/webp;base64," + readFileSync(here("shots/" + f)).toString("base64");
const html = readFileSync(here("reveillon.src.html"), "utf8")
  .replace("__PERFIL__", uri("perfil.webp")).replace("__LOCAL__", uri("local.webp")).replace("__RETRATO__", uri("retrato.webp"));
writeFileSync(here("petgps-reveillon.html"), html);
console.log("petgps-reveillon.html", (html.length / 1024).toFixed(0) + " KB");
