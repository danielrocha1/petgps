# PETGPS — "Uma esperança no meio da tempestade"
### Pacote completo do filme para produzir em outra IA (vídeo, imagem e voz)

Este documento reúne **o roteiro original**, **o que foi feito na animação atual** (tempos, falas, legendas e telas) e **prompts prontos** para gerar o filme em ferramentas de IA de vídeo, imagem e narração (ex.: Veo, Kling, Runway, Sora, Midjourney, ElevenLabs).

---

## 1. Resumo do filme

| Item | Valor |
|---|---|
| Título | Uma esperança no meio da tempestade |
| Marca | PETGPS — Identificação · Localização · Reencontro |
| Duração | 75 segundos (aceitável: 60 a 75 s) |
| Formato principal | Vertical 9:16 (1080 × 1920) para Reels, TikTok e WhatsApp |
| Formato secundário | Horizontal 16:9 (1920 × 1080) para site, apresentações e telas |
| Estilo pedido no roteiro | Animação 3D cinematográfica, personagens expressivos, ambientes detalhados (estilo filme de animação familiar) |
| Idioma | Português do Brasil |
| Mensagem central | "Uma pequena identificação pode fazer uma enorme diferença." |

**Conceito:** uma história curta sobre o medo de perder um animal querido, a angústia da espera e a esperança que surge quando alguém encontra a identificação PETGPS na coleira. O produto aparece como a ponte entre quem encontrou o animal e a família que procura por ele.

**Arco emocional:** tensão e vulnerabilidade (noite, chuva) → passagem dos dias (silêncio, saudade) → virada (alguém lê a tag) → esperança (a mensagem chega) → reencontro (luz quente, abraço) → marca.

---

## 2. Regras do produto (obrigatórias — não podem ser violadas)

1. **A tag NÃO tem GPS e NÃO rastreia o animal.** Nunca mostrar mapa seguindo o cachorro em tempo real, satélite, "localizando…" automático ou sinal saindo da tag.
2. A tag é lida **por QR Code ou NFC** (aproximar o celular). Isso abre o **perfil público do animal** no navegador, sem aplicativo.
3. A localização compartilhada é **a do celular de quem encontrou**, e **só se essa pessoa autorizar** no navegador (aparece o pedido "Permitir").
4. Se a pessoa não autorizar, ela ainda vê o perfil e pode falar com a família.
5. A família recebe um aviso e conversa com quem encontrou (WhatsApp / mensagem).
6. **Mesmo cachorro, mesma coleira e mesma tag em todas as cenas.** Não mudar cor, formato nem posição da tag.

Frase de apoio para usar no vídeo, se quiser deixar explícito:
> "O PETGPS não rastreia o animal: quem encontrou decide se compartilha a própria localização."

---

## 3. Bíblia visual (para manter consistência entre cenas)

### Personagens

**Rex (o cachorro)** — use sempre a mesma descrição em todos os prompts:
> Cachorro de porte médio, amigável, pelagem creme/off-white, **mancha marrom-escura em volta do olho direito dele** (à esquerda de quem olha a foto), **orelhas caídas marrom-escuras**, focinho claro, olhos escuros e expressivos, **coleira azul-marinho** com **uma tag redonda pêssego/laranja-clara** pendurada no centro.

Imagem de referência do Rex (foto usada no perfil do app):
`E:\petgps\dev-data\uploads\pets\f1d9391b-abea-465a-8bed-0c009d58ba7f\retrato-576207.jpg`
(cópia reduzida: `petgps/tools/video/filme/shots/retrato.webp`)

**Tutor (dono do Rex)** — pessoa comum, adulta, muito ligada ao cachorro; é a expressão dele que conduz a emoção. Sugestão fixa para todos os prompts:
> Homem de uns 30 anos, pele morena, cabelo escuro curto, barba curta, jaqueta azul-marinho com capuz, calça jeans, tênis.
(Pode trocar por outra pessoa, mas **mantenha a mesma descrição em todas as cenas**.)

**Pessoa que encontra** — gentil, aproxima-se devagar para não assustar o animal, usa o celular para ler a tag. Sugestão fixa:
> Mulher de uns 25 anos, cabelo cacheado preso, capa de chuva amarela-mostarda, guarda-chuva transparente, mochila.

### A tag PETGPS
Disco redondo pequeno (≈ 3 cm), cor pêssego (#F99B68), pendurado na coleira azul-marinho, com um QR Code pequeno impresso numa face. Sempre visível nos planos em que o cachorro aparece de frente.

### Paleta da marca (do roteiro)
| Cor | Hex |
|---|---|
| Azul-marinho | #10233F |
| Laranja-pêssego | #F99B68 |
| Creme | #F7F3EC |
| Branco | #FFFFFF |

Logo atual do PETGPS: **pino de localização azul (degradê) com uma pata azul-marinho dentro de um círculo branco**. Arquivo vetorial: `petgps/frontend/public/icon.svg` (PNG grande: `petgps/frontend/public/icon-512.png`). Use esse logo na tela final.

### Luz e clima por cena
- Cenas 1–2: noite/dia nublado, chuva, tons frios (azul, cinza), câmera mais inquieta.
- Cena 3: chuva diminuindo, primeiros tons quentes.
- Cena 4: interior, luz do celular iluminando o rosto.
- Cena 5: depois da chuva, sol aparecendo, luz dourada, movimentos suaves.
- Cena 6: fundo azul-marinho limpo com detalhes pêssego.

---

## 4. Roteiro cena a cena (com o que entrou na animação atual)

Os tempos abaixo são os da animação já produzida (75 s). Legendas e narração estão exatamente como no vídeo.

### CENA 1 — A noite da tempestade · 00:00–00:12 · Medo e tensão
- **Imagem:** noite escura, chuva forte, trovões e relâmpagos iluminando uma rua da cidade com postes. O tutor passeia com o Rex (coleira + tag visíveis), segurando um guarda-chuva.
- **Ação:** um trovão muito forte assusta o Rex. Ele se solta e sai correndo. O tutor corre atrás, mas o cachorro some na escuridão.
- **Fala (tutor, gritando):** "Rex! Rex! Volta aqui!" — legenda de 00:06,2 a 00:10.
- **Áudio:** chuva intensa, trovão, passos apressados, latidos distantes. Trilha começa dramática (acordes graves de piano).
- **Ritmo:** cortes rápidos.

### CENA 2 — Dias de angústia · 00:12–00:28 · Emoção e passagem do tempo
- **Imagem (montagem):** o Rex se abriga sob a marquise de uma loja, caminha por ruas molhadas, cansado e com medo. Em paralelo: o tutor cola cartazes de "PROCURA-SE" com a foto do Rex, olha o celular várias vezes, encara a caminha vazia em casa, janela com chuva escorrendo. Passagem do tempo marcada por luz, calendário ou clima.
- **Narração (voz calma, emocionada):**
  - 00:12,4 — "Os minutos viram horas."
  - 00:16,2 — "As horas viram dias."
  - 00:19,6 — "Enquanto um procura por abrigo, o outro procura por uma esperança."
  - 00:24,3 — "Porque quem ama um animal sabe:"
  - 00:26,7 — "ele não é apenas um pet. É parte da família."
- **Áudio:** música emocional contida (piano em arpejos), chuva mais distante, pausas que valorizem a solidão.
- **Ritmo:** montagem contemplativa.

### CENA 3 — Uma pequena esperança · 00:28–00:42 · A virada
- **Imagem:** a pessoa que encontra caminha e vê o Rex abrigado da chuva. Aproxima-se devagar, se agacha, percebe a tag na coleira e pega o celular.
- **Ação:** close na tag. Ela aproxima o celular (NFC) ou aponta para o QR Code. A página do Rex abre no celular. Aparece o pedido do navegador para usar a localização; ela toca em **Permitir**. A tela mostra "Localização enviada!" e as opções de contato.
- **Textos na tela:**
  - Legenda 00:33,2–00:35,6: "Leitura por NFC ou QR Code"
  - Pedido do navegador: "Permitir que o site da tag use a localização deste aparelho?" [Agora não] [Permitir]
  - Legenda 00:39,8–00:42: "Localização compartilhada mediante autorização."
  - Nota pequena: "O PETGPS não rastreia o animal: quem encontrou decide se compartilha a própria localização."
- **Texto sugerido no celular (do roteiro original):**
  ```
  PETGPS · Perfil do animal
  Rex
  Animal identificado. Entre em contato com a família.
  [Compartilhar minha localização]
  Localização compartilhada mediante autorização.
  ```
- **Telas reais do app para usar como referência/inserção** (em `petgps/tools/video/filme/shots/`):
  - `perfil-pedindo.png` — perfil do Rex aberto pela tag, buscando a localização (antes de permitir)
  - `perfil-localizacao.png` — "Localização enviada!"
  - `perfil-sem-permissao.png` — se a pessoa não permitir
  - `perfil.png` — perfil completo
- **Áudio:** a trilha muda gradualmente; a chuva perde força; surge uma melodia suave e esperançosa (piano mais agudo).

### CENA 4 — A mensagem que muda tudo · 00:42–00:55 · Esperança
- **Imagem:** o tutor em casa, preocupado, sentado no sofá. O celular vibra e a tela ilumina o rosto dele.
- **Ação:** chegam dois avisos. Ele fica imóvel por um instante, os olhos se enchem de lágrimas; depois pega as chaves e sai apressado.
- **Notificações na tela do celular:**
  1. `PETGPS · E-mail` — **Nova localização do Rex** — "Alguém leu a tag do Rex e compartilhou onde está."
  2. `Nova mensagem · quem encontrou o Rex` — "Olá! Encontrei seu cachorro! Ele está comigo e está bem. Encontrei a identificação PETGPS na coleira."
- **Telas reais de referência:** `tutor-notificacoes.png`, `tutor-leituras.png`, `tutor-mapa.png` (mapa com o ponto onde a tag foi lida — é a posição de quem encontrou, não um rastreio).
- **Áudio:** som de notificação; a música começa a crescer.

### CENA 5 — De volta para casa · 00:55–01:05 · Reencontro
- **Imagem:** a pessoa que encontrou espera com o Rex em um lugar seguro (porta de uma loja, praça). A chuva já passou, o sol aparece, chão ainda molhado refletindo a luz dourada.
- **Ação:** o tutor chega. O Rex reconhece o dono, abana o rabo, corre e pula nele. O tutor se ajoelha e abraça o cachorro. **Abraço demorado e verdadeiro**, sem pressa de cortar. A pessoa que encontrou sorri ao fundo.
- **Narração:**
  - 00:57,6 — "Uma pequena identificação pode fazer uma enorme diferença."
  - 01:02 — "Porque todo animal merece encontrar o caminho de volta para casa."
- **Áudio:** música no ponto alto (piano + melodia), sons suaves do cachorro.
- **Ritmo:** planos longos.

### CENA 6 — Apresentação PETGPS · 01:05–01:15 · Marca e chamada final
- **Imagem:** transição para fundo azul-marinho com detalhes pêssego. Logo PETGPS e imagem limpa da tag na coleira.
- **Textos na tela (em sequência):**
  - "Seu pet não fala. Mas sua coleira pode ajudar a encontrá-lo."
  - Benefícios:
    - Identificação por NFC e QR Code
    - Perfil do animal acessível pelo celular
    - Localização compartilhada com autorização
    - Contato direto com a família
  - Chamada: **"Proteja quem faz parte da sua família."**
  - Assinatura: **PETGPS — Identificação. Localização. Reencontro.**
- **Áudio:** acordes finais suaves, resolução.
- **Importante:** deixar a tela final tempo suficiente para ler (mínimo 4 s parada no logo + assinatura).

---

## 5. Texto da narração (para gerar a voz numa IA de voz)

Voz sugerida: feminina ou masculina adulta, pt-BR, calma, calorosa, levemente emocionada, ritmo lento. Sem tom de locutor de anúncio.

**Fala do tutor (cena 1, gritando na chuva, voz masculina aflita):**
> Rex! Rex! Volta aqui!

**Narração cena 2:**
> Os minutos viram horas.
> As horas viram dias.
> Enquanto um procura por abrigo, o outro procura por uma esperança.
> Porque quem ama um animal sabe: ele não é apenas um pet. É parte da família.

**Narração cena 5:**
> Uma pequena identificação pode fazer uma enorme diferença.
> Porque todo animal merece encontrar o caminho de volta para casa.

**Opcional, cena 6 (locução final):**
> Proteja quem faz parte da sua família. PETGPS: identificação, localização, reencontro.

---

## 6. Trilha sonora (direção)

- Piano emocional, em lá menor no início (acordes Am – F – Am – E), tensão com trovões.
- Cena 2: arpejos contidos (Am – F – C – G).
- Cena 3: muda para maior, mais aguda e leve (C – G – Am – F).
- Cena 4: cresce (F – G – Am – F – G) + som de notificação.
- Cena 5: ápice com melodia por cima (F – G – C – Am – F).
- Cena 6: resolução suave (F – G – C).
- Efeitos: chuva (forte → distante → some), trovões nas cenas 1–2, latidos, passos na água, notificação de celular, rabo batendo/latido feliz no reencontro.

Prompt para IA de música (ex.: Suno, Udio):
> Emotional cinematic solo piano score, 75 seconds, starts dark and tense in A minor with distant thunder and rain ambience, becomes a soft contemplative arpeggio, then gradually shifts to a hopeful major key, builds to a warm, heartfelt climax around 55 seconds, ends with a gentle resolving chord. No vocals. Family animated film style.

---

## 7. Prompts prontos por cena (IA de vídeo)

Use o mesmo bloco de **estilo** e de **personagens** em todos os prompts para manter consistência. Gere cada cena separada (5–10 s por clipe) e monte no editor.

**Bloco de estilo (cole no início de todos):**
> 3D animated cinematic film, Pixar-like family animation style, expressive characters, detailed environments, soft global illumination, shallow depth of field, vertical 9:16 composition.

**Bloco de personagens (cole quando aparecerem):**
> REX: medium-sized friendly dog, cream/off-white fur, dark brown patch around his right eye (viewer's left), dark brown floppy ears, light muzzle, big dark expressive eyes, navy blue collar with a small round peach-colored tag (with a tiny QR code) hanging at the center.
> TUTOR: man around 30, brown skin, short dark hair, short beard, navy hooded jacket, jeans, sneakers.
> FINDER: woman around 25, curly hair tied up, mustard-yellow raincoat, clear umbrella, backpack.

**Negativo (use em todas, se a ferramenta aceitar):**
> no GPS tracker device, no satellite, no live tracking map following the dog, no glowing signal from the tag, no text distortions, no extra limbs, tag must stay the same color and shape, no brand logos other than PETGPS.

**Cena 1a (0–6 s):**
> [estilo] Dark rainy night in a city street with streetlights, heavy rain, lightning flashes. TUTOR walks REX on a leash under an umbrella. A huge thunderclap; REX flinches in fear, pulls out of the collar leash and runs away into the darkness. Restless handheld camera, cold blue tones.

**Cena 1b (6–12 s):**
> [estilo] TUTOR running in the rain, umbrella dropped, shouting desperately, looking around the empty wet street, REX disappeared. Lightning, cold blue light, puddles splashing.

**Cena 2a (12–20 s):**
> [estilo] Montage: REX shivering under a shop awning at night, rain falling; then REX walking alone on wet empty streets at dawn, tired and scared, collar and peach tag visible. Melancholic, quiet, slow camera.

**Cena 2b (20–28 s):**
> [estilo] Montage: TUTOR taping "PROCURA-SE" posters with REX's photo on poles; TUTOR checking his phone repeatedly; TUTOR at home looking at an empty dog bed by a window with rain running down the glass. Time passing shown by changing light. Grey, soft, sad.

**Cena 3a (28–35 s):**
> [estilo] Daytime light rain fading. FINDER walking finds REX sheltered in a doorway. She crouches slowly and offers her hand gently. Close-up of the peach round tag on the navy collar. She brings her smartphone close to the tag.

**Cena 3b (35–42 s):**
> [estilo] Over-the-shoulder shot of FINDER's phone: a simple pet profile web page with REX's photo opens. A browser pop-up asks to allow location; her thumb taps "Allow". The screen shows a green confirmation. Warmer light starting to appear, rain stopping.
(Substitua o conteúdo da tela pelas imagens reais `perfil-pedindo.png` → `perfil-localizacao.png` na edição.)

**Cena 4 (42–55 s):**
> [estilo] Indoor evening, TUTOR sitting on a sofa, worried. His phone lights up his face with a notification. He freezes, eyes filling with tears, hand over mouth. Then he grabs his keys and rushes out the door. Warm phone glow on his face.
(Na edição, inserir o celular com as notificações da Cena 4.)

**Cena 5 (55–65 s):**
> [estilo] After the rain, golden sunset light, wet street reflecting the sun. FINDER waits with REX outside a small shop. TUTOR arrives running; REX recognizes him, wags his tail, runs and jumps into his arms. TUTOR kneels and hugs REX for a long, heartfelt moment. FINDER smiles in the background. Slow, gentle camera, warm tones.

**Cena 6 (65–75 s):**
> Clean motion graphics on a navy blue (#10233F) background with peach (#F99B68) accents. A close-up of the peach round tag on a navy collar, then the PETGPS logo (blue location pin with a paw inside a white circle). Space for text. Elegant, minimal.
(Os textos da Cena 6 devem ser colocados na edição, não gerados pela IA, para não sair com letras erradas.)

### Para o formato 16:9
Troque "vertical 9:16 composition" por "horizontal 16:9 widescreen composition" e reposicione os textos na edição.

---

## 8. Legendas (arquivo SRT pronto)

```
1
00:00:06,200 --> 00:00:10,000
Tutor: Rex! Rex! Volta aqui!

2
00:00:12,400 --> 00:00:15,800
Os minutos viram horas.

3
00:00:16,200 --> 00:00:19,500
As horas viram dias.

4
00:00:19,600 --> 00:00:24,200
Enquanto um procura por abrigo, o outro procura por uma esperança.

5
00:00:24,300 --> 00:00:26,700
Porque quem ama um animal sabe:

6
00:00:26,700 --> 00:00:30,600
ele não é apenas um pet. É parte da família.

7
00:00:33,200 --> 00:00:35,600
Leitura por NFC ou QR Code

8
00:00:39,800 --> 00:00:42,000
Localização compartilhada mediante autorização.

9
00:00:57,600 --> 00:01:02,000
Uma pequena identificação pode fazer uma enorme diferença.

10
00:01:02,000 --> 00:01:06,600
Porque todo animal merece encontrar o caminho de volta para casa.
```

---

## 9. Checklist antes de finalizar (do roteiro)

- [ ] O mesmo cachorro e a mesma tag aparecem em todas as cenas.
- [ ] A leitura é mostrada como QR Code ou NFC, sem sugerir rastreamento automático.
- [ ] A autorização de localização é visível e compreensível.
- [ ] A mensagem de contato deixa claro que alguém encontrou o cachorro.
- [ ] O reencontro é emocional, mas natural e crível.
- [ ] O logo, as cores e o nome PETGPS estão consistentes.
- [ ] A tela final tem tempo suficiente para o público ler a marca e a chamada.

---

## 10. Arquivos de referência

| Arquivo | O que é |
|---|---|
| `C:\Users\Admin\Downloads\roteiro_animacao_petgps.pdf` | Roteiro original enviado |
| `E:\petgps\petgps\tools\video\filme\petgps-filme.mp4` | Animação atual (75 s, 9:16) |
| `E:\petgps\petgps\tools\video\filme\filme.src.html` | Código da animação (desenho, tempos, legendas, trilha) |
| `E:\petgps\petgps\tools\video\filme\shots\` | Telas reais do app (perfil do Rex, pedido de localização, localização enviada, notificações, mapa) e foto do Rex |
| `E:\petgps\petgps\frontend\public\icon.svg` | Logo atual (pino azul com pata) |

**Mensagem final do filme:**
PETGPS — Identificação. Localização. Reencontro.
Cuidando de quem faz parte da sua família.
