#!/usr/bin/env bash
# Read-only audit of the two Drive `Rap` trees (ticket 20).
#
# Resolves the canonical root (A) and the legacy root (B), lists their
# subfolders, and writes a TSV of every folder plus a duplicate-name report.
# It NEVER moves or deletes anything.
#
# Usage:
#   scripts/with-velox-auth bash -c 'scripts/audit-drive-duplicates.sh /tmp/audit.tsv'
#
# Environment:
#   VELOX_CLIPS_ROOT_ID    canonical root (default: tree A Rap)
#   VELOX_CLIPS_ROOT_B_ID  legacy root    (default: tree B Rap)
set -euo pipefail

BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
ROOT_A="${VELOX_CLIPS_ROOT_ID:-1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx}"
ROOT_B="${VELOX_CLIPS_ROOT_B_ID:-1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY}"
OUT="${1:-drive-duplicates-$(date +%Y%m%d-%H%M%S).tsv}"

if [[ -z "${VELOX_ADMIN_TOKEN:-}" ]]; then
  echo "audit-drive-duplicates: VELOX_ADMIN_TOKEN is required (run under scripts/with-velox-auth)" >&2
  exit 2
fi

auth=(-H "X-Velox-Admin-Token: ${VELOX_ADMIN_TOKEN}")

printf 'root\tname\tid\tmime_type\n' >"$OUT"
for root in "$ROOT_A" "$ROOT_B"; do
  curl -sS -G "$BASE/api/drive/files" --data-urlencode "folder_id=$root" "${auth[@]}" \
    | jq -r --arg root "$root" '.files[] | [$root, .name, .id, .mime_type] | @tsv' \
    >>"$OUT"
done

echo "audit-drive-duplicates: wrote $OUT ($(($(wc -l <"$OUT") - 1)) entries)"
echo "audit-drive-duplicates: duplicate folder names (case-insensitive):"
awk -F '\t' 'NR>1 && $4 == "application/vnd.google-apps.folder" {key=tolower($2); count[key]++; ids[key]=ids[key] " " $1 ":" $3} END {for (k in count) if (count[k] > 1) printf "  %s%s\n", k, ids[k]}' "$OUT" | sort
