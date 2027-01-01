#!/bin/bash
set -euo pipefail

echo "Starting NeuroArtex..."

# Schema and versioned migrations are embedded in the Go binary and applied
# automatically by the backend on startup (db.Open). There is no psql migration
# loop here: the backend is the single source of truth for the schema.

# Check installed tools
echo "Checking tools..."
for tool in nmap nuclei sqlmap hydra radare2 frida masscan ffuf gobuster subfinder httpx; do
    if command -v "$tool" &>/dev/null; then
        echo "  [✓] $tool"
    else
        echo "  [!] $tool not found"
    fi
done

# The backend must listen on all interfaces so the frontend (same container)
# and any port-mapped clients can reach it.
BACKEND_ADDR="${ARTEX_ADDR:-0.0.0.0:8787}"
BACKEND_PORT="${BACKEND_ADDR##*:}"

/app/neuroartex --addr "$BACKEND_ADDR" &
BACKEND_PID=$!
FRONTEND_PID=""

cleanup() {
    trap - INT TERM
    if [ -n "$FRONTEND_PID" ]; then
        kill -TERM "$FRONTEND_PID" 2>/dev/null || true
    fi
    kill -TERM "$BACKEND_PID" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup INT TERM

# Wait for the backend before exposing the UI. A fail-closed isolation or
# database error would otherwise leave only a broken reverse proxy running.
ready=0
for _ in $(seq 1 60); do
    if ! kill -0 "$BACKEND_PID" 2>/dev/null; then
        echo "Backend exited before becoming ready" >&2
        wait "$BACKEND_PID" || true
        exit 1
    fi
    if curl -fsS "http://127.0.0.1:${BACKEND_PORT}/api/health" >/dev/null 2>&1; then
        ready=1
        break
    fi
    sleep 1
done
if [ "$ready" -ne 1 ]; then
    echo "Backend did not become ready within 60s" >&2
    cleanup
    exit 1
fi

# Start the frontend. Its Next.js rewrite proxies /api/* to AUTOPENTEST_API
# (defaults to the in-container backend on 8787).
cd /app/web
NODE_ENV=production ./node_modules/.bin/next start -p 3333 &
FRONTEND_PID=$!

echo ""
echo "NeuroArtex is running!"
echo "  Backend:  http://localhost:${BACKEND_PORT}"
echo "  Frontend: http://localhost:3333"
echo ""

# Wait for either process; if one exits, stop the other and surface the code.
set +e
wait -n "$BACKEND_PID" "$FRONTEND_PID"
status=$?
set -e
echo "A NeuroArtex process exited (status ${status}); shutting down" >&2
cleanup
exit "$status"
