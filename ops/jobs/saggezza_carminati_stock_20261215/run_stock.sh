#!/usr/bin/env bash
set -u
here=$(cd "$(dirname "$0")" && pwd) || exit 1
cd "$here/../../.." || exit 1
dir=ops/jobs/saggezza_carminati_stock_20261215
base=${VELOX_BASE_URL:-http://127.0.0.1:8000}
log=$dir/run_stock.log
echo "$(date +%H:%M:%S) submit carminati" >> "$log"
ack=$(curl -sS -X POST "$base/api/stock-pipeline/run" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: saggezza-carminati-stock-20261215" \
  --data-binary @"$dir/carminati.stock-run.json")
echo "$ack" > "$dir/ack.json"
job=$(printf '%s' "$ack" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("job_id") or "")')
echo "$(date +%H:%M:%S) carminati submitted job=$job ack=$ack" >> "$log"
[ -n "$job" ] || { echo "NO_JOB_ID: $ack" >> "$log"; exit 1; }
printf '%s\n' "$job" > "$dir/job_id.txt"
for _ in $(seq 1 180); do
  line=$(curl -sS "$base/api/jobs/$job/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | python3 "$dir/poll_job.py")
  echo "$(date +%H:%M:%S) carminati $job $line" >> "$log"
  case "$line" in
    SUCCEEDED*|FAILED*|CANCELLED*|INDEX_PENDING*|DEAD_LETTER*) break ;;
  esac
  sleep 20
done
echo "$(date +%H:%M:%S) DONE" >> "$log"
