#!/usr/bin/env bash
# Audit stock coverage per Clips/Saggezza subfolder.
# Stock clips are named clip_NNN.mp4 by the stock pipeline; editorial clips
# from clips/process carry a slug name. Count both.
set -u
out=${1:-/tmp/saggezza_audit.tsv}
: > "$out"
while IFS=$'\t' read -r id name; do
  [ -z "$id" ] && continue
  json=$(./bin/admin drive-ls -json -folder "$id" 2>/dev/null)
  echo "$json" | python3 -c "
import json,sys
raw=sys.stdin.read().strip()
try:
    d,_=json.JSONDecoder().raw_decode(raw.lstrip('{').join(['{','']) if False else raw[raw.index('{'):])
except Exception:
    d={}
entries=d.get('entries') or []
names=[e['name'] for e in entries if e.get('type')=='file']
stock=[n for n in names if n.startswith('clip_') and n.endswith('.mp4')]
edit=[n for n in names if not (n.startswith('clip_') and n.endswith('.mp4'))]
subs=[e['name'] for e in entries if e.get('type')=='folder']
print('\t'.join([sys.argv[1], str(d.get('files')), str(len(stock)), str(len(edit)), str(len(subs)), ','.join(subs)[:60]]))
" "$name" >> "$out"
done < /tmp/saggezza_dirs.tsv
cat "$out"
