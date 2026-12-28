"""Disponibiliza o MCP de leitura do RAG na rede privada do Compose."""

import anyio
import importlib.util
import sys
from pathlib import Path

from mcp.server.transport_security import TransportSecuritySettings

raiz = Path("/opt/rag")
sys.path.insert(0, str(raiz))
spec = importlib.util.spec_from_file_location("rag_mcp_server", raiz / "mcp_server.py")
if spec is None or spec.loader is None:
    raise RuntimeError("MCP do RAG não encontrado no volume somente leitura")
modulo = importlib.util.module_from_spec(spec)
spec.loader.exec_module(modulo)

seguranca = TransportSecuritySettings(
    allowed_hosts=["rag:8890", "127.0.0.1:8890", "localhost:8890"],
    allowed_origins=[],
)
async def main() -> None:
    await modulo.servidor.run_streamable_http_async(
        host="0.0.0.0",
        port=8890,
        streamable_http_path="/mcp",
        stateless_http=True,
        transport_security=seguranca,
    )


anyio.run(main)
