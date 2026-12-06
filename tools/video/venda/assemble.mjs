// Junta a gravação (webm) com a narração (wav por cena) num MP4 H.264 + AAC.
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
const DIR = path.dirname(new URL(import.meta.url).pathname).replace(/^\/([A-Za-z]:)/, "$1");
const OUT = process.argv[2];
const ff = path.join(DIR, "../node_modules/ffmpeg-static/ffmpeg.exe");
const video = path.join(DIR, "raw", fs.readdirSync(path.join(DIR, "raw")).find((f) => f.endsWith(".webm")));
const tl = JSON.parse(fs.readFileSync(path.join(DIR, "timeline.json"), "utf8"));
const trim = Math.max(0, tl[0].start - 0.4); // corta o carregamento inicial

const args = ["-v", "error", "-y", "-ss", trim.toFixed(3), "-i", video];
tl.forEach((s) => args.push("-i", path.join(DIR, "audio", s.id + ".wav")));
const parts = tl.map((s, i) => {
  const ms = Math.round((s.start - trim + 0.15) * 1000);
  return `[${i + 1}:a]aresample=48000,adelay=${ms}:all=1[a${i}]`;
});
const mix = `${tl.map((_, i) => `[a${i}]`).join("")}amix=inputs=${tl.length}:normalize=0:dropout_transition=0,volume=1.15,apad[aout]`;
args.push(
  "-filter_complex", [...parts, mix].join(";"),
  "-map", "0:v", "-map", "[aout]", "-shortest",
  "-c:v", "libx264", "-preset", "medium", "-crf", "22", "-pix_fmt", "yuv420p", "-r", "30", "-movflags", "+faststart",
  "-c:a", "aac", "-b:a", "160k",
  OUT,
);
execFileSync(ff, args, { stdio: "inherit" });
console.log("ok", OUT);
