#!/usr/bin/env bash
# Two-phase, resumable batch over every Stock/Presidents subject not yet uploaded.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE"
mkdir -p logs
COLLECT_WORKERS="${COLLECT_WORKERS:-4}"
WORKERS="${WORKERS:-8}"

pending() {
  python3 - <<'PY'
import json, os
for subject in json.load(open("subjects.json")):
    key = subject["key"]
    state = os.path.join(key, "state.json")
    if os.path.exists(state):
        try:
            if json.load(open(state)).get("uploaded"):
                continue
        except Exception:
            pass
    print(key)
PY
}

mapfile -t PENDING < <(pending)
echo "phase 1: collecting ${#PENDING[@]} subjects with $COLLECT_WORKERS workers"
if [ "${#PENDING[@]}" -gt 0 ]; then
  printf '%s\n' "${PENDING[@]}" | xargs -P "$COLLECT_WORKERS" -I{} bash -c \
    'python3 run_subject.py "$1" --collect-only >"logs/collect_$1.log" 2>&1; echo "$? collect $1" >> logs/batch_status.txt' _ {}
fi

mapfile -t PENDING < <(pending)
echo "phase 2: render+upload ${#PENDING[@]} subjects with $WORKERS workers"
if [ "${#PENDING[@]}" -gt 0 ]; then
  printf '%s\n' "${PENDING[@]}" | xargs -P "$WORKERS" -I{} bash -c \
    'python3 run_subject.py "$1" >"logs/$1.log" 2>&1; echo "$? run $1" >> logs/batch_status.txt' _ {}
fi
echo "batch finished"
python3 summarize.py
