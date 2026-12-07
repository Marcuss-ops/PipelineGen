#!/usr/bin/env bash
# Completa il lavoro: per ogni soggetto con foto gia' raccolte produce i clip a
# 7680x4320 (anti-tremolio), sostituisce quelli su Drive e scrive lo stato.
# Idempotente: salta chi ha gia' state.json con canvas 7680 e uploaded=true.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE"
mkdir -p logs
CONCURRENCY="${CONCURRENCY:-4}"

pending() {
  python3 - "${1:-}" <<'PY'
import glob, json, os, sys
mode = sys.argv[1] if len(sys.argv) > 1 else ""
for path in sorted(glob.glob("*/sources.json")):
    key = os.path.dirname(path)
    state = os.path.join(key, "state.json")
    st = {}
    if os.path.exists(state):
        try:
            st = json.load(open(state))
        except Exception:
            st = {}
    fresh = st.get("uploaded") and st.get("canvas") == "7680:4320"
    if fresh:
        continue
    if mode == "rework" and not os.path.exists(os.path.join(key, "uploaded_files.tsv")) and not st.get("uploaded"):
        continue
    print(key)
PY
}

mapfile -t REWORK < <(pending rework)
if [ "${#REWORK[@]}" -gt 0 ]; then
  echo "rework: ${#REWORK[@]} soggetti (sostituzione su Drive)"
  printf '%s\n' "${REWORK[@]}" | xargs -P "$CONCURRENCY" -I{} bash -c \
    'nice -n 5 python3 render_only.py "$1" --force >"logs/finish_$1.log" 2>&1; echo "$? force $1" >> logs/finish_status.txt' _ {}
fi

mapfile -t NEW < <(pending)
if [ "${#NEW[@]}" -gt 0 ]; then
  echo "prima volta: ${#NEW[@]} soggetti"
  printf '%s\n' "${NEW[@]}" | xargs -P "$CONCURRENCY" -I{} bash -c \
    'nice -n 5 python3 render_only.py "$1" >"logs/finish_$1.log" 2>&1; echo "$? new $1" >> logs/finish_status.txt' _ {}
fi
echo "finish done"
