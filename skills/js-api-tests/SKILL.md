---
name: js-api-tests
description: Testes de segurança reproduzíveis em aplicações JavaScript e APIs após o mapeamento com api-recon.
---

# Testes de JavaScript e APIs

Use esta skill somente após `api-recon` ter produzido um inventário de rotas, métodos e parâmetros. Se o reconhecimento estiver incompleto, declare a cobertura parcial. Execute apenas dentro do escopo autorizado. O objetivo é confirmar ou rejeitar hipóteses com o menor número possível de requisições.

## Preparação

1. Registre origem, subdomínios, contas de teste, funções permitidas e limites de taxa. Não presuma autorização para outra origem encontrada em um bundle.
2. Guarde uma requisição de referência e sua resposta para cada fluxo testado, com método, caminho, status e campos relevantes. Remova tokens, cookies e dados pessoais dos relatórios.
3. Separe observação estática de resultado dinâmico. Trechos de código sugerem caminhos de teste; somente comportamento reproduzido confirma uma falha.
4. Use o navegador MCP quando disponível para observar fluxos reais. A ausência dele ou de conta de teste limita as conclusões.

## Matriz de testes de JS

| Área | Verificação | Evidência mínima |
|---|---|---|
| Bundles e source maps | Procure rotas esquecidas, endpoints, flags, dados embutidos e segredos aparentemente ativos. Confirme um segredo apenas com verificação segura e autorizada; não o divulgue. | Arquivo e posição, valor mascarado, impacto observado. |
| DOM e templates | Rastreie entrada não confiável até sinks como `innerHTML`, `insertAdjacentHTML`, `eval`, `Function` e manipulação de URL. Teste em ambiente autorizado com entrada inofensiva e confirme execução quando aplicável. | Origem, sink, caminho de dados e resultado no navegador. |
| Mensagens entre janelas | Verifique origem esperada, formato de `postMessage`, validação de `event.origin` e ações que a mensagem dispara. | Mensagem de controle, origem e efeito observado. |
| Autenticação no cliente | Compare o que a interface oculta com o que o servidor realmente permite; avalie armazenamento e exposição de tokens sem reutilizar credenciais alheias. | Requisição de controle e decisão do servidor. |
| Service worker e cache | Inspecione escopo, rotas de cache, respostas compartilhadas e persistência após troca de conta, se houver contas autorizadas. | Sequência de navegação e conteúdo isolado por sessão. |
| Dependências | Identifique versões e código incluídos; confirme impacto na aplicação antes de relatar. | Componente, versão e comportamento observado. |

## Matriz de testes de API

| Área | Verificação de baixo impacto |
|---|---|
| Autorização por objeto | Com duas contas de teste autorizadas, compare leitura do próprio recurso e de um recurso da segunda conta. Evite alterações e coleta em massa. |
| Autorização por função | Compare a mesma operação entre funções autorizadas, sem executar ações destrutivas. |
| Métodos e parâmetros | Compare método e tipo aceitos com o inventário; confira validação no servidor e diferenças entre interface e API. |
| CORS e CSRF | Examine políticas e respostas reais com origens de teste controladas; confirme que o navegador permite a ação e que ela tem impacto. |
| Sessões e tokens | Verifique expiração, revogação e escopo com sessões próprias, sem testar tokens de terceiros. |
| GraphQL | Mapeie operações e campos permitidos; compare autorização por campo e objeto com poucos exemplos. |
| Limites e erros | Use poucos pedidos para observar limites, mensagens excessivas e consistência de erros. Não faça força bruta nem fuzzing volumoso. |

## Confirmação e entrega

Para cada hipótese, registre: ativo, pré-condições, requisição de controle, variação testada, resposta, impacto, repetição independente e conclusão (`confirmada`, `não confirmada` ou `não testável`). Uma resposta `200` isolada não prova acesso indevido; compare o corpo e a identidade autorizada. Uma string suspeita no JS não prova execução.

Cadastre endpoints novos com `insert_assets`. Este agente de conversa não tem contexto de tarefa para usar `report_finding`; entregue qualquer falha confirmada com evidência e impacto no resumo, sem alegar cadastro de vulnerabilidade. Responda em português do Brasil e indique explicitamente o que ficou sem teste.
