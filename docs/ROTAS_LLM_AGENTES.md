# Rotas de LLM dos agentes

Configuração aplicada ao ARTEX em 28/12/2026. A ordem é principal → reserva 1 → reserva 2. A execução paralela permanece desligada.

A troca automática só ocorre em falhas técnicas ou de cota antes de uma saída ou ação de ferramenta. Recusas de segurança não acionam outra LLM. A reserva GPT-6.2 Sol API pode gerar cobrança quando utilizada.

| Agente | Função | Principal | Reserva 1 | Reserva 2 |
|---|---|---|---|---|
| `auto` | Operação da plataforma | Claude Sonnet 5 | Claude Opus 5 | GPT-6 Sol OAuth (max) |
| `diff_historico_js` | Comparação histórica de JS | Sol Daybreak Ultra | Claude Mythos 5.1 | Claude Opus 5 |
| `inteligencia_cves` | Correlação de versões e boletins | Claude Mythos 5.2 | Sol Daybreak Ultra | Claude Opus 5 |
| `js_apis` | Testes de JS e APIs | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `logica_negocio` | Fluxos e estados de negócio | Sol Daybreak Ultra | Claude Mythos 5.2 | Claude Opus 5 |
| `owasp_a01` | Controle de acesso | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a02` | Configuração | Sol Daybreak Ultra | Claude Sonnet 5 | GPT-6.2 Sol API |
| `owasp_a03` | Cadeia de suprimentos | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a04` | Criptografia | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a05` | Injeção | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a07` | Autenticação | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a08` | Integridade | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `owasp_a09` | Logs e alertas | Sol Daybreak Ultra | Claude Sonnet 5 | GPT-6.2 Sol API |
| `owasp_a10` | Condições excepcionais | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `pentest` | Teste ofensivo independente | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `pesquisa_interna` | Consulta ao RAG | Claude Sonnet 5 | Sol Daybreak Ultra | Claude Opus 5 |
| `recon_versoes` | Produto e revisão de pacote | Claude Mythos 5.2 | Sol Daybreak Ultra | Claude Mythos 5.1 |
| `reporter` | Redação de relatório | Claude Opus 5 | Claude Sonnet 5 | GPT-6 Sol OAuth (max) |
| `retester` | Reprodução de achados | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `steroids` | Execução de ferramentas HexStrike | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |
| `validador_independente` | Reprodução independente | Sol Daybreak Ultra | Claude Opus 5 | GPT-6.2 Sol API |
| `goals` | Decomposição de objetivos | Claude Sonnet 5 | Sol Daybreak Ultra | Claude Opus 5 |
| `mainagent` | Coordenação e conversa da tarefa | Sol Daybreak Ultra | Claude Opus 5 | GPT-6.2 Sol API |
| `planner` | Planejamento da exploração | Sol Daybreak Ultra | Claude Opus 5 | GPT-6.2 Sol API |
| `worker` | Execução da intenção | Sol Daybreak Ultra | Claude Mythos 5.2 | GPT-6.2 Sol API |

Os perfis Claude Code 5.1, 5.2, Opus e Sonnet têm acesso cyber informado pelo usuário e responderam a um teste simples de acesso nesta instalação. O perfil GPT-6.2 Sol API respondeu à chamada de teste. Os modelos foram distribuídos por função e pela preferência de usar Daybreak nas ações ofensivas; isso não substitui medições de qualidade em tarefas reais.

Referências: [Daybreak no Codex CLI](https://help.openai.com/en/articles/20001607-using-daybreak-in-codex-cli) e [visão geral dos modelos Claude](https://platform.claude.com/docs/en/models/overview).
