#!/usr/bin/env bash
# Validate that a clips.process destination belongs to the canonical Drive
# tree BEFORE the job is submitted (ticket 20). Read-only: it resolves parent
# IDs through /api/drive/resolve-by-id and never moves/creates anything.
#
# Usage:
#   scripts/with-velox-auth bash -c 'scripts/validate-clips-destination.sh <folder_id>'
#
# Exit codes: 0 = inside the canonical root, 3 = outside/unknown, 2 = usage.
set -euo pipefail

BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
ROOT="${VELOX_CLIPS_ROOT_ID:-1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx}"
FOLDER="${1:-}"

if [[ -z "$FOLDER" ]]; then
  echo "usage: validate-clips-destination.sh <folder_id>" >&2
  exit 2
fi
if [[ -z "${VELOX_ADMIN_TOKEN:-}" ]]; then
  echo "validate-clips-destination: VELOX_ADMIN_TOKEN is required (run under scripts/with-velox-auth)" >&2
  exit 2
fi

auth=(-H "X-Velox-Admin-Token: ${VELOX_ADMIN_TOKEN}")
current="$FOLDER"
chain=()
for _ in $(seq 1 20); do
  chain+=("$current")
  if [[ "$current" == "$ROOT" ]]; then
    printf 'OK destination=%s chain=%s\n' "$FOLDER" "$(IFS='<-'; echo "${chain[*]}")"
    exit 0
  fi
  parent=$(curl -sS -X POST "$BASE/api/drive/resolve-by-id" "${auth[@]}" \
    -H 'Content-Type: application/json' -d "{\"ids\":[\"$current\"]}" \
    | jq -r --arg id "$current" '.resolved[] | select(.id==$id) | .parents[0] // empty')
  if [[ -z "$parent" ]]; then
    break
  fi
  current="$parent"
done

printf 'DESTINATION_OUTSIDE_CANONICAL_ROOT destination=%s canonical_root=%s chain=%s\n' \
  "$FOLDER" "$ROOT" "$(IFS='<-'; echo "${chain[*]}")" >&2
exit 3
