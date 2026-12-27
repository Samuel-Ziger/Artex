#!/usr/bin/env python3
"""Expose this user's Codex CLI Sol/Daybreak session as a stdio MCP tool.

The CLI reads the user's existing Codex auth, MCP servers, and skills. ARTEX
never receives or stores those credentials through this bridge.
"""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


TOOL = "run_sol_daybreak"
WORKDIR = Path(__file__).resolve().parent.parent
MODELS = ("gpt-6-sol", "gpt-5.6-sol")
EFFORTS = ("low", "medium", "high", "xhigh", "max", "ultra")
SANDBOXES = ("read-only", "workspace-write")


def reply(request_id, result=None, error=None):
    message = {"jsonrpc": "2.0", "id": request_id}
    if error is None:
        message["result"] = result
    else:
        message["error"] = error
    print(json.dumps(message, ensure_ascii=False), flush=True)


def text_result(value, is_error=False):
    return {"content": [{"type": "text", "text": value}], "isError": is_error}


def run_codex(arguments):
    if not isinstance(arguments, dict):
        return text_result("Envie um objeto com a instrução para o Codex.", True)
    prompt = arguments.get("prompt")
    model = arguments.get("model", "gpt-6-sol")
    effort = arguments.get("effort", "ultra")
    sandbox = arguments.get("sandbox", "read-only")
    if not isinstance(prompt, str) or not prompt.strip() or len(prompt) > 100_000:
        return text_result("A instrução deve ter de 1 a 100000 caracteres.", True)
    if model not in MODELS or effort not in EFFORTS or sandbox not in SANDBOXES:
        return text_result("Modelo Sol, esforço ou sandbox não suportado.", True)

    codex = os.environ.get("ARTEX_CODEX_BIN", str(Path.home() / ".local/bin/codex"))
    with tempfile.TemporaryDirectory(prefix="artex-codex-") as temporary:
        output = Path(temporary) / "last-message.txt"
        stdout = Path(temporary) / "stdout.txt"
        stderr = Path(temporary) / "stderr.txt"
        command = [
            codex, "exec", "--skip-git-repo-check", "-c", "daybreak=true", "--model", model, "--effort", effort,
            "--cyber-access-program", "daybreak_blue",
            "--sandbox", sandbox, "--ephemeral", "--subagents",
            "--output-last-message", str(output), "-C", str(WORKDIR), "-",
        ]
        try:
            with stdout.open("w", encoding="utf-8") as out, stderr.open("w", encoding="utf-8") as err:
                completed = subprocess.run(
                    command,
                    input=prompt + "\n\nResponda em português do Brasil. Preserve comandos, código, caminhos e evidências literalmente.",
                    text=True, stdout=out, stderr=err,
                    timeout=900, check=False,
                )
        except (OSError, subprocess.TimeoutExpired) as exc:
            return text_result(f"Falha ao iniciar o Codex CLI: {exc}", True)
        if completed.returncode:
            return text_result(
                f"O Codex CLI terminou com código {completed.returncode}. Verifique a configuração local do Codex.",
                True,
            )
        answer = output.read_text(encoding="utf-8") if output.exists() else stdout.read_text(encoding="utf-8")
        return text_result(answer[-60_000:] if answer else "O Codex terminou sem uma resposta final.")


def handle(message):
    method = message.get("method")
    request_id = message.get("id")
    if method == "notifications/initialized":
        return
    if request_id is None:
        return
    if method == "initialize":
        reply(request_id, {
            "protocolVersion": "2024-11-05",
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "codex-sol-daybreak", "version": "1.0"},
        })
    elif method == "tools/list":
        reply(request_id, {"tools": [{
            "name": TOOL,
            "description": (
                "Executa uma tarefa no Codex CLI local com modelo Sol e Daybreak Blue. "
                "Ultra é o esforço padrão. O Codex carrega suas skills e servidores MCP "
                "configurados. Use read-only para análise e workspace-write quando o "
                "usuário autorizar alterações. O diretório de trabalho é este projeto ARTEX."
            ),
            "inputSchema": {
                "type": "object",
                "properties": {
                    "prompt": {"type": "string", "description": "Tarefa para o agente Codex CLI."},
                    "model": {"type": "string", "enum": MODELS, "default": "gpt-6-sol"},
                    "effort": {"type": "string", "enum": EFFORTS, "default": "ultra"},
                    "sandbox": {"type": "string", "enum": SANDBOXES, "default": "read-only"},
                },
                "required": ["prompt"],
                "additionalProperties": False,
            },
        }]})
    elif method == "tools/call":
        params = message.get("params") or {}
        if params.get("name") != TOOL:
            reply(request_id, error={"code": -32602, "message": "Ferramenta desconhecida"})
        else:
            reply(request_id, run_codex(params.get("arguments") or {}))
    else:
        reply(request_id, error={"code": -32601, "message": "Método desconhecido"})


def main():
    for line in sys.stdin:
        try:
            message = json.loads(line)
            if isinstance(message, dict):
                handle(message)
        except (ValueError, TypeError) as exc:
            print(f"codex-sol-daybreak MCP: {exc}", file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
