#!/usr/bin/env bash
set -u
here=$(cd "$(dirname "$0")" && pwd) || exit 1
cd "$here/../../.." || exit 1
dir=ops/jobs/saggezza_carminati_stock_20261215
base=${VELOX_BASE_URL:-http://127.0.0.1:8000}
log=$dir/poll-extra7.log
job=job_1797320456221608550_3d0b30b7
for _ in $(seq 1 120); do
  line=$(curl -sS "$base/api/jobs/$job/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | python3 "$dir/poll_job.py")
  echo "$(date +%H:%M:%S) carminati-extra7 $job $line" >> "$log"
  case "$line" in
    SUCCEEDED*|FAILED*|CANCELLED*|INDEX_PENDING*|DEAD_LETTER*) break ;;
  esac
  sleep 30
done
echo "$(date +%H:%M:%S) POLL-DONE" >> "$log"
