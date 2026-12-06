// Extrai o quadro final de cada cena e monta uma folha de contato para revisão.
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
const DIR = path.dirname(new URL(import.meta.url).pathname).replace(/^\/([A-Za-z]:)/, "$1");
const ff = path.join(DIR, "../node_modules/ffmpeg-static/ffmpeg.exe");
const video = path.join(DIR, "raw", fs.readdirSync(path.join(DIR, "raw")).find((f) => f.endsWith(".webm")));
const tl = JSON.parse(fs.readFileSync(path.join(DIR, "timeline.json"), "utf8"));
const dur = (id) => (fs.statSync(path.join(DIR, "audio", id + ".wav")).size - 44) / 48000;
const out = path.join(DIR, "chk-" + Date.now());
fs.mkdirSync(out);
tl.forEach((s, i) => {
  const end = i + 1 < tl.length ? tl[i + 1].start : s.start + dur(s.id) + 1;
  const ts = Math.max(s.start, end - 0.8).toFixed(2);
  execFileSync(ff, ["-v", "error", "-y", "-ss", ts, "-i", video, "-frames:v", "1", "-vf", "scale=480:-1", path.join(out, String(i).padStart(2, "0") + ".png")]);
});
const n = tl.length, cols = 4, rows = Math.ceil(n / cols);
for (let part = 0; part * 12 < n; part++) {
  const files = tl.slice(part * 12, part * 12 + 12).map((_, j) => path.join(out, String(part * 12 + j).padStart(2, "0") + ".png"));
  const args = ["-v", "error", "-y"];
  files.forEach((f) => args.push("-i", f));
  const pad = files.map((_, j) => `[${j}:v]`).join("");
  args.push("-filter_complex", `${pad}xstack=inputs=${files.length}:layout=${files.map((_, j) => `${(j % 3) * 480}_${Math.floor(j / 3) * 300}`).join("|")}:fill=black`, path.join(DIR, `sheet-${part}.png`));
  if (files.length > 1) execFileSync(ff, args);
}
console.log(out, rows);
