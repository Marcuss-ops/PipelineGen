#!/usr/bin/env bash
# Re-index the Al Bano/Romina stock library after the canonical re-encode.
#
# The catalog row is the certificate the final-job handoff declares to the
# worker (content SHA-256, duration, size). Those bytes changed when the library
# was normalized, so every row must be rewritten from the Drive file that is now
# published: index-drive-clip downloads the exact Drive bytes, probes the
# duration and stores the SHA-256 of what it got.
#
# Sequential on purpose: each run opens the SQLite catalog and the outbox.
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

set -a
# shellcheck disable=SC1091
. ./.env
set +a

JOB_DIR=ops/jobs/albano_romina_20261206
: > "$JOB_DIR/reindex.log"
: > "$JOB_DIR/reindex-fail.log"

total=$(ls "$JOB_DIR"/manifests-stock/*.json | wc -l)
done_count=0
for manifest in "$JOB_DIR"/manifests-stock/*.json; do
  name=$(basename "$manifest" .json)
  if ./bin/admin index-drive-clip --manifest "$manifest" >>"$JOB_DIR/reindex.log" 2>&1; then
    done_count=$((done_count + 1))
    printf '%s ok %s [%d/%d]\n' "$(date -u +%FT%TZ)" "$name" "$done_count" "$total" >> "$JOB_DIR/reindex-progress.log"
  else
    printf '%s FAILED %s\n' "$(date -u +%FT%TZ)" "$name" >> "$JOB_DIR/reindex-fail.log"
  fi
done
printf 'done %d/%d at %s\n' "$done_count" "$total" "$(date -u +%FT%TZ)"
