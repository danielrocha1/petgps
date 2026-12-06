// Captura telas reais do PETGPS (rodando localmente) para o filme "Uma esperança no meio da tempestade".
// Uso: node filme/capture.mjs   (API :8080 e frontend :5173 no ar)
import { chromium } from "playwright-core";
import { mkdirSync } from "node:fs";
import { readFileSync } from "node:fs";

const BASE = "http://localhost:5173";
const CODE = "jysxkg4yx4"; // tag do Rex (Labrador) no banco de demonstração
const TUTOR = "gabriela.almeida73@showcase.petgps.test";
const PASS = /DemoPassword = "([^"]+)"/.exec(readFileSync(new URL("../../../backend/internal/api/seed.go", import.meta.url), "utf8"))[1];
const OUT = new URL("./shots/", import.meta.url);
mkdirSync(OUT, { recursive: true });
const shot = (page, name, opts = {}) => page.screenshot({ path: new URL(name, OUT).pathname.slice(1), ...opts });
const pause = (ms) => new Promise((r) => setTimeout(r, ms));

const browser = await chromium.launch({ channel: "msedge", headless: true });
const phone = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, locale: "pt-BR" };

// 1) Quem encontrou: abre a tag por NFC, autoriza a localização.
const finder = await browser.newContext({ ...phone, geolocation: { latitude: -23.561414, longitude: -46.655881, accuracy: 9 } });
await finder.grantPermissions(["geolocation"], { origin: BASE });
let page = await finder.newPage();
await page.goto(`${BASE}/p/${CODE}?s=nfc`);
await page.getByRole("heading", { name: /Eu sou Rex/ }).waitFor();
await pause(2500);
await shot(page, "perfil.png");
await page.mouse.wheel(0, 330); await pause(800);
await shot(page, "perfil-localizacao.png");
await finder.close();

// 1b) O mesmo perfil enquanto o navegador ainda pergunta se pode usar a localização (pedido pendente).
const pend = await browser.newContext(phone);
await pend.addInitScript(() => { navigator.geolocation.getCurrentPosition = () => {}; });
page = await pend.newPage();
await page.goto(`${BASE}/p/${CODE}?s=nfc`);
await page.getByRole("heading", { name: /Eu sou Rex/ }).waitFor();
await pause(2000);
await shot(page, "perfil-pedindo.png");
await pend.close();

// 2) Quem encontrou, antes de autorizar (sem permissão): mostra que o perfil e o contato funcionam mesmo assim.
const finder2 = await browser.newContext(phone);
page = await finder2.newPage();
await page.goto(`${BASE}/p/${CODE}?s=qr`);
await page.getByRole("heading", { name: /Eu sou Rex/ }).waitFor();
await pause(2000);
await page.mouse.wheel(0, 330); await pause(800);
await shot(page, "perfil-sem-permissao.png");
await finder2.close();

// 3) Tutor: notificações e mapa da leitura.
const tutor = await browser.newContext(phone);
page = await tutor.newPage();
await page.goto(`${BASE}/entrar`);
await page.getByLabel(/^E-mail/).fill(TUTOR);
await page.getByLabel(/^Senha/).fill(PASS);
await page.getByRole("button", { name: "Entrar", exact: true }).click();
await page.waitForURL((u) => !u.pathname.startsWith("/entrar"));
await pause(1500);
for (const [path, name] of [["/app/notificacoes", "tutor-notificacoes.png"], ["/app/leituras", "tutor-leituras.png"], ["/app/mapa", "tutor-mapa.png"]]) {
  await page.goto(BASE + path); await pause(3000); await shot(page, name);
}
await tutor.close();

// 4) Ícone da marca.
const plain = await browser.newContext({ viewport: { width: 512, height: 512 }, deviceScaleFactor: 1 });
page = await plain.newPage();
await page.goto(`${BASE}/icon.svg`); await pause(500);
await shot(page, "icone.png", { omitBackground: true });
await browser.close();
console.log("ok");
