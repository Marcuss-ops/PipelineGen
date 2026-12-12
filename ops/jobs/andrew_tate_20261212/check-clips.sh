#!/usr/bin/env bash
# List the YouTube clip rows for video biUbxGn8FEA with Drive + index state.
set -euo pipefail
cd "$(dirname "$0")/../../.."
scripts/with-velox-auth bash -c '
curl -sS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/media/clips/youtube/clips?limit=500" \
  -o /tmp/yt-clips.json
'
python3 - <<'PY'
import json
d = json.load(open('/tmp/yt-clips.json'))
items = d.get('clips') or []
rows = [c for c in items if (c.get('metadata') or {}).get('source_video_id') == 'biUbxGn8FEA']
print('rows for biUbxGn8FEA:', len(rows))
missing = 0
for c in sorted(rows, key=lambda x: (x.get('metadata') or {}).get('start_sec', 0)):
    md = c.get('metadata') or {}
    fid = md.get('drive_file_id') or ''
    if not fid:
        missing += 1
    print('%-34s %4s-%4s drive=%-34s index=%-9s %s' % (
        c['id'], md.get('start_sec'), md.get('end_sec'), fid or 'MISSING',
        md.get('index_state'), md.get('title', '')[:40]))
print('missing drive id:', missing)
PY
