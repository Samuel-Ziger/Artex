# Rotas de LLM dos agentes

Configuração aplicada ao banco desta instalação em 01/01/2027. Os 48 agentes ativos usam uma LLM principal e duas reservas ordenadas. Há 21 principais Codex CLI, 17 Claude CLI e 10 OpenAI API. A execução paralela está desligada e as seis tarefas existentes continuam pausadas.

| Principal | Esforço | Agentes | Reserva 1 | Reserva 2 |
|---|---|---|---|---|
| Codex Sol 6 Daybreak | ultra | `owasp_a05`, `pentest`, `rce`, `validador_independente` | Claude Mythos 5.2 | Codex Terra 5.6 |
| Codex Sol 5.6 Daybreak | ultra | `path_traversal`, `redes`, `retester`, `sqli` | Claude Opus 5.5 | Codex Luna 6 |
| Codex Terra 5.6 Daybreak | ultra | `auto`, `aws`, `dotnet`, `owasp_a02`, `owasp_a03`, `owasp_a10`, `planner`, `steroids`, `worker` | Claude Sonnet 5.5 | Codex Luna 6 |
| Codex Luna 6 Daybreak | max | `cache_cdn`, `dns_takeover`, `goals` | Claude Sonnet 5.5 | Codex Terra 5.6 |
| Codex Luna 5.6 Daybreak | max | `exposicao_pii` | Claude Sonnet 5 | Codex Terra 5.6 |
| Claude Mythos 5.2 Cyber | max | `concorrencia_idempotencia`, `logica_negocio`, `owasp_a01`, `owasp_a07`, `webhooks_integracoes` | Codex Sol 6 | Claude Opus 5.5 |
| Claude Mythos 5.1 Cyber | max | `ad_privilegios`, `cloud_iam`, `oracle`, `owasp_a08` | Codex Sol 5.6 | Claude Mythos 5.2 |
| Claude Opus 5.6 Cyber | max | `mainagent` | Codex Terra 5.6 | Claude Opus 5.5 |
| Claude Sonnet 5.6 Cyber | max | `js_apis`, `supabase`, `websocket_sse` | Codex Terra 5.6 | Claude Sonnet 5.5 |
| Claude Sonnet 5.5 Cyber | max | `firebase_baas`, `mobile_api` | Codex Luna 6 | Claude Sonnet 5.6 |
| Claude Sonnet 5 Cyber | max | `owasp_a04`, `upload_processamento` | Codex Luna 5.6 | Claude Sonnet 5.5 |
| OpenAI API Astra 6.3 | max | `revisor_gravidade` | Claude Opus 5.6 | Codex Terra 5.6 |
| OpenAI API Sol 6.2 | max | `reporter` | Claude Opus 5.5 | Codex Terra 5.6 |
| OpenAI API Sol 6.2 | max | `inteligencia_cves` | Codex Luna 6 | Claude Sonnet 5.5 |
| OpenAI API Sol 6.1 | max | `governanca` | Claude Opus 5 | Codex Terra 5.6 |
| OpenAI API Sol 6.1 | max | `negocio_publico`, `pesquisa_interna` | Codex Luna 5.6 | Claude Sonnet 5 |
| OpenAI API Sol 6.1 | max | `diff_historico_js` | Codex Luna 6 | Claude Sonnet 5.5 |
| OpenAI API Sol 6.1 | max | `cvss` | Claude Sonnet 5.5 | Codex Terra 5.6 |
| OpenAI API Sol 6.1 | max | `owasp_a09`, `recon_versoes` | Claude Sonnet 5 | Codex Terra 5.6 |

Os especialistas que executam testes ofensivos permanecem principalmente no Codex Daybreak ou Claude Cyber. A API OpenAI está configurada com salvaguardas `standard`, sem herdar o Daybreak da conta Codex CLI. Os agentes analíticos usam a API para distribuir a carga. Os modelos Codex compartilham a cota da mesma conta Codex; os Claude compartilham a cota da mesma conta Claude.

## Pool global e perfis aguardando crédito

O pool global de reserva contém somente Codex Sol 6 e Sol 5.6. Os perfis Mistral Medium (#20) e DeepSeek (#21) permanecem cadastrados, com as chaves preservadas, mas estão excluídos do pool e não aparecem em nenhuma rota de agente enquanto não houver crédito. O perfil OpenAI API Terra 6.1 (#19) também está cadastrado, porém não foi atribuído a um agente sem teste de funcionamento.

O ARTEX troca para uma reserva em falhas técnicas ou de cota antes de executar uma ferramenta. Recusas de segurança não acionam troca automática. As chaves da API são criptografadas no banco; o valor armazenado não serve para testar a API diretamente. Ainda não há execução de agente registrada após esta redistribuição porque as tarefas estão pausadas.

Referências: [Daybreak](https://developers.openai.com/api/docs/guides/daybreak), [preços da OpenAI API](https://platform.openai.com/pricing/) e [Cyber Verification Program do Claude](https://support.claude.com/en/articles/14604842-cyber-verification-program).
