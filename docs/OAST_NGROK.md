# Callback HTTP OAST com ngrok

O ngrok permite receber callbacks **HTTP/HTTPS** sem domínio próprio. O túnel aponta somente para uma ponte local em `127.0.0.1:8790`. Essa ponte aceita `GET`, `HEAD` e `POST` em `/oast/{token}` e repassa a chamada ao ARTEX em `127.0.0.1:8787`. Outras rotas, inclusive painel e API, recebem `404`.

## Preparar e iniciar

Com o ARTEX local já ativo, execute na raiz do projeto:

```sh
mkdir -p bin
CGO_ENABLED=0 go build -o bin/artex-oast-bridge ./cmd/artex-oast-bridge
python3 scripts/run_oast_ngrok.py
```

O script inicia a ponte e o ngrok, acompanha a URL pública e a grava em `~/.local/state/artex/oast-ngrok-url`. O ARTEX lê esse arquivo ao criar cada teste; uma troca de URL não exige reiniciar o ARTEX. A URL só é aceita enquanto o arquivo é atualizado pelo processo ativo. `Ctrl+C` encerra os dois processos e remove o arquivo.

Se o ngrok trocar a URL ao reiniciar, callbacks criados com a URL antiga deixarão de funcionar. Gere um novo probe para cada teste após a troca.

Para usar outro local, defina o mesmo `ARTEX_OAST_BASE_URL_FILE` no ambiente do ARTEX e do script. `ARTEX_OAST_BASE_URL` continua disponível para uma URL pública fixa. A variável de arquivo, quando definida, tem prioridade sobre a URL fixa.

Não aponte o ngrok diretamente para a porta `8787`: ela atende também o painel e a API do ARTEX. A porta `8790` deve permanecer ligada a `127.0.0.1`.

## Iniciar automaticamente com o usuário

Depois de validar o funcionamento manual, o modelo [artex-oast-ngrok.service.example](../systemd/artex-oast-ngrok.service.example) pode ser instalado como serviço `systemd --user`. Substitua `@ARTEX_ROOT@` pelo caminho absoluto desta pasta, inclusive no `ExecStart`, e salve como `~/.config/systemd/user/artex-oast-ngrok.service`. Então execute:

```sh
systemctl --user daemon-reload
systemctl --user enable --now artex-oast-ngrok.service
systemctl --user status artex-oast-ngrok.service
```

Se o serviço precisar iniciar antes do primeiro login após um reboot, o administrador do sistema também precisa habilitar `linger` para esse usuário. O modelo presume que o backend local já esteja configurado como `artex-pr51.service`.

## Verificar localmente

Antes de abrir o túnel, é possível executar a ponte isoladamente:

```sh
./bin/artex-oast-bridge
```

Em outro terminal, `curl -i http://127.0.0.1:8790/` deve retornar `404`. Um caminho `/oast/{token}` com token inválido também retorna `404`. Um callback válido criado por `create_oast_probe` retorna `204` e aparece em `list_oast_interactions` quando o túnel estiver ativo.

## Limites

O túnel HTTP do ngrok não recebe consultas DNS autoritativas. Testes que dependem de uma interação **somente DNS** exigem domínio próprio e servidor DNS apropriado. Uma interação HTTP prova que houve retorno ao callback; a conclusão sobre a vulnerabilidade ainda depende da requisição de origem e do efeito observado.

O ARTEX registra o endereço remoto da ponte (`127.0.0.1`) em `remote_addr` neste modo; esse campo não identifica o IP público de quem fez o callback.
