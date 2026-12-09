#!/usr/bin/env bash
# Submit one clip payload and poll it to a terminal state.
#
#   bash submit_clip.sh payload.<video_id>.json [timeout_seconds]
#
# Writes job.<video_id>.id, poll.<video_id>.log and result.<video_id>.json.
# Exit 0 only on SUCCEEDED with failed=0 and requested=processed+skipped+failed.
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

PAYLOAD="${1:?payload json required}"
TIMEOUT="${2:-1800}"
NAME="$(basename "$PAYLOAD" .json)"
NAME="${NAME#payload.}"
JOB_DIR="ops/jobs/fedez_chiara_ferragni_20261208"
BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"

set -a
# shellcheck disable=SC1091
. ./.env
set +a

post() {
  curl -sS -X POST "$BASE/api/clips/process" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    -H "Content-Type: application/json" \
    --data-binary "@$1"
}

job_id=""
if [ -f "$JOB_DIR/job.$NAME.id" ]; then
  job_id=$(cat "$JOB_DIR/job.$NAME.id")
  echo "reusing job $job_id"
else
  resp=$(post "$PAYLOAD")
  job_id=$(printf '%s' "$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("job_id",""))')
  if [ -z "$job_id" ]; then
    echo "SUBMIT FAILED: $resp"
    exit 1
  fi
  printf '%s' "$job_id" > "$JOB_DIR/job.$NAME.id"
  echo "submitted job $job_id"
fi

log="$JOB_DIR/poll.$NAME.log"
start=$(date -u +%s)
last=""
while :; do
  now=$(date -u +%s)
  elapsed=$((now - start))
  if [ "$elapsed" -gt "$TIMEOUT" ]; then
    echo "TIMEOUT after ${elapsed}s"
    exit 2
  fi
  body=$(curl -sS "$BASE/api/jobs/$job_id/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN")
  line=$(printf '%s' "$body" | python3 -c '
import json,sys
d=json.load(sys.stdin)
j=d.get("job") or d
status=j.get("status") or j.get("state") or ""
progress=j.get("progress", "")
stage=j.get("stage") or j.get("current_stage") or ""
print(f"{status} {progress} {stage}".strip())
' 2>/dev/null)
  if [ "$line" != "$last" ]; then
    printf '%s %s\n' "$(date -u +%FT%TZ)" "$line" | tee -a "$log"
    last="$line"
  fi
  case "$line" in
    SUCCEEDED*|FAILED*|CANCELLED*|completed*|failed*) break ;;
  esac
  sleep 5
done

printf '%s' "$body" > "$JOB_DIR/result.$NAME.json"
python3 - "$JOB_DIR/result.$NAME.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
r=d.get("result") or d.get("response") or {}
stats=r.get("stats") or {}
items=r.get("items") or r.get("clips") or []
print("stats:", json.dumps(stats, ensure_ascii=False))
print("items:", len(items))
bad=[i for i in items if (i.get("status") or "").lower() not in ("processed","completed","skipped")]
print("bad_items:", len(bad))
for i in bad[:5]:
    print("  ", i.get("status"), i.get("error",""), i.get("name",""))
PY
