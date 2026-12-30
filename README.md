<div align="center">

<img src="web/public/neuroartex-logo.svg" width="200" alt="NeuroArtex Logo" />

# NeuroArtex

**Sistema autônomo de testes de segurança com múltiplos agentes de IA (Red Team & Pentest)**<br>
Backend em Go · interface em Next.js · dados em PostgreSQL

*Fork aprimorado do ARTEX — 21 ferramentas extras de Worker, motor de avaliação de risco, API de gestão C2, 65 skills ofensivas, 29 configs MCP, relatórios em PDF*

A interface e as respostas geradas usam **português do Brasil por padrão**. Em **Sistema → Configurações → Idioma de exibição**, também é possível escolher inglês, coreano, chinês, espanhol ou japonês.

Português · [한국어](README.ko.md) · [中文](README.zh.md) · [Español](README.es.md) · [日本語](README.ja.md)

[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](https://go.dev)
[![Next.js](https://img.shields.io/badge/Next.js-16.5-000000.svg)](https://nextjs.org)

</div>

---

> ## 🚨 Uso autorizado
>
> Use este projeto **somente em ambientes próprios ou com autorização explícita por escrito**, dentro do escopo combinado. O ARTEX pode automatizar reconhecimento, exploração e outras etapas de um teste de segurança; o uso indevido pode causar danos reais.
>
> Não execute varreduras, sondagens ou exploração em sistemas de terceiros sem permissão. Para aprender e validar o funcionamento, use laboratórios isolados, como OWASP Juice Shop ou DVWA. Consulte o [guia de defesa e detecção](docs/defense-en.md), em inglês, e a seção [Licença e responsabilidade](#licença-e-responsabilidade).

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
- **Provedores de modelo:** chaves de API, endpoints compatíveis com OpenAI e conexão de um plano ChatGPT elegível por OAuth. Consulte o [guia de integração com o plano ChatGPT](docs/chatgpt-plan-integration.md).
- **Codex CLI para modelos Sol:** o provedor `codex-cli` usa a instalação local do Codex, permite o nível de esforço `ultra` e solicita Daybreak Blue nas execuções dos agentes. A disponibilidade efetiva depende da conta e do Codex CLI instalados. As skills e os servidores MCP configurados no Codex podem ser consultados por ele; as ferramentas do ARTEX continuam sendo executadas e registradas pelo ARTEX.
- **Claude Code e OpenRouter:** perfis `claude-cli` usam a sessão autenticada do Claude Code, com seleção de Mythos 5.1, Mythos 5.2, Opus 5 e Sonnet 5. O acesso a recursos de segurança depende da conta Anthropic. Perfis `openrouter` aceitam chave, URL e identificador de modelo configurados na interface.
- **RAG e HexStrike:** o Compose inicia serviços isolados para o RAG local, em modo somente leitura, e para o HexStrike. Os agentes Pesquisa Interna e Steroids recebem apenas o MCP correspondente.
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

As imagens abaixo mostram a interface em inglês com dados fictícios de um laboratório local. A interface pode ser alterada para português nas configurações.

<p align="center">
  <img src="screenshots/en/dashboard.png" width="900" alt="Visão geral do painel"><br>
  <sub><b>Painel:</b> tarefas, achados, ativos, consumo de tokens e atividade.</sub>
</p>

<p align="center">
  <img src="screenshots/en/findings.png" width="900" alt="Lista de achados"><br>
  <sub><b>Achados:</b> resultados por gravidade, estado, ativo e tarefa, com exportação em CSV.</sub>
</p>

<p align="center">
  <img src="screenshots/en/chat.png" width="900" alt="Conversa durante a execução"><br>
  <sub><b>Conversa:</b> acompanhamento da execução e envio de orientações ao agente.</sub>
</p>

As capturas da interface original em chinês estão no [README em chinês](README.zh.md#截图预览).

## Instalação e primeira execução

### Opção 1: Docker Compose

Requisitos: Docker e Docker Compose. O Compose compila as imagens locais (ARTEX, RAG e HexStrike) a partir do código — a imagem do ARTEX é construída em múltiplos estágios (frontend Next.js e binário Go), sem binário pré-compilado no contexto do build. Confira `ARTEX_RAG_PATH` no `.env`.

```bash
git clone https://github.com/BaaRai/NeuroArtex.git
cd NeuroArtex
cp .env.example .env
# Defina uma senha forte em POSTGRES_PASSWORD e confira ARTEX_RAG_PATH no .env.
docker compose up -d --build
docker compose logs artex
```

Abra `http://localhost:8787`. Na primeira visita, crie a senha do administrador em `/setup` usando o token mostrado nos logs (`docker compose logs artex`). O serviço escuta apenas em `127.0.0.1` por padrão. As pastas `./data`, `./skills` e `./.secrets` ficam no host e persistem quando o contêiner é recriado.

O Compose usa um PostgreSQL próprio no volume `pgdata`. Se você já usa um banco PostgreSQL externo com tarefas, ajuste a conexão antes de substituir a instalação atual; não inicie uma segunda instância do ARTEX sobre o mesmo banco. A pasta do RAG é montada somente para leitura em `/opt/rag`, e seu MCP fica acessível apenas na rede privada do Compose.

### Opção 2: compilar este código

Requisitos: Go, Node.js/npm e PostgreSQL. Inicie um banco local ou use `docker compose up -d postgres`; configure a conexão com `ARTEX_PG_DSN` ou em `config.json`. Para gerar o executável com a interface integrada:

```bash
cd web && npm ci && npm run build:static && cd ..
rm -rf server/webui/dist && mkdir -p server/webui/dist
cp -a web/out/. server/webui/dist/
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

O `npm ci` precisa instalar as dependências de desenvolvimento. Se `NODE_ENV=production` estiver definido, use `npm ci --include=dev`. O `start.sh` (`start.bat` no Windows) supervisiona o processo e oferece suporte à atualização pela interface. A aplicação fica em `http://localhost:8787`.

Para usar **Sol, Ultra e Daybreak** com esta compilação, instale o Codex CLI na máquina que executa o ARTEX e faça login com a mesma conta de sistema operacional do serviço. Em **Sistema → LLM**, crie um perfil no formato **Codex CLI (Sol · Daybreak Blue)**, escolha um modelo Sol disponível, defina o esforço `ultra`, teste a conexão e ative o perfil. O ARTEX aceita `gpt-6-sol` e `gpt-5.6-sol` nesse provedor; a execução solicita Daybreak Blue ao Codex CLI. Os MCPs e as skills devem estar configurados para essa mesma instalação do Codex.

Para usar **Claude Code**, autentique o CLI com a conta que executa o serviço e crie perfis `claude-cli` em **Sistema → LLM**. Selecione Mythos 5.1 (`claude-mythos-5-1`), Mythos 5.2 (`claude-mythos-5-2`), Opus 5 ou Sonnet 5 e teste cada perfil. O ARTEX não altera a elegibilidade de acesso de segurança da conta Anthropic. Para **OpenRouter**, crie um perfil `openrouter`, informe a chave e o identificador exato do modelo desejado. Para **DeepSeek**, escolha `DeepSeek API`, informe a chave, teste o modelo `deepseek-flash` ou outro identificador disponível e ative o perfil quando quiser usá-lo como padrão. A URL inicial é `https://api.deepseek.com`; a chave também pode vir de `DEEPSEEK_API_KEY` no ambiente. Agentes sem perfil vinculado usam o perfil global padrão.

Na instalação local, o ARTEX cadastra `rag-interno` como MCP stdio quando encontra `mcp_server.py` no caminho do RAG. O script `rag/run_mcp.sh` usa a `.venv` desse projeto. O MCP `hexstrike` usa `hexstrike/run_mcp.sh`; com `ARTEX_HEXSTRIKE_AUTO_START=1`, `start.sh` inicia também o servidor HexStrike em `127.0.0.1:8888`.

O agente **JS e APIs** usa as skills `api-recon` para mapear rotas e chamadas e `js-api-tests` para verificar hipóteses de segurança com evidências. Ele recebe o MCP `browser` quando estiver configurado. Na execução local, instale `@playwright/mcp` e o Chromium do Playwright com `npm install -g @playwright/mcp playwright && playwright install chromium`; a imagem do Compose já inclui ambos. O planner pode despachar JS e APIs para uma tarefa com intenção, ativos e evidências; o agente registra a saída estruturada no grafo. Sem um perfil próprio, segue a LLM global.

Os **especialistas vinculados à tarefa** recebem `task_id`, `intent_id`, ativos, escopo e referências de evidência. O planner aciona somente o especialista indicado por um sinal no grafo. Além dos agentes de lógica de negócio, diff histórico e OWASP Top 10:2025, Pesquisa Interna, Steroids e JS e APIs também podem atuar em tarefas. Cada despacho mostra estado, conversa, tentativa e erro na tela da tarefa. Resultados confirmados acionam um validador independente, com acesso ao navegador e ao HexStrike, que registra a reprodução e a evidência vinculadas ao fato original. `report_finding` bloqueia achados ligados a esses despachos até a validação confirmar o efeito. O diff histórico consulta o CDX do Internet Archive, limita capturas e bundles do mesmo host e usa HEAD apenas como sinal de existência. Rotas encontradas só no Archive continuam hipóteses.

Em **Sistema → Agentes**, vincule uma LLM principal e até duas reservas em ordem. O ARTEX tenta a reserva em falhas técnicas ou de cota antes de emitir a resposta ou executar uma ferramenta; recusa de segurança não provoca troca automática. Agentes de conversa podem escolher uma segunda LLM em paralelo: ambas usam ferramentas em sessões separadas e a comparação fica registrada na conversa. Reserve objetos de teste diferentes para cada ramo. Ao criar uma tarefa, a opção **Encerramento manual** mantém o trabalho aberto até o botão **Concluir tarefa**; no modo automático, o ARTEX aguarda as intenções e os especialistas ativos antes de encerrar.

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

Um plano ChatGPT elegível pode ser conectado por **Sistema → LLM → Continuar com ChatGPT**, sem chave de API. A autenticação, o armazenamento local das credenciais e as limitações desse modo estão no [guia de integração](docs/chatgpt-plan-integration.md).

### Idioma e agentes

O idioma de exibição é escolhido nas configurações da interface. O ARTEX acrescenta uma instrução de idioma (`langDirective` em `agent/prompt.go`) às mensagens de sistema dos agentes. Prompts padrão e mensagens de interface estão em português do Brasil; termos técnicos e evidências podem continuar no idioma original. O número de workers por tarefa pode ser ajustado nas configurações do sistema; o padrão é 3.

Modelos com canal de raciocínio podem consumir muitos tokens antes de produzir a resposta. Em perfis com limite de saída configurável, aumente `max_tokens` quando a resposta vier vazia. Alguns endpoints compatíveis com OpenAI rejeitam limites maiores que os aceitos pelo próprio modelo; nesse caso, ajuste o limite no perfil LLM.

### Primeiro acesso e exposição na rede

- **Conta inicial:** em `/setup`, informe o token de configuração exibido no log e crie a senha do usuário `ARTEX`. É possível definir `ARTEX_SETUP_TOKEN` antecipadamente ou inicializar a senha com `ARTEX_ADMIN_PASSWORD` (mínimo de 8 caracteres).
- **Endereço:** `-addr` controla a interface e a API; o padrão local é `127.0.0.1:8787`. `-proxy` controla o proxy de captura de tráfego (porta 8788). Para acesso de outras máquinas, configure explicitamente o endereço ou `ARTEX_BIND_ADDR=0.0.0.0` no Compose após concluir a configuração inicial.
- **Sessões:** mudar a senha invalida os tokens anteriores. Depois de recuperar uma conta comprometida, revise também ferramentas, MCPs, perfis LLM e notificações.
- **CORS:** `ARTEX_CORS_ORIGINS` define as origens permitidas para chamadas de navegador à API. A interface integrada usa a mesma origem e normalmente não precisa dessa variável.
- **HTTPS:** ao publicar a aplicação, mantenha a porta 8787 interna e exponha somente a porta 443 por um proxy reverso. Desative o buffering do fluxo SSE para que a atividade apareça em tempo real. Há um [exemplo de Nginx](README.zh.md#反向代理部署https--只开放-443) no README em chinês.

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

- [Guia de defesa e detecção](docs/defense-en.md), em inglês, e [versão em coreano](docs/defense-ko.md): indicadores, medidas de proteção, exemplos de regras e resposta a incidentes.
- [Regras de detecção](detections/): Sigma para logs e SIEM, Suricata para tráfego de rede e uma [camada MITRE ATT&CK](detections/attack/).
- [Indicadores legíveis por máquina](detections/indicators/): CSV e evento MISP com a origem de cada indicador.
- [Triagem de host](detections/triage/artex_host_triage.py): script de leitura para investigar uma máquina suspeita sem depender de SIEM.
- [Testes das detecções](detections/tests/): verificam regras, indicadores e o script de triagem.

Para contribuir com regras, consulte as [orientações de contribuição](CONTRIBUTING.en.md#contributing-detection-rules-and-detection-tests), em inglês.

## Desenvolvimento

```bash
./dev.sh                    # backend, proxy e interface de desenvolvimento
go test ./...               # testes do backend
cd web && npm run dev       # interface com atualização automática
```

Sem `-tags embedui`, `go run ./cmd/artex` não incorpora a interface. Para uma prévia sem backend, execute `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`. O [histórico de mudanças](CHANGELOG.en.md) e o [README em chinês](README.zh.md#开发) trazem mais detalhes do projeto de origem.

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
- Documentação original em chinês: [README.zh.md](README.zh.md).
- SDK dos agentes: [Autumn-27/norma](https://github.com/Autumn-27/norma).
