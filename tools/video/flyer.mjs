// Gera o PDF A6 (e PNGs de conferência) de um flyer de ../../marketing/.
// Uso: node flyer.mjs <html> <pdf> <png> [--sangria=3]
// Com --sangria=N (mm) o PDF sai com N mm de sangria em cada lado (A6 + 2N) e com TrimBox/BleedBox
// marcando o corte, para a gráfica. Sem marcas de corte (a maioria das gráficas pede assim).
import { chromium } from "playwright-core";
import { readFileSync, writeFileSync } from "node:fs";
import { PDFDocument } from "pdf-lib";
const args = process.argv.slice(2);
const [html, pdf, png] = args.filter((a) => !a.startsWith("--"));
const bleed = Number((args.find((a) => a.startsWith("--sangria=")) || "=0").split("=")[1]);
const W = 105, H = 148, mm = 72 / 25.4;
const b = await chromium.launch({ channel: "msedge", headless: true });
const p = await b.newPage({ deviceScaleFactor: 3, viewport: { width: 460, height: 1300 } });
await p.goto("file:///" + html);
// O @page do HTML é A6: sem trocá-lo, o Chromium centraliza o A6 no papel maior e deixa a sangria em branco.
if (bleed) await p.addStyleTag({ content: `:root{--b:${bleed}mm!important}@page{size:${W + 2 * bleed}mm ${H + 2 * bleed}mm;margin:0}` });
await p.evaluate(() => document.fonts.ready);
await p.pdf({ path: pdf, width: `${W + 2 * bleed}mm`, height: `${H + 2 * bleed}mm`, printBackground: true });
const pages = p.locator(".page");
for (let i = 0; i < await pages.count(); i++) await pages.nth(i).screenshot({ path: png.replace(".png", `-${i + 1}.png`) });
await b.close();
if (bleed) {
  const doc = await PDFDocument.load(readFileSync(pdf));
  // O Chromium arredonda a página para cima (~0,2 mm a mais, embaixo e à direita): recorta na medida exata.
  // O conteúdo começa no topo esquerdo, ou seja, em y = altura da página no sistema do PDF.
  const bw = (W + 2 * bleed) * mm, bh = (H + 2 * bleed) * mm;
  for (const pg of doc.getPages()) {
    const y0 = pg.getMediaBox().height - bh;
    pg.setMediaBox(0, y0, bw, bh); pg.setCropBox(0, y0, bw, bh); pg.setBleedBox(0, y0, bw, bh);
    pg.setTrimBox(bleed * mm, y0 + bleed * mm, W * mm, H * mm);
  }
  writeFileSync(pdf, await doc.save());
}
console.log("ok", bleed ? `sangria ${bleed}mm` : "");
