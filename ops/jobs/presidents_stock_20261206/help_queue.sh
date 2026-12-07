#!/usr/bin/env bash
# Affianca run_batch.sh: consuma subito i soggetti gia' raccolti (fase 1 in corso),
# cosi' il render non aspetta la fine della raccolta di tutti i 79.
# Si ferma da solo quando il batch principale entra in fase 2 (per non duplicare).
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE"
mkdir -p logs
CONCURRENCY="${CONCURRENCY:-2}"

candidates() {
  python3 - "${1:-}" <<'PY'
import glob, json, os, sys
started = set()
if os.path.exists("logs/help_started.txt"):
    started = {l.strip() for l in open("logs/help_started.txt") if l.strip()}
for path in sorted(glob.glob("*/state.json")):
    key = path.split("/")[0]
    if key in started:
        continue
    try:
        st = json.load(open(path))
    except Exception:
        continue
    if st.get("uploaded") or st.get("status") != "collected":
        continue
    if (st.get("images") or 0) < 3:
        continue
    print(key)
PY
}

while :; do
  if grep -q '^phase 2:' logs/batch.log 2>/dev/null; then
    echo "main batch entered phase 2, helper stopping"
    break
  fi
  mapfile -t QUEUE < <(candidates)
  if [ "${#QUEUE[@]}" -eq 0 ]; then
    sleep 45
    continue
  fi
  echo "helper: $(date +%H:%M:%S) processing ${#QUEUE[@]} collected subjects (P=$CONCURRENCY)"
  for k in "${QUEUE[@]}"; do echo "$k" >> logs/help_started.txt; done
  printf '%s\n' "${QUEUE[@]}" | xargs -P "$CONCURRENCY" -I{} bash -c \
    'nice -n 10 python3 run_subject.py "$1" >"logs/help_$1.log" 2>&1; echo "$? run $1" >> logs/help_status.txt' _ {}
done
