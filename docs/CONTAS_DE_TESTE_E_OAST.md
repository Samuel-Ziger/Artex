# Contas de teste e OAST

## Contas A e B

Na criação de uma tarefa, cada conta é **opcional** e começa em **Sem conta**. É possível informar uma conta própria existente ou selecionar **Tentar criar conta de teste**. Nesse último caso, informe o usuário ou e-mail pretendido; a senha pode ficar vazia para o ARTEX gerar uma senha aleatória. O cadastro depende do fluxo real do alvo. CAPTCHA, confirmação de e-mail e bloqueios do programa podem impedir a criação; o agente deve registrar o impedimento, sem afirmar que a conta existe.

As senhas são cifradas antes de entrar no PostgreSQL, usando uma chave derivada da chave local do ARTEX. Elas não entram na descrição, no grafo nem nas chamadas de ferramenta. `task_account_http` injeta usuário e senha apenas no corpo HTTP com os marcadores `{{username}}` e `{{password}}`. As sessões de A, B e do validador têm cookies separados. O tráfego dessa ferramenta ignora o proxy de gravação para não persistir a senha; um registro sanitizado da requisição e da resposta fica na tabela `task_account_http_traces`. O validador lê a sequência com `get_task_account_traces` e a repete com uma sessão própria.

Sem contas, os especialistas ainda podem trabalhar com fluxos anônimos. Os testes que exigem login devem ser registrados como não testados, com o motivo.

## OAST HTTP

`create_oast_probe` gera um token por teste e o vincula à tarefa, ao despacho e ao ativo. `list_oast_interactions` recupera as interações recebidas. O callback pode usar uma URL pública fixa em `ARTEX_OAST_BASE_URL` ou a ponte restrita via ngrok descrita em [OAST_NGROK.md](OAST_NGROK.md). Sem uma URL ativa, a ferramenta não gera callbacks. O canal HTTP não fornece DNS OAST; para isso será necessário um domínio próprio e uma zona autoritativa.

Uma interação confirma que houve chamada de retorno. O agente ainda precisa relacioná-la à requisição de origem e demonstrar o impacto antes de registrar um achado.

## Bloqueio de escopo na execução

O despacho de especialistas confere os ativos autorizados. Bash, comandos e scripts personalizados, WebFetch, requisições com contas de teste, leitura de fontes atuais do diff histórico, HexStrike e navegador de tarefas usam o proxy HTTP da tarefa. Os processos externos rodam em um namespace sem saída direta; o proxy aplica bloqueios e alvos permitidos a cada pedido, inclusive após redirecionamento. Sem lista de alvos permitidos, a conexão é recusada. O shell interativo e testes de TCP bruto ficam indisponíveis nesse modo.

Codex Mind e Codex Sol/Daybreak continuam no host como serviços de apoio. Nas tarefas, `port_scan` e `read_url` do Mind e a execução aninhada do Codex Sol ficam bloqueados porque não passam pelo proxy da tarefa; o modelo Daybreak configurado no agente continua disponível. MCPs HTTP/SSE remotos também ficam indisponíveis nas tarefas. Fora de uma tarefa, esses serviços mantêm seu funcionamento normal.
