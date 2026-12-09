#!/usr/bin/env bash
# Indicizza i 20 manifest stock Fedez e Chiara Ferragni uno alla volta.
# Idempotente: un manifest riuscito lascia un marker in indexed-stock/.
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1
JOB=ops/jobs/fedez_chiara_ferragni_20261208
mkdir -p "$JOB/indexed-stock"
: > "$JOB/stock-fail.log"
total=$(ls "$JOB"/manifests-stock/*.json | wc -l)
done_count=0
for manifest in "$JOB"/manifests-stock/*.json; do
  name=$(basename "$manifest" .json)
  marker="$JOB/indexed-stock/$name.ok"
  if [ -f "$marker" ]; then
    done_count=$((done_count + 1))
    continue
  fi
  started=$(date -u +%s)
  if bash ops/jobs/garlasco_20261204/run-with-service-env.sh bin/admin index-drive-clip --manifest "$manifest" >>"$JOB/stock-index.log" 2>&1; then
    date -u +%FT%TZ > "$marker"
    done_count=$((done_count + 1))
    printf '%s ok %s %ss [%d/%d]\n' "$(date -u +%FT%TZ)" "$name" "$(( $(date -u +%s) - started ))" "$done_count" "$total" >>"$JOB/stock-progress.log"
  else
    printf '%s FAILED %s\n' "$(date -u +%FT%TZ)" "$name" >>"$JOB/stock-fail.log"
    printf '%s fail %s [%d/%d]\n' "$(date -u +%FT%TZ)" "$name" "$done_count" "$total" >>"$JOB/stock-progress.log"
  fi
done
printf 'done %d/%d at %s\n' "$done_count" "$total" "$(date -u +%FT%TZ)" > "$JOB/stock-done.marker"
