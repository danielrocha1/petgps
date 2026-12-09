// Filme "O primeiro abraço do ano": cadastra o Coragem no PETGPS local (tutora de demonstração), ativa uma tag
// do estoque e captura as telas reais do perfil aberto pela tag (antes e depois de permitir a localização).
// Uso: node reveillon/capture.mjs   (API :8080 e frontend :5173 no ar; banco de demonstração)
import { chromium } from "playwright-core";
import { readFileSync, writeFileSync, existsSync } from "node:fs";
import { fileURLToPath } from "node:url";

const BASE = "http://localhost:5173";
const TUTOR = "gabriela.almeida73@showcase.petgps.test";
const ADMIN = "admin@demo.petgps.test";
const here = (p) => fileURLToPath(new URL(p, import.meta.url));
const PASS = /DemoPassword = "([^"]+)"/.exec(readFileSync(here("../../../backend/internal/api/seed.go"), "utf8"))[1];
const pause = (ms) => new Promise((r) => setTimeout(r, ms));

const browser = await chromium.launch({ channel: "msedge", headless: true });
async function login(email, opts = {}) {
  const ctx = await browser.newContext({ locale: "pt-BR", ...opts });
  const p = await ctx.newPage();
  await p.goto(`${BASE}/entrar`);
  await p.getByLabel(/^E-mail/).fill(email);
  await p.getByLabel(/^Senha/).fill(PASS);
  await p.getByRole("button", { name: "Entrar", exact: true }).click();
  await p.waitForURL((u) => !u.pathname.startsWith("/entrar"));
  return { ctx, p, api: p.request };
}

let code;
const codeFile = here("shots/tag.txt");
if (existsSync(codeFile)) code = readFileSync(codeFile, "utf8").trim();
else {
  // 1) Admin: uma tag em estoque (código + PIN) de qualquer lote.
  const adm = await login(ADMIN);
  const batches = (await (await adm.api.get(`${BASE}/api/admin/batches`)).json()).items.filter((b) => b.in_stock > 0);
  let pin;
  for (const b of batches) {
    const csv = (await (await adm.api.get(`${BASE}/api/admin/batches/${b.id}/labels.csv`)).text()).trim().split("\n").slice(1).map((l) => l.split(","));
    const row = csv.find((r) => r[5] === "IN_STOCK");
    if (row) { code = row[1]; pin = row[4]; break; }
  }
  await adm.ctx.close();
  if (!code) throw new Error("nenhuma tag em estoque");

  // 2) Tutora: cadastra o Coragem, envia a foto e ativa a tag.
  const tu = await login(TUTOR);
  const pet = await (await tu.api.post(`${BASE}/api/customer/pets`, { headers: { Origin: BASE }, data: { name: "Coragem", species: "DOG", sex: "MALE", breed: "SRD (vira-lata)", color: "Preto com peito branco", size: "LARGE" } })).json();
  const petId = pet.id || pet.pet?.id;
  if (!petId) throw new Error("pet: " + JSON.stringify(pet));
  const up = await tu.api.post(`${BASE}/api/customer/pets/${petId}/photo`, { headers: { Origin: BASE }, multipart: { photo: { name: "coragem.jpg", mimeType: "image/jpeg", buffer: readFileSync(here("shots/coragem-perfil.jpg")) } } });
  if (!up.ok()) throw new Error("foto: " + (await up.text()));
  const act = await tu.api.post(`${BASE}/api/customer/tags/activate`, { headers: { Origin: BASE }, data: { code, pin, pet_id: petId } });
  if (!act.ok()) throw new Error("ativar: " + (await act.text()));
  await tu.ctx.close();
  writeFileSync(codeFile, code);
}
code = code.replace("-", "");
console.log("tag do Coragem:", code);

const phone = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, locale: "pt-BR" };
// 3) Quem encontrou, com o pedido de localização ainda pendente.
let ctx = await browser.newContext(phone);
await ctx.addInitScript(() => { navigator.geolocation.getCurrentPosition = () => {}; });
let page = await ctx.newPage();
await page.goto(`${BASE}/p/${code}?s=nfc`);
await page.getByRole("heading", { name: /Coragem/ }).waitFor();
await pause(2500);
await page.screenshot({ path: here("shots/perfil-pedindo.png") });
await ctx.close();

// 4) Depois de permitir: "Localização enviada!".
ctx = await browser.newContext({ ...phone, geolocation: { latitude: -22.9711, longitude: -43.1822, accuracy: 9 } });
await ctx.grantPermissions(["geolocation"], { origin: BASE });
page = await ctx.newPage();
await page.goto(`${BASE}/p/${code}?s=nfc`);
await page.getByRole("heading", { name: /Coragem/ }).waitFor();
await pause(3000);
await page.screenshot({ path: here("shots/perfil.png") });
await page.mouse.wheel(0, 330); await pause(900);
await page.screenshot({ path: here("shots/perfil-localizacao.png") });
await ctx.close();
await browser.close();
console.log("ok");
