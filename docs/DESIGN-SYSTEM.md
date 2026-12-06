# PETGPS Design System

Código em `frontend/src/ds/`, com importação única: `import { Button, DataTable, … } from "../ds"`. Tokens em `frontend/src/index.css`.

## Direção criativa

Paleta **"Reencontro"**: a marca deve transmitir **confiança e calor**. O navy (#14233C) dá confiança e é a cor das ações principais e do menu lateral. O coral (#C4462A) é a cor da ação emocional, como compartilhar a localização, criar conta ou destacar um ponto (branco sobre coral: 4,9:1, AA). O pêssego (#FFB48A) é o acento suave e a cor primária no tema escuro. A areia (#FAF6F0) é o fundo acolhedor. Verde fica reservado ao estado "sucesso" e vermelho a "perigo/perdido", para que a cor de marca nunca se confunda com status.

Os quatro ambientes compartilham tokens, tipografia e componentes. Muda só o tom:

- **Página pública:** emocional e direta, alvos de toque grandes, sempre em tema claro.
- **Tutor:** acolhedor, com fotos e navegação inferior no mobile.
- **Parceiro:** orientado a vendas, ativações e estoque.
- **Master:** denso e preciso, com dados e hierarquia entre indicadores.

## Tokens (claro e escuro)

Os componentes usam apenas nomes semânticos (`bg-surface`, `text-fg-2`, `border-line`, `bg-primary`…). **Nenhum hexadecimal fora de `index.css`**, e isso é verificado no build de revisão.

| Token | Uso |
|---|---|
| `bg`, `surface`, `surface-2`, `sunken`, `elevated` | fundo da página, cartões, cabeçalhos de tabela, trilhas, menus/modais |
| `line`, `line-strong` | bordas |
| `fg`, `fg-2`, `fg-3` | texto primário, secundário e discreto (todos ≥ 4,5:1 sobre `bg` e `surface`) |
| `primary` / `on-primary` | ação principal (navy no claro, pêssego no escuro) |
| `secondary` / `on-secondary` | ação de destaque / emocional (coral) |
| `accent`, `accent-soft`, `on-accent-soft` | destaques e ícones |
| `success`, `warning`, `danger`, `info` (+ `-soft`) | estados |
| `focus` | anel de foco |
| `chart-1…5`, `chart-grid` | paleta de dados |
| `sidebar-*` | navegação lateral |

O tema escuro é ligado por `data-theme="dark"` no `<html>`, pelo menu da conta, e fica salvo no navegador. A página pública volta sempre ao tema claro.

## Escalas

- **Tipografia:** Inter Variable, hospedada no próprio site (sem Google Fonts, por LGPD e desempenho). Utilitários `type-display`, `type-h1…h4`, `type-body-lg`, `type-body`, `type-body-sm`, `type-caption`, `type-label` e `type-metric` (números tabulares).
- **Espaçamento:** múltiplos de 4px (escala do Tailwind).
- **Raios:** `xs 6`, `sm 8`, `md 10`, `lg 14`, `xl 18`, `2xl 24`. Cartões usam 2xl, campos e botões usam lg.
- **Elevação:** `shadow-xs` (cartões), `sm`, `md` (hover/destaque), `lg` (modais, menus, toasts).
- **Movimento:** `animate-fade-in`, `rise`, `slide-in-*`, `pop` e `shimmer` (skeleton), entre 160 e 260ms com curva *ease-out-quint*. Tudo é desligado com `prefers-reduced-motion`.

## Componentes

| Grupo | Componentes |
|---|---|
| Ações | `Button` (primary, secondary, accent, outline, ghost, danger × sm/md/lg; `loading` bloqueia envio duplicado), `IconButton` (rótulo obrigatório) |
| Formulário | `Input`, `Textarea`, `Select`, `Checkbox`, `Switch` (role=switch), `RadioCards`, `SearchInput`, `PeriodPicker`, `DateRangePicker`, `FormSection`, `useForm` (erros por campo vindos da API e envio único) |
| Feedback | `Alert`, `Toast` (`useToast`), `Skeleton`, `LoadingState`, `EmptyState`, `ErrorState` (com "tentar novamente"), `ErrorBoundary`, `Spinner` |
| Sobreposição | `Modal` e `Drawer` (foco preso, Esc, foco devolvido, rolagem travada), `Menu` (setas do teclado), `Tooltip`, `useConfirm` (substitui `window.confirm`) |
| Exibição | `Card`, `CardHeader`, `StatCard` (com `emphasis` para indicadores estratégicos), `Delta`, `Badge`, `StatusBadge` (ícone + texto, nunca só cor), `Avatar`, `Tabs`, `Breadcrumb`, `Pagination`, `PageHeader`, `DescriptionList`, `Logo` |
| Dados | `DataTable`: paginação no servidor, busca, filtros, ordenação, seleção com ações em lote, menu por linha, skeleton, estado vazio/erro e **modo cartão no mobile** (sem rolagem horizontal) |
| Gráficos | `TimeChart` (linha/área/barras), `Donut`, `RankBars`, `Legend`, `ChartCard`. SVG próprio de ~6 KB com tooltip, eixos localizados (pt-BR, R$) e tabela alternativa para leitores de tela |

## Regras

1. Status sempre com `StatusBadge` (ícone + texto).
2. Ações destrutivas sempre com `useConfirm`, explicando a consequência.
3. Sucesso e falha de ações sempre com toast. Erros de carregamento sempre com `ErrorState`, nunca tela em branco.
4. Listas sempre com `EmptyState` que oriente o próximo passo.
5. No mobile: alvos de toque com no mínimo 40px, botões principais em largura total e nenhuma rolagem horizontal (verificado em 360, 390, 430 e 768px).
6. Tabelas mostram as colunas essenciais. O resto vai para o detalhe (modal) ou fica oculto no mobile (`hideOnMobile`).
