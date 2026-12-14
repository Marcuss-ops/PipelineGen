#!/usr/bin/env bash
# Rebuild the celebrity stock runs into fresh dated destinations, one at a time.
# Run under ./scripts/with-velox-auth so VELOX_ADMIN_TOKEN is exported:
#   ./scripts/with-velox-auth bash ops/jobs/saggezza_stock_rebuild_20261213/run_all.sh
set -u
here=$(cd "$(dirname "$0")" && pwd) || exit 1
cd "$here/../../.." || exit 1   # refactored/
dir=ops/jobs/saggezza_stock_rebuild_20261213
base=${VELOX_BASE_URL:-http://127.0.0.1:8000}
log=$dir/run_all.log

# ONLY lets a resumed run skip the groups that already finished
# (GROUPS is a reserved bash array, do not use it here).
for name in ${ONLY:-fedez briatore bonolis costanzo berlusconi}; do
  payload=$dir/$name.stock-run.json
  [ -f "$payload" ] || { echo "$(date +%H:%M:%S) $name MISSING PAYLOAD" >> "$log"; continue; }

  ack=$(curl -sS -X POST "$base/api/stock-pipeline/run" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    -H "Content-Type: application/json" \
    -H "Idempotency-Key: saggezza-stock-$name-20261213" \
    --data-binary @"$payload")
  job=$(printf '%s' "$ack" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("job_id") or "")')
  echo "$(date +%H:%M:%S) $name submitted job=$job" >> "$log"
  [ -z "$job" ] && continue

  for _ in $(seq 1 240); do
    line=$(curl -sS "$base/api/jobs/$job/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | python3 "$dir/poll_job.py")
    case "$line" in
      SUCCEEDED*|FAILED*|CANCELLED*|INDEX_PENDING*|DEAD_LETTER*)
        echo "$(date +%H:%M:%S) $name $job $line" >> "$log"; break ;;
    esac
    sleep 20
  done
done
echo "$(date +%H:%M:%S) DONE" >> "$log"
