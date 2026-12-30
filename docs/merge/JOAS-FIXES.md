# Correções dos recursos do Joas — triagem

Gerado da investigação (workflow wf_9db9d6df-ec4). Classes: **codigo-aqui** (conserto aqui), **precisa-kali** (código ligado, depende de ferramenta externa), **feature-grande** (decisão/roadmap).

## codigo-aqui

### [C2] Registro de adapters C2: 5 frameworks implementados mas NAO registrados no runtime
- **status:** parcial | **effort:** baixo (poucas linhas + 1 teste)
- **files:** c2/c2_adapter.py, c2/adapters/__init__.py, c2/c2_mcp_server.py
- **fix:** Em c2/c2_adapter.py importar e adicionar as 5 classes faltantes ao ADAPTER_CLASSES (havoc->HavocAdapter, mythic->MythicAdapter, metasploit/msf->MetasploitAdapter, empire->EmpireAdapter, bruteratel/brc4->BruteRatelAdapter). Melhor: eliminar a duplicacao fazendo load_adapters consumir UMA fonte unica — reaproveitar adapters/__init__.py ADAPTERS (adicionando generic_http la) e parar de manter dois dicts. Adicionar teste afirmando: todo arquivo em c2/adapters/ esta registrado, e todo framework citado nas descricoes das tools resolve para a classe especifica (nunca para o GenericHttpAdapter fallback).
- **riscos:** Os adapters exoticos (havoc/mythic/empire/brc4/msf) nunca foram exercitados contra teamserver real; endpoints podem estar desatualizados e exigir validacao no Kali com os C2 de verdade

### [C2] Injecao de comando (shell) em C2OperationsEngine.check_tools (engine.py:414)
- **status:** quebrado | **effort:** baixo
- **files:** c2/operations/engine.py, integration/tools_c2_bridge.go
- **fix:** Em check_tools trocar por shutil.which(tool) (Python puro, sem subprocess) — elimina a injecao por completo e ainda e mais rapido. Se subprocess for obrigatorio, usar subprocess.run(['which', tool], shell=False) e validar cada tool com allowlist/regex ^[A-Za-z0-9._-]+$. Em install_tool, manter o allowlist e preferir argv com shell=False (a entrada playwright usa && e pipe: quebrar em 2 chamadas argv, ou manter shell=True por ser valor constante confiavel). Defesa em profundidade: validar o nome na ponte Go antes de chamar. Teste de regressao: check_tools(['; touch /tmp/pwned']) NAO pode criar o arquivo.
- **riscos:** Enquanto nao corrigido E rodando fora de sandbox (ver feature de isolamento) = RCE no host do agente dirigido pelo LLM/alvo | Impacto so se c2_ops estiver habilitado — mas EnableAll() liga por padrao (ver feature da ponte)

### [C2] Config C2 incompativel entre Go (web UI) e Python (load_adapters)
- **status:** quebrado | **effort:** medio
- **files:** c2/c2_adapter.py, server/neuroartex_c2_api.go, c2/c2-config.example.json
- **fix:** Padronizar UM schema. Mais barato: fazer load_adapters aceitar as duas formas — se `adapters` for lista, converter para {entry['name']: {'kind': entry['framework'], 'base_url': entry['url'], 'token': entry['token'], ...}} ignorando enabled=false. Alternativa: mudar o struct Go para gravar a forma dict/kind que o Python ja espera. Teste de ida-e-volta: chamar nxSaveC2 e depois load_adapters deve devolver o adapter com a classe especifica correta (nao GenericHttpAdapter).
- **riscos:** token: Go grava inline no arquivo, Python prefere token_env — alinhar para nao persistir segredo em disco | Depende da feature de registro (1) para os frameworks exoticos resolverem a classe certa mesmo com o schema corrigido

### [C2] C2 executa FORA do sandbox/isolamento por-tarefa
- **status:** parcial | **effort:** medio (hardening de env+shell); paridade total com o sandbox por-tarefa e maior
- **files:** integration/tools_c2_bridge.go, server/neuroartex_c2_api.go
- **fix:** Rotear callPython pelo mesmo mecanismo de isolamento/egress das demais execucoes (container por-tarefa, ou wrapper landlock/nsjail). No minimo (hardening imediato): nao herdar os.Environ() — passar so ARTEX_C2_* + PATH; restringir cwd; e aplicar a correcao da feature 2 para nao existir shell a injetar. Confirmar no deploy Kali/Docker se o host do agente ja esta containerizado (docker-compose sugere que o servidor artex:local tem security_opt, mas e o container de servico longo-vivo, nao o sandbox descartavel por-tarefa).
- **riscos:** Paridade total com o sandbox por-tarefa pode exigir refactor grande (vira feature-grande) | Validar no Kali: `which`/`apt-get`/`pip3`/`go install` so existem no Linux; no host Windows falhariam — o engine assume ambiente Debian/Kali

### [C2] Ponte Go->C2: registro/injecao das 10 tools e camada de adapters HTTP/CLI
- **status:** funciona | **effort:** baixo (testes + gate opcional)
- **files:** integration/tools_bridge.go, server/neuroartex_bridge.go, server/task_llm.go
- **fix:** Nenhuma correcao no wiring em si; a utilidade depende das features 1 e 3. Adicionar teste de integracao: um worker enxerga as tools c2_* e c2_status alcanca um teamserver stub. IMPORTANTE: como EnableAll() liga c2_ops por padrao, as tools ofensivas (incl. a check_tools injetavel) ficam ATIVAS por padrao no caminho do worker NeuroArtex — considerar gate explicito/opt-in em vez de EnableAll().
- **riscos:** c2_ops ligado por padrao via EnableAll(): superficie ofensiva (incl. vetor de injecao) ativa sem opt-in explicito do operador

### [motor-de-risco] Motor de risco (policy.Assess) só é ligado em tarefas RECARREGADAS, não no caminho de criação ao vivo
- **status:** parcial | **effort:** pequeno (2 linhas + teste; ~1h incluindo teste de regressão)
- **files:** server/manager.go, guard/guard.go, guard/risk.go
- **fix:** Ligar o avaliador no caminho compartilhado de construção. Mais simples: em createTaskWithContext, logo após t := taskFromPG(...) (manager.go:1624), adicionar t.Guard.WithRisk(guard.NewRiskEvaluator(m.pg)) e t.assessmentIdentity = m.taskUserAgents[t.ID], igual ao que (m *Manager).taskFromPG já faz — ou extrair esses 2 passos para um helper m.attachRiskEngine(t) e chamar nos dois lugares (createTaskWithContext e m.taskFromPG) para não divergir. Depois confirmar com teste que uma tarefa recém-criada tem Guard.risk != nil e que um comando crítico é bloqueado sem precisar de restart. ATENÇÃO de ordem: ligar isso ao vivo faz os bugs 'env' (feature 3) e tabelas sec_* ausentes (feature 2) passarem a atingir TODAS as tarefas imediatamente, não só as recarregadas — então landar feature 3 e feature 2 junto ou antes.
- **riscos:** Ativar ao vivo expõe imediatamente os falsos-positivos do 'env' e o log-spam das tabelas ausentes para todas as tarefas | Precisa manter createTaskWithContext e m.taskFromPG em sincronia (risco de só corrigir um dos dois caminhos) | Verificar que o worker usa t.Guard.Hooks() (engine.go:2419) e não uma cópia feita antes do WithRisk

### [motor-de-risco] Tabelas sec_* nunca são criadas por nenhuma migração (sec_policy_decisions, sec_detection_rules, sec_rule_versions, sec_threat_indicators)
- **status:** quebrado | **effort:** médio (escrever 1 SQL; cuidado em casar tipos jsonb/int; ~2-3h com teste de migração)
- **files:** db/security_policy.go, db/migrate.go, db/schema.sql, db/migrations/
- **fix:** Criar migração db/migrations/0052_sec_policy_tables.sql derivando as colunas EXATAS das queries em db/security_policy.go: (1) sec_policy_decisions: id BIGSERIAL PK, tenant_id TEXT NOT NULL, task_id TEXT, agent_name TEXT, tool_name TEXT, risk_level TEXT, confidence DOUBLE PRECISION, decision TEXT, reason TEXT, signals JSONB NOT NULL DEFAULT '[]'::jsonb, input_digest TEXT, policy_version TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT now() + índices (tenant_id,id DESC) e (tenant_id,task_id); (2) sec_threat_indicators: tenant_id TEXT, type TEXT, value TEXT, status TEXT, tags JSONB (NÃO text[] — o código faz json.Unmarshal via decodeStringArray), valid_until TIMESTAMPTZ NULL, PK (tenant_id,type,value); (3) sec_detection_rules: id BIGINT/ BIGSERIAL PK, tenant_id TEXT, name TEXT, severity TEXT, status TEXT, format TEXT, current_version INT; (4) sec_rule_versions: rule_id BIGINT REFERENCES sec_detection_rules(id), version INT, content TEXT, PK (rule_id,version) — tipo de version DEVE casar com current_version pro JOIN v.version=r.current_version. Confirmar que db/migrate.go (go:embed migrations/*.sql) aplica em ordem numérica. Opcional: também espelhar em schema.sql para bancos novos. Separar como feature-grande a ingestão de IOC/Sigma (writers + endpoint admin).
- **riscos:** tags DEVE ser JSONB, não text[] — decodeStringArray usa json.Unmarshal; tipo errado quebra o Scan | version vs current_version precisam do mesmo tipo senão o JOIN não casa | signals é gravado como []byte com json.Valid — coluna JSONB (não TEXT) pro ListPolicyDecisions ler de volta | Criar a tabela só para de dar erro nos readers; IOC/Sigma seguem inertes sem writers/ingestão (feature separada) | ListPolicyDecisions/PolicyDecisionSummary hoje não têm caller (dashboard não ligado) — criar a tabela não torna nada visível sem feature 4

### [motor-de-risco] Regra env_dump bloqueia por substring crua 'env' (falsos positivos graves: venv, .venv, virtualenv)
- **status:** quebrado | **effort:** pequeno (1 needle -> 1 regex + testes; ~1h)
- **files:** security/policy/assess.go, security/policy/assess_test.go, security/policy/env.go, guard/guard.go
- **fix:** Trocar o needle cru "env" por casamento por palavra/token, mantendo os demais. Opção mínima: remover "env" da lista de substrings do env_dump e detectá-lo com um regex de fronteira dedicado (como os outros sinais já fazem), ex.: (?i)(^|[\s;&|])env($|[\s;&|=]) aplicado ao comando; manter needles "printenv", "set -o posix", "export -p". Isso preserva os testes existentes: TestAssessSingleWeakSignalStaysLow usa 'printenv' (casa pelo needle próprio 'printenv', 1 sinal, Medium) e TestAssessSecretEnvExposure usa exatamente 'env' (casa a fronteira). Adicionar testes negativos: 'source .venv/bin/activate', 'python -m venv .venv', 'virtualenv venv', 'go env' NÃO devem disparar env_dump (ou 'go env' pode disparar, decidir). Rodar go test ./security/policy/... e ./guard/... depois.
- **riscos:** Não estreitar demais e perder dumps reais de env — manter printenv/export -p/set -o posix | Como a correção REDUZ bloqueios, só tem efeito prático se feature 1 (ligar ao vivo) também for feita; hoje só afeta tarefas recarregadas | A amplificação via secret_env_exposure depende de os.Environ() ter secret — confirmar em runtime que ARTEX_PG_DSN está no ambiente do processo (está, é o DSN do Postgres)

### [autovote-retest] Auto-voto de achados -> reteste automático (neuroartex_auto_vote)
- **status:** quebrado | **effort:** pequeno (~10-20 linhas, 1 arquivo; ~15-30 min)
- **files:** server/finding_autovote.go, server/finding_retests.go, server/conversations.go, server/neuroartex_scheduler_hook.go, server/scheduler.go, db/finding_retests.go
- **fix:** Conserto só de código em server/finding_autovote.go, espelhando o handler HTTP (finding_retests.go:104-110). Passos: 1) Dentro da goroutine, após 'retest, conv, created, err := s.m.pg.CreateFindingRetest(ctx, findingID, notes)' e os guards 'if err != nil { return }' / 'if !created { return }', ACRESCENTAR o dispatch: busyKey := s.convBusyKey(conv.ID); s.chatMu.Lock(); s.chatBusy[busyKey] = true; s.chatMu.Unlock(); s.runConversation(conv, retest.InitialMessage(), busyKey). 2) Manter o log.Printf existente depois do dispatch. 3) runConversation já roda em sua própria goroutine e usa s.ctx (não o ctx do evento) — correto para turno longo; o ctx=context.Background() do hook afeta apenas a transação de criação. 4) Não precisa de worker novo nem migration: a deduplicação já é garantida por CreateFindingRetest (lock FOR UPDATE da finding + checagem de reteste ativo em db/finding_retests.go:134-140), então eventos repetidos da mesma finding não duplicam. Verificação: setar neuroartex_auto_vote=true (PUT /api/settings), gerar finding com poeLevel<2 (ou high/critical sem rationale), e confirmar que a linha finding_retests sai de pending->running->completed e que o verdict/summary/evidence são gravados; checar conversation_activities da conversa 'retester'.
- **riscos:** Carga/custo: com auto_vote on e muitos achados de baixa confiança, cada um dispara um turno de agente LLM. É opt-in (default false), mas vale documentar o custo. | Depende de um chat agent/LLM resolvível (resolveChatAgent). Se não houver provider configurado, runConversationTurn sela o reteste como 'failed' em vez de rodar — comportamento correto, mas gera retestes falhos visíveis. | A detecção pode super-disparar se FindingByNodeID retornar PoELevel=0 por padrão (0<2 => needsVote sempre). Não é bloqueador do fluxo, mas conferir se PoELevel vem populado para evitar reteste em toda finding.

### [autovote-retest] Auto-voto não valida retestUnavailable() antes de criar (reteste órfão)
- **status:** parcial | **effort:** trivial (~3-5 linhas; junto do patch do item 1)
- **files:** server/finding_autovote.go, server/finding_retests.go
- **fix:** Conserto só de código: no início de maybeAutoVoteFinding, depois de concluir que needsVote==true e antes de agendar a goroutine (ou logo no começo da goroutine antes de CreateFindingRetest), chamar 'if code, reason := s.retestUnavailable(); code != 0 { log.Printf("[neuroartex-autovote] retest indisponível para finding %d: %s", findingID, reason); return }'. Faz parte do mesmo patch do item 1.
- **riscos:** Defensivo; sem risco relevante. Apenas evita criar conversas/retestes fadados ao fracasso quando o agente retester está desabilitado.

### [telas-maquete] workers/subscriptions — Agent Subscriptions
- **status:** parcial | **effort:** medio
- **files:** web/src/app/(main)/workers/subscriptions/page.tsx, subscription/provider.go, subscription/registry.go, subscription/session.go, web/src/lib/api.ts
- **fix:** 1) Lista de agentes: expor o pacote subscription/ via /api/subscriptions (GET providers+installed/version, POST connect/configure) e fazer fetch aqui; ligar Connect/Configure. 2) Dialog 'Add API Subscription': chamar api.saveLLMProfile (provider/apiKey/models/baseUrl -> LLM profile) em vez de console.log, e listar via api.llmProfiles. 3) O bloco de config MCP e texto estatico (ok).
- **riscos:** apiKey e segredo — postar com seguranca (input ja e type=password), nunca logar | 'connected' dos agentes so e honesto se os binarios CLI estiverem instalados localmente (deteccao via subscription/ provider.Installed)

### [pdf-mcp] neuroartex-mcp-server: tools/list anuncia 18 rotas inexistentes (conserto imediato = podar a lista)
- **status:** parcial | **effort:** pequeno (~1h: podar slice + switch + ajustar testes/README)
- **files:** cmd\neuroartex-mcp-server\main.go
- **fix:** CONSERTO HONESTO E IMEDIATO (só código aqui, pequeno): editar o slice tools em cmd/neuroratex-mcp-server/main.go para expor apenas as 9 tools cujo backend existe, OU colocar as 18 restantes atrás de uma env flag (ex.: NEUROARTEX_MCP_EXPERIMENTAL=1) para não anunciá-las por padrão. Assim o tools/list passa a refletir a realidade e os agentes param de chamar endpoints mortos. Também remover/ajustar o switch correspondente em callTool (linhas 272-332). Obs: as 18 rotas em si viram features separadas (C2, Mobile, Workers, Workflows) listadas abaixo — este item é só parar de mentir no tools/list.
- **riscos:** Se outras camadas (UI, docs) assumem as 27 tools, reduzir para 9 pode expor que os recursos nunca existiram — é o comportamento honesto, mas muda a narrativa de marketing. | Das 9 que 'funcionam' validei existência de ROTA; create_task (POST /api/tasks) envia o JSON bruto {name,description,goal,turbo} — vale conferir se o schema do handler createTask casa com esses campos (possível mismatch de corpo, não verificado em profundidade).

### [infra-mortos] Dockerfile.neuroartex - build quebrado (4 bloqueios)
- **status:** quebrado | **effort:** ~30-45 min (mais o tempo de validar que cmd/artex compila no merge)
- **files:** Dockerfile.neuroartex, cmd/artex/main.go, go.mod, server/server.go
- **fix:** Linha 6: trocar `./cmd/server/main.go` por `./cmd/artex` (mantem -o /neuroartex, que o entrypoint executa como /app/neuroartex). Linha 7 (cmd/neuroartex-mcp-server/main.go) esta OK, existe. Linhas 63-68: remover os 6 COPY (deep/gates/voting/planner/memory/learning) pois o codigo da Phase 6 nao existe no merge. Linha 1: subir base para golang:1.26-bookworm para casar com go.mod (ou baixar o diretivo `go` no go.mod para a versao real instalada). Linha 72: corrigir URL do healthcheck para http://localhost:8080/api/health. go.sum existe (ok para o COPY go.mod go.sum).
- **riscos:** Ao apontar para ./cmd/artex o build pode expor erros de compilacao herdados do merge (nao verificavel sem rodar go build, que evitei por ser read-only) | Remover os 6 COPY significa sem assets Phase 6 - ok porque o codigo nao existe | golang:1.26-bookworm precisa existir no registry; se nao, alinhar pelo go.mod

### [infra-mortos] docker-compose.neuroartex.yml - Postgres exposto publicamente + senha fixa
- **status:** parcial | **effort:** ~15 min
- **files:** docker-compose.neuroartex.yml
- **fix:** Remover o mapeamento `ports: 5432:5432` do servico postgres (a app fala com o banco por DB_HOST=postgres na rede neuroartex-net; nao precisa expor no host). Se acesso local for mesmo necessario, limitar a 127.0.0.1:5432:5432. Substituir senha fixa por variavel/secret: POSTGRES_PASSWORD=${DB_PASS:?defina valor forte} e DB_PASS vindo de .env (nao commitado). Remover a chave `version` obsoleta.
- **riscos:** Trocar a senha exige atualizar o env do servico neuroartex em sincronia | Remover o port mapping quebra ferramentas externas que esperavam host:5432

### [infra-mortos] Migracao 0051 - 10 tabelas Phase 6 sem nenhum uso
- **status:** morto | **effort:** Caminho A (drop/cleanup): ~30 min. Caminho B (wire do feature): feature-grande, dias
- **files:** db/migrations/0051_neuroartex_phase6.sql, db/migrate.go
- **fix:** Decidir intencao. (A) Se Phase 6 NAO sera trazida: NAO editar a 0051 in-place - db/migrate.go valida checksum das migrations ja aplicadas (erro 'checksum changed' derruba DBs existentes). Adicionar uma NOVA migracao append-only que faz DROP TABLE das 10 tabelas; em DB novo, alternativamente remover a 0051 antes do primeiro apply. (B) Se Phase 6 e desejada: isso vira feature-grande (portar o codigo de memory/voting/gates/learning/killchain + repositorios que leem/escrevem essas tabelas). Recomendado agora: caminho A (drop via nova migracao).
- **riscos:** migrate.go impoe checksum em migracao aplicada: editar 0051 no lugar quebra bancos existentes - usar migracao nova de DROP | Se outra area do merge planeja usar essas tabelas, o drop seria prematuro - alinhar com quem cuida de Phase 6

### [infra-mortos] Pacotes Go orfaos (7 bibliotecas com 0 importadores)
- **status:** morto | **effort:** ~20 min
- **files:** security/audit, security/intel, security/lab, security/release, security/secretbox, security/validation, subscription
- **fix:** Confirmar com `go build ./...` ou linter de pacote nao-usado e entao deletar os 7 diretorios: security/audit, security/intel, security/lab, security/release, security/secretbox, security/validation, subscription. Como tem 0 importadores e nao sao binarios, a remocao nao quebra build algum e reduz superficie. Se algum for API futura deliberada, manter com nota/doc - mas hoje sao peso morto.
- **riscos:** Baixo: 0 importadores significa que deletar nao quebra o build | Verificar que nenhum loader por reflexao/plugin referencia por nome de dir (nao encontrado)

### [infra-mortos] oob/server.go - MultiOOBServer nunca instanciado (codigo morto dentro de pacote vivo)
- **status:** morto | **effort:** ~20 min
- **files:** oob/server.go, integration/tools_bridge.go, oob/oob.go, oob/listener.go
- **fix:** Remover oob/server.go e o placeholder `_ = oob.MultiOOBConfig{}` em integration/tools_bridge.go:651 (senao a referencia fica pendurada). Manter oob/oob.go e oob/listener.go. Checar oob/oob_test.go: se testa MultiOOBServer, remover esses testes junto. Rodar go build/go test do pacote oob apos remocao.
- **riscos:** Precisa remover tambem a linha placeholder em tools_bridge.go:651 | Confirmar que oob_test.go nao cobre MultiOOBServer antes de apagar

### [infra-mortos] GUARDA: pacotes alegados mortos que estao VIVOS (nao deletar)
- **status:** funciona | **effort:** 0 (guardrail - evitar quebra)
- **files:** sandbox, server/update.go, integration/offensive.go, integration/tools_bridge.go, server/neuroartex_bridge.go, server/oob.go
- **fix:** NENHUMA alteracao - NAO deletar estes pacotes. O unico morto nesse grupo e oob/server.go (MultiOOBServer), tratado em feature separada. Se o objetivo for poda de codigo morto, podar apenas os alvos das features 'Pacotes Go orfaos' e 'oob/server.go'.
- **riscos:** Deletar qualquer um destes (como a suspeita original sugeria) quebraria o build - sandbox e selfupdate sao especialmente centrais

### [infra-mortos] docker-entrypoint.sh - loop de migrations em caminho inexistente (runtime, menor)
- **status:** parcial | **effort:** ~10 min
- **files:** docker-entrypoint.sh, db/migrate.go
- **fix:** Remover o loop de psql de migrations do docker-entrypoint.sh (o binario aplica as migrations embutidas no Open). Se um pre-run por psql for mesmo desejado, apontar para as migrations reais embutidas/db - mas e desnecessario.
- **riscos:** Nenhum: o loop ja e no-op; remover apenas clarifica o comportamento

## precisa-kali

### [telas-maquete] mobile/mobsf — MobSF (Mobile Security Framework)
- **status:** parcial | **effort:** grande
- **files:** web/src/app/(main)/mobile/mobsf/page.tsx, mobile/mobsf/integration.py, web/src/lib/chunked-upload.ts
- **fix:** 1) Go: criar handlers /api/mobile/mobsf (POST upload -> multipart para MobSF /api/v1/upload + /api/v1/scan; GET lista de scans; GET report/pdf; GET health/status) que invocam/portam mobile/mobsf/integration.py (via subprocess python ou reimplementacao em Go). Persistir registros de scan. 2) Frontend: trocar o estado estatico por fetch nessas rotas, ligar o Upload (ja existe util web/src/lib/chunked-upload.ts) e fazer polling de progress; derivar o badge Connected de um health-check real. 3) Segredo MOBSF_API_KEY vem de env/config, nunca do browser.
- **riscos:** Analise real exige um servidor MobSF rodando (MOBSF_URL + MOBSF_API_KEY); analise dinamica ainda precisa de emulador/dispositivo Android | Upload de APK/IPA grandes (multipart/chunked) | Manuseio do segredo MOBSF_API_KEY

### [telas-maquete] mobile/emulators — Device Emulators
- **status:** parcial | **effort:** grande
- **files:** web/src/app/(main)/mobile/emulators/page.tsx, mobile/emulators/manager.py, mobile/emulators/vphone.py, mobile/emulators/apksim.py, mobile/emulators/rea.py, cmd/neuroartex-mcp-server/main.go
- **fix:** 1) Go: criar /api/mobile/emulators (GET list, POST create, POST {id}/start, POST {id}/stop, DELETE) fazendo proxy para mobile/emulators/manager.py OU reaproveitando a infra existente de REA/ADB broker. 2) Frontend: fetch da lista, ligar launch/start/stop, mostrar status/ip ao vivo.
- **riscos:** Cada provider exige backend/credenciais proprios: Android SDK/AVD local (precisa KVM/HAXM), vPhone/REA (servidor+API key), Corellium (pago) | Sobreposicao com a infra REA/ADB ja existente — risco de duplicar arquitetura

### [telas-maquete] mobile/frida — Frida Instrumentation
- **status:** parcial | **effort:** grande
- **files:** web/src/app/(main)/mobile/frida/page.tsx, mobile/frida/hooks.py, tools/frida/advanced.py, cmd/neuroartex-mcp-server/main.go
- **fix:** 1) Go: criar /api/mobile/frida (GET templates, POST inject/deploy {script,target,device}, GET sessions/logs) fazendo proxy para mobile/frida/hooks.py / tools/frida/advanced.py. 2) Frontend: carregar templates do backend, ligar Deploy (escolher device/target/processo), streamar saida do hook (SSE — ja existe web/src/lib/sse.ts); editor para 'New Hook Script'.
- **riscos:** Frida exige o pacote frida/frida-tools + frida-server rodando num device/emulador rooteado; e intrinsecamente dinamico | Saida ao vivo precisa de streaming (SSE); deploy de hook e stateful por sessao

### [telas-maquete] mobile/binary — Binary Analysis (Radare2/IDA/Ghidra)
- **status:** parcial | **effort:** grande
- **files:** web/src/app/(main)/mobile/binary/page.tsx, mobile/ida/bridge.py, cmd/artex-android-surface/main.go
- **fix:** 1) Go: criar /api/mobile/binary (POST upload; POST r2 command -> exec radare2 -c numa sessao por binario; GET analise; launch IDA/Ghidra via mobile/ida/bridge.py). Manter sessao r2 viva por binario carregado. 2) Frontend: ligar Upload, enviar comandos r2 ao backend e renderizar saida real; detectar e exibir status 'installed/available' de cada ferramenta em vez de hardcode.
- **riscos:** Precisa de radare2/r2ghidra instalados (e opcionalmente Ghidra; IDA Pro e comercial) | Executar comandos r2 no servidor = risco de sandbox/exec; o status 'installed' deve ser detectado, nao hardcoded

### [pdf-mcp] Relatório PDF via Typst (report/pdf.go)
- **status:** parcial | **effort:** trivial (instalar typst no Kali ~5 min; adicionar ao Dockerfile ~15 min)
- **files:** report\pdf.go, server\server.go, Dockerfile.neuroartex
- **fix:** 1) USO IMEDIATO no Kali: instalar o binário typst (download do release estático em github.com/typst/typst, ou `cargo install typst-cli`), garantir que está no PATH do processo do servidor; depois GET /api/exploration/findings/export?format=pdf&company=...&dates=... já gera o PDF. Nenhuma mudança de código necessária. 2) PARA CONTAINER (conserto de código/config aqui): adicionar no estágio final do Dockerfile.neuroratex (e no Dockerfile principal, se for o que roda em prod) um passo que baixa o binário typst e copia para /usr/local/bin. 3) NIT opcional de robustez: escTypst (pdf.go:269) escapa # $ @ < > _ * mas não escapa barra-invertida nem crase; CVSSVector e Evidence entram em contextos de código (crase/```); entrada exótica poderia quebrar o compile. Baixo risco, mas vale escapar crase/barra nos campos crus.
- **riscos:** Sem typst instalado o recurso parece 'quebrado' mas na verdade está só faltando a dependência (501 é o comportamento esperado). | escTypst não escapa crase/barra-invertida: evidência/CVSS com esses caracteres pode fazer o typst compile falhar (erro 500) em casos raros.

### [pdf-mcp] MCP C2 (4 rotas: /api/c2, /api/c2/sessions, /api/c2/execute, /api/c2/generate)
- **status:** quebrado | **effort:** médio (~1-2 dias p/ ponte Go->Python das 4 rotas; + depende de C2 externo instalado/rodando)
- **files:** cmd\neuroartex-mcp-server\main.go, c2\c2_adapter.py, c2\c2_mcp_server.py, integration\tools_c2_bridge.go, server\server.go
- **fix:** Opção A (religar — médio): criar handlers Go em server/ registrados como /api/c2, /api/c2/sessions, /api/c2/execute, /api/c2/generate que fazem ponte para os adapters Python existentes (subprocess chamando c2/c2_adapter.py, ou falando com o c2_mcp_server.py), reusando integration/tools_c2_bridge.go. Depois as 4 tools funcionam — MAS só de verdade quando houver um framework C2 real rodando (Sliver/Cobalt Strike/teamserver) acessível. Opção B (honesta curta): remover essas 4 tools do MCP até a ponte existir. Depende de ferramenta externa no Kali (teamserver C2 + binários sliver-client/etc.).
- **riscos:** c2_execute injeta comandos em sessões reais de C2 — religar sem sandbox/escopo é perigoso; a annotation é wr (destrutivo) mas não há controle de autorização na ponte. | Requer frameworks C2 externos licenciados/instalados (Cobalt Strike é pago); sem eles as rotas existiriam mas falhariam no adapter.

### [pdf-mcp] MCP Mobile (7 rotas: scan, report, emulators x3, frida, ida)
- **status:** quebrado | **effort:** médio-grande (~2-4 dias p/ 7 pontes Go->Python; + stack mobile externa: MobSF/Frida/IDA/emulador)
- **files:** cmd\neuroartex-mcp-server\main.go, mobile\mobsf\integration.py, mobile\frida\hooks.py, mobile\ida\bridge.py, mobile\emulators\manager.py, server\server.go
- **fix:** Opção A (religar — médio/grande): criar handlers Go /api/mobile/scan, /api/mobile/report/{hash}, /api/mobile/emulators(+/{id}/start), /api/mobile/frida/inject, /api/mobile/ida/analyze que fazem ponte (subprocess/HTTP) para os módulos Python de mobile/. Opção B (honesta curta): remover as 7 tools até a ponte existir. De qualquer modo, DEPENDE DE FERRAMENTAS EXTERNAS no Kali: instância MobSF rodando (localhost:8000 + API key), Frida server, IDA Pro (licença paga), e emuladores Android (vphone/apksim/rea). Sem essas ferramentas as rotas existiriam mas não produziriam resultado.
- **riscos:** IDA Pro é licença paga; MobSF/Frida/emuladores exigem setup pesado no Kali — recurso não é 'só código'. | mobile_scan faz upload de APK/IPA para MobSF; cuidar de tamanho/limite e de onde o arquivo vem.

## feature-grande

### [C2] Operacoes autonomas do engine sao stubs (operation_plan, execute_technique, credential_dump, persistence, privesc, lateral_movement, generate_*)
- **status:** morto | **effort:** alto (execucao real) / baixo (apenas re-rotular honestamente)
- **files:** c2/operations/engine.py, integration/tools_c2_bridge.go
- **fix:** Decidir a intencao. Se devem ser reais: ligar execute_technique/credential_dump/etc. a camada de adapters (traduzir a tecnica MITRE em adapter.execute(session, command) contra o C2 configurado) — trabalho substancial, exige gates de autorizacao/escopo. Se sao so planejadores/metadados: re-rotular as descricoes das tools Go e os payloads de resultado para nao enganar LLM/operador (ex.: status:'plan_only'), mantendo execute_technique como auxilio de planejamento ou removendo-o. Correcao minima honesta = re-rotular (codigo-aqui, baixo); execucao real = feature-grande.
- **riscos:** Expor capacidades ofensivas reais ao LLM exige autorizacao/escopo/ledger antes de implementar de verdade | Implementacao real depende das features 1 e 3 (registro e config) estarem corrigidas

### [motor-de-risco] Admin/dashboard da runtime policy não está ligado (SetRuntimePolicy e leitores do log de decisões sem callers)
- **status:** parcial | **effort:** médio-grande (handlers HTTP + auth + UI; depende da feature 2)
- **files:** db/security_policy.go, server/server.go, guard/risk.go
- **fix:** Expor endpoints da Manager/server: GET/PUT runtime policy (usando GetRuntimePolicy/SetRuntimePolicy) e GET do log de decisões + summary (ListPolicyDecisions/PolicyDecisionSummary), com auth de operador. Depende de a feature 2 (tabela sec_policy_decisions) existir para o log ter dados e para os endpoints de leitura não darem 500. Front-end do dashboard de segurança é trabalho adicional. Escopo honesto: é o que falta para o operador controlar e auditar o motor de risco — hoje ele roda com defaults e é invisível.
- **riscos:** SetRuntimePolicy escreve read_only/fail_closed/risk_engine/egress/emergency_stop no settings — expor sem auth forte permite desligar o guard via API | ListPolicyDecisions/PolicyDecisionSummary dão erro até a tabela sec_policy_decisions existir (feature 2 é pré-requisito) | Sem este wiring, as features 1-3 funcionam mas ficam sem observabilidade/controle pelo operador

### [telas-maquete] workers/pool — Worker Pool
- **status:** parcial | **effort:** muito-grande
- **files:** web/src/app/(main)/workers/pool/page.tsx, cmd/neuroartex-mcp-server/main.go, web/src/lib/api.ts
- **fix:** Primeiro decidir a arquitetura: (a) mapear a tela no sistema existente de task/intent/agent (GET workers = intents ativos; modelos via /api/llm/profiles), ou (b) construir um subsistema novo de orquestracao (spawn/pause/stop worker, binding de modelo por tipo, metricas cpu/mem/uptime/jobs). Depois expor /api/workers + ligar fetch/acoes no frontend.
- **riscos:** Nao depende de Kali (e puro codigo), mas e um subsistema inteiro | Sobrepoe/duplica a execucao planner-intent ja existente (BaaRai) vs conceito de 'workers' do Artex — ambiguidade de escopo | cpu/mem/uptime exigem um modelo de processo real

### [telas-maquete] workers/queue — Job Queue
- **status:** parcial | **effort:** medio
- **files:** web/src/app/(main)/workers/queue/page.tsx
- **fix:** Depois que o backend de workers existir, adicionar GET /api/workers/jobs (ou /queue) e opcional cancel/retry, e fazer fetch aqui; se reaproveitar o sistema de intents/tasks, mapear na fila de intents ja existente (o frontend em si e trivial de ligar uma vez que o backend exista).
- **riscos:** Sem sentido sem o workers/pool (#pool) — bloqueado por ele | Se mapeado na fila de intents existente, encolhe em direcao a codigo-aqui; precisa acordar o modelo de job

### [pdf-mcp] MCP Workers (4 rotas: /api/workers, /spawn, /tasks, /models)
- **status:** morto | **effort:** remover = pequeno (~30 min); construir de verdade = grande (~1+ semana)
- **files:** cmd\neuroartex-mcp-server\main.go, agent\worker.go
- **fix:** Não há o que 'religar' — o subsistema de worker-pool/queue HTTP nunca foi implementado. Duas saídas: (1) HONESTA CURTA (código aqui): remover as 4 tools do MCP; (2) GRANDE: projetar e construir do zero um serviço de orquestração de workers (pool, fila, atribuição de modelos) + as 4 rotas, decidindo se reaproveita agent/worker.go. Recomendo (1) agora e (2) como feature de roadmap.
- **riscos:** Confundir agent/worker.go (interno) com um 'worker pool' orquestrável leva a estimativa errada; são coisas diferentes.

### [pdf-mcp] MCP Workflows (3 rotas: POST /api/workflows, /{id}/run, GET /{id})
- **status:** morto | **effort:** remover = pequeno (~30 min); construir de verdade = grande (~1+ semana)
- **files:** cmd\neuroartex-mcp-server\main.go, agent\finding_workflow.go
- **fix:** Mesma lógica dos Workers: nada a religar. (1) HONESTA CURTA (código aqui): remover as 3 tools do MCP; (2) GRANDE: construir motor de workflows (definição de steps, execução, status) + as 3 rotas. Recomendo (1) agora.
- **riscos:** finding_workflow.go não é um motor de workflow genérico; não dá pra só 'expor' ele nas rotas.
