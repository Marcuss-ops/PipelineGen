#!/usr/bin/env bash
# Render 5 s slow push-in clips from the downloaded stills using the exact
# canonical stock video profile (1920x1080, 24 fps, libx264 high 4.0,
# yuv420p, GOP 48, bf=0, closed GOP, timescale 90000, AAC 48 kHz stereo).
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IMG_DIR="$HERE/images"
OUT_DIR="$HERE/clips"
mkdir -p "$OUT_DIR"

frames=120          # 5 s @ 24 fps
zoom="0.05"         # slow push-in
canvas="7680:4320"  # 4x supersample: kills zoompan integer-stepping jitter
shopt -s nullglob
images=("$IMG_DIR"/*.jpg)
if [ "${#images[@]}" -eq 0 ]; then
  echo "no images in $IMG_DIR" >&2
  exit 1
fi

for img in "${images[@]}"; do
  base="$(basename "$img" .jpg)"
  out="$OUT_DIR/donald_trump_jr_${base}.mp4"
  ffmpeg -y -loglevel error \
    -i "$img" \
    -f lavfi -t 5 -i anullsrc=channel_layout=stereo:sample_rate=48000 \
    -vf "scale=${canvas}:force_original_aspect_ratio=increase:flags=lanczos,crop=${canvas},zoompan=z='1+${zoom}*(0.5-0.5*cos(PI*on/(${frames}-1)))':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=${frames}:s=1920x1080:fps=24,format=yuv420p,setsar=1" \
    -frames:v "$frames" \
    -c:v libx264 -preset veryfast -crf 23 -refs 1 \
    -profile:v high -level:v 4.0 -pix_fmt yuv420p \
    -g 48 -keyint_min 48 -sc_threshold 0 -bf 0 -flags +cgop \
    -x264-params "scenecut=0:open-gop=0:keyint=48:min-keyint=48" \
    -colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv \
    -video_track_timescale 90000 \
    -c:a aac -b:a 128k -ar 48000 -ac 2 \
    -t 5 -movflags +faststart \
    "$out"
  echo "rendered $(basename "$out")"
done
echo "done: ${#images[@]} clips in $OUT_DIR"
