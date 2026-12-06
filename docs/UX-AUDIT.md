# Auditoria de UX/UI — antes do redesign (dez/2026)

Base auditada: 22 arquivos, cerca de 3,3 mil linhas de frontend, 43 rotas, 16 modais e 19 tabelas. Inspeção visual feita no navegador em 390px e 1280px.

## Inventário e prioridade

| Área | Rotas | Prioridade | Principais problemas |
|---|---|---|---|
| Página pública da tag | `/p/:code` | **P0** | Boa estrutura, mas carrega o bundle inteiro (573 KB com painéis e Leaflet) em celulares antigos. Falta o estado "localização obtida". Ativação de tag nova sem fluxo guiado |
| Dashboard master | `/admin` | **P0** | 11 indicadores com o mesmo peso. Só um gráfico de barras sem tooltip nem eixos. Nada de receita, crescimento, ativações, atividade recente ou alertas. Sem filtro de período |
| Layout dos painéis | todos | **P0** | Sidebar fixa, não recolhível e sem grupos. Sem header, breadcrumb, busca, central de notificações ou menu do usuário. Navegação inferior no mobile limitada a 5 itens arbitrários |
| Cadastro de animal | `/app/animais/novo` | **P1** | Formulário único e longo. A foto só pode ser enviada depois de salvar. Associação da tag em outra tela |
| Ativação NFC | `/app/tags?ativar=` | **P1** | Modal genérico com erro único. Não distingue tag disponível, já ativada (sua ou de outra pessoa), bloqueada ou inválida |
| Assinatura | `/app/assinatura` | **P1** | Condições espalhadas. Sem estado de "pagamento recusado". Comparação entre planos fraca |
| Painel do parceiro | `/parceiro/*` | **P1** | Dashboard com 6 indicadores do mesmo peso e sem visão de resultados (ativações e vendas no tempo) |
| Tabelas admin | 13 telas | **P1** | Rolagem horizontal no mobile. Sem ordenação, seleção nem menu por linha. Ações soltas como botões de texto |
| Formulários | ~20 | **P2** | Sem indicação de obrigatório, sem toast de sucesso, envio duplicado possível em alguns botões |
| Autenticação | 5 telas | **P2** | Visual correto, mas fora da nova identidade |
| Landing e páginas legais | 3 | **P2** | Paleta antiga |

## Inconsistências encontradas

- **Paleta:** tokens fixos (`brand-*`, `go-*`) e 7 hexadecimais espalhados nos componentes (mapa e status). Sem modo escuro e sem tokens semânticos (surface, border, status).
- **Tipografia:** sem escala definida. Pesos e tamanhos variam por página e as fontes do sistema mudam entre plataformas.
- **Status:** cor é o único sinal em alguns badges; falta ícone ou texto complementar.
- **Feedback:** mensagens de sucesso inline em algumas telas e `alert()` nativo em outras. Sem toasts.
- **Carregamento:** spinner genérico em todo lugar, sem skeletons.
- **Erros:** `Alert` vermelho genérico, sem ação de "tentar novamente".
- **Duplicação:** filtros de status reimplementados em cada página. Modais de formulário repetem a mesma estrutura.
- **Acessibilidade:** foco visível OK. Faltavam `aria-current` na navegação, alvos de toque de 44px nos ícones e contraste revisado do texto secundário.

## Plano

1. Tokens semânticos (light e dark), escala tipográfica, espaçamentos, raios e sombras.
2. Componentes do design system (`src/ds`).
3. Shell dos painéis: sidebar agrupada e recolhível, header com breadcrumb, busca, notificações e menu do usuário.
4. Dashboard master com séries reais. O backend ganha apenas agregações de leitura.
5. Parceiro e telas administrativas.
6. Tutor: assistente de cadastro e ativação NFC guiada (o backend ganha uma verificação de tag sem efeito colateral).
7. Página pública com code-splitting, e assinaturas.
8. Inspeção em 360–1920px e revisão de acessibilidade.
