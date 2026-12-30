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

if [ -x "$HOME/.local/bin/playwright-mcp" ]; then
    exec "$HOME/.local/bin/playwright-mcp" --headless --executable-path "$browser" "$@"
fi
if command -v playwright-mcp >/dev/null 2>&1; then
    exec playwright-mcp --headless --executable-path "$browser" "$@"
fi
exec npx --no-install @playwright/mcp --headless --executable-path "$browser" "$@"
