#!/usr/bin/env bash
# Compatibilidade com instruções antigas. A instalação tem um único fluxo.
set -euo pipefail
cd "$(cd "$(dirname "$0")" && pwd)"
printf '[ARTEX] setup.sh agora encaminha para install.sh.\n'
printf '[ARTEX] A página /setup cria a senha após o servidor iniciar.\n'
exec ./install.sh "$@"
