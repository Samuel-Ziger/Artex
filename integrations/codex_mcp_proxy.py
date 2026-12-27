#!/usr/bin/env python3
"""Start an MCP from the user's Codex config without copying secrets into ARTEX."""

import os
from pathlib import Path
import sys
import tomllib


def main():
    if len(sys.argv) != 2:
        raise SystemExit("uso: codex_mcp_proxy.py <nome do MCP configurado>")
    config_path = Path(os.environ.get("CODEX_HOME", str(Path.home() / ".codex"))) / "config.toml"
    config = tomllib.loads(config_path.read_text(encoding="utf-8"))
    server = config.get("mcp_servers", {}).get(sys.argv[1])
    if not server:
        raise SystemExit(f"MCP {sys.argv[1]!r} não está na configuração do Codex")
    command = server.get("command")
    args = server.get("args", [])
    if not isinstance(command, str) or not command or not isinstance(args, list):
        raise SystemExit("Somente comandos MCP stdio configurados são suportados")
    env = os.environ.copy()
    env.update({str(k): str(v) for k, v in server.get("env", {}).items()})
    os.execvpe(command, [command, *args], env)


if __name__ == "__main__":
    main()
