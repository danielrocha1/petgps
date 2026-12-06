# Vídeos tutoriais

Roteiros que gravaram os vídeos do PETGPS: o sistema rodando de verdade, com narração (voz do Windows) e legendas.

- `record.mjs` + `narracao.json`: tutorial completo (admin, venda direta, clínica parceira).
- `venda/record.mjs` + `venda/narracao.json`: venda direta pelo painel admin.
- `flyer.mjs`: gera o PDF A6 dos flyers de `../../marketing/` (`node flyer.mjs <html> <pdf> <png>`). Para gráfica, acrescente `--sangria=3`: o PDF sai com 111 × 154 mm (3 mm de sangria em cada lado), TrimBox/BleedBox marcando o corte e sem marcas de corte.

## Como regravar

1. Instale as dependências aqui: `npm install` (Playwright e ffmpeg). Precisa do Microsoft Edge instalado.
2. Restaure o banco de demonstração para o estado antes do vídeo, senão os cadastros do roteiro já vão existir:
   `pg_restore -h localhost -p 55432 -U postgres -d petgps_dev --clean --if-exists ../../../dev-data/petgps_dev.before-venda.dump`
3. **Reinicie a API depois de restaurar o banco** (senão ela erra com "plano em cache").
4. Suba a API (`:8080`) e o frontend (`:5173`).
5. Gere a narração: `powershell -File tts.ps1 -Json narracao.json -OutDir audio` (na pasta `venda/`, use os arquivos de lá).
6. Grave: `node record.mjs` (cria `raw/*.webm` e `timeline.json`).
7. Confira um quadro por cena: `node check.mjs` (gera `sheet-*.png`).
8. Monte o MP4: `node assemble.mjs saida.mp4`.

O roteiro `venda/` usa o caminho do `psql` e um código de tag do estoque central fixos no topo do `record.mjs`; ajuste antes de gravar.
Ele também usa um `mailrender.exe` para desenhar o e-mail de convite. Esse executável era temporário e não foi salvo. Para gerá-lo, crie um `main.go` em `backend/` que chama `notify.Render`.
