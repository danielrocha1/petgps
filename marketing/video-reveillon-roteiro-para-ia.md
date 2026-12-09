# PETGPS — "O primeiro abraço do ano"
### Filme de esperança de fim de ano (fogos de artifício e animais que fogem) — pacote completo para produzir em outra IA

Mesmo estilo do filme "Uma esperança no meio da tempestade": começa com medo, passa pela angústia, vira esperança quando alguém lê a tag e termina no reencontro.

---

## 1. Resumo

| Item | Valor |
|---|---|
| Título | O primeiro abraço do ano |
| Título alternativo | Depois dos fogos, o caminho de volta |
| Marca | PETGPS — Identificação · Localização · Reencontro |
| Duração | 75 segundos (aceitável: 60 a 75 s) |
| Formato principal | Vertical 9:16 (1080 × 1920) para Reels, TikTok, Status do WhatsApp |
| Formato secundário | Horizontal 16:9 (1920 × 1080) |
| Estilo | Animação 3D cinematográfica, estilo filme de animação familiar, mesmo visual do filme da tempestade |
| Idioma | Português do Brasil |
| Mensagem central | "Para nós, os fogos anunciam um novo começo. Para eles, podem ser o começo de um pesadelo." |
| Quando publicar | De meados de dezembro até 31/12 (prevenção) e de novo em 1º/01 (reencontros) |

**Conceito:** à meia-noite da virada, enquanto todos comemoram, o barulho dos fogos apavora o Coragem. Ele foge por um portão aberto e passa a noite perdido. Muitos animais somem nessa mesma noite. Na primeira manhã do ano, alguém o encontra, lê a tag PETGPS e a família recebe o aviso. O primeiro abraço do ano é o do reencontro.

**Arco emocional:** festa e alegria (contraste) → pânico dos fogos e fuga → noite de procura (muitos cartazes, muitos animais) → amanhecer silencioso, alguém encontra → a mensagem chega → reencontro ao nascer do sol → marca e dicas.

---

## 2. Regras do produto (obrigatórias)

1. **A tag NÃO tem GPS e NÃO rastreia o animal.** Nada de mapa seguindo o cachorro, satélite, sinal saindo da tag ou "localizando…" automático.
2. A tag é lida **por QR Code ou NFC** (aproximar o celular). Abre o **perfil público do animal** no navegador, sem aplicativo.
3. A localização enviada é **a do celular de quem encontrou**, e **só se essa pessoa permitir** no navegador.
4. Se ela não permitir, ainda vê o perfil e fala com a família (WhatsApp).
5. **Mesmo cachorro, mesma coleira e mesma tag em todas as cenas.**

Frase de apoio, se quiser deixar explícito na cena 3:
> "O PETGPS não rastreia o animal: quem encontrou decide se compartilha a própria localização."

---

## 3. Guia visual

### Personagens

**Coragem (o cachorro)** — cachorro de verdade, já cadastrado no PETGPS (é ele que aparece na página inicial do site). Use a mesma descrição em todos os prompts:
> Cachorro de porte médio, **pelagem preta brilhante**, **mancha branca no peito** em forma de faixa, **focinho e sobrancelhas grisalhos** (cachorro maduro), orelhas semi-caídas, olhos castanhos expressivos, olhar doce e um pouco desconfiado. Usa **coleira azul-marinho** com **uma tag redonda pêssego/laranja-clara** pendurada no centro.

Foto de referência: `petgps/frontend/src/assets/coragem.webp` (foto original no bucket R2, pasta `pets/`).
Obs.: na foto real ele está sem coleira; no filme ele usa sempre a coleira azul-marinho com a tag pêssego.

**Família (tutores)** — sugestão fixa:
> **Mãe**, uns 38 anos, pele morena clara, cabelo castanho ondulado na altura dos ombros, vestido branco de Réveillon.
> **Filha (Bia)**, uns 9 anos, cabelo cacheado com uma tiara dourada, vestido branco. É ela quem tem o laço mais forte com o Coragem.

**Quem encontra** — um gari na primeira manhã do ano, varrendo os restos da festa (realista e simbólico no Brasil):
> Homem de uns 50 anos, pele negra, bigode grisalho, **uniforme laranja de gari** com faixas refletivas, boné, vassoura grande. Gentil, fala baixo com o cachorro.

### A tag PETGPS
Disco redondo pequeno (≈ 3 cm), cor pêssego (#F99B68), na coleira azul-marinho, com um QR Code pequeno numa face. Visível sempre que o cachorro aparece de frente.

### Paleta
| Cor | Hex | Uso |
|---|---|---|
| Azul-marinho | #10233F | céu da noite, tela final |
| Laranja-pêssego | #F99B68 | tag, detalhes, amanhecer |
| Creme | #F7F3EC | luz do dia, fundos |
| Branco | #FFFFFF | roupas de Réveillon, textos |
| Dourado (só no filme) | #F2C14E | fogos, enfeites, luz do amanhecer |

Logo: **pino de localização azul (degradê) com uma pata azul-marinho dentro de um círculo branco** — `petgps/frontend/public/icon.svg`.

### Luz e clima
- Cena 1: interior quente da festa (dourado), depois clarões coloridos e frios dos fogos.
- Cena 2: noite com fumaça dos fogos, clarões vermelhos/verdes, ruas vazias, tons frios.
- Cena 3: madrugada azulada virando amanhecer, ruas com confete e restos de festa, silêncio.
- Cena 4: interior, luz do celular no rosto da mãe, que não dormiu.
- Cena 5: nascer do sol, luz dourada e pêssego, praia ou praça.
- Cena 6: fundo azul-marinho limpo com detalhes pêssego e dourado.

---

## 4. Roteiro cena a cena

### CENA 1 — A virada · 00:00–00:12 · Alegria que vira medo
- **Imagem:** casa cheia, família de branco, mesa de ceia, TV mostrando a contagem regressiva. O Coragem está deitado embaixo da mesa, orelhas para trás, desconfortável com o barulho.
- **Ação:** todos contam "3… 2… 1…". À meia-noite, o céu explode em fogos. O Coragem se assusta, treme, corre pela casa, sai pela porta da varanda e foge pelo **portão que alguém deixou aberto** para os convidados. Bia vê e corre atrás.
- **Falas:**
  - Todos (contagem, ao fundo): "Três… dois… um… Feliz Ano Novo!"
  - Bia (gritando, desesperada) — 00:08: "Coragem! Coragem, volta!"
- **Áudio:** música de festa abafada, contagem, estouros muito fortes e graves, latido assustado, portão batendo. A trilha corta para um acorde grave.
- **Ritmo:** cortes rápidos, câmera na altura do cachorro quando ele foge.

### CENA 2 — A noite mais longa · 00:12–00:26 · Medo e procura
- **Imagem (montagem):** o Coragem corre por ruas cheias de fumaça e clarões, se esconde embaixo de um carro estacionado, tremendo, com a tag aparecendo. Em paralelo: a mãe e a Bia procuram com a lanterna do celular, chamando. Um poste com **vários cartazes de "PROCURA-SE"** de cães e gatos diferentes — muitos animais sumiram naquela noite.
- **Narração (voz calma, emocionada):**
  - 00:12,5 — "Para nós, os fogos anunciam um novo começo."
  - 00:16,5 — "Para eles, podem ser o começo de um pesadelo."
  - 00:20,5 — "Em cada estouro, um coração dispara. E na primeira manhã do ano, muitas famílias acordam com um lugar vazio."
- **Áudio:** fogos ficando distantes, coração acelerado (sutil), piano contido em tom menor.
- **Ritmo:** montagem contemplativa, planos curtos e silenciosos.

### CENA 3 — A primeira manhã · 00:26–00:40 · A virada
- **Imagem:** amanhecer de 1º de janeiro. Rua silenciosa, confete, serpentina, garrafas e restos de fogos no chão. O gari varre a calçada e ouve um choramingo. Encontra o Coragem encolhido embaixo de um banco.
- **Ação:** o gari se agacha devagar, estende a mão, fala baixinho. O Coragem cheira, se acalma. O gari vê a tag, aproxima o celular (NFC) ou aponta para o QR Code. Abre a página do Coragem. Aparece o pedido do navegador para usar a localização; ele toca em **Permitir**. A tela confirma "Localização enviada!".
- **Fala do gari (baixinho):** "Calma, amigão… tá tudo bem. Vamos achar sua família."
- **Textos na tela:**
  - Legenda 00:31–00:33,5: "Leitura por NFC ou QR Code"
  - Pedido do navegador: "Permitir que o site da tag use a localização deste aparelho?" [Agora não] [Permitir]
  - Legenda 00:37,5–00:40: "Localização compartilhada mediante autorização."
- **Texto no celular (perfil público):**
  ```
  PETGPS · Perfil do animal
  Coragem
  Animal identificado. Entre em contato com a família.
  [Compartilhar minha localização]
  [Falar com a família no WhatsApp]
  ```
- **Telas reais de referência** (mesmo layout, trocando nome e foto): `petgps/tools/video/filme/shots/perfil-pedindo.png`, `perfil-localizacao.png`.
- **Áudio:** silêncio da manhã, passarinhos, vassoura no chão; a trilha muda para tom maior, suave e esperançosa.

### CENA 4 — A mensagem · 00:40–00:52 · Esperança
- **Imagem:** a mãe sentada na porta de casa, ainda de vestido branco, olheiras, segurando a coleira reserva / o brinquedo do Coragem. A Bia dorme encostada no ombro dela. O celular vibra e ilumina o rosto.
- **Ação:** ela lê, leva a mão à boca, os olhos se enchem de lágrimas. Acorda a Bia: "Acharam o Coragem!". As duas saem correndo.
- **Notificações na tela:**
  1. `PETGPS` — **Nova localização do Coragem** — "Alguém leu a tag do Coragem e compartilhou onde está."
  2. `WhatsApp · quem encontrou o Coragem` — "Bom dia e feliz Ano Novo! Encontrei seu cachorro na praça. Ele está assustado, mas está bem. Vi a identificação PETGPS na coleira."
- **Fala da mãe (emocionada, para a filha) — 00:48:** "Filha… acharam o Coragem!"
- **Áudio:** som de notificação; a música começa a crescer.

### CENA 5 — O primeiro abraço do ano · 00:52–01:04 · Reencontro
- **Imagem:** praça ao nascer do sol, luz dourada e pêssego, restos de confete brilhando no chão. O gari espera sentado no banco com o Coragem.
- **Ação:** a Bia chega correndo. O Coragem a reconhece, levanta as orelhas, abana o rabo e corre até ela. A Bia se ajoelha e abraça o Coragem demoradamente; a mãe abraça os dois. O gari sorri, tira o boné, e a mãe agradece com um aperto de mão. **Abraço longo, sem pressa.**
- **Narração:**
  - 00:55 — "Uma pequena identificação pode transformar o pior susto do ano…"
  - 00:59,5 — "…no primeiro abraço do ano."
- **Áudio:** música no ponto alto, latido feliz, risada da Bia.
- **Ritmo:** planos longos.

### CENA 6 — PETGPS · 01:04–01:15 · Marca, dicas e chamada
- **Imagem:** fundo azul-marinho com fogos dourados suaves e silenciosos ao fundo (sem estouro). Close da tag pêssego na coleira azul-marinho. Logo PETGPS.
- **Textos na tela (em sequência):**
  - "Neste fim de ano, proteja quem tem medo dos fogos."
  - Dicas:
    - Deixe seu pet em um cômodo fechado e seguro durante a queima de fogos.
    - Confira portões, janelas e varandas.
    - Mantenha a identificação na coleira.
  - Chamada: **"PETGPS: se ele se perder, alguém pode trazê-lo de volta."**
  - Assinatura: **PETGPS — Identificação. Localização. Reencontro.**
- **Áudio:** acordes finais suaves, sem estouros.
- **Tempo de leitura:** mínimo 4 s parado no logo + assinatura.

---

## 5. Narração e falas (para IA de voz)

Voz do narrador: adulta, pt-BR, calma, calorosa, levemente emocionada, ritmo lento. Sem tom de anúncio.

**Cena 1 — contagem (várias vozes, festa ao fundo):**
> Três… dois… um… Feliz Ano Novo!

**Cena 1 — Bia (criança, gritando, desesperada):**
> Coragem! Coragem, volta!

**Cena 2 — narrador:**
> Para nós, os fogos anunciam um novo começo.
> Para eles, podem ser o começo de um pesadelo.
> Em cada estouro, um coração dispara. E na primeira manhã do ano, muitas famílias acordam com um lugar vazio.

**Cena 3 — gari (homem maduro, voz baixa e gentil):**
> Calma, amigão… tá tudo bem. Vamos achar sua família.

**Cena 4 — mãe (emocionada, quase chorando):**
> Filha… acharam o Coragem!

**Cena 5 — narrador:**
> Uma pequena identificação pode transformar o pior susto do ano… no primeiro abraço do ano.

**Cena 6 — narrador (opcional):**
> Neste fim de ano, proteja quem tem medo dos fogos. PETGPS: identificação, localização, reencontro.

---

## 6. Trilha sonora

- Cena 1: música de festa animada e abafada (como vindo de outra sala) → corte seco no primeiro estouro → acorde grave de piano.
- Cena 2: piano em tom menor, contido; fogos distantes; batimento cardíaco sutil.
- Cena 3: silêncio, passarinhos; piano muda para tom maior, notas soltas e leves.
- Cena 4: cresce, com cordas suaves; som de notificação.
- Cena 5: ápice emocional, piano + cordas, melodia aberta.
- Cena 6: resolução suave, sininhos discretos (clima de Ano Novo), sem estouros.

Prompt para IA de música (Suno, Udio):
> Emotional cinematic piano and strings score, 75 seconds. Opens with muffled festive party music that cuts abruptly into a deep, tense piano chord; then a sad, restrained minor-key piano with distant fireworks and a subtle heartbeat; at 26 seconds it turns into a quiet hopeful major-key melody with morning birds; builds with soft strings to a warm heartfelt climax around 55 seconds; ends gently with delicate chimes. No vocals. Family animated film style.

**Cuidado com o áudio:** evite estouros muito altos e agudos na mixagem final — muita gente assiste com o pet por perto. Use estouros graves e abafados, mais sentidos do que ouvidos.

---

## 7. Prompts prontos por cena (IA de vídeo)

Gere cada trecho separado (5–10 s), mantendo os mesmos blocos de estilo e personagens.

**Bloco de estilo (início de todos):**
> 3D animated cinematic film, Pixar-like family animation style, expressive characters, detailed environments, soft global illumination, shallow depth of field, vertical 9:16 composition.

**Bloco de personagens:**
> CORAGEM: medium-sized dog with glossy black fur, a white stripe on his chest, grey muzzle and grey eyebrows (mature dog), semi-floppy ears, warm brown expressive eyes, wearing a navy blue collar with a small round peach-colored tag (with a tiny QR code) hanging at the center.
> MOTHER: woman around 38, light brown skin, shoulder-length wavy brown hair, white New Year's Eve dress.
> BIA: girl around 9, curly hair with a golden headband, white dress.
> STREET SWEEPER: Black man around 50, grey mustache, orange street-sweeper uniform with reflective stripes, cap, large broom, gentle.

**Negativo:**
> no GPS tracker device, no satellite, no live tracking map following the dog, no glowing signal from the tag, tag always the same peach color and round shape, no distorted text, no extra limbs, no injured animals, no gore.

**Cena 1a (0–6 s):**
> [estilo] Warm cozy living room on New Year's Eve, family in white clothes around a festive dinner table, golden decorations, TV showing a countdown. CORAGEM lies under the table with ears flattened, uneasy. Everyone counts down and cheers.

**Cena 1b (6–12 s):**
> [estilo] At midnight the sky outside explodes with colorful fireworks through the windows. CORAGEM panics, runs through the house, out the balcony door and through an open front gate into the street. BIA runs after him shouting. Fast cuts, low camera at dog height, flashes of red and green light.

**Cena 2a (12–19 s):**
> [estilo] Night street full of firework smoke and colorful flashes. CORAGEM runs scared, then hides under a parked car, trembling, the peach tag visible on his collar. Cold tones, quiet, melancholic.

**Cena 2b (19–26 s):**
> [estilo] MOTHER and BIA searching empty streets at night with a phone flashlight, calling out. A lamp post covered with many "PROCURA-SE" lost pet posters of different dogs and cats. Distant fireworks in the sky. Sad, slow camera.

**Cena 3a (26–33 s):**
> [estilo] Dawn on January 1st, silent street covered with confetti, streamers and firework debris. STREET SWEEPER sweeping hears a whimper and finds CORAGEM curled up under a park bench. He crouches slowly and offers his hand; CORAGEM sniffs and calms down. Soft blue-to-peach dawn light.

**Cena 3b (33–40 s):**
> [estilo] Close-up of the round peach tag on the navy collar. STREET SWEEPER brings his smartphone close to the tag. Over-the-shoulder shot of the phone: a simple pet profile web page opens; a browser pop-up asks to allow location, his thumb taps "Allow", a green confirmation appears. Morning birds, warm light rising.
(Na edição, substitua a tela pela captura real do perfil, trocando para "Coragem" e a foto dele.)

**Cena 4 (40–52 s):**
> [estilo] Early morning, MOTHER sitting on her front doorstep still in her white dress, tired eyes, holding a dog toy, BIA asleep on her shoulder. Her phone lights up her face with a notification. She covers her mouth, eyes fill with tears, wakes BIA, and both run out. Warm phone glow, soft morning light.
(Na edição, inserir o celular com as duas notificações da Cena 4.)

**Cena 5 (52–64 s):**
> [estilo] Sunrise in a small town square, golden and peach light, confetti sparkling on the ground. STREET SWEEPER sits on a bench with CORAGEM. BIA arrives running; CORAGEM recognizes her, ears up, tail wagging, runs to her. BIA kneels and hugs him for a long heartfelt moment; MOTHER hugs them both. STREET SWEEPER smiles and tips his cap; MOTHER shakes his hand thankfully. Slow gentle camera.

**Cena 6 (64–75 s):**
> Clean motion graphics on a navy blue (#10233F) background with soft, silent golden fireworks bokeh in the distance and peach (#F99B68) accents. Close-up of the round peach tag on a navy collar, then the PETGPS logo (blue location pin with a paw inside a white circle). Empty space for text. Elegant and calm.
(Textos e dicas da Cena 6 entram na edição, não na IA.)

**Para 16:9:** troque "vertical 9:16 composition" por "horizontal 16:9 widescreen composition".

---

## 8. Legendas (SRT)

```
1
00:00:03,000 --> 00:00:06,000
Três… dois… um… Feliz Ano Novo!

2
00:00:08,000 --> 00:00:11,500
Bia: Coragem! Coragem, volta!

3
00:00:12,500 --> 00:00:16,300
Para nós, os fogos anunciam um novo começo.

4
00:00:16,500 --> 00:00:20,300
Para eles, podem ser o começo de um pesadelo.

5
00:00:20,500 --> 00:00:26,000
Em cada estouro, um coração dispara. E na primeira manhã do ano, muitas famílias acordam com um lugar vazio.

6
00:00:28,000 --> 00:00:30,800
Gari: Calma, amigão… tá tudo bem. Vamos achar sua família.

7
00:00:31,000 --> 00:00:33,500
Leitura por NFC ou QR Code

8
00:00:37,500 --> 00:00:40,000
Localização compartilhada mediante autorização.

9
00:00:48,000 --> 00:00:51,000
Mãe: Filha… acharam o Coragem!

10
00:00:55,000 --> 00:00:59,300
Uma pequena identificação pode transformar o pior susto do ano…

11
00:00:59,500 --> 00:01:04,000
…no primeiro abraço do ano.
```

---

## 9. Texto para a legenda do post (Instagram / TikTok)

> Para nós, os fogos são festa. Para muitos cães e gatos, são pânico — e todo fim de ano tem animal que foge assustado. 🎆🐾
> Neste Réveillon: deixe seu pet num cômodo fechado e seguro, confira portões e janelas e mantenha a identificação na coleira.
> Com a tag PETGPS, quem encontrar seu pet lê o QR Code ou aproxima o celular, vê o perfil dele e fala direto com você. 💙
> #PETGPS #Réveillon #FogosDeArtifício #PetPerdido #CuidadoAnimal #ReencontroPet

(Fale com a PETGPS no WhatsApp: (21) 98862-8452)

---

## 10. Checklist antes de finalizar

- [ ] O Coragem é o mesmo em todas as cenas (preto, peito branco, focinho grisalho) e a tag pêssego não muda.
- [ ] A leitura aparece como QR Code ou NFC; nada de rastreamento automático.
- [ ] A permissão de localização aparece e é compreensível.
- [ ] A mensagem deixa claro que alguém encontrou o cachorro.
- [ ] Os estouros não ficam altos demais na mixagem.
- [ ] Nenhum animal aparece ferido; o tom é de cuidado, não de choque.
- [ ] As dicas de prevenção aparecem na tela final.
- [ ] Logo, cores e nome PETGPS consistentes; tela final com tempo para ler.

---

## 11. Arquivos de referência

| Arquivo | O que é |
|---|---|
| `E:\petgps\petgps\frontend\src\assets\coragem.webp` | Foto do Coragem (referência do personagem) |
| `E:\petgps\petgps\marketing\video-roteiro-para-ia.md` | Pacote do filme anterior (tempestade), mesmo estilo |
| `E:\petgps\petgps\tools\video\filme\petgps-filme.mp4` | Animação anterior, para referência de ritmo e estilo |
| `E:\petgps\petgps\tools\video\filme\shots\` | Telas reais do app (perfil, pedido de localização, localização enviada, notificações) |
| `E:\petgps\petgps\frontend\public\icon.svg` | Logo atual (pino azul com pata) |

**Mensagem final:**
PETGPS — Identificação. Localização. Reencontro.
Neste fim de ano, proteja quem tem medo dos fogos.
