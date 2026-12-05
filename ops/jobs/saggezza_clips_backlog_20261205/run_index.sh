#!/usr/bin/env bash
# Index the pre-2026-12-05 Saggezza backlog (368 clips), one manifest at a time.
#
# Idempotent: a successful clip leaves a marker under indexed/ and is skipped on
# rerun. Failures are logged in fail.log and the loop continues. JOBS=n runs
# n clips in parallel (default 3: the bottleneck is the Drive download + ffprobe).
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

set -a
# shellcheck disable=SC1091
. ./.env
set +a

JOB_DIR=ops/jobs/saggezza_clips_backlog_20261205
JOBS=${JOBS:-3}
mkdir -p "$JOB_DIR/indexed"
: > "$JOB_DIR/fail.log"
rm -f "$JOB_DIR/done.marker"

total=$(ls "$JOB_DIR"/manifests/*.json | wc -l)
export JOB_DIR
export -f 2>/dev/null || true

index_one() {
  manifest="$1"
  name=$(basename "$manifest" .json)
  marker="$JOB_DIR/indexed/$name.ok"
  if [ -f "$marker" ]; then
    return 0
  fi
  started=$(date -u +%s)
  if ./bin/admin index-drive-clip --manifest "$manifest" >>"$JOB_DIR/index.log" 2>&1; then
    date -u +%FT%TZ > "$marker"
    elapsed=$(( $(date -u +%s) - started ))
    printf '%s ok %s %ss\n' "$(date -u +%FT%TZ)" "$name" "$elapsed" >>"$JOB_DIR/run-progress.log"
  else
    printf '%s FAILED %s\n' "$(date -u +%FT%TZ)" "$name" >>"$JOB_DIR/fail.log"
    printf '%s fail %s\n' "$(date -u +%FT%TZ)" "$name" >>"$JOB_DIR/run-progress.log"
  fi
}

export -f index_one
: > "$JOB_DIR/run-progress.log"
ls "$JOB_DIR"/manifests/*.json | xargs -r -P "$JOBS" -I{} bash -c 'index_one "$@"' _ {}

done_count=$(ls "$JOB_DIR"/indexed/*.ok 2>/dev/null | wc -l)
printf 'done %d/%d at %s\n' "$done_count" "$total" "$(date -u +%FT%TZ)" > "$JOB_DIR/done.marker"
cat "$JOB_DIR/done.marker"
