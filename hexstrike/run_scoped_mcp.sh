#!/bin/sh
# Run the HexStrike API and its MCP adapter inside one task network namespace.
# The namespace's only external route is the ARTEX scoped HTTP proxy.
set -eu
cd "$(dirname "$0")/.."

if [ -x ./hexstrike/.venv/bin/python ]; then
    python=./hexstrike/.venv/bin/python
else
    python=python3
fi

# The backend and adapter share only this namespace's loopback. Other hosts must
# keep using the proxy injected by scopenet.Command.
export HEXSTRIKE_HOST=127.0.0.1
export HEXSTRIKE_PORT=8888
export ARTEX_HEXSTRIKE_URL=http://127.0.0.1:8888
export NO_PROXY=127.0.0.1,localhost
export no_proxy=127.0.0.1,localhost

"$python" -u ./hexstrike/hexstrike_server.py >/tmp/artex-hexstrike-server.log 2>&1 &
backend=$!
cleanup() {
    kill -TERM "$backend" 2>/dev/null || true
    wait "$backend" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

i=0
while [ "$i" -lt 30 ]; do
    if curl -q --noproxy 127.0.0.1 -fsS --max-time 1 http://127.0.0.1:8888/ready >/dev/null 2>&1; then
        break
    fi
    if ! kill -0 "$backend" 2>/dev/null; then
        cat /tmp/artex-hexstrike-server.log >&2
        exit 1
    fi
    i=$((i + 1))
    sleep 1
done
if [ "$i" -ge 30 ]; then
    echo "HexStrike não iniciou em 30 segundos" >&2
    exit 1
fi

"$python" ./hexstrike/hexstrike_mcp.py --server "$ARTEX_HEXSTRIKE_URL"
