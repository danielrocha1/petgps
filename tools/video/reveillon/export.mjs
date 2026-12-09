// Exporta o filme de Réveillon para MP4 (1080x1920, 30 fps) com trilha, efeitos e narração.
// Uso: node reveillon/build.mjs && powershell -File reveillon/tts.ps1 -Json reveillon/narracao.json -OutDir reveillon/audio && node reveillon/export.mjs [saida.mp4]
import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
const FF = createRequire(import.meta.url)("ffmpeg-static");
const here = (p) => fileURLToPath(new URL(p, import.meta.url));
const OUT = process.argv.slice(2).find((a) => !a.startsWith("--")) || here("petgps-reveillon.mp4");
const FPS = 30;
// [arquivo, início (s), velocidade] — casa com as legendas de filme.src.html
const NARR = [["n03", 2.2, 1.25], ["n08", 7.4, 1.3], ["n125", 12.4, 1.15], ["n165", 17.2, 1.15], ["n205", 21.9, 1.15], ["n28", 30.9, 1.25], ["n48", 48.6, 1.1], ["n55", 55.6, 1.1], ["n595", 61.5, 1.1]];

const run = (args, input) => new Promise((ok, bad) => { const p = spawn(FF, ["-loglevel", "error", "-y", ...args], { stdio: [input ? "pipe" : "ignore", "inherit", "inherit"] });
  p.on("exit", (c) => (c ? bad(new Error("ffmpeg " + c)) : ok())); if (input) input(p.stdin); });

const MIX_ONLY = process.argv.includes("--mix-only");
if (!MIX_ONLY) {
const browser = await chromium.launch({ channel: "msedge", headless: true });
const page = await browser.newPage({ viewport: { width: 1200, height: 2100 }, deviceScaleFactor: 1, reducedMotion: "no-preference" });
await page.goto("file:///" + here("petgps-reveillon.html").replace(/\\/g, "/"));
await page.addStyleTag({ content: ".stage{height:1920px!important;width:1080px!important;border-radius:0!important}#big{display:none}" });
await page.waitForFunction(() => window.__filme && document.fonts.status === "loaded");
await page.evaluate(() => document.fonts.load("800 40px Inter"));
await page.waitForTimeout(800);
const w = await page.evaluate(() => document.getElementById("cv").width);
if (w !== 1080) throw new Error("canvas com largura " + w);

// trilha + efeitos sintetizados (OfflineAudioContext)
writeFileSync(here("audio/trilha.wav"), Buffer.from(await page.evaluate(() => window.__filme.audio()), "base64"));
console.log("trilha ok");

// quadros
const frames = Math.round(75 * FPS);
await run(["-f", "image2pipe", "-framerate", String(FPS), "-c:v", "mjpeg", "-i", "-", "-c:v", "libx264", "-preset", "medium", "-crf", "20", "-pix_fmt", "yuv420p", here("audio/video.mp4")],
  async (stdin) => {
    for (let i = 0; i < frames; i++) {
      const b64 = await page.evaluate((t) => window.__filme.shot(t).split(",")[1], i / FPS);
      if (!stdin.write(Buffer.from(b64, "base64"))) await new Promise((r) => stdin.once("drain", r));
      if (i % 150 === 0) console.log(`quadro ${i}/${frames}`);
    }
    stdin.end();
  });
await browser.close();
}

// mixagem: trilha + narração
const inputs = ["-i", here("audio/video.mp4"), "-i", here("audio/trilha.wav")];
const parts = [];
NARR.forEach(([f, t, sp], i) => { inputs.push("-i", here(`audio/${f}.wav`));
  parts.push(`[${i + 2}:a]atempo=${sp},aresample=44100,aformat=channel_layouts=stereo,volume=1.6,adelay=${Math.round(t * 1000)}|${Math.round(t * 1000)}[n${i}]`); });
const voices = NARR.map((_, i) => `[n${i}]`).join("");
const filter = `${parts.join(";")};${voices}amix=inputs=${NARR.length}:normalize=0,apad=whole_dur=75[vz];[vz]asplit[vz1][vz2];[1:a][vz1]sidechaincompress=threshold=0.05:ratio=6:release=400[duck];[duck][vz2]amix=inputs=2:normalize=0,alimiter=limit=0.95[a]`;
await run([...inputs, "-filter_complex", filter, "-map", "0:v", "-map", "[a]", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-shortest", "-movflags", "+faststart", OUT]);
console.log("pronto:", OUT);
