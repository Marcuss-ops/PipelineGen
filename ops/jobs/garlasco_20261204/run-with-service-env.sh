#!/usr/bin/env bash
# Esegue un comando con l'ambiente esatto del processo pipelinegen.
#
# Serve per `bin/pipelinegen admin ...`: il CLI carica la config e vuole gli
# stessi segreti della systemd unit (VELOX_DELIVERY_HMAC_SECRET, token admin),
# che non stanno in una shell interattiva. I valori non vengono mai stampati:
# l'ambiente viene letto da /proc/<pid>/environ e passato con `env -i`.
#
# Uso (serve sudo per leggere /proc/<pid>/environ):
#   sudo bash ops/jobs/garlasco_20261204/run-with-service-env.sh \
#     /path/to/refactored/bin/pipelinegen admin --help
set -Eeuo pipefail

PID="${PIPELINEGEN_PID:-$(pgrep -f 'bin/pipelinegen --mode all' | head -1)}"
[[ -n "${PID}" && -r "/proc/${PID}/environ" ]] || {
  printf 'run-with-service-env: environ del processo %s non leggibile (serve sudo)\n' "${PID:-?}" >&2
  exit 2
}
mapfile -d '' -t ENVP < "/proc/${PID}/environ"
exec env -i "${ENVP[@]}" "$@"
