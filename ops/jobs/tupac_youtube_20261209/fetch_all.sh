#!/usr/bin/env bash
set -u
cd "$(dirname "$0")"
for id in $(cat ids.txt); do
  (
    code=$(curl -sS --max-time 300 -G "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/transcript" \
      --data-urlencode "url=https://www.youtube.com/watch?v=$id" \
      -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
      -o "transcripts/$id.json" -w '%{http_code}')
    echo "$id http=$code bytes=$(wc -c < "transcripts/$id.json" 2>/dev/null || echo 0)"
  ) &
done
wait
echo '--- sizes ---'
ls -l transcripts
