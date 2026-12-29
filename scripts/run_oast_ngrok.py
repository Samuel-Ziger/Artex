#!/usr/bin/env python3
"""Expose only the ARTEX HTTP OAST callback through a dedicated ngrok tunnel."""

import json
import os
from pathlib import Path
import signal
import socket
import subprocess
import sys
import tempfile
import time
from urllib.error import URLError
from urllib.parse import urlparse
from urllib.request import build_opener, ProxyHandler


ROOT = Path(__file__).resolve().parent.parent
BRIDGE_ADDR = "127.0.0.1:8790"
TUNNELS_API = "http://127.0.0.1:4040/api/tunnels"
DEFAULT_URL_FILE = Path.home() / ".local" / "state" / "artex" / "oast-ngrok-url"
stop = False


def on_signal(_signum, _frame):
    global stop
    stop = True


def read_public_url():
    # Local API only. The empty ProxyHandler avoids an inherited HTTP proxy.
    opener = build_opener(ProxyHandler({}))
    try:
        with opener.open(TUNNELS_API, timeout=2) as response:
            tunnels = json.load(response).get("tunnels", [])
    except (OSError, URLError, ValueError):
        return None
    for tunnel in tunnels:
        target = str(tunnel.get("config", {}).get("addr", ""))
        if target not in (BRIDGE_ADDR, f"http://{BRIDGE_ADDR}"):
            continue
        candidate = str(tunnel.get("public_url", ""))
        parsed = urlparse(candidate)
        if parsed.scheme == "https" and parsed.hostname and not parsed.username and not parsed.path and not parsed.query and not parsed.fragment:
            return candidate
    return None


def publish_url(path, url):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, temporary = tempfile.mkstemp(prefix=".oast-ngrok-", dir=path.parent, text=True)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as output:
            output.write(url + "\n")
        os.chmod(temporary, 0o600)
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def remove_own_url(path, url):
    if not url:
        return
    try:
        if path.read_text(encoding="utf-8").strip() == url:
            path.unlink()
    except FileNotFoundError:
        pass


def terminate(process):
    if process is None or process.poll() is not None:
        return
    process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait()


def bridge_ready(process):
    for _ in range(50):
        if process.poll() is not None:
            return False
        try:
            with socket.create_connection(("127.0.0.1", 8790), timeout=0.2):
                return True
        except OSError:
            time.sleep(0.1)
    return False


def main():
    signal.signal(signal.SIGINT, on_signal)
    signal.signal(signal.SIGTERM, on_signal)
    bridge_binary = Path(os.environ.get("ARTEX_OAST_BRIDGE_BINARY", ROOT / "bin" / "artex-oast-bridge"))
    url_file = Path(os.environ.get("ARTEX_OAST_BASE_URL_FILE", DEFAULT_URL_FILE))
    if not bridge_binary.is_file() or not os.access(bridge_binary, os.X_OK):
        print("Ponte OAST não compilada. Consulte docs/OAST_NGROK.md.", file=sys.stderr)
        return 1

    bridge = None
    tunnel = None
    published = None
    try:
        bridge = subprocess.Popen([str(bridge_binary)])
        if not bridge_ready(bridge):
            print("Ponte OAST não iniciou em 127.0.0.1:8790.", file=sys.stderr)
            return 1
        # A previous unclean shutdown must not leave an apparently live URL.
        url_file.unlink(missing_ok=True)
        if stop:
            return 0
        tunnel = subprocess.Popen([
            "ngrok", "http", BRIDGE_ADDR, "--inspect=false", "--log=stderr",
        ])
        for _ in range(60):
            if stop or tunnel.poll() is not None or bridge.poll() is not None:
                break
            published = read_public_url()
            if published:
                break
            time.sleep(0.5)
        if not published:
            print("ngrok não publicou uma URL HTTPS para a ponte OAST.", file=sys.stderr)
            return 1
        publish_url(url_file, published)
        print(f"Callback HTTP OAST ativo em {published}/oast/{{token}}")
        while not stop and bridge.poll() is None and tunnel.poll() is None:
            time.sleep(5)
            current = read_public_url()
            if current:
                if current != published:
                    published = current
                    print(f"URL do callback HTTP OAST atualizada: {published}/oast/{{token}}")
                # Refresca o mtime; o backend rejeita URLs de túnel sem sinal recente.
                publish_url(url_file, published)
        return 0 if stop else 1
    except FileNotFoundError:
        print("Comando ngrok não encontrado no PATH.", file=sys.stderr)
        return 1
    finally:
        remove_own_url(url_file, published)
        terminate(tunnel)
        terminate(bridge)


if __name__ == "__main__":
    sys.exit(main())
