// Folha de quadros para revisar o filme: node reveillon/check.mjs [t1,t2,...]
import { chromium } from "playwright-core";
import { mkdirSync, writeFileSync, readdirSync, unlinkSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
const FF = createRequire(import.meta.url)("ffmpeg-static");
const here = (p) => fileURLToPath(new URL(p, import.meta.url));
const T = (process.argv[2] || "1,3.5,4.5,5.2,6,8,9.5,13,18,23,27,30,33,36,38.5,41,43,45.5,47,49.5,52,54,56,60,66,70,74").split(",").map(Number);
mkdirSync(here("check"), { recursive: true });
for (const f of readdirSync(here("check"))) unlinkSync(here("check/" + f));
const b = await chromium.launch({ channel: "msedge", headless: true });
const p = await b.newPage({ viewport: { width: 1200, height: 2100 } });
const errs = []; p.on("pageerror", (e) => errs.push(e.message)); p.on("console", (m) => m.type() === "error" && errs.push(m.text()));
await p.goto("file:///" + here("petgps-reveillon.html").replace(/\\/g, "/"));
await p.addStyleTag({ content: ".stage{height:1920px!important;width:1080px!important;border-radius:0!important}#big{display:none}" });
await p.waitForFunction(() => window.__filme && document.fonts.status === "loaded"); await p.waitForTimeout(800);
for (const [i, t] of T.entries()) {
  const b64 = await p.evaluate((t) => window.__filme.shot(t, .85).split(",")[1], t);
  writeFileSync(here(`check/f${String(i).padStart(2, "0")}.jpg`), Buffer.from(b64, "base64"));
}
await b.close();
const cols = Math.min(7, T.length), rows = Math.ceil(T.length / cols);
spawnSync(FF, ["-loglevel", "error", "-y", "-i", here("check/") + "f%02d.jpg", "-vf", `scale=270:-1,tile=${cols}x${rows}:padding=6:color=white`, here("check/sheet.jpg")], { stdio: "inherit" });
console.log("quadros:", T.length, errs.length ? "ERROS: " + errs.join(" | ") : "sem erros");
