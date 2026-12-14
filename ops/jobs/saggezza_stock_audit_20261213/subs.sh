#!/usr/bin/env bash
# Count files inside the subfolders of a Drive folder (one level).
# Usage: subs.sh <folder_id> <label>
set -u
id=$1; label=${2:-$1}
json=$(./bin/admin drive-ls -json -folder "$id" 2>/dev/null)
echo "$json" | python3 -c "
import json,sys,subprocess
raw=sys.stdin.read()
d,_=json.JSONDecoder().raw_decode(raw[raw.index('{'):])
label=sys.argv[1]
if not (d.get('files') or d.get('folders')):
    print(f'{label}: EMPTY')
for e in d.get('entries',[]):
    if e['type']!='folder': continue
    sub=subprocess.run(['./bin/admin','drive-ls','-json','-folder',e['id']],capture_output=True,text=True).stdout
    try: s,_=json.JSONDecoder().raw_decode(sub[sub.index('{'):])
    except Exception: s={}
    names=[x['name'] for x in (s.get('entries') or []) if x.get('type')=='file']
    stock=[n for n in names if n.startswith('clip_') and n.endswith('.mp4')]
    print(f'{label} / {e[\"name\"]}: files={len(names)} stock={len(stock)} dirs={s.get(\"folders\")}')
" "$label"
