# api-recon — manual de referência

Receitas de grep, modelo de `config.json` e solução de problemas. Todos os grep são executados no diretório `js/`. Para bundles em linha única, use antes `js-beautify` ou `sed 's/}/}\n/g'`; geralmente basta um grep raw com janela de contexto.
## Descrição dos scripts

Todos os arquivos em `scripts/` são **templates de referência** e devem ser ajustados conforme o site-alvo antes da execução. Pontos de alteração típicos:

| Script | Itens comumente ajustados |
|---|---|
| `harvest_static.py` | regex de endpoint, parsing de manifest webpack/Vite, publicPath de micro-frontend, retry/concorrência |
| `runtime_harvest.js` | nome do campo neutralize e valor de sucesso, regras de correspondência de stub e estrutura de body, origem das routes, gravação de WS, `waitUntil`/`routeTimeout`/`proxy` |
| `preload.js` | `loginPathRe`, stubs L1, `neutralize.fields`, `apiPattern`, se o L3 está habilitado, `recordDetail`, `observe.*`, `neutralizeVueRouter` |
| `spider_mpa.py` | `--exclude` para links destrutivos, cookie, depth/max, filtragem do mesmo domínio |
| `extract_route_map.py` | regex de `routeMap` / `routeLink`, padrão de nomenclatura de KEY |
| `build_perm_tree.py` | parsing de `userRouteAuth`, heurística de hierarquia `ROOTS`/`PREFIX_PARENT`, nome do campo externo do stub |
| `config.json` | ponto de entrada unificado para todos os parâmetros específicos do site acima |

Recomenda-se colocar os arquivos ajustados no diretório de trabalho da tarefa (ex.: `recon/`), e indicar no relatório as alterações específicas em relação aos scripts de referência.

---
## A. Três portões de engenharia reversa

### A1. Portão de renderização — "Como determinar se já está logado?"

```bash
grep -rhoaE '.{0,40}(isLogin|isAuthenticated|loggedIn|hasLogin|requireAuth)\b.{0,80}' js | head
grep -rhoaE 'function (getUser|getToken|getAuth)[0-9]?\([^)]*\)\{.{0,200}' js | head
grep -rhoaE '(localStorage|sessionStorage)\.getItem\("[^"]+"\)' js | sort -u
grep -rhoaE '(Cookies?|cookie)\.(get|load)\("[^"]+"\)' js | sort -u
grep -rhoaE '\batob\(|JSON\.parse\(|jwt|decode' js | head
```

Encontre a cadeia `isLogin = f(getUser())` → `getUser = decode(storage.read(KEY))`, determine a **chave de armazenamento**, o **contêiner** (Cookie vs localStorage) e a **codificação**:

| Codificação | Forma de forjar no config |
|---|---|
| string em texto puro / `"1"` / token | `"value": "anything-truthy"` |
| `JSON.parse(x)` | `"value": "json:{\"id\":1,\"username\":\"admin\"}"` |
| `JSON.parse(atob(x))` | `"value": "b64json:{\"id\":1,\"username\":\"admin\"}"` |
| JWT | JWT sem assinatura/`alg:none`, ou assinado com chave dentro do bundle |
| Criptografado (SM2/AES/RSA) | Procure chave hardcoded; o portão de renderização só pode ser forjado quando o blob for decodificável; caso contrário, usar fallback estático |

→ gravar em `cookies` / `localStorage`.

### A2. Portão do interceptador — "O que dispara o redirecionamento para /login?"

```bash
grep -rhoaE '.{0,60}(interceptors\.response|axios|request\.use).{0,120}' js | head
grep -rhoaE '.{0,40}(response_code|errcode|errno|\bcode\b|\bret\b|\bstatus\b)\s*[=!]==?\s*[\-0-9]{1,4}.{0,60}' js | head -20
grep -rhoaE '.{0,40}(未登录|请重新登录|登录已过期|unauthorized|登录失效|授权|token.{0,10}invalid).{0,40}' js | head
grep -rhoaE '.{0,30}(location\.href|router\.(push|replace)|navigate)\([^)]*login[^)]*\)' js | head
```

Determine: **nome do campo**, **valor de sucesso** (geralmente `0` ou `200`), **valor de falha que dispara o redirecionamento**. Validar com uma sessão "junk" (lixo):

```bash
curl -sk -X POST -H 'Cookie: <fakekey>=junk' https://target/api/<protected> -d '{}' -H 'Content-Type: application/json'
```

→ gravar em `neutralize.fields` + `neutralize.success`.

### A3. Portão de conteúdo — "De onde vêm o menu/permissões?"

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl|resource|nav)[^"]*"' js | sort -u
grep -rhoaE '.{0,30}(menus|permissions|menuList|routeList|authList|role_permissions)\b.{0,120}' js | head
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|hasPermission|checkAuth' js | head
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head
```

**Dois níveis de dados** (comum em back-offices corporativos):

| API | Payload típico | Consumidor |
|---|---|---|
| `.../role_permissions` | `{ permissions: string[], role_type }` | Guarda de rotas, ACL em nível de botão |
| `.../permissions/all` | `tree[{ code, position, children }]` | Renderização do menu lateral |
| `userRouteAuth` no bundle | `{ CODE: { url, name? } }` | mapeamento code → path no front-end |
| `routeMap` no bundle | `{ KEY: { name, link } }` | resolução de alias (webpack `o.DASHBOARD`) |

Leia o código do consumidor para confirmar: como `getResultTree(tree, permissions)` filtra, e qual campo `v-if` / `hasAuth(code)` verifica.

**Forjar manualmente** (sites pequenos): construir um payload permissivo → `stubs`.

**Restauração completa da árvore de permissões** (sites grandes, barra lateral/submódulos ainda em branco): ver **seção I**.

---
## B. Modelo de config.json

```json
{
  "baseUrl": "https://target/",
  "runtimeMode": "both",
  "chromium": "/usr/bin/chromium",

  "cookies": [
    { "name": "auth", "value": "b64json:{\"id\":1,\"username\":\"admin\",\"role\":\"admin\",\"func\":{},\"permissions\":[\"*\"]}" }
  ],
  "localStorage": { "token": "faketoken", "isLogin": "1" },

  "neutralize": {
    "fields": ["response_code", "code", "errno", "ret", "status"],
    "success": 0,
    "flags": { "success": true, "message": "ok" }
  },
  "forward": true,
  "loginUrlPattern": "/login",
  "apiPattern": "/api/|/rest/|/graphql",

  "mockTier": "L1+L2",
  "recordDetail": true,
  "observe": {
    "storageReads": false,
    "cookieReads": false,
    "xhrHeaders": true
  },
  "neutralizeVueRouter": true,
  "stubs": [
    {
      "match": "permissions/all|/menu|role_permissions",
      "body": {
        "response_code": 0, "code": 0,
        "data": {
          "permissions": ["*"],
          "menus": [
            { "name": "dashboard", "path": "/dashboard", "show": true, "children": [] },
            { "name": "alert", "path": "/alert", "show": true, "children": [] }
          ]
        }
      }
    }
  ],

  "explore": {
    "clickTabs": true,
    "clickTables": true,
    "pushStateFallback": true,
    "maxMenuItems": 50
  },

  "routes": ["/dashboard", "/alert", "/asset", "/device", "/report", "/config", "/system"],
  "waitMs": 1500, "perRouteMs": 900, "headless": true,
  "waitUntil": "domcontentloaded",
  "routeTimeout": 12000,
  "proxy": "",

  "captureResponses": true, "recordWs": true, "respMax": 600
}
```

Descrição dos campos:
- `runtimeMode`: `depth` (Puppeteer), `coverage` (browser MCP), `both`
- Prefixo de `cookies[].value`: `b64json:` → base64(JSON); `json:` → JSON bruto; sem prefixo → literal
- `forward: true` encaminha requisições reais e reescreve campos de código; `false` stub totalmente offline
- `mockTier`: nível de preload habilitado no modo coverage, ex.: `L1+L2`, `L1+L2+L3`
- `routes` vem de `routes.txt`; após o menu forge, o harness acrescenta automaticamente `<a href>`
- `captureResponses` / `recordWs` válidos apenas no modo depth
- `waitUntil`: para SPAs grandes use `domcontentloaded`, para evitar que `networkidle2` trave
- `routeTimeout`: timeout (em milissegundos) do `page.goto` de uma única rota
- `proxy`: `--proxy-server` do Puppeteer; também é possível definir `HTTP_PROXY` / `HTTPS_PROXY`

### B1. Modelo de stub duplo (role_permissions + permissions/all)

```json
"stubs": [
  {
    "match": "role_permissions",
    "body": {
      "response_code": 0,
      "data": {
        "permissions": ["MONITOR", "MONITOR_ALERT", "THREAT", "ASSETS_RISK"],
        "role_type": "SUPER_ADMIN"
      }
    }
  },
  {
    "match": "permissions/all",
    "body": {
      "response_code": 0,
      "data": [
        {
          "code": "MONITOR",
          "position": 1,
          "children": [
            { "code": "MONITOR_ALERT", "position": 1, "children": [] }
          ]
        }
      ]
    }
  }
]
```

Os nomes dos campos externos (`response_code` / `code` / `data`) devem ser consistentes com o portão do interceptor em A2; `permissions` deve cobrir todos os codes de folha (leaf) na árvore.

---
## C. Modo coverage: configuração do preload

Edite o objeto `CONFIG` no topo de `scripts/preload.js`, ou substitua-o antes da injeção via CDP:

```javascript
const CONFIG = {
  loginPathRe: /\/(login|signin)(\/|$|\?)/i,
  mockTier: 'L1+L2',
  forward: true,
  recordDetail: true,
  extractUrlsFromResponse: true,
  neutralizeVueRouter: true,
  observe: { storageReads: false, cookieReads: false, xhrHeaders: true },
  neutralize: { fields: ['response_code', 'code'], success: 0 },
  stubs: [ /* Igual aos stubs de config.json */ ],
  apiPattern: /\/(api|apis|v\d+|dev|internal|graphql)\//i,
};
```

Verificação: `window.__API_RECON_PRELOAD__ === true` e pathname estável.

Exporte o resultado da gravação:

```javascript
JSON.stringify({
  apis: [...window.__API_RECON_LOG__],
  detail: window.__API_RECON_DETAIL__,
  routes: [...(window.__API_RECON_ROUTES__ || [])],
  observe: window.__API_RECON_OBSERVE__,
}, null, 2)
```

---
## D. Capacidade de Hook preload / runtime

Capacidade de Hook de navegador embutida e cobertura do preload (coverage) e runtime_harvest (depth):

| Capacidade de Hook | Valor para a descoberta de API | Cobertura |
|---|---|---|
| Hook fetch / XHR.open | Registra URL/método da requisição | ✅ `recordDetail` + `__API_RECON_LOG__` |
| Hook XHR.setRequestHeader | Descobre cabeçalhos como Authorization | ✅ `observe.xhrHeaders` |
| Hook de leitura de localStorage/cookie | Confirma nomes de chaves de sessão | ⚠️ Opcional `observe.storageReads/cookieReads` |
| Obtenção de rotas do Vue | Completa frontendRoutes | ✅ `__API_RECON_ROUTES__`（rotas já carregadas） |
| Neutralização do guard de rotas do Vue / bloqueio de redirecionamento de login | Expande módulos para disparar APIs | ✅ `neutralizeVueRouter` + neutralização de redirecionamento nativo |
| Obtenção de rotas do React | Completa rotas | ⚠️ Estático + cliques; sem Hook dedicado |
| Bloqueio de redirecionamento de página (path de login) | Permanece na página para análise | ⚠️ Bloqueia apenas o path de login, evitando interferir na navegação de negócio |
| Hook de bibliotecas de criptografia (CryptoJS/SM etc.) | Parâmetros criptografados → corpo de API em texto claro | ❌ É necessário fazer Hook manualmente nos parâmetros de entrada da função de criptografia; conclusão registrada na config |
| Bypass de anti-depuração | Caso contrário, o runtime não consegue registrar a API | ❌ É necessário tratamento manual; o estático ainda é utilizável |

---
## E. Regex de extração de Endpoint (quando o estático for muito escasso)

Relaxe a função `extract_endpoints` em `harvest_static.py`, ou faça manualmente:

```bash
grep -rhoaE '"/[a-z][A-Za-z0-9_/\-]{3,}"' js | sort -u
grep -rhoaE '/api/[a-zA-Z0-9_./-]+' js | sort -u
```
## F. Solução de problemas

| Sintoma | Causa → Tratamento |
|---|---|
| Poucas APIs estáticas | Dialeto do endpoint não corresponde → relaxar regex (seção D) |
| Número de chunks ≪ manifest | Chunk somente CSS ou não implantado; 404 já teve retry |
| Runtime ainda exibe página de login | Erro no gate de renderização → revisar A1: nome da chave, container, codificação, domain |
| Entra no shell mas módulo em branco | Gate de conteúdo → menu forge (A3); o path de `routes` pode estar errado |
| Cada rota só tem bootstrap/locale | Código de permissão incompleto → restaurar árvore de permissões na seção I; verificar duplo stub de `role_permissions` + `permissions/all` |
| Barra lateral tem itens mas subpágina em branco | Árvore sem nó intermediário ou code inconsistente com `userRouteAuth` |
| Toda API redireciona para login | Gate do interceptor → confirmar `neutralize`; campos aninhados precisam estender a lógica de walk |
| Frames WS em 0 | É necessário interação do usuário antes de subscribe; aumentar `perRouteMs` |
| Corpo da resposta vazio | Só há resposta real quando `forward: true` |
| Chromium ausente | Instalar chromium ou definir `config.chromium` / `CHROMIUM` |
| Muitos Mocks mas ainda redireciona para login | Hook tarde demais ou faltando setter de `location.href` → document-start + preload |
| Listas totalmente vazias | Array vazio em L3 é normal; continuar clicando em Tab/configurações/detalhes |
| Confundir ação Redux com rota | Filtrar paths internos contendo get/set/change/clear/toggle/upload |
| Vue ainda redireciona para login | Preload não é document-start → mudar o momento da injeção; ou quando `neutralizeVueRouter: false`, limpar os guards manualmente |
| Há URL na resposta mas não entrou no log | Ativar `extractUrlsFromResponse`; ou extrair manualmente de `__API_RECON_DETAIL__` |
| Não sabe o nome do header Authorization | Ativar `observe.xhrHeaders` ou verificar os headers da requisição no DevTools |
| Runtime extremamente lento / timeout | Mudar para `waitUntil: domcontentloaded`; reduzir `routeTimeout`; não usar `networkidle2` |
| Falha na conexão do proxy | Verificar `proxy` / variáveis de ambiente; a porta do proxy do Puppeteer deve coincidir com a do curl |

---
## G. Objetivo hardened

Quando o servidor valida a sessão progressivamente (cookie assinado não forjável, menu renderizado no servidor e não stubável), o runtime trava no shell. Comportamento esperado:

- **Análise estática é suficiente para a enumeração de endpoints** — o path do módulo está no código
- Se a autorização permitir, execute o mesmo harness com uma **sessão real**: `forward: true`, sem necessidade de neutralize, capturando methods/params/responses reais

---
## H. Checklist de tarefa única

1. Confirmar o escopo de autorização
2. **Ler** `scripts/harvest_static.py` → ajustar conforme o alvo → executar → revisar `api_static.txt`, `routes.txt`
3. **Phase 1b**: expansão de janela por âncora de path + camada de vinculação → `param_candidates.json` (seção J)
4. Fazer engenharia reversa de A1/A2/A3 → escrever `config.json` específico do site
5. **Ler e ajustar** `runtime_harvest.js` / `preload.js` antes de executar
6. `runtimeMode=depth`: `npm install` → executar o script de harvest ajustado
7. `runtimeMode=coverage/both`: injeção document-start do preload ajustado → enumeração dinâmica via browser MCP + **matriz de disparo de parâmetros**
8. Módulo não renderiza → **restauração da árvore de permissões da seção I** → aplicar patch nos stubs → executar novamente
9. Diff de múltiplas amostras de parâmetros + inferência reversa a partir de erros → `params_merged.json`
10. Mesclar → `site_map.json` + `api_merged.txt`, anotando honestamente a cobertura, as lacunas e os pontos de alteração dos scripts

---
## I. Restauração da árvore de permissões (aprofundamento da Phase 4)

Usado quando o `menus: [{ path, show: true }]` simples do forge não funciona e os submódulos ainda não montam.

### I1. Localizar o módulo auth

```bash
grep -l 'userRouteAuth' js/*.js
grep -l 'routeMap\|routeLink' js/*.js
grep -rhoaE 'getResultTree|role_permissions|permissions/all' js | head
```

Registrar: **path da API de permissões**, **nome do campo de resposta**, **nome do arquivo chunk consumido**.

### I2. Extrair o routeMap

```bash
python3 scripts/extract_route_map.py recon/js recon/
# Produz recon/route_map.json
```

Se `[!] no routeMap pattern found`: relaxe a regex em `extract_route_map.py`, ou faça grep manual:

```bash
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head -20
```

### I3. Construir árvore de permissões + stub

```bash
python3 scripts/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Lógica do script:
1. Analisar `userRouteAuth={MONITOR:{url:...},...}` (incluindo o alias webpack `He=o.DASHBOARD`)
2. Usar `route_map.json` para resolver alias → path real
3. Inferir o parent pelo prefixo do code (`MONITOR_ALERT` → `MONITOR`)
4. Gerar `permissions_tree.json`, `permissions_all_stub.json`, `role_permissions_stub.json`
5. Com `--config`, escrever automaticamente em `stubs` e estender `routes` no `config.json`

**Ajustar conforme o alvo** (no topo do script):
- `DEFAULT_ROOTS`: lista de codes dos módulos de nível superior
- `DEFAULT_PREFIX_PARENT`: mapeamento `PREFIX_` → parent
- `DEFAULT_EXTRA_PARENT`: nós órfãos sem relação de prefixo

### I4. Validar consistência do stub

```bash
# A quantidade de permissões deve ser próxima da quantidade em userRouteAuth
wc -l recon/perm_codes_all.txt
# As rotas devem cobrir todos os links de route_map
python3 -c "import json; m=json.load(open('recon/route_map.json')); r=set(json.load(open('recon/config.json'))['routes']); print('missing', [v['link'] for v in m.values() if v['link'] not in r])"
```

### I5. Rerodar o runtime e comparar

```bash
node recon/runtime_harvest.js recon/config.json
# Compare as entradas de runtime_api.json antes e depois do mock; confira APIs de módulo como /attack e /asset
```

| Antes do forge | Depois do forge (sucesso) |
|---|---|
| Mesmas 3–5 chamadas de bootstrap em cada rota | Rotas diferentes disparam APIs de módulo diferentes |
| Apenas `/api/locale/language` | Aparecem endpoints de módulo `/api/web/...` |
| `routes.txt` com poucas rotas | 80–110+ `routes` vindas do route_map |

### I6. Se ainda falhar

- **Modo coverage**: clicar na barra lateral + Tab; o gating de permissões pode só ser requisitado após a interação
- **Campos do stub**: comparar a API real (curl + sessão real) com a estrutura aninhada do stub
- **Guardas extras**: fazer grep de `hasPermission|checkRole|func.` e outras verificações em nível de botão, estendendo `role_permissions.permissions`
- **Fallback estático**: o path da API de módulo ainda está em `api_static.txt`; o runtime só complementa METHOD/body; parâmetros permanecem em `param_candidates.json` + amostras já registradas

---
## J. Engenharia reversa de parâmetros (Phase 1b / 5b / 5c)

**Metodologia, não script genérico.** Para encontrar path use regex; para encontrar parâmetros use expansão de janela por âncora + cadeia de binding da UI + diff de múltiplas amostras + dedução reversa a partir de erros.

### J1. Expansão de janela por âncora — do path ao objeto de empacotamento

```bash
# Use o caminho conhecido na Fase 1 como âncora
grep -n '"/api/user/list"' js/*.js
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' js | head
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' js | head
grep -rhoaE '(get|post|put|delete|patch)\([^,]+,\s*\{' js | head
```

### J2. Camada de wrapper e forma de transporte

```bash
# axios / requisição centralizada
grep -rhoaE '(axios|request)\.(get|post|put|delete|patch)\(' js | head
grep -rhoaE 'interceptors\.(request|response)' js | head

# GraphQL
grep -rhoaE '(query|mutation)\s+\w+|gql`|graphql\(' js | head
grep -rhoaE '\$[a-zA-Z_]+\s*:\s*(Int|String|Boolean|\[)' js | head

# FormData / multipart
grep -rhoaE 'FormData|\.append\(' js | head

# Parâmetros de caminho
grep -rhoaE 'path:\s*"/[^"]*:[^"]+"' js | head
grep -rhoaE 'useParams|route\.params|\$route\.params' js | head
```

### J3. Portão de validação — obrigatório / formato / enum

```bash
grep -rhoaE '(required|message|pattern|enum|validator)\s*:' js | head
grep -rhoaE 'yup\.|zod\.|async-validator|Form\.Item|a-form-item|el-form-item' js | head
grep -rhoaE 'rules\s*:\s*\[|name:\s*["\'][a-zA-Z_]+["\']' js | head
grep -rhoaE 'label.*value|options\s*:\s*\[' js | head
```

### J4. Camada de binding — formulário → API

```bash
grep -rhoaE 'onFinish|handleSubmit|getFieldsValue|validateFields' js | head
grep -rhoaE '(pick|omit|transform|dayjs|moment)\(' js | head
```

Complemento em runtime: DevTools → Network → requisição → **initiator** (call stack), rastreie de `fetch`/`send` para cima até a função de empacotamento.

### J5. Parâmetros criptografados

```bash
grep -rhoaE 'encrypt|decrypt|sign|CryptoJS|sm2|sm3|sm4|RSA|AES' js | head
```

**Não chute campos sobre o texto cifrado** — faça Hook na **entrada** da função de criptografia, registre o payload em texto plano antes da criptografia; grave a conclusão em `config.json` / `param_candidates.json`.

### J6. Matriz de disparo de parâmetros (obrigatório na Phase 3)

Para cada módulo, registre uma vez por operação, faça diff do body/query da requisição:

| Operação | Atenção |
|---|---|
| Primeira tela da lista | Valores padrão de paginação |
| Busca | keyword, filters |
| Filtro avançado | Campos opcionais |
| Criar/editar | Entity completa |
| Lote/exportação | `ids[]`, `exportType` |
| Ordenação/paginação | `sortField`, `order` |

Produto: `param_samples.json`: `[{ "path", "method", "action": "search", "body", "query", "headers" }]`

### J7. Regras de confiança

| Confiança | Condição |
|---|---|
| **Alta** | Callsite estático + ≥2 amostras de runtime consistentes |
| **Média** | Apenas estático, ou apenas 1 vez em runtime |
| **Baixa** | Dedução reversa a partir de resposta/erro, sem segunda verificação |
| **A disparar** | Campo conhecido estaticamente, UI/permissão ainda não alcançou |

### J8. Configuração rápida por cenário

| Cenário | Sequência |
|---|---|
| Página de lista REST | J1 objeto de empacotamento → J6 quatro diffs → J3 rules |
| Formulário de criar/editar | J3 Form name → J4 cadeia de submit → submissão em runtime + deixar em branco de propósito para ver o 400 |
| GraphQL | J2 declaração de variables → runtime registra variables de cada operation |
| Body criptografado | J5 Hook na entrada → campos antes da criptografia são os params reais |

### J9. Mapeamento com as fases do api-recon

| api-recon | recon de parâmetros |
|---|---|
| Phase 1 estático | J1 expansão de janela por âncora |
| Phase 2 A2 interceptor | Campos injetados globalmente (tenantId, sign) |
| Phase 3 runtime | J6 matriz de disparo + `param_samples.json` |
| Phase 4 árvore de permissões | Formulários diferentes por módulo → só com permissão suficiente todos os campos são disparados |
| Phase 5 mesclagem | `params_merged.json` + confiança; não defina obrigatoriedade com base em uma única amostra |

### J10. Resolução de problemas

| Sintoma | Tratamento |
|---|---|
| Nome de campo existe estaticamente mas nunca aparece em runtime | Marcar como "a disparar"; completar árvore de permissões / clicar em filtro avançado / cada option de select vinculado |
| Mesmo path com formatos de body diferentes | Normal — registrar separadamente por `action`, não forçar a mesclagem do schema |
| Resposta stub é falsa mas quer ver params | **Veja a requisição outbound** body/headers, não deduza a partir da resposta do stub |
| 400 reporta campo aninhado | Atenção ao wrapper externo `data`/`bizData`/`variables` |
| GraphQL só mostra o nome da operation | Expanda o JSON de `variables`; busque estaticamente por `$var: Type` |

---
