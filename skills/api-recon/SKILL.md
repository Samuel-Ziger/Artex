---
name: api-recon
description: Chamado ao coletar interfaces de API de um site.
---

# API Recon (Reconhecimento de Interfaces Frontend)

Com **autorização prévia**, descobrir da forma mais completa possível: **APIs de backend** (caminho, método, parâmetros, corpo da resposta), **rotas de frontend** e **pontos de acionamento de funcionalidades da UI** (abas, modais, ações de tabela, etc.).

---
<a id="limites-e-proibicoes"></a>
## Limites e Proibições (Leitura Obrigatória para o Agent · Violação = Extrapolação de Escopo)

Esta skill faz **apenas reconhecimento de superfície de API / parâmetros**, não é uma fase de descoberta de vulnerabilidades ou exploração.

### Limites da tarefa

| Escopo | Permitido | Proibido |
|---|---|---|
| **Alvo** | Enumerar path, method, parâmetros, rotas, pontos de acionamento de UI | Vulnerabilidades de SQLi/XSS/escalonamento de privilégios/brute-force/fuzz, ataques de manipulação de pacotes, operações destrutivas |
| **Autenticação** | Hook + stub/mock para contornar a porta de login **do lado do cliente** | Solicitar ou adivinhar credenciais de usuário; tentar envio real de formulário de login |
| **Runtime** | Interceptar interfaces sem credenciais, usar respostas mock para fazer a SPA entrar na camada pós-login | Depender de fluxos que exigem sessão real de backend para continuar |

### Análise dinâmica sem credenciais (padrão da Fase 3)

1. Via `preload.js` / `runtime_harvest.js`, **interceptar e stubar** as interfaces de bootstrap de login, permissões, menu etc.;
2. Para as interfaces de consulta de negócio, retornar um body mock **com estrutura correta, código de negócio de sucesso, e dados que podem ser vazios**;
3. Fazer o frontend renderizar a página pós-login mesmo em ambiente sem backend ou com 401, acionando assim mais requisições XHR/fetch/WebSocket;
4. **Dados vazios, tabelas em branco, UI de placeholder são todos esperados** — não mude para login real ou teste de vulnerabilidades por causa disso.

**Em uma frase**: use mock para abrir as rotas e montar os componentes do frontend, **registre apenas as requisições outbound**; o que o backend retorna não importa, o que importa é quais outras interfaces o frontend **ainda vai disparar**.

### Proibições rígidas de fluxo

| Proibido | Alternativa |
|---|---|
| Fazer grep/curl/Read no entry point principal `index-*.js` para extrair paths de API antes de concluir a Fase 1 | Executar `OUTDIR/harvest_static.py` |
| Escrever manualmente scripts como `extract_apis.py` para substituir o harvest | Modificar `OUTDIR/harvest_static.py` e executar novamente |
| Repetir o mesmo grep/comando ≥2 vezes mesmo após falhar | Mudar de estratégia: ler tool_logs, modificar o harvest, consultar reference |
| Pular os gates A/B e executar diretamente a versão original de `scripts/` | Copiar para OUTDIR e ajustar conforme o alvo |
| Usar nome de usuário/senha reais, OTP, OAuth etc. para autenticação | stub/mock (ver acima) |
| Pular o stub sob o pretexto de "obter dados reais", fazendo testes de escalonamento de privilégios/injeção | Registrar apenas outbound, dentro do limite de recon |
| Excluir, exportar dados sensíveis, escrita em lote ou outras operações irreversíveis | Cliques de coverage também se aplicam |
| Afirmar ter obtido todas as páginas e interfaces sem concluir o runtime + enumeração dinâmica | Ver "Definição de Conclusão" ou indicar as limitações |
| Afirmar dominar todos os parâmetros sem concluir a matriz de acionamento de parâmetros + diff | Matriz da Fase 3b + diff da Fase 5 |
| Inferir campos obrigatórios/opcionais com base em uma única amostra de runtime | Diff com múltiplas amostras ou dedução reversa a partir de regras de validação/erros |

---
## Modelo de duas camadas + modos de execução

| Camada | Resultado | Limite |
|---|---|---|
| **Estática** (JS bundle) | Caminhos completos de endpoints, rascunho de rotas, candidatos a campos de pontos de montagem | Sem método HTTP; parâmetros devem ir para a Fase 1b; perde URLs concatenadas em tempo de execução |
| **Runtime** (sessão ativa) | Método + body + resposta + URL dinâmica + WS/SSE; diff multiamostra completa parâmetros | A página precisa realmente renderizar para disparar requisições; uma única amostra não basta para definir obrigatório/opcional |

| Modo de execução | Engine | Aplicável a |
|---|---|---|
| **depth** | `runtime_harvest.js` (Puppeteer) | Inventário de API, METHOD/params/corpo de resposta, WS/SSE, execução em lote reprodutível |
| **coverage** | browser + `preload.js` | Clicar em Tab/popups/tabelas, cobertura mais profunda de pontos funcionais |
| **both** | primeiro depth, depois coverage | Mais completo, maior tempo de execução |

**Metodologia de parâmetros** (sem script genérico): path usando harvest/regex; parâmetros usando **expansão de janela por âncora + cadeia de vínculo de UI + diff multiamostra + inferência reversa a partir de erros** (receitas de grep na seção J de [reference.md](reference.md)).

---
## Definição de conclusão

Todos os itens abaixo devem ser satisfeitos para declarar que o recon está concluído:

- [ ] **Estático**: a Fase 1 (harvest) produz `api_static.txt`, `routes.txt`, `js/`
- [ ] **Runtime**: pelo menos depth ou coverage; coverage/both exige **Hook efetivo + ciclo de enumeração dinâmica**
- [ ] **Entrou no sistema**: ao acessar o path de negócio, não está em `/login` (atenção às rotas com hash)
- [ ] **Parâmetros**: coverage/both conclui a matriz de disparo de parâmetros + `param_samples.json`; a Fase 5 mescla em `params_merged.json`
- [ ] **Profundidade** (se a página do módulo estiver em branco): a Fase 4 reconstrói a árvore de permissões e executa novamente, até surgir uma **API de nível de módulo** (não apenas locale/bootstrap)
- [ ] **Entrega**: os produtos da Fase 5 estão completos (ver tabela de produtos da Fase 5); `insert_assets` grava os ativos de serviço e endpoint

---
<a id="scripts-e-gates"></a>
## Scripts e Gates

`scripts/` são apenas templates de referência, **proibido** rodar o original diretamente e tratá-lo como resultado final.

**Regra**: leia primeiro → adapte ao objetivo → grave em `OUTDIR` (ex.: `recon/`) → registre em `CHANGES.md`; se não corresponder, reescreva conforme a metodologia, aproveitando apenas a estrutura.

| Gate | Quando | Script de referência → cópia em OUTDIR | Ajustes comuns |
|---|---|---|---|
| **A (estático)** | Após a Phase 0, **antes da primeira** execução de harvest/spider | `harvest_static.py` / `spider_mpa.py` | **Na maioria dos sites o regex padrão já funciona direto**; só ajuste o regex de endpoint, o `publicPath` do webpack/Vite ou o exclude/cookie de MPA quando o manifest/dialeto não corresponder |
| **B (runtime)** | Após a Phase 2, antes de rodar depth/coverage | `runtime_harvest.js` / `preload.js` + `config.json` | Chaves de Cookie/localStorage, valor de sucesso do neutralize, stubs, regex de login, prefixo da api, hash/history |

**Ordem obrigatória para SPA** (não intercambiável; a numeração das Phases tem prioridade sobre "explorar antes de rodar o script"):

| Passo | Obrigatório | Proibido |
|---|---|---|
| Após concluir a Phase 0 | Próximo comando Bash = `python3 OUTDIR/harvest_static.py <URL> OUTDIR` | curl/grep/Read no entry principal `index-*.js` (geralmente >500KB) |
| Gate A | Copiar o script → ajustar pouco conforme necessário → **rodar imediatamente** | Extrair a API manualmente antes de decidir se faz harvest |
| Antes de concluir a Phase 1 | Validar o resultado com `wc -l`; se 404, ajustar o harvest e tentar de novo | Escrever script de extract manual; fazer grep repetido em URLs não baixadas |
| A partir da Phase 1b | grep apenas em `OUTDIR/js/*.js` | Usar o bundle principal em vez do harvest |

- ✅ Copiar `harvest_static.py` → (opcional) ajustar o regex → **rodar imediatamente**
- ❌ curl no bundle principal → grep várias vezes → escrever extract temporário → só fazer harvest no final
- **MPA**: após a Phase 0, próximo comando Bash = `python3 OUTDIR/spider_mpa.py ...`
<a id="restricoes-de-ferramentas"></a>
## Restrições de Ferramentas e Saída

| Restrição | Descrição |
|---|---|
| Arquivos grandes | `index-*.js` >100KB **proibido** fazer Read/grep para dentro do contexto; usar script OUTDIR em lote |
| Saída de grep | Deve usar `\| head -20` ou `-m 5`; manter no diálogo apenas o resumo do path, não colar trechos do bundle |
| Validação | Usar `wc -l`, `ls \| wc -l`; não fazer Read do diretório inteiro |
| Sondagem inicial com regex | Opcional, ≤1 vez, apenas em chunks pequenos ≤50KB ou HTML; a análise estática formal segue o harvest |
| reference | Receitas/modelos/solução de problemas ver [reference.md](reference.md), não duplicar o texto completo inline |

---
## Roteiro de Execução

```
Fase 0: classificação + OUTDIR
  → Portão A → Fase 1: coleta estática (executar imediatamente)
  → Fase 1b: parâmetros
  → Fase 2: três portas de autenticação → config.json
  → Portão B → Fase 3: execução dinâmica + matriz de parâmetros
  → Fase 4: árvore de permissões (se necessária) → repetir Fase 3
  → Fase 5: consolidar relatório + cadastrar todos os serviços e endpoints em insert_assets
```

Marque em sequência; **sem concluir o item anterior não é permitido avançar para a próxima Phase**.

1. [ ] **Phase 0**: exploração inicial SPA/MPA; criar `OUTDIR` → [Phase 0](#fase-0)
2. [ ] **Portão A + Phase 1**: copiar script → **imediatamente** harvest → validar com `wc -l` → [Phase 1](#fase-1)
3. [ ] **Phase 1b**: expansão de janela de âncora + camada de binding → `param_candidates.json` → [Phase 1b](#fase-1b)
4. [ ] **Phase 2**: três portões de autenticação → `config.json` → [Phase 2](#fase-2)
5. [ ] **Portão B**: ajustar script de runtime → [Phase 3](#fase-3)
6. [ ] **Phase 3**: depth / coverage / both; confirmar entrada no shell; matriz de disparo de parâmetros → `param_samples.json`
7. [ ] **Phase 4** (se necessário): árvore de permissões → patch stubs → reexecutar Phase 3 → [Phase 4](#fase-4)
8. [ ] **Phase 5**: mesclar resultados + relatório + `insert_assets` → [Phase 5](#fase-5)

---
<a id="fase-0"></a>
## Fase 0 — Classificação

Buscar o HTML de entrada, **criar `OUTDIR`** (não altere o `scripts/` do skill):

- **SPA**: shell vazio + `<div id=app>` + chunk → Fase 1–5
- **MPA**: SSR + `<form>`, sem bundle de endpoint → após o Gate A:

```bash
python3 recon/spider_mpa.py <BASE_URL> <OUTDIR> [--cookie "session=..."] [--max 300] [--depth 5] [--exclude "logout|delete|destroy"]
```

Gera `forms.txt`, `links.txt`, `api_inline.txt`. Se SPA tiver forms ≈ 0 → mudar para a Fase 1.

---
<a id="fase-1"></a>
## Fase 1 — Estática

Siga [Scripts e gates](#scripts-e-gates) · [Restrições de ferramentas e saída](#restricoes-de-ferramentas)。

```bash
python3 recon/harvest_static.py <BASE_URL> <OUTDIR>
```

harvest: analisa o script HTML → manifest webpack/Vite → baixa todos os chunks lazy → produz `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt`。

```bash
wc -l OUTDIR/api_static.txt OUTDIR/routes.txt
ls OUTDIR/js | wc -l
```

- Número de chunks vs manifest: 404 deve ser corrigido reexecutando o harvest, não faça curl manual chunk por chunk
- `api_static.txt` com poucos itens → relaxe o regex de endpoint dentro do OUTDIR e reexecute (ver reference)

<a id="fase-1b"></a>
### Fase 1b — Engenharia reversa de parâmetros

O path vem da Fase 1; os campos de parâmetros exigem recon separado. Regras de grep em [Restrições de ferramentas e saída](#restricoes-de-ferramentas)。

**Critério de conclusão**: ser capaz de responder, para as interfaces importantes — nome do campo, local de transmissão, inferência de tipo, se é obrigatório, valor de amostra, nível de confiança。

#### 1b.0 — Forma de transmissão

| Forma | Onde está o parâmetro | Prioridade na análise estática |
|---|---|---|
| REST JSON | body + query | âncora do path ao lado de `(params\|data\|body)\s*:\s*\{` |
| GraphQL | `variables` | template gql, `$page: Int` |
| form tradicional | urlencoded | `<form>`, `FormData` |
| upload de arquivo | multipart | `FormData.append` |
| parâmetro de rota | `/user/:id` | tabela de rotas + `useParams` / `$route.params` |
| criptografado/assinado | embutido em `sign`/`data` | Hook na função de criptografia nos parâmetros de entrada (seção D do reference) |

Produto: cada interface marcada com `transport: query|json|form|graphql|encrypted`。

#### 1b.1 — Expansão de janela a partir da âncora

Usando o path conhecido como âncora, expanda a janela para encontrar o objeto de montagem do pacote:

```bash
grep -n '"/api/user/list"' OUTDIR/js/*.js | head -20
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' OUTDIR/js/*.js | head -20
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' OUTDIR/js/*.js | head -20
```

| Camada de encapsulamento | Pista de parâmetro |
|---|---|
| instância axios | `data` / `params` |
| request unificado | interceptor injeta campos globais |
| cliente OpenAPI | assinatura do método gerada |
| React Query / SWR | segundo argumento do hook |
| composable Vue | argumento de entrada do composable |

Resíduos de tipo: `yup`/`zod`/rules, `Form.Item name=`, Swagger embutido。

→ `param_candidates.json`: `{ path, fields[], source: "static-callsite", confidence }`

#### 1b.2 — Camada de binding

```
Form field → onFinish/handleSubmit → transform → API payload
```

| Fonte de binding | Técnica |
|---|---|
| submit de formulário | seguir submit → transform → API |
| busca em tabela | `getFieldsValue()` → `params` |
| rota | `:id` / `?tab=` |
| interceptor | campos globais injetados `tenantId`, paginação, sign |
| select de enum | `options` → valores de enum da API |

No DevTools, rastreie a call stack a partir de `fetch`/`XHR.send` subindo até a função de montagem do pacote。

#### 1b.3 — As três perguntas da montagem do pacote (≠ as três portas de autenticação da Fase 2)

| Pergunta | O que responder |
|---|---|
| **Montagem** | onde o payload é construído (build), vestígios de transform |
| **Validação** | required, pattern, enum |
| **Transmissão** | path / query / body / multipart / header |

A porta do interceptor (Fase 2) lê de passagem os campos globais injetados (Authorization, `X-Tenant-Id`, sign)。

#### 1b.4 — Conexão com a Fase 3

Os campos candidatos vêm da camada estática/binding; **obrigatório/opcional/dependência condicional** exige a matriz de parâmetros da Fase 3 + diff + a inferência reversa de erros da Fase 5。

---
<a id="fase-2"></a>
## Fase 2 — Três portas de autenticação

No `OUTDIR/js/` faça grep (com `head`), escreva em `config.json` (receita em reference):

| Porta | Pergunta | Palavras-chave |
|---|---|---|
| **Porta de renderização** | Como saber se já está logado? | `isLogin`, `getToken`, Cookie/localStorage |
| **Porta do interceptador** | O que dispara o redirecionamento para `/login`? | `response_code`, `errno`, axios interceptor |
| **Porta de conteúdo** | De onde vêm menu/permissões? | `menu`, `permission`, `role`, `acl`, `routes` |

É proibido tratar nomes de chaves do localStorage como credenciais — é necessário confirmar a partir da cadeia de chunks/requisições.

**Saída = Portão B**: a conclusão vai para `config.json`, e modifique `OUTDIR/runtime_harvest.js` / `preload.js`.

### Fase 2b — Observação de API (opcional)

Use o `preload.js` dentro do OUTDIR para confirmar nomes de chaves de sessão, Authorization, URLs de API aninhadas:

| Configuração | Resultado |
|---|---|
| `recordDetail: true` | `__API_RECON_DETAIL__` |
| `observe.xhrHeaders: true` | observação de headers |
| `extractUrlsFromResponse: true` | sub-APIs dentro da resposta |
| `observe.storageReads/cookieReads: true` | retroalimentar o config |
| `neutralizeVueRouter: true` | `__API_RECON_ROUTES__` |

A cada rodada, exporte via coverage: `__API_RECON_LOG__`, `__API_RECON_DETAIL__`, `__API_RECON_ROUTES__`, `__API_RECON_OBSERVE__`.

---
<a id="fase-3"></a>
## Fase 3 — Tempo de execução

É necessário já ter passado pelo portão B; respeite [Limites e Proibições](#limites-e-proibicoes) · estratégia de mock sem credenciais.

`config.json` define `"runtimeMode": "depth" | "coverage" | "both"` (modelo em reference).

### Hook e stub (compartilhados entre depth e coverage)

| Camada | Escopo | Objetivo |
|---|---|---|
| L1 exata | stub de auth/permissão/bootstrap | passar pela autenticação da primeira tela |
| L2 correção negativa | todas as respostas JSON | código de não autenticado → sucesso |
| L3 fallback | `/api` etc. não capturados pela L1 | corpo de sucesso vazio, para sustentar a UI |

- **depth**: fake auth + `forward` alterando código de negócio + `stubs`; percorre `routes` (hash/history); gera `runtime_api.json`
- **coverage**: **document-start** injeta `preload.js` (CDP `addScriptToEvaluateOnNewDocument` ou Userscript)

Verificação: `window.__API_RECON_PRELOAD__` existe; o path de negócio não retorna a `/login`.

```bash
cd recon && npm install
node runtime_harvest.js config.json
```

### 3b — enumeração dinâmica de coverage (obrigatório)

1. Navegação principal/barra lateral — clicar em cada item, aguardar 1–3s de rede
2. Tab — `role=tab`, `.ant-tabs-tab`
3. Tabela — visualizar/editar/detalhes da primeira linha
4. Barra de ferramentas — exportar, filtrar, criar novo (**evitar exclusões irreversíveis**)
5. A cada entrada de módulo — mesclar API/rotas
6. SPA — para paths não cobertos por `routes.txt`, usar `pushState` controlado (proibido em MPA)

**Matriz de disparo de parâmetros** (obrigatório): para cada módulo, registrar uma vez por tipo de operação, **diff com múltiplas amostras**:

| Operação | Parâmetros adicionais comuns |
|---|---|
| Primeira tela da lista | paginação + filtro padrão |
| Clicar em buscar | keyword, filter |
| Filtro avançado | mais opcionais |
| Criar/editar | entity completa |
| Lote/exportar/ordenar | `ids[]`, `exportType`, `sortField` |

**Sob stub, o body/headers de saída ainda são reais** — baseie-se na requisição real. Gravação → `scan_raw.json`, `param_samples.json`, `api_detail.json`.

- **Vue**: `neutralizeVueRouter: true` + preload document-start
- **React**: `routes.txt` + cliques na barra lateral + `pushState`
- **both**: primeiro 3a depth, depois 3b coverage

---
<a id="fase-4"></a>
## Fase 4 — Restauração da árvore de permissões

**Gatilho**: página do módulo em branco / apenas bootstrap por rota (ex.: locale) → gate de conteúdo não aprovado.

| Sintoma | Significado |
|---|---|
| Entrou no shell com sucesso | Gate de renderização + gate do interceptor aprovados |
| Itens faltando na barra lateral/clique em branco | shape do stub ou códigos de permissão incompletos |
| Mesmas APIs e muito poucas por rota | `v-if permission` não aprovado |
| `routes.txt` muito menor que o bundle | é necessário completar a partir do módulo auth |

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl)[^"]*"' OUTDIR/js/*.js | sort -u | head -30
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|menuList|authList' OUTDIR/js/*.js | head -20
```

Cadeia típica: `role_permissions` (flat codes) + `permissions/all` (tree) → `getResultTree` → `userRouteAuth[CODE].url`.

```bash
python3 recon/extract_route_map.py recon/js recon/
python3 recon/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Produtos intermediários: `route_map.json`, `userRouteAuth.json`, `permissions_tree.json`, `*_stub.json`, `perm_codes_all.txt`.

Verificação do stub: `response_code` externo consistente com o gate do interceptor; flat codes alinhados com a tree; `routes` cobre todos os links de `route_map`.

Após atualizar `config.json`, **execute novamente a Fase 3**. Para SPAs de grande porte, é possível ajustar `waitUntil`, `routeTimeout`, `perRouteMs` (ver seção A3/I da referência).

---
<a id="fase-5"></a>
## Fase 5 — Consolidação e relatório

### Tabela de produtos

| Arquivo | Fase | Conteúdo |
|---|---|---|
| `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt` | 1 | Bundle estático e paths |
| `param_candidates.json` | 1b | Candidatos a campos de parâmetros estáticos |
| `config.json` | 2 | Três portões + configuração de runtime |
| `runtime_api.json` | 3a | Gravação detalhada de depth (incluindo WS/SSE) |
| `param_samples.json`, `scan_raw.json`, `api_detail.json` | 3b | Múltiplas amostras, log de cliques, detail |
| `route_map.json` etc. | 4 | Arquivos intermediários da árvore de permissões (se executado) |
| `params_merged.json` | 5 | Campos de parâmetros consolidados + confiança |
| `api_merged.txt` | 5 | `METHOD /path [params] [static\|runtime\|both]` |
| `site_map.json` | 5 | Rotas, API, params, pontos funcionais, limitações |
| **insert_assets** | 5 | Gravação de todos os ativos de serviços e endpoints no acervo de ativos |

### 5b — Consolidação de parâmetros

A partir do diff de `param_samples.json`, **não há script de consolidação genérico**. As regras de confiança estão descritas na referência J7 (alta/média/baixa/a disparar).

### 5c — Inferência reversa por erro

Dentro do escopo autorizado, é possível enviar requisições incompletas para ler erros 400 (**trata-se de reconhecimento de parâmetros, não de teste de vulnerabilidade**): `field 'x' is required`, erros de enumeração, etc. Atenção ao wrapper `data`, a `variables`, e ao `bizData` antes da criptografia.

O relatório deve indicar: runtimeMode, número de APIs estáticas/runtime, confiança dos parâmetros, módulos não cobertos, e um resumo do `CHANGES.md` em relação ao script de referência.

Estrutura sugerida para `site_map.json`:

```json
{
  "site": "https://example.com",
  "runtimeMode": "both",
  "appType": "vue-spa",
  "routeGuardStrategy": ["nav-neutralize", "L1-auth", "L2-patch", "forward"],
  "apisFromStatic": [],
  "apisFromRuntime": [],
  "apis": [],
  "params": [{ "method": "POST", "path": "/api/user/list", "transport": "json", "fields": [] }],
  "frontendRoutes": [],
  "routesVerifiedByClick": [],
  "featuresTriggered": [],
  "limitations": ""
}
```

Mais campos e receitas de grep em [reference.md](reference.md).

---
## Observações Gerais

- **Independente de framework**: os métodos de lazy load do webpack/Vite/Angular são semelhantes
- **Transporte**: REST/JSON, GraphQL, WebSocket, SSE; gRPC-web está fora do escopo
- **SSR**: fetch do lado do cliente pode ser gravado; RSC/Server Actions não são totalmente enumeráveis
- **Pontos cegos**: JSVMP, WASM, validação forte HMAC/mTLS → estático + indicar limitações
- **Pontos cegos de parâmetros**: vinculação condicional, hidden params, empacotamento WASM → "a ser acionado"/"inacessível"
- **Estático é a rede de segurança**: quando o runtime é bloqueado, o estático ainda consegue enumerar endpoints

---
## Recursos adicionais

- Receitas do Grep, modelo de `config.json`, solução de problemas, Hooks, seção J de engenharia reversa de parâmetros, modelo de site_map: **[reference.md](reference.md)**
- O caminho dos scripts de referência está na tabela em [Scripts e portões de controle](#scripts-e-gates)
