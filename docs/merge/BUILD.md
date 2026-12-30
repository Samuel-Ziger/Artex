# Build no Kali (Linux)

Esta árvore foi montada no Windows **sem compilador Go**, então NÃO foi compilada.
O build e os testes acontecem aqui, no Kali. O `go build` é o detector definitivo
de qualquer símbolo que o merge tenha deixado pendurado — rode e me mande os erros.

## Pré-requisitos
- Go 1.26, Node 22, Docker + docker compose, Postgres (para os testes do server).
- Acesso de rede (o primeiro build baixa os módulos, incl. o `replace` do norma →
  github.com/BaaRai/Norma v0.4.15).

## Passos
```sh
# 1. dependências (adiciona suas libs indiretas: uuid, x/mod, x/tools, atomic, kr/pretty; gera go.sum)
go mod tidy

# 2. backend
go build ./...     # << me manda QUALQUER erro daqui; é o que preciso pra fechar o merge
go vet ./...

# 3. testes (a suíte do server exige ARTEX_TEST_PG_DSN apontando pra um Postgres de teste)
go test ./...

# 4. frontend
cd web && npm ci && npm run build && cd ..
```

## Ou tudo via Docker (compila backend+web multi-stage)
```sh
docker compose -f docker-compose.yml build
docker compose -f docker-compose.yml up
```

## Pontos de atenção no primeiro build
- `norma/tool`: seu código usa o subpacote `github.com/Autumn-27/norma/tool`. Confirme
  que o `BaaRai/Norma v0.4.15` (o replace) tem esse subpacote; se não tiver, o build
  acusa e a gente ajusta o replace/versão.
- Line endings: clone/faça checkout do repo no Kali (não copie a pasta do Windows crua).
  O `.gitattributes` força LF, então os `.sh` funcionam.
- Veja PENDENCIAS.md para o que o merge deixou pela metade e RISCOS-DETALHADOS.md
  para os 87 pontos que os revisores de merge anotaram arquivo a arquivo.
