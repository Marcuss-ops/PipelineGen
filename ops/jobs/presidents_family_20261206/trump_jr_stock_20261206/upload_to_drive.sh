#!/usr/bin/env bash
# Upload rendered clips to Stock/Presidents/Trump/Donald Trump Jr.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REFACTORED="$HERE/../../../.."
ADMIN="$REFACTORED/bin/admin"
FOLDER_ID="1LyU0KMiu-0Rc3h6HoGAbW93jt7sr94f1"
LOG="$HERE/upload.log"
: > "$LOG"
cd "$REFACTORED"   # credentials.json is resolved from the repo root

for clip in "$HERE"/clips/*.mp4; do
  clip="$(readlink -f "$clip")"
  name="$(basename "$clip")"
  out="$("$ADMIN" upload-drive-file --input "$clip" --folder-id "$FOLDER_ID" --filename "$name" 2>>"$LOG")"
  echo "$out" | tee -a "$LOG"
done
echo "uploaded $(ls "$HERE"/clips/*.mp4 | wc -l) clips to $FOLDER_ID" | tee -a "$LOG"
