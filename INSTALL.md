# Install ARTEX

[Guia principal em português](README.md#instalação-e-primeira-execução).

[English](INSTALL.md) · [Bahasa Indonesia](INSTALL.id.md) · [日本語](INSTALL.ja.md) · [Русский](INSTALL.ru.md)

ARTEX is self-hosted. The supported setup is Docker Compose, which starts ARTEX and PostgreSQL
together. You need an LLM API key for exploration, but the console starts without one and you can
add it later in the UI.

| Path | Needs | Use it when |
| --- | --- | --- |
| One-command script | Docker with Compose v2.20+ and buildx | You want to install and start the full stack |
| Docker Compose | Docker Engine 28+ or Docker Desktop, Compose v2.20+, buildx | You want to see and control every step |
| Prebuilt binary or source build | Go 1.26, Node 22, an existing PostgreSQL, Linux started as root | You cannot run Docker or want a single binary |

## Requirements

- Docker Engine with Compose v2.20+ and the buildx plugin. Docker Desktop includes both.
  The checkout build stops at `failed to parse platform` when buildx is missing.
- Rootless Podman works for the container engine when its API socket is reachable as a Unix socket.
  The runner always dials `/var/run/docker.sock` inside its container, and Compose mounts the host
  side from `ARTEX_DOCKER_SOCK`; `install.sh` and `update.sh` resolve a rootless Podman socket
  (`podman info`), validate it, and write it to `.env`. Set `ARTEX_DOCKER_SOCK` yourself for any other
  engine path. Task networking, cgroup limits and port publishing under rootless Podman are not
  verified yet (#742), so the scripts still warn rather than claiming full support.
- PostgreSQL 16 is started by the Compose files. A local binary or a standalone container needs an
  existing database.
- An Anthropic or OpenAI compatible API key for exploration. It can be set in `.env` or later in
  **System, LLM**.
- Ports 8787 (console) and 8788 (recording proxy) free on the host.

## Option 1: one-command script, recommended

```bash
git clone https://github.com/Samuel-Ziger/Artex.git
cd Artex
./install.sh
```

Run it as your regular Docker-enabled user, without `sudo`. The script creates a private `.env`,
generates the PostgreSQL password and runner token, uses a project name, networks and image tags unique to this
checkout, builds the panel and every task image, starts the stack and checks `/api/health`. Running
it again preserves existing credentials and data. Exported shell variables that could override
the saved Compose identity and credentials are rejected. It can also install Docker on supported Linux
distributions. `setup.sh` only forwards to this same installer; `/setup` is the web page for setting
the initial administrator password.

The external RAG is optional. Set `ARTEX_RAG_PATH` in `.env` to a directory with `mcp_server.py` and
run `./install.sh` again to build and enable its MCP. Without it, ARTEX still starts.

Open <http://localhost:8787>. On the first visit, `/setup` asks for the one-time setup token printed
at startup:

```bash
docker compose logs artex | grep "Setup token"
```

## Option 2: Docker Compose manual

```bash
git clone https://github.com/Samuel-Ziger/Artex.git
cd Artex
cp .env.example .env
chmod 600 .env
# Replace POSTGRES_PASSWORD=change-me-please and set ARTEX_RUNNER_TOKEN
# (for example, generate each value with openssl rand -hex 32).
# Set a unique COMPOSE_PROJECT_NAME (this also prefixes local image tags) and ARTEX_EGRESS_NET,
# ARTEX_CAPTURE_NET, ARTEX_TASK_NET_PREFIX if other ARTEX stacks exist.
docker compose build artex artex-runner hexstrike
docker compose --profile build-only build artex-worker artex-egress-proxy
# Optional RAG: set ARTEX_RAG_PATH, COMPOSE_PROFILES=rag and
# ARTEX_RAG_MCP_URL=http://rag:8890/mcp in .env, then: docker compose build rag
docker compose up -d --no-build
docker compose logs artex | grep "Setup token"
```

`ARTEX_RUNNER_TOKEN` is empty in `.env.example` on purpose: it is a secret shared by the panel and
the runner, so each installation needs its own value. Paste what `openssl rand -hex 32` prints after
`ARTEX_RUNNER_TOKEN=` before the first `docker compose` command. In PowerShell, where `cp` and
`openssl` may be missing, the same two steps are:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }   # keeps an existing .env
$b = New-Object byte[] 32
[System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
-join ($b | ForEach-Object { $_.ToString('x2') })   # paste the output after ARTEX_RUNNER_TOKEN=
```

The two build commands are both needed: `artex-worker` and `artex-egress-proxy` are build-only
services the runner instantiates per task, and a plain `docker compose up -d --build` skips them
(the first task then fails with `No such image: <project>-egress-proxy:local`, #900).

Open <http://localhost:8787>, paste the setup token, then choose the console password.

Check the stack:

```bash
docker compose ps
docker compose port artex 8787
curl -sS http://127.0.0.1:8787/api/health
```

`/api/health` answers `{"ok":true}` without a session. `docker compose port` should show
`127.0.0.1:8787`.

### Docker Desktop on Windows and macOS

Docker Desktop serves host bind mounts in a way that defeats the agent isolation self-test, so the
`artex` container can restart in a loop with `self-test failed`. Layer the named-volume file:

```bash
# From this checkout — the build-only sandbox images need an explicit build (#900):
docker compose build artex artex-runner hexstrike
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

Use the same `-f` pair for later commands (`logs`, `up -d artex`, `down`). On macOS, Windows
(Git Bash) and Docker Desktop for Linux, `./install.sh` selects the overlay in `.env` when the
host `data/` and `keys/` directories are empty. It stops if either has files, because switching
to empty named volumes would hide existing data or keys. The CLI and OAuth bind mounts live under
the image's private home directory, which the agent executor cannot traverse.

For an existing bind-mount installation, stop the old stack, back up `data/` and `keys/`, then copy
their contents into the overlay's named volumes before setting `COMPOSE_FILE`. With a Unix shell
(including Git Bash with Docker path conversion enabled), after building the image:

```bash
docker compose -f docker-compose.yml down
docker compose -f docker-compose.yml -f docker-compose.desktop.yml run --rm --no-deps --user 0:0 \
  -v "$PWD/data:/import/data:ro" -v "$PWD/keys:/import/keys:ro" \
  --entrypoint /bin/sh artex -c 'cp -a /import/data/. /app/data/ && cp -a /import/keys/. /app/keys/'
```

Then set `COMPOSE_FILE='docker-compose.yml:docker-compose.desktop.yml'` in `.env` on macOS/Linux,
or use `;` as the separator on Windows, and run `./install.sh` again. Docker Engine inside WSL2
with the checkout under `/mnt/c` has the same bind-mount problem: use the overlay or move the
checkout to the WSL2 native filesystem.

### Access from another machine

The console binds `127.0.0.1` by default. To reach it from Windows when ARTEX runs in WSL, from a
remote server, or from another host, either keep the loopback binding and use a tunnel:

```bash
ssh -L 8787:127.0.0.1:8787 user@server
```

then open <http://localhost:8787> on your machine, or expose it deliberately:

```bash
# .env
ARTEX_BIND_ADDR=0.0.0.0
```

```bash
docker compose up -d artex
```

Only expose it behind a firewall or a reverse proxy. The setup token protects the first-run claim,
not the console afterwards.

## Other installation paths

- Build the binary from source: use `./install.sh --local` only after preparing PostgreSQL and the
  Linux isolation permissions described below. Docker Compose is the supported quick start.
- Prebuilt GHCR images: use `docker-compose.ghcr.yml` with a published image tag if you prefer
  a prebuilt deployment; check that the tag exists before switching an existing installation.
- Kubernetes: the Helm chart in [`deploy/helm/artex`](deploy/helm/artex/README.md) runs the panel,
  PostgreSQL and the sandbox runner with its Kubernetes backend: each task runs in its own pods, and
  no container runtime socket is mounted. It needs Kubernetes 1.31 or later, a CNI that enforces
  NetworkPolicy and images of 0.7.2 or later.

## Troubleshooting

### `required variable ARTEX_RUNNER_TOKEN is missing a value`

Compose stops before it builds or starts anything because `.env` is missing or its
`ARTEX_RUNNER_TOKEN=` line is empty. `.env.example` ships no token, and only `install.sh` and
`update.sh` generate one. Run Compose from the checkout, create `.env` if it does not exist, and set
the token as shown in [Option 2](#option-2-docker-compose-manual), which has the PowerShell commands
for Windows. Paste the printed value itself: Compose runs no command it finds in `.env`, so a line
such as `ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)` is refused at start.

If `.env` holds a token and the message stays, the shell has an empty `ARTEX_RUNNER_TOKEN` of its
own, and Compose reads the shell before `.env`. Remove it with `unset ARTEX_RUNNER_TOKEN`, or
`Remove-Item Env:ARTEX_RUNNER_TOKEN` in PowerShell.

### `http://localhost:8787` does not answer

1. `docker compose ps` must show `postgres` and `artex` as running, not restarting.
2. `docker compose port artex 8787` must show a mapping. If it prints nothing, you started the wrong
   Compose file or an override removed the ports.
3. `curl -sS http://127.0.0.1:8787/api/health` on the Docker host. If it returns `{"ok":true}`, ARTEX
   is up and the problem is networking or the browser.
4. Read the startup log: `docker compose logs --tail=120 artex`. Do not share the setup token.
5. If the browser is not on the Docker host, see [Access from another machine](#access-from-another-machine).

### The `artex` container restarts in a loop

Look for `self-test failed` or `crash` in the logs. On Docker Desktop, or with Docker Engine inside
WSL2 on `/mnt/c`, use the [Desktop overlay](#docker-desktop-on-windows-and-macos). On native Linux,
check that `./data`, `./keys` and `./skills` are on a filesystem that enforces POSIX ownership, not a
Windows or 9p mount.

### SELinux denies access to `./data`, `./keys` or `./skills`

On Fedora, RHEL, Rocky or Alma with SELinux enforcing, a bind mount needs a label. Layer the opt-in
overlay, which applies private `:Z` labels to `./data` and `./keys` so only the ARTEX container can
read the keys, and a shared `:z` label to `./skills`, which the sandbox workers read too:

```bash
docker compose -f docker-compose.yml -f docker-compose.selinux.yml up -d
```

Do not add `:z` to `./data` or `./keys`: a shared label lets other containers on the host read the
encryption keys. Keep secrets out of `./skills` for the same reason. The shared label also lets
processes in other containers write `./skills` where its file permissions allow.

A file in `./skills` can still end up with a label the sandbox workers cannot read. A skill created
in the panel (a new skill, or a new file in one) may get the panel container's private label, and a
file moved into `./skills` on the host keeps the label it had before (`mv` and `cp -a` keep it,
and so does copying over an existing file; only a new file created or copied there gets the shared
label). Restarting a container does not reliably fix this: Podman skips relabeling a volume it has
already relabeled. Relabel the tree on the host (`-H` follows `./skills` if it is a symlink), then
check that the files show `container_file_t:s0`:

```bash
sudo chcon -R -H -t container_file_t -l s0 ./skills
ls -RZ ./skills/
```

### `docker buildx version` fails

Install the buildx plugin:

- Debian/Ubuntu: `sudo apt-get install docker-buildx-plugin`
- Fedora: `sudo dnf install docker-buildx-plugin`
- macOS with Colima: `brew install docker-buildx`

### A local build stops with `agent isolation self-test failed`

A binary started outside Docker (`./install.sh` option 2, `./start.sh`, `./artex`) runs agent
processes as an unprivileged executor (uid 10001), and startup is fail-closed when that isolation
cannot be checked:

- `the server is not root` or `the privilege drop is off`: start ARTEX as root, for example
  `sudo ./start.sh`.
- `the probe did not run through the Bash shim: exit status 126 ... Permission denied`: uid 10001
  cannot traverse an ancestor directory of the `artex` binary. A checkout under a home directory
  with mode `0700` triggers this even with `sudo ./start.sh`. Inspect `namei -l "$PWD/artex"` and
  place the checkout under a path that uid 10001 can traverse, or grant only traversal with an ACL.
- `data/transcripts` or `data/noa` is not owned by the server: those private directories were
  created by a previous local run. Stop ARTEX and set only those directories to `root:root` with
  mode `0700`. The Docker installer does this automatically for the Compose deployment.

### `fork/exec /usr/bin/bash: no such file or directory`

The agent Bash tool starts `bash` before running your command, so your command never ran. This is a
host or image problem, not a command error. Inside the container or on the host:

```bash
ls -l /usr/bin/bash /bin/bash /bin/sh
file /usr/bin/bash
ldd /usr/bin/bash
```

Install bash if it is missing (`apt-get install -y bash` on Debian/Ubuntu, `apk add bash` on Alpine).
If only `/bin/bash` exists, create the expected path with `ln -s /bin/bash /usr/bin/bash` as root, or
use the official Docker image, which includes bash. Restart ARTEX after the fix.

### The top right says `dev`

`dev` means the build carried no version stamp, not a different branch. A checkout built through
`install.sh` or `update.sh` on current main stamps `ARTEX_VERSION` from `git describe` and
`ARTEX_REVISION` from `git rev-parse HEAD`. To identify an older local build, run `git describe
--tags --always --dirty` or `git rev-parse HEAD` in the checkout it was built from. If the checkout is
gone, the image ID and build date are the only remaining identifiers.

### Port 8787 or 8788 is already allocated

Stop the process using the port (`ss -ltnp | grep 8787`) or change the host side of the mapping in
`docker-compose.yml`. The container side stays 8787.

### I lost the setup token

The token is printed at startup. Read it again from the current container log:

```bash
docker compose logs artex | grep -i "setup token"
```

If the first-run setup is already complete, use the console password instead. Restarting the stack
does not reset an existing password.

### The GHCR image cannot be pulled

`ghcr.io/baarai/artex:0.7.2` pulls without GHCR credentials. A `denied` error means the tag is
misspelled or predates the first publish: set `ARTEX_IMAGE_TAG` to a published tag (`0.7.2` or
`latest`), or use the checkout build in [Option 2](#option-2-docker-compose-manual).

## Update and back up

After updating the checkout, run `./install.sh` again to rebuild all images and restart the stack
while preserving `.env`, PostgreSQL, keys and task data. For a manual update, repeat the build commands
from [Option 2](#option-2-docker-compose-manual), including the `build-only` images and optional RAG,
then run `docker compose up -d --no-build`.
Back up PostgreSQL, `./data` and `./keys` (see [`scripts/backup.sh`](scripts/backup.sh)). A database
dump without `keys/secret.key` cannot restore the encrypted secrets.

## Getting help

Open an installation issue with your OS, Docker setup, installation method, `docker compose ps`,
the exact error and the last 120 log lines. Remove the setup token, passwords, API keys and target
data first. The issue form asks for these fields.
