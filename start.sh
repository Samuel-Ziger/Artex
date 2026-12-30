#!/bin/sh
# ARTEX supervisor start script (Linux / macOS / Docker ENTRYPOINT)
#
# Usage:
#   ./start.sh                       run in the foreground (Ctrl-C to stop)
#   nohup ./start.sh >artex.log 2>&1 &   run persistently in the background
#   ./start.sh -addr :9000           extra arguments are passed through to artex as-is
#
# It does exactly one thing: run artex and, once the process exits, decide by exit code whether to relaunch it.
#
#   0      user stopped normally  -> exit the loop
#   other  crash               -> rerun after backoff (1→2→4... up to 60 seconds)
set -u

cd "$(dirname "$0")" || exit 1

BIN=./artex
[ -x "$BIN" ] || { echo "[artex] Executável não encontrado: $BIN" >&2; exit 1; }

RESTART_CODE=75
MAX_DELAY=60

child=0
stopping=0
hexstrike_child=0

start_hexstrike() {
	[ "${ARTEX_HEXSTRIKE_AUTO_START:-0}" = "1" ] || return 0
	if [ -x ./hexstrike/.venv/bin/python ]; then
		python=./hexstrike/.venv/bin/python
	else
		python=python3
	fi
	"$python" -u ./hexstrike/hexstrike_server.py &
	hexstrike_child=$!
	i=0
	while [ "$i" -lt 30 ]; do
		if curl -fsS --max-time 1 http://127.0.0.1:8888/ready >/dev/null 2>&1; then
			echo "[artex] HexStrike iniciado em 127.0.0.1:8888"
			return 0
		fi
		if ! kill -0 "$hexstrike_child" 2>/dev/null; then
			wait "$hexstrike_child" || true
			echo "[artex] HexStrike encerrou durante a inicialização" >&2
			return 1
		fi
		i=$((i + 1))
		sleep 1
	done
	echo "[artex] HexStrike não respondeu em 30 segundos" >&2
	kill -TERM "$hexstrike_child" 2>/dev/null || true
	wait "$hexstrike_child" || true
	return 1
}

start_hexstrike || exit 1

# Forward stop signals to artex itself.
#
# Under Docker this is required: docker stop sends SIGTERM only to PID 1 (this script),
# never to the child. Without forwarding, artex never sees the signal and cannot shut down gracefully; after 10 seconds it gets
# hard-killed by SIGKILL and any running task is cut off mid-flight.
forward() {
	stopping=1
	if [ "$child" -ne 0 ]; then
		kill -TERM "$child" 2>/dev/null || true
	fi
	if [ "$hexstrike_child" -ne 0 ]; then
		kill -TERM "$hexstrike_child" 2>/dev/null || true
	fi
}
trap forward INT TERM

delay=1
while :; do
	# A stop that arrived after the last check (e.g. during the backoff below) must not start artex again.
	if [ "$stopping" -eq 1 ]; then
		echo "[artex] stopped"
		exit 0
	fi

	"$BIN" "$@" &
	child=$!

	# A signal interrupts wait and makes it return >128. At that point the child is still shutting down gracefully;
	# wait must be called once more to get its real exit code.
	wait "$child"
	code=$?
	if [ "$code" -gt 128 ]; then
		wait "$child"
		code=$?
	fi
	child=0
	if [ "$hexstrike_child" -ne 0 ]; then
		kill -TERM "$hexstrike_child" 2>/dev/null || true
		wait "$hexstrike_child" 2>/dev/null || true
		hexstrike_child=0
	fi

	if [ "$stopping" -eq 1 ]; then
		echo "[artex] Serviço encerrado"
		exit 0
	fi

	case "$code" in
		0)
			echo "[artex] Encerramento normal"
			exit 0
			;;
		"$RESTART_CODE")
			# 업데이트/롤백이 준비되었습니다. 다시 실행하면 artex 가 기동 시 버전 교체를 완료합니다(selfupdate.Bootstrap 참조).
			echo "[artex] Reinicialização solicitada para aplicar a nova versão…"
			delay=1
			start_hexstrike || exit 1
			;;
		*)
			echo "[artex] Encerramento inesperado (código=$code); reiniciando em ${delay}s" >&2
			# Sleep in the background and wait on it: a trap runs only after a foreground command
			# returns, but it interrupts wait at once, and forward() kills the sleep. A stop during
			# the backoff (up to 60 seconds, past docker stop's 10-second grace period) then exits now.
			sleep "$delay" &
			child=$!
			wait "$child"
			child=0
			delay=$((delay * 2))
			[ "$delay" -gt "$MAX_DELAY" ] && delay=$MAX_DELAY
			start_hexstrike || exit 1
			;;
	esac
done
