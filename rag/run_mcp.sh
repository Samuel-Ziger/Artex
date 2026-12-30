#!/bin/sh
set -eu
RAG_PATH=${ARTEX_RAG_PATH:-/home/client01/Área de trabalho/Explorações/_rag}
cd "$RAG_PATH"
exec "$RAG_PATH/.venv/bin/python" "$RAG_PATH/mcp_server.py"
