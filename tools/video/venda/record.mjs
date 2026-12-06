// Grava o vídeo da venda direta pelo painel admin.
// Uso: node record.mjs   (API em :8080 e Vite em :5173 precisam estar no ar)
import { chromium } from "playwright-core";
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";

const DIR = path.dirname(new URL(import.meta.url).pathname).replace(/^\/([A-Za-z]:)/, "$1");
const BASE = "http://localhost:5173";
const PASS = "petgps-demo-2026"; // senha das contas de demonstração (backend/internal/api/seed.go)
const W = 1440, H = 900;
const narr = JSON.parse(fs.readFileSync(path.join(DIR, "narracao.json"), "utf8"));
const dur = (id) => (fs.statSync(path.join(DIR, "audio", id + ".wav")).size - 44) / 48000;

const OVERLAY = `(() => {
  if (window.top !== window) return;
  const css = \`
  #__cap{position:fixed;left:50%;bottom:26px;transform:translateX(-50%);max-width:1100px;width:max-content;box-sizing:border-box;
    background:rgba(20,35,60,.93);color:#fff;font:500 20px/1.45 "Inter Variable","Segoe UI",sans-serif;padding:13px 24px;border-radius:14px;
    z-index:2147483646;box-shadow:0 12px 32px rgba(0,0,0,.28);pointer-events:none;text-align:center;letter-spacing:-.005em}
  #__cap:empty{display:none}
  #__cur{position:fixed;left:-60px;top:-60px;width:26px;height:26px;margin:-13px 0 0 -13px;border-radius:50%;
    background:rgba(196,70,42,.28);border:2.5px solid #c4462a;z-index:2147483647;pointer-events:none;transition:transform .12s,background .12s}
  #__cur.down{transform:scale(.72);background:rgba(196,70,42,.6)}
  #__title{position:fixed;inset:0;z-index:2147483645;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:18px;
    background:radial-gradient(900px 600px at 75% 30%,rgba(196,70,42,.55),transparent 60%),#14233c;color:#fff;font-family:"Inter Variable","Segoe UI",sans-serif;
    animation:__fi .5s ease both}
  #__title .k{font-size:15px;letter-spacing:.14em;text-transform:uppercase;color:#ffb48a;font-weight:600}
  #__title .t{font-size:58px;font-weight:700;letter-spacing:-.03em;text-align:center;max-width:1100px;line-height:1.08}
  #__title .s{font-size:22px;color:rgba(255,255,255,.75);text-align:center;max-width:900px}
  @keyframes __fi{from{opacity:0}to{opacity:1}}\`;
  function mount() {
    if (document.getElementById("__cur")) return;
    const st = document.createElement("style"); st.textContent = css; document.documentElement.appendChild(st);
    const cap = document.createElement("div"); cap.id = "__cap"; cap.textContent = sessionStorage.getItem("__cap") || "";
    const cur = document.createElement("div"); cur.id = "__cur";
    const x = sessionStorage.getItem("__cx"), y = sessionStorage.getItem("__cy");
    if (x) { cur.style.left = x + "px"; cur.style.top = y + "px"; }
    document.documentElement.appendChild(cap); document.documentElement.appendChild(cur);
  }
  window.__mount = mount;
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", mount); else mount();
  addEventListener("mousemove", (e) => { const c = document.getElementById("__cur"); if (!c) return; c.style.left = e.clientX + "px"; c.style.top = e.clientY + "px";
    sessionStorage.setItem("__cx", e.clientX); sessionStorage.setItem("__cy", e.clientY); }, true);
  addEventListener("mousedown", () => document.getElementById("__cur")?.classList.add("down"), true);
  addEventListener("mouseup", () => document.getElementById("__cur")?.classList.remove("down"), true);
  window.__setCap = (t) => { sessionStorage.setItem("__cap", t); mount(); document.getElementById("__cap").textContent = t; };
  window.__title = (k, t, s, still) => { document.getElementById("__title")?.remove(); const d = document.createElement("div"); d.id = "__title";
    if (still) d.style.animation = "none";
    d.innerHTML = '<div class="k"></div><div class="t"></div><div class="s"></div>'; d.children[0].textContent = k; d.children[1].textContent = t; d.children[2].textContent = s || "";
    document.documentElement.appendChild(d); sessionStorage.setItem("__title", JSON.stringify([k, t, s])); };
  window.__untitle = () => { sessionStorage.removeItem("__title"); document.getElementById("__title")?.remove(); };
  // o cartão de título sobrevive à navegação (evita "piscar" a página por baixo)
  const keep = sessionStorage.getItem("__title");
  if (keep) { const go = () => window.__title(...JSON.parse(keep), true); if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", go); else go(); }
})();`;

const browser = await chromium.launch({ channel: "msedge", headless: true });
const ctx = await browser.newContext({
  viewport: { width: W, height: H }, deviceScaleFactor: 1, locale: "pt-BR", timezoneId: "America/Sao_Paulo",
  recordVideo: { dir: path.join(DIR, "raw"), size: { width: W, height: H } },
  geolocation: { latitude: -23.561414, longitude: -46.655881, accuracy: 9 }, // Av. Paulista
  permissions: [],
});
await ctx.grantPermissions(["geolocation"], { origin: BASE });
await ctx.addInitScript(OVERLAY);
const page = await ctx.newPage();
const t0 = Date.now();
const timeline = [];
const pause = (ms) => page.waitForTimeout(ms);

async function cap(text) { await page.evaluate((t) => window.__setCap(t), text).catch(() => {}); }
/** Uma cena: legenda + narração; as ações rodam enquanto a voz fala. */
async function scene(id, fn = async () => {}) {
  timeline.push({ id, start: (Date.now() - t0) / 1000 });
  await cap(narr[id]);
  const s = Date.now();
  await fn();
  const remain = dur(id) * 1000 + 450 - (Date.now() - s);
  if (remain > 0) await pause(remain);
}
async function goto(url) { await page.goto(BASE + url); await page.waitForLoadState("domcontentloaded"); await pause(900); }
async function moveTo(loc) {
  await loc.scrollIntoViewIfNeeded();
  const b = await loc.boundingBox();
  if (!b) return;
  await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 22 });
  await pause(180);
}
async function click(loc) { await loc.waitFor({ state: "visible" }); await moveTo(loc); await loc.click(); await pause(450); }
async function type(loc, text, delay = 38) { await click(loc); await loc.fill(""); await loc.pressSequentially(text, { delay }); await pause(200); }
async function select(loc, label) { await moveTo(loc); await loc.selectOption({ label }); await pause(500); }
async function scrollBy(dy, steps = 8) { for (let i = 0; i < steps; i++) { await page.mouse.wheel(0, dy / steps); await pause(70); } await pause(300); }
const nav = (name) => page.locator("aside, nav").getByRole("link", { name, exact: true }).first();
async function login(email) {
  await goto("/entrar");
  await type(page.getByLabel(/^E-mail/), email, 30);
  await type(page.getByLabel(/^Senha/), PASS, 30);
  await click(page.getByRole("button", { name: "Entrar", exact: true }));
  await page.waitForURL((u) => !u.pathname.startsWith("/entrar"));
  await pause(1500);
}
async function logout() { await page.evaluate(() => fetch("/api/auth/logout", { method: "POST", credentials: "include" })); }
async function title(k, t, s) { await page.evaluate(([a, b, c]) => window.__title(a, b, c), [k, t, s]); }
async function untitle() { await page.evaluate(() => window.__untitle()); }

const PSQL = "E:/Program Files/PostgreSQL/18/bin/psql.exe";
const sql = (q) => execFileSync(PSQL, ["-h", "localhost", "-p", "55432", "-U", "postgres", "-d", "petgps_dev", "-tAc", q], { encoding: "utf8" }).trim();
const TAG = "59cjn-ycx5j"; // tag do lote "Venda direta · dezembro 2026" (estoque central)
const CLIENTE = { nome: "Fernanda Lima", email: "fernanda.lima@exemplo.test", cel: "(11) 98888-5566" };
const dlg = page.getByRole("dialog");

try {
  // ------------------------------------------------------------ Abertura
  await goto("/");
  await title("Tutorial PETGPS", "Venda direta pelo painel admin", "Cadastrar o cliente, ativar a tag e entregar");
  await scene("intro", () => pause(600));
  await untitle();
  await scene("v_site", async () => {
    await pause(900);
    const sec = page.locator("#comprar");
    await sec.scrollIntoViewIfNeeded();
    await page.evaluate(() => document.getElementById("comprar").scrollIntoView({ behavior: "smooth", block: "center" }));
    await pause(1500);
    await moveTo(page.getByRole("button", { name: "Falar com a PETGPS" }));
    await pause(1200);
    await moveTo(page.getByRole("button", { name: "Já recebi o convite" }));
  });

  // ------------------------------------------------------------ Venda pelo admin
  await scene("v_login", () => login("admin@demo.petgps.test"));
  await scene("v_estoque", async () => {
    await click(nav("Tags e estoque"));
    await pause(1500);
    const lote = page.getByText("Venda direta · dezembro 2026").first();
    if (await lote.count()) await moveTo(lote);
    await pause(1500);
  });
  await scene("v_menu", async () => {
    await click(nav("Venda direta"));
    await pause(1200);
    await moveTo(page.getByText("Como funciona uma venda").first());
    await pause(1500);
  });
  await scene("v_nova", async () => {
    await click(page.getByRole("button", { name: "Nova venda" }));
    await dlg.getByLabel("Nome do tutor").waitFor();
    await pause(300);
    await type(dlg.getByLabel("Nome do tutor"), CLIENTE.nome);
    await type(dlg.getByLabel(/^E-mail/), CLIENTE.email, 28);
    await type(dlg.getByLabel("Celular"), CLIENTE.cel);
    await click(dlg.getByRole("checkbox"));
  });
  let saleUrl = "";
  await scene("v_criada", async () => {
    await click(dlg.getByRole("button", { name: "Cadastrar e enviar convite" }));
    await page.waitForURL(/\/admin\/vendas\/.+/);
    saleUrl = new URL(page.url()).pathname;
    await pause(1500);
    await moveTo(page.getByText("Andamento da venda").first());
    await pause(1500);
  });
  await scene("v_animal", async () => {
    await click(page.getByRole("button", { name: "Cadastrar animal" }).first());
    await type(dlg.getByLabel("Nome do animal"), "Bidu");
    await select(dlg.getByLabel("Sexo"), "Macho");
    await type(dlg.getByLabel("Raça"), "Beagle", 40);
    await type(dlg.getByLabel(/Telefone de contato/), CLIENTE.cel);
    await click(dlg.getByRole("button", { name: "Cadastrar animal" }));
    await dlg.waitFor({ state: "hidden" });
    await pause(1000);
  });
  await scene("v_tag", async () => {
    await click(page.getByRole("button", { name: "Ativar tag" }).first());
    await dlg.getByLabel("Código da tag").waitFor();
    await pause(300);
    await type(dlg.getByLabel("Código da tag"), TAG, 80);
    await click(dlg.getByRole("button", { name: "Ativar identificação" }));
    await dlg.waitFor({ state: "hidden" });
  });
  await scene("v_entrega", async () => {
    await moveTo(page.getByText("Identificação ativa").first());
    await pause(1500);
    await moveTo(page.getByText("Tag entregue e ativada").first());
  });

  // ------------------------------------------------------------ Lado da cliente
  await title("Do lado da cliente", "O convite chega por e-mail", "Ela cria a senha e acompanha tudo pelo celular");
  await scene("c_cap", async () => { await logout(); await pause(300); });
  // e-mail real do convite, renderizado com o mesmo modelo que o sistema envia
  const payload = sql(`SELECT payload FROM notification_logs WHERE recipient='${CLIENTE.email}' AND template='customer_invite' ORDER BY created_at DESC LIMIT 1`);
  const link = JSON.parse(payload).link;
  const mail = JSON.parse(execFileSync(path.join(DIR, "mailrender.exe"), ["customer_invite"], { input: payload, encoding: "utf8" }));
  await page.evaluate(({ subject, html, to }) => {
    document.body.innerHTML = `
      <div style="position:fixed;inset:0;background:#e9e5df;display:flex;align-items:center;justify-content:center;font-family:'Segoe UI',sans-serif">
        <div style="width:1000px;height:780px;background:#fff;border-radius:16px;box-shadow:0 30px 60px -24px rgba(20,35,60,.35);overflow:hidden;display:flex;flex-direction:column">
          <div style="padding:22px 30px;border-bottom:1px solid #ece8e1">
            <div style="font-size:13px;color:#8a8f99">Caixa de entrada</div>
            <div id="__subj" style="font-size:24px;font-weight:600;color:#172033;margin-top:4px"></div>
            <div style="font-size:14px;color:#5c6475;margin-top:8px"><b>PETGPS</b> &lt;nao-responda@petgps.com.br&gt; · para <span id="__to"></span></div>
          </div>
          <iframe id="__mail" style="flex:1;border:0;width:100%"></iframe>
        </div>
      </div>`;
    document.getElementById("__subj").textContent = subject;
    document.getElementById("__to").textContent = to;
    document.getElementById("__mail").srcdoc = html;
    window.__mount();
  }, { ...mail, to: CLIENTE.email });
  await untitle();
  await scene("c_email", async () => {
    await pause(1800);
    const btn = page.frameLocator("#__mail").getByRole("link", { name: /Definir senha/ });
    await moveTo(btn);
    await pause(1500);
  });
  await scene("c_senha", async () => {
    await page.goto(link);
    await page.getByLabel(/^Nova senha/).waitFor();
    await pause(500);
    await type(page.getByLabel(/^Nova senha/), PASS, 35);
    await type(page.getByLabel(/^Confirme a senha/), PASS, 35);
    await click(page.getByRole("button", { name: "Salvar senha" }));
    await page.getByText(/Senha definida/).first().waitFor();
    await pause(800);
  });
  await scene("c_login", async () => {
    await click(page.getByRole("button", { name: "Entrar" }).or(page.getByRole("link", { name: "Entrar" })).first());
    await page.waitForURL(/\/entrar/);
    await pause(500);
    await type(page.getByLabel(/^E-mail/), CLIENTE.email, 25);
    await type(page.getByLabel(/^Senha/), PASS, 30);
    await click(page.getByRole("button", { name: "Entrar", exact: true }));
    await page.waitForURL(/\/app/);
    await pause(1000);
  });
  await scene("c_painel", async () => {
    await moveTo(page.getByText("Bidu").first());
    await pause(1500);
    await moveTo(page.getByText("Escolher um plano").first());
  });
  await scene("c_plano", async () => {
    await click(nav("Assinatura"));
    await pause(1800);
    await scrollBy(420, 8);
    const plan = page.getByRole("button", { name: /Assinar/ }).first();
    if (await plan.count()) await moveTo(plan);
    await pause(2500);
  });

  // ------------------------------------------------------------ De volta ao admin
  await logout();
  await scene("d_admin", async () => {
    await login("admin@demo.petgps.test");
    await goto(saleUrl);
    await moveTo(page.getByText("Tutor acessou o painel").first());
    await pause(1500);
    await moveTo(page.getByText("Assinatura ativa").first());
  });
  await scene("d_lista", async () => {
    await click(nav("Venda direta"));
    await pause(1200);
    await moveTo(page.getByText(CLIENTE.nome).first());
    await pause(1500);
  });
  await title("PETGPS", "Você vende. O cliente cuida do resto.", "Cadastro · animal · tag · convite · assinatura");
  await scene("d_fim", () => pause(500));
  await pause(1200);
} catch (e) {
  console.error("FALHA:", e.message);
  await page.screenshot({ path: path.join(DIR, "falha.png") }).catch(() => {});
  process.exitCode = 1;
} finally {
  fs.writeFileSync(path.join(DIR, "timeline.json"), JSON.stringify(timeline, null, 1));
  const v = page.video();
  await ctx.close();
  await browser.close();
  if (v) console.log("VIDEO", await v.path());
}
