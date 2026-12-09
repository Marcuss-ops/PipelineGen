#!/usr/bin/env bash
# Canonicalize the whole Saggezza clip library.
#
# For every video file in the library:
#   download -> probe -> if outside VELOX_ASSEMBLY_READY_V1 re-encode with the
#   canonical recipe -> replace the Drive file in place (same file ID) ->
#   index the served bytes so the catalog carries the measured facts.
#
# Identity is never invented: a file named
# `yt_<video>_<start>_<end>_vN_<slug>.mp4` keeps the YouTube asset row it
# already owns (`--reuse-yt-identity`), everything else keeps its Drive file ID
# as the asset ID. Re-running is safe: files that already satisfy the contract
# are probed and re-indexed, not re-encoded.
#
# The library is processed one top-level folder at a time so a failure is
# bounded and the local mirror never has to hold the whole library at once
# (41.5 GB of source against ~55 GB free).
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

set -a
# shellcheck disable=SC1091
. ./.env
set +a

JOB_DIR=ops/jobs/saggezza_canonical_20261209
ROOT_FOLDER=${ROOT_FOLDER:-1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4}
LOCAL_SUBDIR=${LOCAL_SUBDIR:-saggezza-canonical}
PARALLEL=${PARALLEL:-4}
MIN_FREE_GB=${MIN_FREE_GB:-12}
LOG=$JOB_DIR/run.log
FOLDERS=$JOB_DIR/top-folders.tsv

mkdir -p "$JOB_DIR"

if [[ ! -s $FOLDERS ]]; then
  ./bin/admin drive-ls -folder "$ROOT_FOLDER" -recursive -max-depth 1 -json 2>/dev/null \
    | python3 "$JOB_DIR/topfolders.py" > "$FOLDERS"
fi

trap 'rm -rf "data/media/$LOCAL_SUBDIR"' EXIT

# Resume: a folder that already has a DONE/FAIL line in the log is not
# restarted. Re-running the whole command on a half-finished library would
# re-download and re-probe everything for no benefit.
COMPLETED=$JOB_DIR/completed-folders.txt
if [[ -s $LOG ]]; then
  grep -E ' (DONE|FAIL)  \[' "$LOG" | sed -E 's/.*\] //' | sort -u > "$COMPLETED"
else
  : > "$COMPLETED"
fi

total=$(wc -l < "$FOLDERS")
index=0
fails=0
skipped=0
printf '%s RUN start folders=%d parallel=%d resume_skip=%d\n' \
  "$(date -u +%FT%TZ)" "$total" "$PARALLEL" "$(wc -l < "$COMPLETED")" >> "$LOG"

while IFS=$'\t' read -r id name; do
  index=$((index + 1))
  if grep -Fxq "$name" "$COMPLETED"; then
    skipped=$((skipped + 1))
    continue
  fi
  free_gb=$(df -BG --output=avail . | tail -1 | tr -dc '0-9')
  if (( free_gb < MIN_FREE_GB )); then
    printf '%s STOP disk=%sGB < %sGB before [%s]\n' \
      "$(date -u +%FT%TZ)" "$free_gb" "$MIN_FREE_GB" "$name" >> "$LOG"
    fails=$((fails + 1))
    break
  fi
  printf '%s START [%d/%d] %s (%s)\n' "$(date -u +%FT%TZ)" "$index" "$total" "$name" "$id" >> "$LOG"
  if ./bin/admin ingest-stock-folder \
      -folder-id "$id" \
      -local-subdir "$LOCAL_SUBDIR" \
      -category clip_drive \
      -group saggezza \
      -parallel "$PARALLEL" \
      -timeout 8h >> "$LOG" 2>&1; then
    printf '%s DONE  [%d/%d] %s\n' "$(date -u +%FT%TZ)" "$index" "$total" "$name" >> "$LOG"
  else
    printf '%s FAIL  [%d/%d] %s\n' "$(date -u +%FT%TZ)" "$index" "$total" "$name" >> "$LOG"
    fails=$((fails + 1))
  fi
  rm -rf "data/media/$LOCAL_SUBDIR"
done < "$FOLDERS"

printf '%s RUN end processed=%d/%d skipped=%d fails=%d\n' \
  "$(date -u +%FT%TZ)" "$index" "$total" "$skipped" "$fails" >> "$LOG"
