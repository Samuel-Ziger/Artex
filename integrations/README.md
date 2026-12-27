# Codex CLI no ARTEX

`codex_sol_mcp.py` expõe a ferramenta MCP `run_sol_daybreak`. Ela inicia o Codex
CLI da conta local com `gpt-6-sol` (ou `gpt-5.6-sol`), Daybreak Blue e esforço
Ultra por padrão. Os parâmetros da ferramenta permitem escolher o modelo Sol,
o esforço e o sandbox. O diretório de trabalho é esta instalação do ARTEX.

O Codex CLI usa sua própria autenticação, seus MCPs e as skills disponíveis
nessa conta. O ARTEX não copia os tokens do Codex. `codex_mcp_proxy.py` também
pode iniciar diretamente um MCP stdio já cadastrado em `~/.codex/config.toml`;
esta instalação usa o servidor `mind`.

Para executar as próprias tarefas do ARTEX com Daybreak, selecione um perfil LLM
do formato `codex-cli`, modelo `gpt-6-sol` ou `gpt-5.6-sol` e esforço `ultra`.
Cada chamada do agente passa pelo Codex CLI local, que carrega o MCP Mind e as
skills da conta. As chamadas das ferramentas do ARTEX voltam ao ARTEX para
execução e registro. O perfil `chatgpt-plan` usa o OAuth direto e não ativa
Daybreak: um teste desse caminho retornou `access_programs.cyber: standard`.

A ferramenta MCP `run_sol_daybreak` continua disponível para chamadas pontuais.
Ela não muda o provedor LLM da tarefa. O provedor `codex-cli` é o caminho para
usar Daybreak Blue e Ultra em todas as rodadas do modelo durante a tarefa.

Os scripts exigem Python 3.11 ou superior e um Codex CLI instalado na conta
que executa o ARTEX. O serviço ARTEX precisa rodar nessa conta, com acesso ao
seu `HOME`, para encontrar a configuração local do Codex.
