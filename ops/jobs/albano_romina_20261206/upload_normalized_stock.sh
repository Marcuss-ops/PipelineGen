#!/usr/bin/env bash
# upload_normalized_stock.sh — replace the Al Bano/Romina stock library on Drive
# with the canonical encodes produced by normalize_stock_library.sh.
#
# `upload-drive-file` publishes with ConflictOverwrite, and the publisher
# updates an existing same-name file in place (Drive Files.Update), so every
# clip keeps its original file ID. That matters twice: the catalog rows, the
# manifests and the pool index all key on those IDs, and the final-job payload
# declares the content SHA-256 of the exact bytes the worker will download.
#
# Usage: upload_normalized_stock.sh <dst_dir> [parallel]
set -euo pipefail

DST=${1:?normalized library root}
PARALLEL=${2:-2}
ADMIN=${ADMIN:-./bin/admin}

export ADMIN

# drive_folder maps the local per-source directory (the YouTube id) to its Drive
# folder id. A case statement, not an associative array: the upload runs in
# xargs subshells and arrays are not exported.
drive_folder() {
  case $1 in
    5mi4ZM_kKPU) echo 19G_ULGsS14PTzpjUXC68ZjRl2kF-FB3g ;;
    9PZGRJrLerI) echo 1tUPWK2_bglxrwDuz2BD1xL3naWXpU4tD ;;
    D5mWWim_LXQ) echo 1jcw3P7NbR3djCBrDg4csXTjuf-equDXq ;;
    FDoSs3bS0Fg) echo 1xWNvQuAYw_I388lm4s7pSjKGs16D2TXw ;;
    mQfIrh50SfY) echo 1y5cq44JFiJGr7lHoXLvj6QrBkrxUzUs3 ;;
    pnY0NfDxyio) echo 1qo_1yHP9PaRtmpaR1jY_ezdJCUF5s5_t ;;
    QSYafEIkQOQ) echo 1r_7-3NzXiUAhxl-FASollLEgRcpmJZPH ;;
    v_4TiA3fqc8) echo 1CwVzH-A5bFHvtvom6AbN8TQQtRO7X0au ;;
    xUj-lfx6vbo) echo 1RGZzVEwBFVWknP6httuAqwKyp-8Bzlfz ;;
    YY4DVtE4irg) echo 1IP60cC-MuR79KWzcBaTnDzHFcrdmXmmL ;;
    zbZ-fSBqCK4) echo 1ORm3zyLd8wiTiY5LgtQOap0NqeaFhlik ;;
    *) return 1 ;;
  esac
}

export -f drive_folder

upload_one() {
  local file=$1 dst_root=$2
  local rel=${file#"$dst_root"/}
  local folder=${rel%%/*}
  local name=${rel##*/}
  local folder_id
  if ! folder_id=$(drive_folder "$folder"); then
    echo "SKIP unknown Drive folder for $rel" >&2
    return 1
  fi
  local out
  out=$("$ADMIN" upload-drive-file -input "$file" -folder-id "$folder_id" -filename "$name" 2>&1 | grep -m1 'uploaded successfully' || true)
  if [[ -z $out ]]; then
    echo "FAIL $rel" >&2
    return 1
  fi
  echo "OK $rel ${out#*id=}"
}
export -f upload_one

find "$DST" -name '*.mp4' -print0 |
  xargs -0 -P "$PARALLEL" -I{} bash -c 'upload_one "$1" "$2"' _ {} "$DST"
