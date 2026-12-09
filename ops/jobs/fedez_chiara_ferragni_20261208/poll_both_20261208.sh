#!/usr/bin/env bash
# Polla i due job del batch 2026-12-08 fino a stato terminale e salva i result.
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1
DIR="ops/jobs/fedez_chiara_ferragni_20261208"
BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
set -a; . ./.env; set +a
DEADLINE=$(( $(date -u +%s) + ${1:-540} ))
declare -A JOBS=(
  [86bZE_HwGn8]=$(cat "$DIR/job.86bZE_HwGn8.id")
  [ZOn-lIJ9Dic]=$(cat "$DIR/job.ZOn-lIJ9Dic.id")
)
declare -A DONE=( [86bZE_HwGn8]=0 [ZOn-lIJ9Dic]=0 )
while :; do
  all=1
  for v in 86bZE_HwGn8 ZOn-lIJ9Dic; do
    [ "${DONE[$v]}" = 1 ] && continue
    all=0
    body=$(curl -sS "$BASE/api/jobs/${JOBS[$v]}/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN")
    line=$(printf '%s' "$body" | python3 -c '
import json,sys
d=json.load(sys.stdin); j=d.get("job") or d
print(j.get("status") or j.get("state") or "", j.get("progress",""), j.get("stage") or j.get("current_stage") or "")
' 2>/dev/null)
    printf '%s %s %s\n' "$(date -u +%T)" "$v" "$line" | tee -a "$DIR/poll.$v.log"
    case "$line" in
      SUCCEEDED*|FAILED*|CANCELLED*|completed*|failed*)
        printf '%s' "$body" > "$DIR/result.$v.json"
        DONE[$v]=1 ;;
    esac
  done
  [ "$all" = 1 ] && { echo ALL_TERMINAL; exit 0; }
  [ "$(date -u +%s)" -ge "$DEADLINE" ] && { echo TIMEOUT; exit 2; }
  sleep 10
done
