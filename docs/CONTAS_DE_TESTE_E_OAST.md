# Contas de teste e OAST

## Contas A e B

Na criação de uma tarefa, cada conta é **opcional** e começa em **Sem conta**. É possível informar uma conta própria existente ou selecionar **Tentar criar conta de teste**. Nesse último caso, informe o usuário ou e-mail pretendido; a senha pode ficar vazia para o ARTEX gerar uma senha aleatória. O cadastro depende do fluxo real do alvo. CAPTCHA, confirmação de e-mail e bloqueios do programa podem impedir a criação; o agente deve registrar o impedimento, sem afirmar que a conta existe.

As senhas são cifradas antes de entrar no PostgreSQL, usando uma chave derivada da chave local do ARTEX. Elas não entram na descrição, no grafo nem nas chamadas de ferramenta. `task_account_http` injeta usuário e senha apenas no corpo HTTP com os marcadores `{{username}}` e `{{password}}`. As sessões de A, B e do validador têm cookies separados. O tráfego dessa ferramenta ignora o proxy de gravação para não persistir a senha; um registro sanitizado da requisição e da resposta fica na tabela `task_account_http_traces`. O validador lê a sequência com `get_task_account_traces` e a repete com uma sessão própria.

Sem contas, os especialistas ainda podem trabalhar com fluxos anônimos. Os testes que exigem login devem ser registrados como não testados, com o motivo.

## OAST HTTP

`create_oast_probe` gera um token por teste e o vincula à tarefa, ao despacho e ao ativo. `list_oast_interactions` recupera as interações recebidas. Para expor o callback, configure `ARTEX_OAST_BASE_URL` com a URL pública que encaminha `/oast/` ao servidor. Sem essa URL, a ferramenta não gera callbacks. O canal HTTP não fornece DNS OAST; para isso será necessário um domínio próprio e uma zona autoritativa.

Uma interação confirma que houve chamada de retorno. O agente ainda precisa relacioná-la à requisição de origem e demonstrar o impacto antes de registrar um achado.

## Bloqueio de escopo na execução

O despacho de especialistas e `task_account_http` conferem os ativos e hosts autorizados. Bash, comandos e scripts personalizados e MCPs stdio locais executados por uma tarefa usam um namespace de rede sem saída direta. O acesso HTTP/HTTPS passa por um proxy da tarefa que verifica as regras de bloqueio e os alvos permitidos a cada pedido. Sem uma lista de alvos permitidos, o proxy recusa a conexão. O shell interativo fica indisponível nas tarefas. Programas que exigem TCP bruto não conseguem usar essa ponte.

O HexStrike, o navegador, o Codex Mind e o Codex Sol/Daybreak dependem de serviços locais e permanecem fora desse namespace. MCPs HTTP/SSE remotos também permanecem fora dele. Nessas ferramentas, o interceptor verifica os destinos explícitos dos argumentos, mas essa verificação não isola a rede do serviço externo. Não trate o bloqueio delas como garantia de que todo acesso de rede foi filtrado pelo proxy da tarefa.
