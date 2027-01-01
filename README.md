<div align="center">

<img src="web/public/neuroartex-logo.svg" width="200" alt="NeuroArtex Logo" />

# NeuroArtex

**Sistema autônomo de testes de segurança com múltiplos agentes de IA (Red Team & Pentest)**<br>
Backend em Go · interface em Next.js · dados em PostgreSQL

*Fork aprimorado do ARTEX — 21 ferramentas extras de Worker, motor de avaliação de risco, API de gestão C2, 65 skills ofensivas, 29 configs MCP, relatórios em PDF*

A interface e as respostas geradas usam **português do Brasil por padrão**. Em **Sistema → Configurações → Idioma de exibição**, também é possível escolher inglês, coreano, chinês, espanhol ou japonês.

Documentação principal em português do Brasil.

[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](https://go.dev)
[![Next.js](https://img.shields.io/badge/Next.js-16.5-000000.svg)](https://nextjs.org)

</div>

---

> ## 🚨 Uso autorizado
>
> Use este projeto **somente em ambientes próprios ou com autorização explícita por escrito**, dentro do escopo combinado. O ARTEX pode automatizar reconhecimento, exploração e outras etapas de um teste de segurança; o uso indevido pode causar danos reais.
>
> Não execute varreduras, sondagens ou exploração em sistemas de terceiros sem permissão. Para aprender e validar o funcionamento, use laboratórios isolados, como OWASP Juice Shop ou DVWA. Consulte o [material de defesa e detecção](detections/README.md) e a seção [Licença e responsabilidade](#licença-e-responsabilidade).

O ARTEX coordena agentes baseados em modelos de linguagem para **dividir objetivos, usar ferramentas e registrar ativos, fatos e vulnerabilidades em grafos**. O backend em Go pode incorporar a interface Next.js em um único executável. O PostgreSQL armazena os dados da aplicação.

Esta edição deriva do projeto [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX), distribuído sob AGPL-3.0. Os prompts padrão dos agentes, a interface, os relatórios e as respostas foram adaptados para português do Brasil. Evidências e trechos técnicos preservam o texto original.

## Índice

- [Recursos desta edição](#recursos-desta-edição)
- [Recursos do NeuroArtex (motor ofensivo)](#recursos-do-neuroartex-motor-ofensivo)
- [Capturas de tela](#capturas-de-tela)
- [Instalação e primeira execução](#instalação-e-primeira-execução)
- [Configuração](#configuração)
- [Arquitetura](#arquitetura)
- [Defesa e detecção](#defesa-e-detecção)
- [Desenvolvimento](#desenvolvimento)
- [Licença e responsabilidade](#licença-e-responsabilidade)

## Recursos desta edição

- **Saída em vários idiomas:** português do Brasil por padrão, com cinco outros idiomas selecionáveis. Comandos, URLs, código e logs brutos mantêm sua forma original para preservar as evidências.
- **Provedores de modelo:** chaves de API, endpoints compatíveis com OpenAI e conexão de um plano ChatGPT elegível por OAuth. O cadastro e o teste de conexão ficam em **Sistema → LLM**.
- **Codex CLI com Daybreak:** o provedor `codex-cli` lê o catálogo da instalação local e oferece os modelos Daybreak Blue visíveis para a conta. Sol e Terra usam até `ultra`; Luna usa até `max`. As skills e os servidores MCP configurados no Codex podem ser consultados por ele; as ferramentas do ARTEX continuam sendo executadas e registradas pelo ARTEX.
- **Claude Code e OpenRouter:** perfis `claude-cli` usam a sessão autenticada do Claude Code. Nesta instalação, os perfis Cyber incluem Mythos 5.1/5.2, Opus 5/5.5/5.6 e Sonnet 5/5.5/5.6 com esforço `max`. O acesso efetivo depende da conta Anthropic e da cota disponível. Perfis `openrouter` aceitam chave, URL e identificador de modelo configurados na interface.
- **RAG e HexStrike:** o Compose inicia o HexStrike e pode ativar o RAG local em um serviço isolado, com os arquivos montados somente para leitura. Os agentes Pesquisa Interna e Steroids recebem apenas o MCP correspondente.
- **Versões e CVEs candidatas:** ao encontrar um serviço ou aplicação numa tarefa ativa, o agente Reconhecimento de versões registra produto, versão, distribuição, revisão do pacote, método, evidência, data e confiança por campo. Uma nova observação aciona o agente Inteligência de CVEs, que consulta boletins do fornecedor e da distribuição antes de correlacionar CVE.org, NVD e OSV. O CISA KEV só altera a prioridade. As candidatas aparecem no painel do ativo e geram uma pista para o planejador quando há uma condição concreta a verificar. Uma CVE candidata não é uma vulnerabilidade confirmada; somente o worker pode registrar um achado após reproduzir a falha. PoCs públicas ficam como referência, sem execução automática. Tarefas pausadas não recebem novas análises.
- **Observabilidade e defesa:** grafos de ativos e exploração, histórico das etapas, guia de defesa, regras de detecção e indicadores.

## Recursos do NeuroArtex (motor ofensivo)

Esta edição integra o motor ofensivo do NeuroArtex: além das ~50 ferramentas nativas do ARTEX, o LLM do Worker recebe **21 ferramentas extras** e decide de forma autônoma quando usá-las conforme o contexto da tarefa.

- **Motor de avaliação de risco (guard chain):** toda chamada de ferramenta passa por um `RiskEvaluator` antes de executar — verificação de honeypot, correlação de indicadores de ameaça (IOCs), regras Sigma sobre comandos de shell e classificação passiva de WAF (7 fornecedores). Vereditos: `block` (crítico), `pause` → aprovação humana (alto), `restrict` → somente leitura (médio), `allow`. Ligado em `guard/guard.go`.
- **21 ferramentas extras do Worker:** detecção de prompt injection, requisições com impersonação de fingerprint TLS, geração de payloads evasivos de WAF (XSS/SQLi/CMDi/SSRF/XXE/SSTI), pontuação de evasão de EDR, listener OOB (HTTP/DNS), perfis de adversários (15 grupos APT), skills de ICS/OT, catálogo de LOLBins, correlação de credenciais, detecção de honeypots/canários e as ferramentas de C2.
- **API de gestão de C2:** endpoints HTTP sob `/api/neuroartex/c2` para listar, adicionar, remover e testar frameworks de C2 e listar sessões/beacons. 8 adaptadores Python em `c2/adapters/` (Cobalt Strike, Sliver, Havoc, Mythic, Brute Ratel C4, Metasploit, Empire, Adaptix); configure em `c2/c2-config.json`.
- **Relatórios em PDF:** geração de relatórios de pentest via [Typst](https://typst.app/) (requer o binário `typst` no PATH): capa, sumário executivo, barras de gravidade, achados com CVSS/evidência e metodologia (`GET /api/findings/export?format=pdf`).
- **Revalidação automática de achados (auto-vote):** reteste automático e independente de achados de baixa confiança (opcional, em Configurações → `neuroartex_auto_vote`), usando o sistema de reteste nativo do ARTEX.
- **Stealth, shield e evasão:** motor de evasão de WAF (8 perfis, 7 categorias de payload, 10 codificações, impersonação TLS), escudo de prompt injection (sanitização antes de a saída chegar ao agente) e base de pontuação de evasão de EDR (6 plataformas).
- **AD e credenciais:** análise de caminhos de ataque em Active Directory (importação BloodHound, caminho mínimo de Dijkstra, 35+ técnicas, ADCS ESC1–ESC13) e inteligência de credenciais entre serviços (9 tipos, spray ciente de bloqueio, análise de senha).
- **Skills, MCPs e agentes:** 65 categorias de skills (arquivos markdown com comandos reais), 29 definições de servidores MCP pré-configuradas em `mcp/configs/` (detecção automática com `./scripts/setup-mcps.sh`) e 533 definições de agentes ofensivos em `agents_md/` (do NeuroSploit).

## Capturas de tela

As imagens abaixo mostram telas de uma execução de exemplo. A interface pode ser alterada para português nas configurações.

<p align="center">
  <img src="screenshots/tasks.png" width="900" alt="Lista de tarefas"><br>
  <sub><b>Tarefas:</b> objetivos, progresso e estado das execuções.</sub>
</p>

<p align="center">
  <img src="screenshots/findings.png" width="900" alt="Lista de achados"><br>
  <sub><b>Achados:</b> resultados por gravidade, estado, ativo e tarefa, com exportação em CSV.</sub>
</p>

<p align="center">
  <img src="screenshots/chat.png" width="900" alt="Conversa durante a execução"><br>
  <sub><b>Conversa:</b> acompanhamento da execução e envio de orientações ao agente.</sub>
</p>

O [grafo de exploração](screenshots/graph.png) mostra a relação entre ativos, intenções, fatos e achados.

## Instalação e primeira execução

### Instalação em um comando

Requisitos: Docker Engine com acesso ao socket local, Docker Compose **v2.20 ou superior**, Buildx e espaço livre para compilar as imagens (recomendamos 15 GB na primeira instalação). Execute como seu usuário normal, com acesso ao Docker; **não use `sudo` no instalador**. O instalador não altera outros projetos Docker nem aceita variáveis exportadas que substituam as credenciais e o nome do projeto salvos no `.env`.

```bash
git clone https://github.com/Samuel-Ziger/Artex.git
cd Artex
./install.sh
```

O `install.sh` cria um `.env` privado, gera senha aleatória para o PostgreSQL e token do runner, usa nomes próprios para o projeto, as redes e as imagens, compila o painel com a interface integrada e constrói as imagens do runner, worker, proxy de saída e HexStrike. Em seguida inicia os serviços e só conclui quando `/api/health` responde. Uma nova execução preserva a senha, o token, o banco e os dados existentes.

O **RAG é opcional**. Para ativar seu MCP, defina `ARTEX_RAG_PATH` no `.env` com o caminho do projeto que contém `mcp_server.py` e execute `./install.sh` novamente. O instalador valida o arquivo, habilita o perfil `rag`, compila o serviço e monta o diretório somente para leitura. Sem esse caminho, o ARTEX inicia normalmente e mantém a pesquisa interna desativada.

No Docker Desktop para macOS, Windows ou Linux, o instalador seleciona o arquivo `docker-compose.desktop.yml`, que usa volumes nativos para dados, chaves e skills. Se `./data` ou `./keys` já contiverem arquivos de uma execução anterior, ele para antes de iniciar: consulte a [migração para volumes do Desktop](INSTALL.md#docker-desktop-on-windows-and-macos) para preservar esses arquivos.

### Primeiro acesso

Abra <http://127.0.0.1:8787/setup>. A página **`/setup` cria a senha inicial do administrador**; ela não instala programas. Consulte o token gerado no seu terminal, sem enviá-lo a ninguém:

```bash
docker compose logs artex | grep 'Setup token for the /setup page'
```

Depois do login, cadastre e teste ao menos uma LLM em **Sistema → LLM**. Sem uma LLM configurada, o painel abre, mas o motor de tarefas fica ocioso. O arquivo `setup.sh` existe por compatibilidade e chama o mesmo `install.sh`; o instalador recomendado é `./install.sh`.

### Iniciar, conferir e parar

Dentro da pasta do projeto:

```bash
docker compose up -d --no-build       # iniciar novamente, sem recompilar
docker compose ps                     # estado dos serviços
curl -fsS http://127.0.0.1:8787/api/health
docker compose down                   # parar; preserva os volumes e dados
```

O painel escuta em `127.0.0.1:8787`. O PostgreSQL usa um volume próprio; `./data`, `./keys`, `./skills` e `./.secrets` persistem no host. Nunca use `docker compose down -v` se quiser manter o banco. Para atualizar o código e todas as imagens, atualize o checkout e execute `./install.sh` novamente.

### Compilação local avançada

O binário local exige Go, Node.js/npm, PostgreSQL e Linux com isolamento dos agentes. O processo precisa iniciar como root para reduzir os agentes ao UID 10001, e esse UID precisa conseguir percorrer o caminho do executável. Em uma pasta pessoal com permissão `0700`, `sudo ./start.sh` ainda pode falhar com `Permission denied`. A instalação Docker acima já configura o usuário do contêiner e corrige os diretórios privados. Consulte [INSTALL.md](INSTALL.md) antes de usar `./install.sh --local` ou iniciar o binário diretamente.

Para usar **Daybreak**, autentique o Codex CLI no usuário do host que executa o Compose; a imagem Docker já inclui o CLI e monta a sessão de `~/.codex`. Em instalação local, instale e autentique o CLI no usuário que executa o serviço. Em **Sistema → LLM**, crie um perfil no formato **Codex CLI**, consulte os modelos disponíveis e teste a conexão. Nesta conta, o catálogo oferece `gpt-6-sol`, `gpt-6-luna`, `gpt-5.6-sol`, `gpt-5.6-terra` e `gpt-5.6-luna` com Daybreak Blue. Deixe o esforço automático para usar o máximo do modelo: `ultra` em Sol/Terra, `max` em Luna. A execução solicita Daybreak Blue ao Codex CLI. Os MCPs e as skills devem estar configurados para essa mesma instalação do Codex.

Para usar **Claude Code**, autentique o CLI com a conta que executa o serviço e crie perfis `claude-cli` em **Sistema → LLM**. Nesta instalação há perfis Mythos 5.1/5.2, Opus 5/5.5/5.6 e Sonnet 5/5.5/5.6; o esforço máximo documentado para eles é `max`. Teste o perfil antes de usá-lo como principal, pois presença no catálogo não comprova cota ou acesso efetivo. O ARTEX não altera a elegibilidade de acesso de segurança da conta Anthropic. Para **OpenRouter**, crie um perfil `openrouter`, informe a chave e o identificador exato do modelo desejado. Para **DeepSeek**, escolha `DeepSeek API`, informe a chave, teste o modelo `deepseek-flash` ou outro identificador disponível e ative o perfil quando quiser usá-lo como padrão. A URL inicial é `https://api.deepseek.com`; a chave também pode vir de `DEEPSEEK_API_KEY` no ambiente. Agentes sem perfil vinculado usam o perfil global padrão.

Para usar a **API da OpenAI sem Daybreak**, crie um perfil **OpenAI (Responses API)** com modelo `gpt-6.2-sol`, URL `https://api.openai.com/v1` e argumentos adicionais `{"access_programs":{"cyber":"standard"}}`. A aprovação Daybreak de uma conta pessoal no Codex CLI não habilita Daybreak para sua chave de API; a API tem cobrança e permissões próprias. Cadastre a chave somente em **Sistema → LLM**, teste a conexão e então vincule o perfil a agentes de análise ou relatório. Sem chave, mantenha o perfil excluído da seleção automática.

Para usar **Mistral Medium 3.5**, escolha **Mistral API** no formulário de LLM. Essa opção usa o protocolo OpenAI compatível, o modelo `mistral-medium-3-5`, a URL `https://api.mistral.ai/openai/v1` e esforço `high`. O plano Free permite criar uma chave, mas não executar chamadas de API; a Mistral retorna HTTP 402 até haver uso de API incluído no plano ou créditos pré-pagos. O Le Chat Free pode ser usado manualmente, mas não fornece o Medium 3.5 ao motor de agentes do ARTEX. O modelo está depreciado e sua retirada está prevista para 30/04/2027; confirme disponibilidade antes de ativar o perfil. Mantenha-o excluído da seleção automática até um teste de conexão bem-sucedido. Veja [as rotas de LLM](docs/ROTAS_LLM_AGENTES.md) antes de alterar as reservas.

Na instalação local, o ARTEX cadastra `rag-interno` como MCP stdio quando encontra `mcp_server.py` no caminho do RAG. O script `rag/run_mcp.sh` usa a `.venv` desse projeto. O MCP `hexstrike` usa `hexstrike/run_mcp.sh`; com `ARTEX_HEXSTRIKE_AUTO_START=1`, `start.sh` inicia também o servidor HexStrike em `127.0.0.1:8888`.

O agente **JS e APIs** usa as skills `api-recon` para mapear rotas e chamadas e `js-api-tests` para verificar hipóteses de segurança com evidências. Ele recebe o MCP `browser` quando estiver configurado. Na execução local, instale `@playwright/mcp` e o Chromium do Playwright com `npm install -g @playwright/mcp playwright && playwright install chromium`; a imagem do Compose já inclui ambos. O planner pode despachar JS e APIs para uma tarefa com intenção, ativos e evidências; o agente registra a saída estruturada no grafo. Sem um perfil próprio, segue a LLM global.

Os **especialistas vinculados à tarefa** recebem `task_id`, `intent_id`, ativos, escopo e referências de evidência. O planner procura despachar um ou dois especialistas quando um sinal concreto ainda precisa de verificação; vincular um MCP ao agente, por si só, não o executa. Pesquisa Interna consulta `rag-interno` para dúvidas documentais; especialistas web usam `browser` somente quando precisam observar a interface renderizada ou a sessão; Steroids, acionado apenas pelo Automático, usa `hexstrike` para uma verificação pontual. O RAG interno de uma tarefa expõe somente `consultar_rag`, inclusive quando o alvo exige cabeçalhos ou restrições por caminho; MCPs que fazem tráfego ao alvo permanecem sujeitos às regras da tarefa. Em **Sistema → MCP**, confira o estado da conexão e o contador de chamadas tentadas; zero indica que nenhuma ferramenta daquele servidor foi invocada, mesmo que esteja vinculado a agentes. Além dos agentes de lógica de negócio, diff histórico e OWASP Top 10:2025, Pesquisa Interna, Steroids e JS e APIs também podem atuar em tarefas. Cada despacho mostra estado, conversa, tentativa e erro na tela da tarefa. Resultados confirmados acionam um validador independente, com acesso ao navegador e ao HexStrike, que registra a reprodução e a evidência vinculadas ao fato original. `report_finding` bloqueia achados ligados a esses despachos até a validação confirmar o efeito. O diff histórico consulta o CDX do Internet Archive, limita capturas e bundles do mesmo host e usa HEAD apenas como sinal de existência. Rotas encontradas só no Archive continuam hipóteses.

Em **Sistema → Agentes**, vincule uma LLM principal e até duas reservas em ordem. O ARTEX tenta a reserva em falhas técnicas ou de cota antes de emitir a resposta ou executar uma ferramenta; recusa de segurança não provoca troca automática. Agentes de conversa podem escolher uma segunda LLM em paralelo: ambas usam ferramentas em sessões separadas e a comparação fica registrada na conversa. Reserve objetos de teste diferentes para cada ramo. Ao criar uma tarefa, a opção **Encerramento manual** mantém o trabalho aberto até o botão **Concluir tarefa**; no modo automático, o ARTEX aguarda as intenções e os especialistas ativos antes de encerrar.

Em **Sistema → Configurações**, cadastre o username padrão do Bugcrowd. Ao criar uma tarefa na categoria **Bug Bounty**, escolha usar esse username, substituí-lo ou desativá-lo. Informe os cabeçalhos `X-*` exigidos pelo programa; use `{username}` no valor para inserir o identificador escolhido, por exemplo `X-Correlation-Id: bc-{username}`. O ARTEX salva os valores resolvidos na tarefa e os aplica às requisições que passam pelas ferramentas HTTP controladas; ferramentas raw que não conseguem garantir o cabeçalho são bloqueadas. As categorias **Pentest** e **Bug Bounty** preenchem descrição e objetivo e exigem ao menos um alvo autorizado no formulário.

## Configuração

### Banco de dados e modelos

O banco pode ser configurado em `config.json` ou pela variável `ARTEX_PG_DSN`:

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "sua-senha",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

Para usar provedores com chave de API, defina `ANTHROPIC_API_KEY` ou `OPENAI_API_KEY` no ambiente, ou cadastre o perfil em **Sistema → LLM**. As variáveis opcionais `ARTEX_LLM_PROVIDER`, `ARTEX_LLM_MODEL`, `ARTEX_LLM_BASE_URL` e `ARTEX_LLM_PROXY` ajustam o provedor padrão. Para modelos externos compatíveis com OpenAI, configure a URL base correspondente.

Um plano ChatGPT elegível pode ser conectado por **Sistema → LLM → Continuar com ChatGPT**, sem chave de API. A sessão OAuth fica em `./.secrets`, fora do Git; a disponibilidade de modelos e recursos depende da conta conectada.

### Idioma e agentes

O idioma de exibição é escolhido nas configurações da interface. O ARTEX acrescenta uma instrução de idioma (`langDirective` em `agent/prompt.go`) às mensagens de sistema dos agentes. Prompts padrão e mensagens de interface estão em português do Brasil; termos técnicos e evidências podem continuar no idioma original. O número de workers por tarefa pode ser ajustado nas configurações do sistema; o padrão é 3.

Modelos com canal de raciocínio podem consumir muitos tokens antes de produzir a resposta. Em perfis com limite de saída configurável, aumente `max_tokens` quando a resposta vier vazia. Alguns endpoints compatíveis com OpenAI rejeitam limites maiores que os aceitos pelo próprio modelo; nesse caso, ajuste o limite no perfil LLM.

### Primeiro acesso e exposição na rede

- **Conta inicial:** em `/setup`, informe o token de configuração exibido no log e crie a senha do usuário `ARTEX`. É possível definir `ARTEX_SETUP_TOKEN` antecipadamente ou inicializar a senha com `ARTEX_ADMIN_PASSWORD` (mínimo de 8 caracteres).
- **Endereço:** `-addr` controla a interface e a API; o padrão local é `127.0.0.1:8787`. `-proxy` controla o proxy de captura de tráfego (porta 8788). Para acesso de outras máquinas, configure explicitamente o endereço ou `ARTEX_BIND_ADDR=0.0.0.0` no Compose após concluir a configuração inicial.
- **Sessões:** mudar a senha invalida os tokens anteriores. Depois de recuperar uma conta comprometida, revise também ferramentas, MCPs, perfis LLM e notificações.
- **CORS:** `ARTEX_CORS_ORIGINS` define as origens permitidas para chamadas de navegador à API. A interface integrada usa a mesma origem e normalmente não precisa dessa variável.
- **HTTPS:** ao publicar a aplicação, mantenha a porta 8787 interna e exponha somente a porta 443 por um proxy reverso. Desative o buffering do fluxo SSE para que a atividade apareça em tempo real.

## Arquitetura

O ARTEX combina um backend Go, interface Next.js, PostgreSQL e agentes que usam o SDK [`norma`](https://github.com/Autumn-27/norma). O mecanismo central mantém **dois grafos**: um catálogo compartilhado de ativos e um registro da exploração de cada tarefa.

```mermaid
flowchart TB
  UI["Interface Next.js"] --> API["API Go · autenticação · SSE"]
  API --> ENG["Motor de tarefas"]
  ENG --> PL["Planejador"]
  ENG --> WK["Workers"]
  PL --> EG[("Grafo de exploração")]
  WK --> EG
  WK --> AG[("Grafo de ativos")]
  WK --> PX["Proxy de tráfego"]
  PL -.-> EXT["MCP · skills · memória · relatórios"]
  WK -.-> EXT
```

- **Grafo de ativos:** reúne domínios, subdomínios, IPs, serviços, aplicações e endpoints. É compartilhado entre tarefas e evita duplicações.
- **Grafo de exploração:** registra objetivos, intenções, fatos, achados e orientações de uma tarefa, com os vínculos entre cada etapa.
- **Âncoras:** associam fatos, intenções e achados aos ativos concretos que os originaram.
- **Planejador:** lê o estado dos grafos e cria novas intenções quando há uma direção de investigação ainda não coberta.
- **Worker:** recebe uma intenção, executa ferramentas, registra o processo e grava os resultados. Outros workers podem consultar os registros de execução por `search_all_worker_traces`, `list_worker_traces` e `get_worker_trace`.

O motor reage às mudanças nos grafos: desperta o planejador, distribui as intenções e espera os workers registrarem novos resultados. Uma lista de planejamento compartilhada entre rodadas mantém a ordem de etapas dependentes. A aplicação também oferece conversa com um agente durante a tarefa.

## Defesa e detecção

O repositório inclui material para equipes de defesa observarem e responderem à atividade de agentes autônomos:

- [Guia de defesa e detecção](detections/README.md) e [versão em coreano](detections/README.ko.md): indicadores, medidas de proteção, exemplos de regras e resposta a incidentes.
- [Regras de detecção](detections/): Sigma para logs e SIEM, Suricata para tráfego de rede e uma [camada MITRE ATT&CK](detections/attack/).
- [Indicadores legíveis por máquina](detections/indicators/): CSV e evento MISP com a origem de cada indicador.
- [Triagem de host](detections/triage/artex_host_triage.py): script de leitura para investigar uma máquina suspeita sem depender de SIEM.
- [Testes das detecções](detections/tests/): verificam regras, indicadores e o script de triagem.

Para contribuir com regras, consulte as [orientações de contribuição](CONTRIBUTING.md).

## Desenvolvimento

```bash
./dev.sh                    # backend, proxy e interface de desenvolvimento
go test ./...               # testes do backend
cd web && npm run dev       # interface com atualização automática
```

Sem `-tags embedui`, `go run ./cmd/artex` não incorpora a interface. Para uma prévia sem backend, execute `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`. Consulte o [histórico de mudanças](CHANGELOG.md).

## Licença e responsabilidade

### Licença

O código é distribuído sob a **GNU Affero General Public License v3.0 (AGPL-3.0)**. Leia os termos integrais em [LICENSE](LICENSE). A licença define os direitos e as obrigações de uso, modificação e distribuição, inclusive a disponibilização do código fonte correspondente quando uma versão modificada é oferecida a usuários por uma rede.

### Uso responsável

Use o ARTEX apenas em sistemas próprios ou dentro de um escopo de teste **explicitamente autorizado por escrito**. Respeite a legislação aplicável a segurança de redes, proteção de dados e crimes informáticos. Em particular, trate dados pessoais acessados durante um teste conforme as regras da jurisdição pertinente. O projeto original destaca as leis sul-coreanas de redes e proteção de dados.

### Isenção de responsabilidade

O software é fornecido **“COMO ESTÁ”**, sem garantias. O usuário é responsável por planejar, autorizar e conduzir suas atividades de forma legal e segura. Consulte o arquivo de licença para os termos jurídicos aplicáveis.

## Projeto de origem

Esta edição une o guia e as adaptações em português do Brasil do ARTEX (Samuel) ao motor ofensivo do NeuroArtex. Créditos da linhagem:

- Repositório original: [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) — motor autônomo de pentest.
- [ARTEX-Ultra](https://github.com/markmini1234/ARTEX-Ultra) — regras de detecção, atualização automática, compose reforçado.
- [artex-arsenal-kit](https://github.com/JoasASantos/artex-arsenal-kit) — skills ofensivas, adaptadores C2 e ferramentas.
- [NeuroSploit](https://github.com/JoasASantos/NeuroSploit) — 533 definições de agentes ofensivos.
- SDK dos agentes: [Autumn-27/norma](https://github.com/Autumn-27/norma).
