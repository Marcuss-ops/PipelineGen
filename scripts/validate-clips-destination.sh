#!/usr/bin/env bash
# Validate that a clips.process destination belongs to the authorized Drive
# root for a batch BEFORE the job is submitted. Read-only: resolves nodes
# through POST /api/drive/resolve-by-id and never moves/creates anything.
#
# Usage:
#   scripts/validate-clips-destination.sh [--root <folder_id>] <folder_id>
#   VELOX_CLIPS_ROOT_ID=<root> scripts/validate-clips-destination.sh <folder_id>
#
# Root precedence: --root, then VELOX_CLIPS_ROOT_ID, then Rap A
# (1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx).
#
# Exit codes: 0 = resolved, authorized, outside the excluded Rap B branch;
#             2 = usage; 3 = outside/unknown root or excluded branch;
#             4 = resolution error / invalid node / malformed response.
set -euo pipefail

DEFAULT_ROOT="1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx"
RAP_B="1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY"
FOLDER_MIME="application/vnd.google-apps.folder"
MAX_DEPTH=64
BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"

usage() {
  echo "usage: validate-clips-destination.sh [--root <folder_id>] <folder_id>" >&2
  exit 2
}

CLI_ROOT=""
CLI_ROOT_SET=0
FOLDER=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --root)
      [[ $# -ge 2 && -n "${2:-}" ]] || usage
      CLI_ROOT="$2"
      CLI_ROOT_SET=1
      shift 2
      ;;
    --root=*)
      CLI_ROOT="${1#--root=}"
      [[ -n "$CLI_ROOT" ]] || usage
      CLI_ROOT_SET=1
      shift
      ;;
    -h|--help)
      usage
      ;;
    --)
      shift
      [[ $# -eq 1 && -z "$FOLDER" ]] || usage
      FOLDER="$1"
      shift
      ;;
    -*)
      usage
      ;;
    *)
      [[ -z "$FOLDER" ]] || usage
      FOLDER="$1"
      shift
      ;;
  esac
done
[[ -n "$FOLDER" ]] || usage

if [[ $CLI_ROOT_SET -eq 1 ]]; then
  ROOT="$CLI_ROOT"
elif [[ -n "${VELOX_CLIPS_ROOT_ID:-}" ]]; then
  ROOT="$VELOX_CLIPS_ROOT_ID"
else
  ROOT="$DEFAULT_ROOT"
fi

if [[ -z "${VELOX_ADMIN_TOKEN:-}" ]]; then
  echo "validate-clips-destination: VELOX_ADMIN_TOKEN is required (run under scripts/with-velox-auth)" >&2
  exit 2
fi
command -v jq >/dev/null 2>&1 || { echo "validate-clips-destination: jq required" >&2; exit 2; }
command -v curl >/dev/null 2>&1 || { echo "validate-clips-destination: curl required" >&2; exit 2; }

declare -A RESOLVED_OK=()
declare -A NODE_MIME=()
declare -A NODE_TRASHED=()
declare -A NODE_PARENT=()
declare -A NODE_PARENT_COUNT=()

resolve_node() {
  local id="$1"
  local body status payload
  body=$(jq -cn --arg id "$id" '{ids: [$id]}')
  if ! payload=$(curl -sS -w $'\n%{http_code}' -X POST "$BASE/api/drive/resolve-by-id" \
      -H "X-Velox-Admin-Token: ${VELOX_ADMIN_TOKEN}" \
      -H 'Content-Type: application/json' -d "$body" 2>/dev/null); then
    echo "RESOLVE_ERROR id=${id} reason=curl_failed" >&2
    return 4
  fi
  status="${payload##*$'\n'}"
  payload="${payload%$'\n'*}"
  if [[ "$status" != "200" ]]; then
    echo "RESOLVE_ERROR id=${id} http_status=${status}" >&2
    return 4
  fi
  if ! printf '%s' "$payload" | jq -e '
        type == "object"
        and (.ok == true)
        and (.error_count == 0)
        and ((.errors // []) | length == 0)
        and (.resolved | type == "array")
        and (.resolved_count == 1)
        and (.resolved | length == 1)
      ' >/dev/null 2>&1; then
    echo "RESOLVE_ERROR id=${id} reason=malformed_response_or_missing_record" >&2
    return 4
  fi
  local rid mime trashed parent_count parent
  rid=$(printf '%s' "$payload" | jq -r '.resolved[0].id // ""')
  mime=$(printf '%s' "$payload" | jq -r '.resolved[0].mime_type // ""')
  trashed=$(printf '%s' "$payload" | jq -r '.resolved[0].trashed // false')
  parent_count=$(printf '%s' "$payload" | jq -r '(.resolved[0].parents // []) | length')
  if [[ "$rid" != "$id" ]]; then
    echo "RESOLVE_ERROR id=${id} reason=id_mismatch found=${rid}" >&2
    return 4
  fi
  if [[ "$mime" != "$FOLDER_MIME" ]]; then
    echo "RESOLVE_ERROR id=${id} reason=not_a_folder mime=${mime}" >&2
    return 4
  fi
  if [[ "$trashed" == "true" ]]; then
    echo "RESOLVE_ERROR id=${id} reason=trashed" >&2
    return 4
  fi
  if [[ "$parent_count" -gt 1 ]]; then
    echo "RESOLVE_ERROR id=${id} reason=ambiguous_parent count=${parent_count}" >&2
    return 4
  fi
  parent=$(printf '%s' "$payload" | jq -r '.resolved[0].parents[0] // ""')
  RESOLVED_OK["$id"]=1
  NODE_MIME["$id"]="$mime"
  NODE_TRASHED["$id"]="$trashed"
  NODE_PARENT_COUNT["$id"]="$parent_count"
  NODE_PARENT["$id"]="$parent"
  return 0
}

# Always resolve the destination itself, even when it equals the expected root.
if ! resolve_node "$FOLDER"; then
  exit 4
fi

current="$FOLDER"
chain=()
declare -A SEEN=()
found_root=0
excluded=0
depth=0

while true; do
  if [[ -n "${SEEN[$current]:-}" ]]; then
    printf 'DESTINATION_CHAIN_CYCLE destination=%s root=%s chain=%s node=%s\n' \
      "$FOLDER" "$ROOT" "$(IFS='<-'; echo "${chain[*]}")" "$current" >&2
    exit 3
  fi
  SEEN["$current"]=1
  chain+=("$current")
  depth=$((depth + 1))
  if [[ "$depth" -gt "$MAX_DEPTH" ]]; then
    printf 'DESTINATION_CHAIN_TOO_DEEP destination=%s root=%s chain=%s\n' \
      "$FOLDER" "$ROOT" "$(IFS='<-'; echo "${chain[*]}")" >&2
    exit 3
  fi
  if [[ -z "${RESOLVED_OK[$current]:-}" ]]; then
    if ! resolve_node "$current"; then
      exit 4
    fi
  fi
  if [[ "$current" == "$ROOT" ]]; then
    found_root=1
  fi
  if [[ "$current" == "$RAP_B" ]]; then
    excluded=1
  fi
  if [[ "${NODE_PARENT_COUNT[$current]}" == "0" ]]; then
    break
  fi
  current="${NODE_PARENT[$current]}"
done

chain_str="$(IFS='<-'; echo "${chain[*]}")"
if [[ "$excluded" -eq 1 ]]; then
  printf 'DESTINATION_IN_EXCLUDED_BRANCH destination=%s root=%s excluded_root=%s chain=%s\n' \
    "$FOLDER" "$ROOT" "$RAP_B" "$chain_str" >&2
  exit 3
fi
if [[ "$found_root" -ne 1 ]]; then
  printf 'DESTINATION_OUTSIDE_CANONICAL_ROOT destination=%s root=%s chain=%s\n' \
    "$FOLDER" "$ROOT" "$chain_str" >&2
  exit 3
fi
printf 'OK destination=%s root=%s chain=%s\n' "$FOLDER" "$ROOT" "$chain_str"
exit 0
