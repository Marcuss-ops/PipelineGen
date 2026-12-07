#!/usr/bin/env bash
# normalize_stock_library.sh — one-off canonicalization of a stock library.
#
# The remote final-job worker assembles with packet copy and only accepts
# sources whose avcC is CanonicalVideoExtradataSHA256 (7201ce80…ae5a). The
# Al Bano/Romina library was 132/132 level 4.1 with 2 B-frames, so every run
# died in PUBLISHING_DOCUMENTS with SOURCE_CERTIFICATION_INCOMPATIBLE
# (docs/tickets/produzioni-20261206/20-libreria-stock-non-assembly-ready.md).
#
# The encoder block below is a verbatim copy of
# internal/kernel/media/canonical_video.go CanonicalVideoEncoderArgs(), which
# is the recipe that reproduces the certified avcC. Audio is copied untouched:
# only the video bitstream is re-encoded, and the video stream is the only one
# the worker packet-copies.
#
# Usage: normalize_stock_library.sh <src_dir> <dst_dir> [parallel]
set -euo pipefail

SRC=${1:?source dir}
DST=${2:?destination dir}
PARALLEL=${3:-8}

encode_one() {
  local in=$1 out=$2
  mkdir -p "$(dirname "$out")"
  ffmpeg -nostdin -y -hide_banner -loglevel error -i "$in" \
    -map 0:v:0 -map 0:a? \
    -vf "scale=1920:1080:force_original_aspect_ratio=increase,crop=1920:1080,setsar=1,format=yuv420p" \
    -c:v libx264 -preset veryfast -crf 23 -refs 1 \
    -profile:v high -level:v 4.0 -pix_fmt yuv420p \
    -g 48 -keyint_min 48 -sc_threshold 0 -bf 0 -flags +cgop \
    -x264-params "scenecut=0:open-gop=0:keyint=48:min-keyint=48" \
    -colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv \
    -video_track_timescale 90000 \
    -c:a copy \
    "$out"
}
export -f encode_one

find "$SRC" -name '*.mp4' -print0 |
  xargs -0 -P "$PARALLEL" -I{} bash -c '
    src_root=$1; dst_root=$2; file=$3
    rel=${file#"$src_root"/}
    encode_one "$file" "$dst_root/$rel"
  ' _ "$SRC" "$DST" {}
