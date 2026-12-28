# Tarefas de Bug Bounty e Pentest

Na tela **Nova tarefa**, escolha a categoria **Bug Bounty** ou **Pentest**. A descrição e o objetivo serão preenchidos com o método de trabalho da categoria e poderão ser editados. O botão **Restaurar descrição e objetivo da categoria** recupera o texto padrão. Essas categorias usam encerramento manual para que uma meta parcial não encerre uma pesquisa aberta.

Preencha **Alvos autorizados** com um item por linha. São aceitos domínio exato, `*.dominio`, IP, CIDR e URL. Uma URL é interpretada pelo host: caminho, esquema e porta não limitam o teste. Use as regras de interceptação da tarefa quando precisar restringir um caminho ou uma URL específica. O domínio exato não libera automaticamente subdomínios; `*.dominio` libera somente os subdomínios, não o domínio principal. Para incluir ambos, liste ambos.

Cada lista aceita até 500 entradas, com limite combinado de 32 KiB para manter o contexto da tarefa utilizável.

Preencha **Alvos fora de escopo** com o mesmo formato. Eles viram regras de bloqueio e têm precedência sobre as liberações. **Regras e restrições do programa** recebe limites de requisições, técnicas proibidas, horários e outras condições em texto livre.

Quando há alvos autorizados, todas as permissões devem estar nessa lista. Regras manuais adicionais de liberação são recusadas para evitar ampliar o escopo por acidente. Regras manuais de bloqueio continuam disponíveis.

Ao criar a tarefa, os alvos autorizados entram no escopo e no inventário, as regras de bloqueio e liberação são salvas, e o escopo é acrescentado à descrição enviada aos agentes. O banco grava esses dados na mesma transação da tarefa. Os mecanismos internos de registro de ativos e de intenção aplicam as regras; comandos externos e ferramentas MCP também devem seguir as instruções de escopo, pois não há um filtro universal de rede para eles.

Exemplo:

```text
Alvos autorizados:
example.com
*.example.com
api.example.net
198.51.100.0/24

Alvos fora de escopo:
admin.example.com
*.terceiros.example.com
198.51.100.20

Regras e restrições:
Usar apenas contas de teste. Não executar testes de indisponibilidade.
```
