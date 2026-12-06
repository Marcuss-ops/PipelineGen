#!/usr/bin/env bash
# Presidents family tree — Clips + Stock (2026-12-06)
#
# Creates, under each canonical Drive root:
#   Presidents/<Cognome>/<Familiare>
# for the last 15 US presidents (Trump 45+47 has one folder; FDR is the 15th
# distinct person). Idempotent: drive-create-folder reuses exact-name folders
# and fails closed on ambiguous duplicates, so a rerun is safe.
#
# Outputs (next to this script):
#   ids.tsv     root, president, member, folder_id, status
#   create.log  one line per operation, plus admin stderr
#   verify_clips.json / verify_stock.json  drive-ls snapshot (depth 2)
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REFACTORED="$(cd "$HERE/../../.." && pwd)"
ADMIN="$REFACTORED/bin/admin"
IDS="$HERE/ids.tsv"
LOG="$HERE/create.log"

CLIPS_ROOT="1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD"
STOCK_ROOT="1HiznfBK9OZr_CcvcJRzkBw12_3rL3x7_"

: >"$IDS"
: >"$LOG"
printf 'root\tpresident\tmember\tfolder_id\tstatus\n' >>"$IDS"

create() { # parent name root president member
  local parent="$1" name="$2" root="$3" pres="$4" member="$5"
  local out rc id
  out="$("$ADMIN" drive-create-folder --parent "$parent" --name "$name" 2>>"$LOG")"
  rc=$?
  if [[ $rc -eq 0 ]] && id="$(printf '%s\n' "$out" | sed -n 's/^folder_id=//p' | head -1)" && [[ -n "$id" ]]; then
    printf '%s\t%s\t%s\t%s\tOK\n' "$root" "$pres" "$member" "$id" >>"$IDS"
    printf '[ok] %s/%s/%s -> %s\n' "$root" "$pres" "$member" "$id" >>"$LOG"
    printf '%s' "$id"
    return 0
  fi
  printf '%s\t%s\t%s\t-\tFAIL rc=%s\n' "$root" "$pres" "$member" "$rc" >>"$IDS"
  printf '[fail] %s/%s/%s rc=%s: %s\n' "$root" "$pres" "$member" "$rc" "$out" >>"$LOG"
  return 1
}

# president|spouse(s) and children, comma separated
FAMILIES="$(cat <<'EOF'
Trump|Melania Trump,Ivana Trump,Marla Maples,Donald Trump Jr,Ivanka Trump,Eric Trump,Tiffany Trump,Barron Trump
Biden|Jill Biden,Beau Biden,Hunter Biden,Naomi Biden,Ashley Biden
Obama|Michelle Obama,Malia Obama,Sasha Obama
Bush|Laura Bush,Barbara Bush,Jenna Bush Hager
Clinton|Hillary Clinton,Chelsea Clinton
Bush Sr|Barbara Bush,George W Bush,Jeb Bush,Neil Bush,Marvin Bush,Dorothy Bush Koch,Robin Bush
Reagan|Nancy Reagan,Jane Wyman,Maureen Reagan,Michael Reagan,Patti Davis,Ron Reagan
Carter|Rosalynn Carter,Jack Carter,Chip Carter,Jeff Carter,Amy Carter
Ford|Betty Ford,Michael Ford,Jack Ford,Steven Ford,Susan Ford Bales
Nixon|Pat Nixon,Tricia Nixon Cox,Julie Nixon Eisenhower
Johnson|Lady Bird Johnson,Lynda Bird Johnson Robb,Luci Baines Johnson
Kennedy|Jacqueline Kennedy Onassis,Caroline Kennedy,John F Kennedy Jr,Patrick Bouvier Kennedy
Eisenhower|Mamie Eisenhower,John Eisenhower,Doud Dwight Eisenhower
Truman|Bess Truman,Margaret Truman
Roosevelt|Eleanor Roosevelt,Anna Roosevelt,James Roosevelt,Elliott Roosevelt,Franklin D Roosevelt Jr,John Roosevelt
EOF
)"

CLIPS_PRES_ID=""
STOCK_PRES_ID=""

for entry in "Clips:$CLIPS_ROOT" "Stock:$STOCK_ROOT"; do
  label="${entry%%:*}"
  root_id="${entry#*:}"
  pres_id="$(create "$root_id" "Presidents" "$label" "-" "-")"
  if [[ -z "$pres_id" ]]; then
    printf '[fatal] %s: Presidents folder not created\n' "$label" >>"$LOG"
    continue
  fi
  printf '%s\tPresidents\t-\t%s\tROOT\n' "$label" "$pres_id" >>"$IDS"
  if [[ "$label" == "Clips" ]]; then CLIPS_PRES_ID="$pres_id"; else STOCK_PRES_ID="$pres_id"; fi

  while IFS='|' read -r president members; do
    [[ -z "$president" ]] && continue
    pid="$(create "$pres_id" "$president" "$label" "$president" "-")"
    [[ -z "$pid" ]] && continue
    IFS=',' read -ra people <<<"$members"
    for person in "${people[@]}"; do
      person="$(printf '%s' "$person" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
      [[ -z "$person" ]] && continue
      create "$pid" "$person" "$label" "$president" "$person" >/dev/null || true
    done
  done <<<"$FAMILIES"
done

if [[ -n "$CLIPS_PRES_ID" ]]; then
  "$ADMIN" drive-ls --folder "$CLIPS_PRES_ID" --recursive --max-depth 1 --json \
    >"$HERE/verify_clips.json" 2>>"$LOG"
fi
if [[ -n "$STOCK_PRES_ID" ]]; then
  "$ADMIN" drive-ls --folder "$STOCK_PRES_ID" --recursive --max-depth 1 --json \
    >"$HERE/verify_stock.json" 2>>"$LOG"
fi

printf '\ncreated=%s failed=%s\n' \
  "$(awk -F'\t' '$5=="OK"' "$IDS" | wc -l)" \
  "$(awk -F'\t' '$5 ~ /^FAIL/' "$IDS" | wc -l)"
printf 'clips_presidents=%s\nstock_presidents=%s\n' "${CLIPS_PRES_ID:--}" "${STOCK_PRES_ID:--}"
