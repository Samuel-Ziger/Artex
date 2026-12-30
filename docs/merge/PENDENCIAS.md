# Pendências do merge (Artex + NeuroArtex + BaaRai)

## Como a árvore foi montada
- Base = NeuroArtex (já é BaaRai + trabalho do Joas).
- Phase A: 85 arquivos exclusivos do Artex (Samuel) trazidos.
- 10 arquivos juntaram por merge 3-vias automático.
- Phase B: 66 conflitos resolvidos (estrutura do Neuro como base, features do Samuel
  enxertadas, PT-BR preferido). Nada do Samuel descartado de propósito.
- Phase C: 18 arquivos do Samuel que o Neuro tinha removido, re-adicionados.

## Features do Samuel que o merge deixou PELA METADE (a re-portar)
O Neuro removeu subsistemas inteiros do Samuel; onde dava, foram preservados, mas
estes ficaram incompletos e precisam ser religados para honrar "não abro mão de nada do meu":

1. **Login por plano ChatGPT** — o pacote `chatgptplan` foi removido pela linhagem
   BaaRai/Neuro. O branch em server_mgmt.go foi neutralizado (responde "indisponível").
   Re-portar: o pacote + campo `s.chatGPTPlan` + fluxo OAuth + a UI.
2. **UI de provedores CLI** (`web/.../system/llm/page.tsx`) — a tela de adicionar/
   configurar chatgpt-plan / codex-cli / claude-cli foi descartada (dependia do reducer
   do Neuro). Os providers de backend `codex-cli` e `claude-cli` EXISTEM; falta a UI.
3. **Intake de contas de teste na criação da tarefa** — `encryptTaskTestAccounts` e
   `taskTestAccountReq` existem (server/task_test_accounts.go), mas o handler de criação
   do server (fluxo do Neuro) não os chama nem popula escopo/TestAccounts/CompletionMode
   a partir do formulário. Re-ligar no createTask.
4. **Conclusão manual na criação** — `finishTaskManually` foi preservado, mas não há mais
   caminho para setar `CompletionMode="manual"` no momento da criação.
5. **notify.Lang** — rótulos de push/e-mail não seguem o idioma escolhido (o pacote notify
   do merged não tem `Lang`). Religar se quiser severidade/status localizados nas notificações.
6. **Dois self-updates** — `selfupdate/` (Neuro, aponta pro repo morto Autumn-27/artex) e
   `server/update.go` (Samuel). Decidir qual fica e apontar pro repo certo.

## Recursos do Joas que foram anunciados e não funcionam (próxima fase: corrigir)
C2 (injeção de shell + adapters só parcialmente registrados), 7 telas maquete
(mobile/{binary,emulators,frida,mobsf}, workers/{pool,queue,subscriptions}), motor de
risco (security/policy só roda em tarefa recarregada; tabelas sec_* nunca criadas),
voto automático de achados (reteste nunca roda), PDF Typst, neuroartex-mcp-server
(rotas inexistentes), migração 0051 (tabelas sem uso), Dockerfile.neuroartex (não
compila), ~5k linhas Go em pacotes sem uso. Ver COMPARACAO_ARTEX_NEUROARTEX.md.

## Cuidado importante: arquivos "baked" na base a5d4797
Alguns arquivos do Samuel são idênticos à base dele (a5d4797) porque o trabalho dele já
estava na base. Esses NÃO passaram pelo merge (meu diff "Samuel vs base" não os viu), e a
árvore ficou com a versão do Neuro — podendo perder código do Samuel que o Neuro não tinha.
O `config/config.go` (i18n: ActiveLanguage/Language) era um caso e **já foi restaurado**
(config/language.go). Pode haver outros. O `go build` no Kali lista os símbolos indefinidos;
me manda a lista que eu localizo e restauro do artex/main.
