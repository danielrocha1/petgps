// Grava o tutorial PETGPS: admin → venda direta → clínica parceira.
// Uso: node record.mjs   (API em :8080 e Vite em :5173 precisam estar no ar)
import { chromium } from "playwright-core";
import fs from "node:fs";
import path from "node:path";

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

try {
  // ------------------------------------------------------------ Abertura
  await goto("/");
  await title("Tutorial", "PETGPS — do estoque ao reencontro", "Painel administrativo · venda direta · clínica parceira");
  await scene("intro", () => pause(600));
  await untitle();

  // ------------------------------------------------------------ Parte 1 · Admin
  await scene("a_login", () => login("admin@demo.petgps.test"));
  await scene("a_dash", async () => { await pause(1200); await scrollBy(520, 10); await pause(1500); await scrollBy(600, 10); await pause(1200); await scrollBy(-1120, 10); });
  await scene("a_planos", async () => { await click(nav("Planos")); await pause(1500); });
  await scene("a_parceiros", async () => { await click(nav("Parceiros")); await pause(1500); await click(page.getByRole("button", { name: "Novo parceiro" })); });
  const dlg = page.getByRole("dialog");
  await scene("a_parceiro_form", async () => {
    await type(dlg.getByLabel("Nome fantasia"), "Pet Shop Amigo Fiel");
    await select(dlg.getByLabel("Tipo"), "Pet shop").catch(() => {});
    await type(dlg.getByLabel(/^E-mail/), "contato@amigofiel.exemplo.test", 25);
    await type(dlg.getByLabel("Telefone"), "(19) 3333-4455");
    await type(dlg.getByLabel("Cidade"), "Campinas");
    await type(dlg.getByLabel("UF"), "SP");
    await moveTo(dlg.getByLabel("% sobre mensalidades"));
    await pause(1200);
  });
  await scene("a_parceiro_ok", async () => {
    await click(dlg.getByRole("button", { name: "Cadastrar parceiro" }));
    await dlg.waitFor({ state: "hidden" });
    await pause(800);
    await moveTo(page.getByText("Pet Shop Amigo Fiel").first());
  });
  await scene("a_tags", async () => { await click(nav("Tags e estoque")); await pause(1800); });
  const makeBatch = async (label, dest) => {
    await click(page.getByRole("button", { name: "Gerar lote" }));
    await dlg.getByLabel("Quantidade").waitFor();
    await pause(400);
    await type(dlg.getByLabel("Identificação do lote"), label, 28);
    await type(dlg.getByLabel("Quantidade"), "20");
    await select(dlg.getByLabel("Destino"), dest);
    await click(dlg.getByRole("button", { name: "Gerar tags" }));
    await dlg.waitFor({ state: "hidden" });
    await pause(1200);
  };
  await scene("a_lote_central", () => makeBatch("Venda direta · dezembro 2026", "Estoque central"));
  await scene("a_lote_parceiro", () => makeBatch("Clínica Vida Animal · dezembro 2026", "Clínica Veterinária Vida Animal"));
  await scene("a_etiquetas", async () => { await moveTo(page.getByRole("link", { name: /Etiquetas/ }).first()); await pause(2500); });

  // códigos e PINs dos lotes recém-criados (no vídeo, vêm da etiqueta e do cartão da embalagem)
  const batches = (await (await page.request.get(BASE + "/api/admin/batches")).json()).items;
  const csvOf = async (label) => {
    const b = batches.find((x) => x.label === label);
    const txt = await (await page.request.get(`${BASE}/api/admin/batches/${b.id}/labels.csv`)).text();
    const [hdr, ...rows] = txt.trim().split(/\r?\n/).map((l) => l.split(","));
    return rows.map((r) => Object.fromEntries(hdr.map((h, i) => [h, r[i]])));
  };
  const direct = (await csvOf("Venda direta · dezembro 2026"))[0];
  const clinic = (await csvOf("Clínica Vida Animal · dezembro 2026"))[0];
  fs.writeFileSync(path.join(DIR, "tags-usadas.json"), JSON.stringify({ direct: direct.codigo, clinic: clinic.codigo }));

  // ------------------------------------------------------------ Parte 2 · Venda direta
  await title("Parte 2", "Venda direta ao cliente", "O cliente recebe a tag em casa e faz tudo pelo site");
  await scene("b_cap", async () => { await logout(); await goto("/cadastro"); });
  await untitle();
  await scene("b_cadastro", async () => { await pause(800); await moveTo(page.getByLabel("Nome completo")); });
  await scene("b_conta", async () => {
    await type(page.getByLabel("Nome completo"), "Camila Rocha");
    await type(page.getByLabel(/^E-mail/), "camila.rocha@exemplo.test", 25);
    await type(page.getByLabel("Celular"), "(11) 97777-1234");
    await type(page.getByLabel(/^Senha/), PASS, 25);
    await click(page.getByRole("checkbox").first());
  });
  await scene("b_boasvindas", async () => {
    await click(page.getByRole("button", { name: "Criar conta" }));
    await page.waitForURL(/\/app/);
    await pause(1800);
    await moveTo(page.getByRole("link", { name: /Cadastrar seu pet/ }).first()).catch(() => {});
  });
  await scene("b_basico", async () => {
    const l = page.getByRole("link", { name: /Cadastrar seu pet/ }).first();
    if (await l.count()) await click(l); else await goto("/app/animais/novo");
    await page.getByLabel("Nome do animal").waitFor();
    await type(page.getByLabel("Nome do animal"), "Pandora");
    await click(page.getByText("Gato", { exact: true }));
    await select(page.getByLabel("Sexo"), "Fêmea");
    await page.getByLabel("Data de nascimento").fill("2022-03-10");
    await pause(400);
  });
  const cont = () => click(page.getByRole("button", { name: /^(Continuar|Pular por enquanto|Continuar sem tag)/ }));
  await scene("b_foto", async () => {
    await cont();
    await moveTo(page.getByRole("button", { name: "Escolher foto" }));
    await page.locator('input[type="file"]').setInputFiles(path.join(DIR, "pandora.jpg"));
    await pause(1200);
  });
  await scene("b_tracos", async () => {
    await cont();
    await type(page.getByLabel("Raça"), "SRD");
    await select(page.getByLabel("Porte"), "Pequeno").catch(() => {});
    await type(page.getByLabel("Cor / pelagem"), "cinza");
    await type(page.getByLabel("Características físicas"), "olhos amarelos, coleira verde", 30);
    await type(page.getByLabel("Comportamento"), "tímida, se aproxima com petisco", 30);
  });
  await scene("b_contato", async () => {
    await cont();
    await type(page.getByLabel("Telefone (WhatsApp)"), "(11) 97777-1234");
    await type(page.getByLabel("Mensagem para quem encontrar"), "Estou perdida? Minha família quer me encontrar!", 26);
    await type(page.getByLabel("Informações de saúde"), "Castrada. Alérgica a dipirona.", 30);
    await click(page.getByText("Mostrar na página pública"));
  });
  await scene("b_tag", async () => {
    await cont();
    await type(page.getByLabel("Código da tag"), direct.codigo, 70);
    await type(page.getByLabel("PIN de ativação"), direct.pin_ativacao, 90);
  });
  await scene("b_confere", async () => { await cont(); await pause(1500); });
  await scene("b_pronto", async () => {
    await click(page.getByRole("button", { name: "Salvar cadastro" }));
    await pause(2500);
  });
  await scene("b_assinatura", async () => {
    await click(nav("Assinatura"));
    await pause(2000);
    await scrollBy(450, 8);
    const plan = page.getByRole("button", { name: /Assinar/ }).first();
    if (await plan.count()) await moveTo(plan);
    await pause(2500);
  });

  // celular de quem encontrou: página pública dentro de uma moldura de celular
  await page.evaluate(({ code }) => {
    document.body.innerHTML = `
      <div style="position:fixed;inset:0;display:flex;align-items:center;justify-content:center;gap:72px;background:#faf6f0;font-family:'Inter Variable','Segoe UI',sans-serif">
        <div style="max-width:420px;color:#172033">
          <div style="font-size:14px;letter-spacing:.12em;text-transform:uppercase;color:#a8361a;font-weight:600">Quem encontrou</div>
          <div style="font-size:40px;font-weight:700;letter-spacing:-.03em;line-height:1.1;margin-top:10px">Aproximou o celular da tag da Pandora</div>
          <div style="font-size:18px;color:#5c6475;margin-top:14px;line-height:1.5">Sem aplicativo e sem cadastro. A página abre direto no navegador do celular.</div>
        </div>
        <div style="width:392px;height:800px;border-radius:52px;background:#0b1424;padding:12px;box-shadow:0 30px 60px -20px rgba(20,35,60,.45)">
          <iframe src="/p/${code}?s=nfc" allow="geolocation" style="width:100%;height:100%;border:0;border-radius:42px;background:#fff"></iframe>
        </div>
      </div>`;
    window.__mount();
  }, { code: direct.codigo.replace("-", "") });
  const phone = page.frameLocator("iframe");
  await scene("b_achado", () => pause(1200));
  await scene("b_gps", async () => {
    await phone.getByText(/Localização enviada|localização foi enviada|enviada/i).first().waitFor({ timeout: 25000 }).catch(() => {});
    await pause(1500);
    const f = page.frames().find((x) => x.url().includes("/p/"));
    if (f) for (let i = 0; i < 6; i++) { await f.evaluate(() => scrollBy(0, 70)); await pause(120); }
    const wa = phone.getByRole("button", { name: /WhatsApp/ }).first();
    if (await wa.count()) await moveTo(wa);
    await pause(1500);
  });
  await scene("b_alerta", async () => {
    await goto("/app");
    await pause(1200);
    await click(nav("Localizações"));
    await pause(4000);
  });

  // ------------------------------------------------------------ Parte 3 · Clínica parceira
  await title("Parte 3", "Venda pela clínica parceira", "Atendimento no balcão, com estoque e comissão da clínica");
  await scene("c_cap", async () => { await logout(); await goto("/entrar"); });
  await untitle();
  await scene("c_login", () => login("equipe1@showcase.petgps.test"));
  await scene("c_resultados", async () => { await pause(1000); await scrollBy(560, 10); await pause(1200); await scrollBy(-560, 8); });
  await scene("c_estoque", async () => {
    await click(nav("Estoque de tags"));
    await pause(1200);
    await scrollBy(700, 12);
    await moveTo(page.getByText("Disponível").last());
    await pause(1200);
  });
  await scene("c_novo", async () => {
    await click(nav("Clientes e ativações"));
    await pause(900);
    await click(page.getByRole("button", { name: "Novo cliente" }).first());
    await type(dlg.getByLabel("Nome do tutor"), "Rafael Monteiro");
    await type(dlg.getByLabel(/^E-mail/), "rafael.monteiro@exemplo.test", 25);
    await type(dlg.getByLabel("Celular"), "(11) 96666-2020");
    await click(dlg.getByRole("checkbox"));
    await click(dlg.getByRole("button", { name: "Cadastrar e enviar convite" }));
    await page.waitForURL(/\/parceiro\/clientes\/.+/);
    await pause(1200);
  });
  await scene("c_animal", async () => {
    await click(page.getByRole("button", { name: "Cadastrar animal" }).first());
    await type(dlg.getByLabel("Nome do animal"), "Bento");
    await select(dlg.getByLabel("Sexo"), "Macho");
    await type(dlg.getByLabel("Raça"), "Golden Retriever", 30);
    await type(dlg.getByLabel(/Telefone de contato/), "(11) 96666-2020");
    await click(dlg.getByRole("button", { name: "Cadastrar animal" }));
    await dlg.waitFor({ state: "hidden" });
    await pause(1200);
  });
  await scene("c_ativar", async () => {
    await click(page.getByRole("button", { name: "Ativar tag" }).first());
    await type(dlg.getByLabel("Código da tag"), clinic.codigo, 70);
    await click(dlg.getByRole("button", { name: "Ativar identificação" }));
    await dlg.waitFor({ state: "hidden" });
  });
  await scene("c_ok", async () => { await moveTo(page.getByText("Identificação ativa").first()); await pause(1500); });
  await scene("c_vendas", async () => { await click(nav("Vendas e comissões")); await pause(1500); await scrollBy(500, 10); await pause(1200); });

  // ------------------------------------------------------------ Fechamento
  await logout();
  await scene("d_admin", async () => {
    await login("admin@demo.petgps.test");
    await click(nav("Comissões"));
    await pause(2500);
  });
  await title("PETGPS", "Identificação · Localização · Reencontro", "Admin · venda direta · clínica parceira");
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
