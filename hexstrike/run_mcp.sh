#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ -x ./hexstrike/.venv/bin/python ]; then
    PYTHON=./hexstrike/.venv/bin/python
else
    PYTHON=python3
fi
exec "$PYTHON" ./hexstrike/hexstrike_mcp.py --server "${ARTEX_HEXSTRIKE_URL:-http://127.0.0.1:8888}"
