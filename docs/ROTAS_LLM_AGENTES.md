# Rotas de LLM dos agentes

Configuração aplicada ao banco desta instalação em 01/01/2027. Os 48 agentes ativos têm uma LLM principal e duas reservas ordenadas. A execução paralela continua desligada. As seis tarefas existentes permanecem pausadas. A tabela inicial registra a distribuição Codex/Claude anterior à inclusão dos perfis de API; as alterações atuais estão abaixo.

| Principal | Esforço | Agentes | Reserva 1 | Reserva 2 |
|---|---|---|---|---|
| Codex Sol 6 Daybreak | ultra | `owasp_a05`, `pentest`, `rce`, `validador_independente` | Claude Mythos 5.2 | Codex Terra 5.6 |
| Codex Sol 5.6 Daybreak | ultra | `path_traversal`, `redes`, `retester`, `sqli` | Claude Opus 5.5 | Codex Luna 6 |
| Codex Terra 5.6 Daybreak | ultra | `auto`, `aws`, `dotnet`, `owasp_a02`, `owasp_a03`, `owasp_a10`, `planner`, `steroids`, `worker` | Claude Sonnet 5.5 | Codex Luna 6 |
| Codex Luna 6 Daybreak | max | `cache_cdn`, `cvss`, `diff_historico_js`, `dns_takeover`, `goals`, `inteligencia_cves` | Claude Sonnet 5.5 | Codex Terra 5.6 |
| Codex Luna 5.6 Daybreak | max | `exposicao_pii`, `negocio_publico`, `owasp_a09`, `pesquisa_interna`, `recon_versoes` | Claude Sonnet 5 | Codex Terra 5.6 |
| Claude Mythos 5.2 Cyber | max | `concorrencia_idempotencia`, `logica_negocio`, `owasp_a01`, `owasp_a07`, `webhooks_integracoes` | Codex Sol 6 | Claude Opus 5.5 |
| Claude Mythos 5.1 Cyber | max | `ad_privilegios`, `cloud_iam`, `oracle`, `owasp_a08` | Codex Sol 5.6 | Claude Mythos 5.2 |
| Claude Opus 5.6 Cyber | max | `mainagent`, `revisor_gravidade` | Codex Terra 5.6 | Claude Opus 5.5 |
| Claude Opus 5.5 Cyber | max | `reporter` | Codex Terra 5.6 | Claude Opus 5 |
| Claude Opus 5 Cyber | max | `governanca` | Codex Terra 5.6 | Claude Opus 5.5 |
| Claude Sonnet 5.6 Cyber | max | `js_apis`, `supabase`, `websocket_sse` | Codex Terra 5.6 | Claude Sonnet 5.5 |
| Claude Sonnet 5.5 Cyber | max | `firebase_baas`, `mobile_api` | Codex Luna 6 | Claude Sonnet 5.6 |
| Claude Sonnet 5 Cyber | max | `owasp_a04`, `upload_processamento` | Codex Luna 5.6 | Claude Sonnet 5.5 |

O ARTEX troca para uma reserva em falhas técnicas ou de cota antes de executar uma ferramenta. Recusas de segurança não acionam troca automática. Os cinco modelos Codex estão marcados como disponíveis para Daybreak Blue no catálogo local. O Claude CLI mostrou Opus/Sonnet 5.5 e 5.6; Opus 5.5 e Sonnet 5.5 já tinham uso registrado, e Opus 5.6 e Sonnet 5.6 responderam a uma chamada curta com esforço `max` nesta instalação em 01/01/2027.

Todos os modelos Codex compartilham a cota da mesma conta Codex; todos os Claude compartilham a cota da mesma conta Claude. A distribuição entre modelos não amplia essas cotas.

## Perfis de API e distribuição atual

| Perfil | Modelo e esforço | Estado | Agentes vinculados |
|---|---|---|---|
| OpenAI API Astra 6.3 | `gpt-6.3-astra` · `max` | Chave cadastrada; teste HTTP 200; fora do pool global | `revisor_gravidade` |
| OpenAI API Sol 6.2 | `gpt-6.2-sol` · `max` | Chave cadastrada; teste HTTP 200; fora do pool global | `reporter`, `inteligencia_cves` |
| OpenAI API Sol 6.1 | `gpt-6.1-sol` · `max` | Chave cadastrada; teste HTTP 200; fora do pool global | `governanca`, `negocio_publico`, `pesquisa_interna`, `diff_historico_js` |
| OpenAI API Terra 6.1 | `gpt-6.1-terra` · `max` | Chave cadastrada; teste ainda não observado; fora do pool global | Nenhum |
| Mistral Medium 3.5 API (aguardando acesso) | `mistral-medium-3-5` · `high` | Sem chave; Free sem chamadas API; fora do pool global | Nenhum |

Os sete agentes vinculados à API mantêm o modelo anterior como reserva 1 e outro Codex/Claude como reserva 2. Os agentes que executam testes ofensivos mantêm Codex Daybreak e Claude Cyber como principais. Os perfis OpenAI API enviam `access_programs.cyber=standard` explicitamente; a aprovação pessoal Daybreak do Codex CLI não se aplica à chave API. O Medium 3.5 está depreciado e tem retirada prevista para 30/04/2027; o Le Chat Free não oferece uma rota de API para os agentes.

Referências: [Daybreak](https://developers.openai.com/api/docs/guides/daybreak), [modelo OpenAI Sol 6.2](https://developers.openai.com/api/docs/models/gpt-6.2-sol), [limites da Mistral](https://docs.mistral.ai/admin/billing-usage/usage-limits/), [Mistral Medium 3.5](https://docs.mistral.ai/models/mistral-medium-3-5-26-04), [Cyber Verification Program](https://support.claude.com/en/articles/14604842-cyber-verification-program) e [esforço do Claude](https://platform.claude.com/docs/en/build-with-claude/effort).
