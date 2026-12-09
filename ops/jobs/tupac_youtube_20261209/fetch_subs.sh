#!/usr/bin/env bash
set -u
id="$1"
out="transcripts/$id.json"
code=$(curl -sS --max-time 300 -G "http://127.0.0.1:8000/api/clips/transcript" \
  --data-urlencode "url=https://www.youtube.com/watch?v=$id" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -o "$out" -w '%{http_code}')
echo "$id http=$code bytes=$(wc -c < "$out" 2>/dev/null || echo 0)"
