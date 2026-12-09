#!/usr/bin/env bash
# Inventory the Totti/Ilary catalog clips with their measured codec facts.
# Read-only: ANN search + operator asset detail, no writes.
set -Eeuo pipefail
cd "$(dirname "$0")/../../.."

BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
OUT="${1:-ops/jobs/totti_ilary_20261209/clip-inventory.tsv}"
IDS=$(mktemp)
trap 'rm -f "$IDS"' EXIT

scripts/with-velox-auth bash -c '
set -Eeuo pipefail
base="$1"
ids="$2"
for q in "Totti Ilary" "Francesco Totti" "Ilary Blasi" "Totti Corona" "Ilary Corona"; do
  body=$(jq -nc --arg q "$q" "{query:\$q,mode:\"ann\",filters:{source:\"youtube\",media_type:\"video\"},limit:100}")
  curl -sS -X POST "$base/api/media/search" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
    --data-binary "$body" | jq -r ".items[].asset_id // empty" >> "$ids"
done
' _ "$BASE_URL" "$IDS"

sort -u "$IDS" -o "$IDS"
printf 'asset_id\tduration_ms\tassembly_ready\tknown\treason\tprobe\tcodec\tprofile\tlevel\twidth\theight\tfps\textradata\tfolder_path\tdrive_id\ttitle\n' > "$OUT"

scripts/with-velox-auth bash -c '
set -Eeuo pipefail
base="$1"
out="$2"
shift 2
for id in "$@"; do
  curl -sS "$base/api/assets/operator/assets/$id" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq -r --arg id "$id" "
      [\$id,
       (.duration_ms // 0),
       (.assembly_ready // false),
       (.assembly_ready_known // false),
       (.assembly_ready_reason // \"\"),
       (.metadata.video_probe // \"\"),
       (.metadata.video_codec // \"\"),
       (.metadata.video_profile // \"\"),
       (.metadata.video_level // \"\"),
       (.metadata.video_width // \"\"),
       (.metadata.video_height // \"\"),
       (.metadata.video_fps // \"\"),
       (.metadata.video_extradata_sha256 // \"\"),
       (.folder_path // \"\"),
       ((.locations // []) | map(select(.location_kind==\"drive\")) | .[0].external_id // \"\"),
       (.title // .name // \"\")]
      | @tsv" >> "$out"
done
' _ "$BASE_URL" "$OUT" $(cat "$IDS")

echo "wrote $OUT ($(($(wc -l < "$OUT") - 1)) assets)"
