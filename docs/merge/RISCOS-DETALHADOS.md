# Riscos reportados pelos agentes de merge

Arquivos resolvidos: 66 | arquivos com risco: 48 | riscos totais: 87

### server/assembly.go
- connectMCPForTask do Samuel (isolamento por-tarefa de MCP stdio via scopenet.New, incl. o caso especial hexstrike/run_scoped_mcp.sh) NAO e mais chamado no loop de conexao; o Neuro usa connectMCP + modelo de sandbox dele. A funcao continua definida em server/mcpdiscover.go, entao nao ha perda de simbolo AQUI. Porem mcpdiscover.go esta em conflito separado e, no estado atual, connectMCPForTask chama connectMCP(ctx, m) [2 args] que NAO bate com a assinatura do Neuro connectMCP(ctx, m, priv) [3 args] — risco de nao compilar no Linux, mas em OUTRO arquivo (mcpdiscover.go), de quem resolver aquele grupo.
- Sem risco de compilacao dentro de assembly.go: verifiquei que todos os simbolos usados existem na arvore mesclada com assinaturas compativeis — scopenet.WrapBash(CoreTool,*db.DB,int64), scopenet.NewTaskWebFetch, intercept.TargetScopeFromContext, agent.PortuguesePromptSeeds, agent.TranslateToolText/TranslateToolSchema, db.TranslateSystemPrompt/AddAgentToToolBinding/TranslateSystemTool, agent.SetToolResolve/OperatorTool/SandboxContextMissing, handleMCPToolsListError, applyTraceSearchDefaults, diagnoseBashTool.

### server/server.go
- chatGPTPlan (Sign in with ChatGPT) foi totalmente removido porque o Neuro removeu o pacote chatgptplan, que NAO existe na arvore mesclada (sem diretorio, sem nenhum import). Em server.go nao sobrou nenhuma referencia (0). RISCO CROSS-FILE: server_mgmt.go (em conflito, de outro grupo) ainda referencia s.chatGPTPlan nos handlers chatgpt-plan; ele PRECISA ser resolvido para o lado do Neuro tambem, senao NAO compila no Linux (s.chatGPTPlan indefinido, pacote chatgptplan ausente). O campo agent.Config.ChatGPTPlan ainda existe no pacote agent, mas nao e mais ligado a um TokenSource.
- Intake de criacao de tarefa do Samuel descartado (ScopeTargets/ExcludedTargets/ScopeRestrictions de engagement-scope, TestAccounts na criacao, CompletionMode no request) porque os helpers do servidor encryptTaskTestAccounts e o tipo de request taskTestAccountReq NAO existem na arvore mesclada — usei o fluxo createTaskWithContext do Neuro. Observacao: db.TaskCreateOptions ainda tem TestAccounts/InitialScopes/CompletionMode e db.PrepareEngagementScope existe, mas server.go nao os popula mais a partir do formulario. Consequencia: embora a rota+handler finishTaskManually (encerramento manual, usa t.CompletionMode) tenham sido preservados, pode nao haver mais caminho em server.go para DEFINIR CompletionMode="manual" na criacao.
- Modelo de auth antigo do Samuel descartado (passHash/authMu/initMu/loginLimiter/passHashLoaded/passHashAt) em favor do do Neuro (pwdVersion/pwdState/sessions/sessCache/setupMu/loginLimit/pwdLimit). Verifiquei que NENHUM arquivo da arvore mesclada referencia os campos descartados (s.passHash=0, s.loginLimiter=0, s.authMu=0, s.initMu=0), entao server.go fica consistente; mas auth.go (em conflito, outro grupo) tem de ser resolvido para o modelo do Neuro tambem.
- Bloco 24 (handler de update de finding): mantive a atribuicao obrigatoria do Neuro body.CVSSVector = &canonical (canonicalizacao CVSS) e descartei o log de mudanca de status do Samuel, que referenciava variaveis notified/from inexistentes no handler do Neuro (log so; sem impacto de compilacao).
- Menor: a rota /oast/{token} do Samuel agora passa pelo wrap securityHeaders+limitRequestBody do Neuro (o Samuel servia sem wrap). Callbacks OAST passam a receber headers de seguranca e limite de tamanho de corpo — provavelmente benigno, mas e uma mudanca de comportamento.
- Menor: o modelo de cache de chat-agent do Neuro (provCacheMu/provCacheGen/profChatAgents) e o helper newChatAgent standalone do Samuel (auto-merge em regiao comum) coexistem; ambos compilam (verificado: nenhuma referencia pendente a profMu), mas ha dois caminhos de construcao de ChatAgent que podem divergir em comportamento. Vem das regioes auto-merge (fora dos meus blocos de conflito).
- Sem quebra de compilacao esperada dentro do proprio server.go: verifiquei assinaturas dos handlers adicionados (listTaskSpecialistDispatches, taskAssetVersionIntelligence, finishTaskManually sao func(w,r)) e a existencia de todas as dependencias de regioes auto-merge (providerForAgentRoute, GetAgentLLMRoutes, SetTaskStatusGuarded, Engine.cancelExec, agent.AbortGoalMet, Engine.beginTaskOperation/decInflight, db Task.CompletionMode, loginLimiter/newLoginLimiter).

### server/task_llm.go
- isRetryableStreamError agora termina com 'return llmpool.EligibleForFailover(context.Background(), err)' (Samuel) em vez de 'return true' (Neuro). Compila (llmpool.EligibleForFailover existe em llmpool/pool.go:464), mas MUDA o comportamento: alguns erros transitorios que o Neuro re-tentava agora sao classificados pela politica conservadora do pool. Revisar se e o desejado.
- agentBindingProvider: adaptei o retorno para 's.providerForAgentRoute(agentKey, *id, prov, cfg), cfg, *id, true' (funcao do Samuel + 4o valor *id do Neuro). providerForAgentRoute existe (server/llmpool.go:427, ja usado em server.go) e e superset de poolForBinding, entao compila; apenas confirmar que a rota por agente e o caminho desejado para bindings.
- current() foi renomeado para currentFor(ctx) (assinatura do Neuro). Nenhum chamador do antigo current() de taskLLMRuntime restou no repo (os de mcp_lazy.go sao outro tipo) e os testes ja chamam currentFor(ctx); so quebraria codigo do Samuel fora do grupo que ainda chamasse o antigo current() sem ctx (nao encontrado).

### server/customtool.go
- runScriptTool: para Python com task e sem sandbox, a execucao agora passa por execPythonInScope do Samuel (isolamento de rede via scopenet), que NAO aplica a separacao de privilegio execPriv do Neuro (o caminho sem task continua em execPython(..., s.execPriv)). Combinei os dois modelos de isolamento por ramo; compila (scopenet.New/Command, Proxy.SocketPath/Close, agent.RunInfoFrom, s.execPriv, execScriptInSandbox todos verificados), mas a precedencia scopenet-vs-execPriv e um julgamento que precisa de revisao de seguranca.
- runHTTPTool: o proxy baseado em scopenet do Samuel foi descartado por ser estruturalmente incompativel com o pipeline de transporte do Neuro (que ja faz egress por task via recording proxy). Compila, mas se o produto depende especificamente de scopenet para a tool http, isso e uma divergencia de comportamento a revisar.
- Import github.com/BaaRai/NeuroArtex/scopenet foi adicionado e e usado (WrapBash e execPythonInScope); o pacote scopenet e seus simbolos foram verificados presentes no repo merge.

### server/conversations.go
- transcriptErrorSummary (helper do Samuel) ficou DEFINIDO mas sem chamador no resultado do merge (o call-site provavelmente resolveu para o lado Neuro). Compila (funcao de pacote nao usada e permitida em Go), mas e codigo morto — ligar no caminho de transcript do main-agent de task que o Samuel pretendia, ou remover.
- Acrescentei conversationWG.Add(1)/Done() em runTaskConversationSync (nao existia em nenhum dos lados para essa funcao especifica) espelhando o runConversationSync do Neuro, para preservar o rastreio de shutdown na nova rota de conversa de task; confirmar se e desejado.
- Simbolos todos verificados presentes: runParallelConversation/parallelProfileForAgent (server/conversations_parallel.go), metodos de despacho (db/task_specialist_runs.go), llmpool.EligibleForFailover, e os campos taskID/sourceTaskIDs/dispatchID em triggeredRun (server/server.go).

### server/server_mgmt.go
- pgListModels, branch chatgpt-plan (~linha 3252): chama s.chatGPTPlan.Models(r.Context()) e itera model.Slug. Essa API vem do módulo externo github.com/Autumn-27/norma (replace -> github.com/BaaRai/Norma v0.4.15), NÃO é usada em nenhum outro ponto da árvore merged (o Neuro removeu o único chamador) e não deu para verificar nesta máquina (sem Go e sem cache de módulo). O tipo chatgptplan.Manager e o método .Status() estão confirmados em server/server.go, e Models()/.Slug era a API do base, então provavelmente continua válida — mas CONFIRMAR no Linux; se o fork BaaRai/Norma mudou a assinatura de Models() ou renomeou o campo Slug, essa branch não compila (correção trivial: ajustar o mapeamento ou remover a branch, já que codex-cli/claude-cli são estáticos e independentes).

### server/orchestration.go
- Build-level, cross-group (not a defect in this file): the file uses the agent package (agent.PortuguesePromptSeeds, agent.SandboxContextMissing) and indirectly the db package, and both packages still contain UNRESOLVED conflict markers in other groups' files (agent/promptcatalog.go, agent/tools.go, agent/planner.go, agent/provider.go, agent/compaction.go; db/tasks.go, db/db.go, db/config.go, db/asset_intercept_match.go). The server package cannot compile on Linux until those are resolved.
- Depends on Samuel's tool-group helpers versionIntelTools/seedVersionIntelTools (server/version_intel.go) and taskSpecialistTools/seedTaskSpecialistTools (server/task_specialists.go); verified present and conflict-free in the merged tree, but a missing/renamed symbol there would break the hostTools/seed calls.
- Runtime (not compile): reporter seeding relies on agent.PortuguesePromptSeeds() still containing the "reporter" key (verified in agent/prompts_pt.go). If a later agent-package resolution drops that key, the reporter would be seeded with an empty prompt.

### server/engine.go
- Behavioral/design (resolved by adaptation, not a compile risk, worth a human sanity check): Neuro completes-and-cancels workers the moment goals settle (CompleteTaskIfGoalsSettled -> cancelExecIfCurrent), while Samuel waits for in-flight work. The merge keeps Neuro's fenced completion as the base and inserts Samuel's three gates (manual mode, active intents, pending task-specialist dispatches) as early breaks BEFORE completion, so completion is deferred while work is in flight and cancelExecIfCurrent becomes a safety net only. Both intents are preserved, but Neuro's timing assumption changes (completion may now span extra planning rounds).
- Build-level, cross-group (not a defect in this file): engine.go depends on the db package (SettleIntentClaim, SettleIntentClaimBlocked, ClaimPausedIntentToken, ActiveTaskSpecialistDispatches, and CompleteTaskIfGoalsSettled whose underlying db call lives in db/tasks.go) and the agent package (Abort* causes, harness.Reason*, SandboxContextMissing). Both packages still have UNRESOLVED conflict markers in other groups' files (notably db/tasks.go and several agent/*.go). The server package will not compile on Linux until those groups finish.
- Samuel-feature dependencies verified present and conflict-free: Task.CompletionMode (server/manager.go + db + dto), db.DB.ActiveTaskSpecialistDispatches(int64)(int,error) (db/task_specialist_runs.go), strconv import (engine.go:11), HasActiveIntent/HasOpenGoal (db/exploration.go). If a later db-package resolution changes the ActiveTaskSpecialistDispatches signature or drops CompletionMode, these two gates would fail to compile.
- Minor localization (non-compile): a few Neuro-added non-log strings remain English in an otherwise PT-BR product - the `stop` reason strings fed to checkpointUnfinished ('the turn limit of the run was reached', 'the time limit of the run was reached', 'the run ended without recording any result') and Neuro's checkpointUnfinished reason text. Left in English deliberately because they are Neuro's new stored data that Samuel never localized; translating them is out of scope for conflict resolution and could alter stored/compared values.

### server/mcpdiscover.go
- connectMCPForTask cai de volta para connectMCP(ctx,m,ExecPrivilege{}) com privilegio zero (sem exec-drop), porque a funcao do Samuel nao recebe ExecPrivilege. Comportamento pode diferir da intencao do Neuro; a reconciliacao das duas estrategias de isolamento (scopenet do Samuel vs sandbox+connectTaskMCP do Neuro) acontece no call-site em assembly.go, que esta em outro grupo e ainda em conflito.
- trMsg e as constantes errMCP* foram removidas pelo Neuro em toda a arvore e nao existem no merge; troquei a chamada do Samuel por um literal PT. ALERTA cross-file (fora do meu grupo): trMsg ainda e referenciado em server/notifier.go e server/server.go no working tree, entao o pacote nao compila ate esses serem resolvidos sem trMsg.

### server/goals.go
- Conflito D muda comportamento: quando HA provedor LLM mas a decomposicao retorna zero objetivos validos, a task deixou de falhar (o 'goal decomposition produced no valid goals' do Neuro) e passa a cair no fallback do Samuel (semeia o objetivo original como objetivo unico). Compila, mas sobrepoe a decisao deliberada do Neuro de tratar isso como falha de contrato do modelo.

### server/asset_intercept.go
- A validacao mais simples do Samuel e a mensagem de erro PT dele para domain_suffix ('Informe um dominio valido para o sufixo de subdominios') foram substituidas pela validacao estrita (em ingles) do Neuro. Comportamento: padroes de dominio agora sao canonicalizados/validados em vez de armazenados como texto livre (alinha com a camada de enforcement, conforme o comentario do Neuro). Sem risco de compilacao.

### server/testmain_test.go
- Removi o setup de desabilitar o loop de notificacao em background do Samuel porque notifyBackgroundDisabledEnv (e o gate em server.go) nao existem no merge — o Neuro removeu; manter causaria erro de simbolo indefinido. Se o grupo que resolve notifier.go/server.go restaurar essa const+gate, o flake de TestNotifyDeliveriesHistoryAndRetry pode voltar e o setenv precisaria ser re-adicionado (cross-file, fora do meu grupo).
- Removi ARTEX_LANG='ko' (localizacao coreana foi removida pelo Neuro; nada le ARTEX_LANG no codigo nao-teste do merge; o TestMain do Neuro nao setava). Sem impacto de compilacao.
- A suite do servidor no merge agora EXIGE ARTEX_TEST_PG_DSN (distinto de ARTEX_PG_DSN) para rodar contra banco (isolamento do Samuel, ja fixado no rabo compartilhado) — comportamento ja comprometido no merge, nao introduzido por mim.

### server/chat_llm_resolve_test.go
- Este teste agora guarda a semantica do Samuel para resolveChatAgent (agente sem binding ignora o pin da conversa e usa o default global). A guarda de regressao oposta do Neuro (perfil da conversa e honrado) nao se aplica ao resolveChatAgent do merge (server.go, outro grupo, que passa nil). Se a intencao do produto fosse a do Neuro, tanto server.go quanto este teste precisariam mudar; como esta no merge, estao consistentes. Sem risco de compilacao.

### agent/chat.go
- Chama resolveOutputLang() e langDirective(): dependem de agent/outputlang.go, AUSENTE na arvore mesclada (Neuro removeu; existe em artex/main e no base a5d4797). Sem restaurar esse arquivo, o pacote agent inteiro NAO compila.

### agent/compaction.go
- Rotulos internos PT do Samuel (Nos a resumir, Relacoes entre os nos, Origem comum) foram substituidos pela reescrita estruturada do Neuro (rotulos EN em fixed/lines); apenas o compressionSystemPrompt ficou em PT. Nao e risco de compilacao.

### agent/goals.go
- Chama resolveOutputLang()/langDirective(): dependem de agent/outputlang.go (AUSENTE). Sem restaura-lo o pacote nao compila.
- goalsDefaultTmpl (const EN) pode ter ficado sem uso; const de pacote sem uso NAO quebra compilacao em Go.

### agent/mainagent.go
- Chama resolveOutputLang()/langDirective(): dependem de agent/outputlang.go (AUSENTE). Sem restaura-lo o pacote nao compila.
- mainAgentDefaultTmplPt (Samuel) pode ter ficado sem uso; const sem uso nao quebra compilacao.

### agent/planner.go
- Chama resolveOutputLang()/langDirective(): dependem de agent/outputlang.go (AUSENTE). Sem restaura-lo o pacote nao compila.
- plannerDefaultTmpl (const EN) pode ter ficado sem uso; const sem uso nao quebra compilacao.

### agent/prompt.go
- langDirective usa langPhrase, langBare e defaultOutputLang, todos definidos em agent/outputlang.go, que esta AUSENTE (Neuro removeu; presente em artex/main e no base a5d4797). ESTE e o risco dominante: restaurar agent/outputlang.go (ex.: git checkout artex/main -- agent/outputlang.go) ou nenhum dos 7 arquivos de prompt compila. O arquivo esta fora da lista dos 14, por isso NAO foi recriado aqui.

### agent/promptcatalog.go
- Depende de db.TaskSpecialists (loop em BuiltinPromptSeeds) e das 5 consts de especialista; verificados presentes. Sem risco de compilacao identificado.

### agent/provider.go
- Perfil codex-cli: o case seta c.CodexCLI mas NAO existe newCodexCLIProvider nem dispatch em NewProvider (so ClaudeCLI despacha). Isso compila, mas o perfil codex-cli nao sobe um provider Codex real (lacuna funcional pre-existente do ramo do Samuel; correcao exigiria arquivo fora dos 14).
- ChatGPTPlan/TokenSource: campos mantidos; o wiring OAuth/transport pode viver em outro arquivo (nao verificado). Compila; verificar em runtime.
- newClaudeCLIProvider (provider_claude_cli.go), validateBedrockGateway/bedrockGatewayTransport, openAIContentCompatTransport e llmpool.IsClaudeUsageLimitMessage verificados presentes na arvore.

### agent/tools.go
- Nenhum risco de compilacao: CVECandidateAsset, LinkCVECandidateIntent, isOperatorManagedGoal, RequireIndependentSpecialistValidation, addProofState, pid/pidList, intp/idp/str verificados presentes; nao usa resolveOutputLang.

### agent/toolcatalog.go
- As novas chaves de ferramentas (js_apis/recon_versoes/inteligencia_cves) so sao uteis se as ferramentas correspondentes estiverem registradas em outro lugar; mapa de strings compila de qualquer forma. Sem risco de compilacao.

### agent/worker.go
- Chama resolveOutputLang()/langDirective(): dependem de agent/outputlang.go (AUSENTE). Sem restaura-lo o pacote nao compila.
- workerDefaultTmpl (const EN) ficou sem uso (troquei para workerDefaultTmplPt); const de pacote sem uso NAO quebra compilacao em Go.

### agent/prompt_test.go
- Usa OutputLanguage (var func) e SupportedOutputLangs, definidos em agent/outputlang.go (AUSENTE). Sem restaurar esse arquivo o teste nao compila. Os testes TestLangDirective* exigem que workerSystem/plannerSystem anexem langDirective (ja garantido) e que outputlang.go exista.

### agent/provider_quota_test.go
- A classificacao de quota agora depende de llmpolicy.IsQuotaExhaustedMessage, llmpool.IsClaudeUsageLimitMessage e dos marcadores chineses inline em provider.go; se o comportamento de llmpolicy/llmpool (pacotes externos) mudar, alguma assercao pode falhar. Compila; nenhuma string positiva fica sem cobertura na analise atual.

### merged/README.md
- Sem risco de compilação (documentação). Caveats: a URL de clone github.com/BaaRai/NeuroArtex foi inferida do caminho de import — confirmar o repositório real; os links de idioma README.ko.md/zh.md/es.md vêm do Samuel e podem não existir no repo mesclado.

### merged/start.sh
- O merge automático havia PERDIDO a definição RESTART_CODE=75 (ela ficava fora dos conflitos), mas o caso "$RESTART_CODE") permanecia no lado do Samuel; com set -u (linha 13) isso quebraria o supervisor no primeiro encerramento ('RESTART_CODE: unbound variable'). Restaurei RESTART_CODE=75 — valor confirmado em selfupdate/selfupdate.go, que sai com 75 ao aplicar a atualização. Sem risco de compilação (script sh); depende de curl e python3/venv para o auto-start do HexStrike, ambos presentes na imagem.

### merged/docker-compose.yml
- Nome de imagem 'artex-pt-daybreak:local' (Samuel) trocado por 'artex:local' (Neuro) por coerência com os demais serviços (artex-runner:local etc.); não há referência externa a nenhum dos dois, impacto apenas cosmético.
- DEEPSEEK_API_KEY é lida pelo Go do merge, mas NÃO é repassada ao contêiner artex pelo compose (nenhum dos lados repassava; OPENROUTER_API_KEY sim). DeepSeek via variável de ambiente no Docker não chega ao contêiner — cadastrar o perfil pela UI, ou acrescentar 'DEEPSEEK_API_KEY: ${DEEPSEEK_API_KEY:-}' ao environment.
- ARTEX_CHATGPT_AUTH_FILE, ARTEX_CHATGPT_REDIRECT_URI, ARTEX_CORS_ORIGINS e ARTEX_HEXSTRIKE_URL são repassadas mas NÃO têm leitor no código Go do merge (0 refs). O login por plano ChatGPT, o CORS e a URL do HexStrike (features do Samuel) podem ficar inertes a menos que o servidor mesclado implemente esses leitores (o Neuro usa ARTEX_FRAME_ANCESTORS/ARTEX_TRUSTED_PROXIES). ARTEX_RAG_MCP_URL tem 1 ref em db/db.go e está OK.

### merged/Dockerfile
- A cauda comum fixa 'USER client01' (não-root), mas o executor em-contêiner do Neuro (artex-exec uid 10001, usado só com ARTEX_SANDBOX=off) precisa de root para rebaixar privilégio; no modo degradado isso NÃO funcionará rodando como client01. O modo sandbox padrão (workers em contêineres separados via artex-runner) não é afetado.
- Os navegadores do Playwright são instalados em /root/.cache/ms-playwright (ENV comum do Neuro) enquanto o runtime roda como client01; a leitura depende de 'chmod 0711 /root'. O navegador compartilhado no painel (ARTEX_SHARED_BROWSER, desligado por padrão) pode não conseguir abrir o Chromium como client01; os navegadores dos workers não são afetados. O Samuel evitava isso com PLAYWRIGHT_BROWSERS_PATH=/ms-playwright (linha fora dos conflitos; não alterada).
- O fluxo do Samuel de 'compilar no Kali e COPY dist/amd64/artex' foi substituído por compilação dentro do Docker (stage build com build.sh). O build passa a exigir a toolchain multi-stage (Go 1.26, Node 22), fornecida pelo próprio Docker — não é mais preciso pré-compilar o binário no host.

### merged/.env.example
- ARTEX_BIND (Samuel) foi renomeada para ARTEX_BIND_ADDR (Neuro, que é o nome usado pelo compose/egress-guard); ARTEX_TAG (Samuel) foi substituída por ARTEX_IMAGE_TAG (ARTEX_TAG agora é variável morta: 0 refs no repo). Documentado em comentário no arquivo.
- ARTEX_CORS_ORIGINS e ARTEX_CHATGPT_REDIRECT_URI ficam como placeholders: não há leitor no Go do merge (0 refs). Sem risco de compilação (é template de .env).

### tasks/page.tsx
- The hybrid depends on web/src/app/(main)/function/tasks/_state/create-task-sheet.reducer.ts (Neuro's, OUT OF SCOPE, not modified). The dispatch calls I added use only existing actions (formFieldChanged with description/goal/selectedTemplateID, templateApplied, taskCreated, request/started, request/finished); if that reducer's action/CreateTaskForm types differ from what the summary recorded, those dispatches could fail to type-check. Confirmed against the imported names but the reducer file itself was not opened in this pass.
- Samuel's local const t = useTranslations('tasksPage') was dropped (his namespaced keys like create.* do not exist in Neuro's global @/i18n). All user-facing strings in the resolved regions now use either Neuro's global t('English key') or Samuel's hardcoded PT-BR literals, so no create.* key lookups remain; useTranslations is neither imported nor referenced in the file.

### lib/types.ts
- The format union now carries chatgpt-plan/codex-cli/claude-cli even though system/llm/page.tsx (Neuro base) no longer renders UI to configure chatgpt-plan/codex-cli. These are harmless extra union members for the frontend (no assertNever / exhaustive switch over format exists anywhere in the merged web tree, so adding members does not break compilation), but they imply a backend that can emit/accept those formats.

### lib/api.ts
- Samuel's methods finishTask (POST /tasks/{id}/finish), taskSpecialistDispatches (GET /tasks/{id}/specialists) and taskAssetVersionIntelligence call backend routes that come from Samuel's Go backend; if that backend is not part of the same merge on Kali, these calls compile but 404 at runtime. Frontend-only, no TS error.

### components/agent-editor.tsx
- Reads AgentDetail.llm_routes and writes patch.fallback_profile_ids / patch.parallel_profile_id via api.saveAgentConfig. Both the type field (types.ts) and the patch keys (api.ts) now exist, so it compiles; functionally it depends on Samuel's backend populating llm_routes on the agent GET and honoring those keys on PATCH.

### llm/page.tsx
- INCOMPATIBLE / Samuel feature not preserved: Samuel's CLI/keyless LLM-provider subsystem (UI + logic to add and configure chatgpt-plan / codex-cli / claude-cli providers) was discarded here because Neuro deliberately removed that subsystem and it cannot be reapplied through conflict blocks without rewriting Neuro's out-of-scope reducer body. Compiles cleanly, but on Linux the LLM settings page will not offer those provider-configuration controls, and a profile whose format is chatgpt-plan/codex-cli may render with Neuro's generic format selector showing no matching option. This is the one place Samuel's logic was genuinely dropped; flag for Samuel's review.

### detail/page.tsx
- Depends on Samuel's backend endpoints GET /tasks/{id}/specialists and POST /tasks/{id}/finish, and on Task.completion_mode being populated by the backend. All three exist in the merged frontend (types.ts + api.ts), so no TS error; runtime behavior needs Samuel's backend present.

### assets/page.tsx
- Minor i18n regression for Samuel: the asset-intercept kind groupings are now Neuro's English headers rather than Samuel's PT-BR grouping scheme. Display-only, compiles fine; note for later localization.

### _tabs/coverage-graph-tab.tsx
- The version-intelligence feature (VersionIntelligence + api.taskAssetVersionIntelligence) is Samuel-origin and absent from Neuro's HEAD, but it is fully present in the merged types.ts/api.ts, so the frontend compiles. It relies on Samuel's backend version-intelligence endpoint at runtime.

### db/asset_intercept_match.go
- Adaptation (not compile): the user-facing label for 'domain_suffix' is Samuel's Portuguese while 'fuzzy_domain' kept Neuro's English "Domain (fuzzy)" (Samuel's Chinese label dropped). Cosmetic label text only.

### guard/guard.go
- Verified CheckTaskToolScope(ctx, toolName string, raw json.RawMessage) (bool,string) exists in Neuro at intercept/task_tool_scope.go with a matching signature and had no other production caller, so wiring Samuel's gate is the only live use. No compile risk.

### db/config.go
- Behavioral (not compile): 'chatgpt-plan' is kept in the WHERE union and CLI normalization, but Neuro's tree has no provider implementation for it (0 refs); it only matters if selected at runtime.
- Behavioral (not compile): folding Samuel's dedicated CLI branch into Neuro's unified UPDATE path means switching an existing keyed profile to a CLI format no longer force-clears the stored api_key (documented inline).

### intercept/prompt.go
- Behavioral (not compile): Neuro's English judge consts live on only as unused *Legacy package-level identifiers (allowed in Go); the live judge prompt is Samuel's Portuguese.
- Behavioral (not compile): a judge reply in the English template format is handled only by the added English branch in ParseVerdict; the active prompt elicits Portuguese (PT+ZH parsed primarily).

### llmpool/pool.go
- Added a `regexp` import: a pre-existing merge defect left the common-region claudePlanLimitRe = regexp.MustCompile(...) without its import in either side's import block.
- Behavioral (not compile): hard-failure classification is the OR-union of Neuro's quota check with Samuel's IsClaudeUsageLimitMessage/IsCodexSessionExpiredMessage, so the breaker now also trips on those; ErrExhausted message text is Samuel's Portuguese.

### llmpool/pool_test.go
- Test-behavior (not compile): Samuel's 'status 403: forbidden' = no-failover assertion was removed to align with Neuro's always-failover-on-403 policy now in pool.go; the other 403 assertions (safety policy / billing) remain.

### db/schema.sql
- Runtime-only (not compiled): the unioned format CHECK is permissive; a format value with no provider implementation on one lineage (e.g. chatgpt-plan) is accepted by the constraint and would only fail when actually exercised, not at schema apply.

### db/db.go
- Behavioral (not compile): the single 'browser' MCP row is launched via Neuro's playwright-mcp binary; Samuel's ./browser/run_mcp.sh launcher and its npx migration were dropped (one command per row, genuinely incompatible). Samuel's other MCPs and visibility links still bind to the 'browser' row by name.
- Behavioral (not compile): builtinAgents carries Samuel's PT-BR agent descriptions; Neuro's longer English descriptions were not merged in (product is PT-BR).
- Runtime (not compile): the expanded api-recon and new js-api-tests entries reference agent keys (diff_historico_js, logica_negocio, owasp_*) seeded outside db.go; if those agents are not seeded the skill-visibility binds are harmless no-ops.

### db/tasks.go
- Behavioral (not compile): CreateTaskWithContext uses Neuro's NormalizePlanHeartbeat and TaskMode-aware coverageEnabled; Samuel's lowercase normalizeHeartbeat variant and simple coverageEnabled were dropped. normalizeHeartbeat is not defined anywhere in the tree, so there is no undefined/unused-symbol error.
- No compile risk identified: Samuel's CompletionMode is fully integrated (struct fields + persisted completion_mode + scanned), all referenced Samuel symbols/types and the completion_mode column verified present, duplicate InterceptRules field removed, INSERT and scan arities verified.
