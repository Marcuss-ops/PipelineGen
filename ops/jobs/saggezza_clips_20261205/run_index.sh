#!/usr/bin/env bash
# Index the 2026-12-05 Saggezza clip batch, one manifest at a time.
#
# Idempotent: a successful clip leaves a marker under indexed/ and is skipped
# on rerun. Failures are logged and the loop continues (continue-on-error).
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

set -a
# shellcheck disable=SC1091
. ./.env
set +a

JOB_DIR=ops/jobs/saggezza_clips_20261205
mkdir -p "$JOB_DIR/indexed"
: > "$JOB_DIR/fail.log"
rm -f "$JOB_DIR/done.marker"

total=$(ls "$JOB_DIR"/manifests/*.json | wc -l)
done_count=0
for manifest in "$JOB_DIR"/manifests/*.json; do
  name=$(basename "$manifest" .json)
  marker="$JOB_DIR/indexed/$name.ok"
  if [ -f "$marker" ]; then
    done_count=$((done_count + 1))
    continue
  fi
  started=$(date -u +%s)
  if ./bin/admin index-drive-clip --manifest "$manifest" >>"$JOB_DIR/index.log" 2>&1; then
    date -u +%FT%TZ > "$marker"
    done_count=$((done_count + 1))
    elapsed=$(( $(date -u +%s) - started ))
    printf '%s ok %s %ss [%d/%d]\n' "$(date -u +%FT%TZ)" "$name" "$elapsed" "$done_count" "$total" >>"$JOB_DIR/run-progress.log"
  else
    printf '%s FAILED %s\n' "$(date -u +%FT%TZ)" "$name" >>"$JOB_DIR/fail.log"
    printf '%s fail %s [%d/%d]\n' "$(date -u +%FT%TZ)" "$name" "$done_count" "$total" >>"$JOB_DIR/run-progress.log"
  fi
done
printf 'done %d/%d at %s\n' "$done_count" "$total" "$(date -u +%FT%TZ)" > "$JOB_DIR/done.marker"
