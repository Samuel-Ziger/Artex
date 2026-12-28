#!/bin/sh
set -eu

browser=""
for candidate in /usr/bin/chromium /usr/bin/chromium-browser /ms-playwright/chromium-*/chrome-linux64/chrome /ms-playwright/chromium-*/chrome-linux/chrome "$HOME"/.cache/ms-playwright/chromium-*/chrome-linux64/chrome; do
    if [ -x "$candidate" ]; then
        browser="$candidate"
        break
    fi
done

if [ -z "$browser" ]; then
    echo 'Chromium não encontrado. Instale o navegador com playwright install chromium.' >&2
    exit 1
fi

case "$browser" in
    /ms-playwright/*) set -- --no-sandbox "$@" ;;
esac

exec npx --no-install @playwright/mcp --headless --executable-path "$browser" "$@"
