#!/usr/bin/env bash
# Invia tutti i payload del batch e scrive jobs.json (payload -> job_id).
set -euo pipefail
cd "$(dirname "$0")"
out=jobs.json
echo "{" > "$out"
first=1
for p in payloads/*.json; do
  key="saggezza-garofano-malanga-20261214-$(basename "$p" .json)"
  resp=$(./submit.sh "$p" "$key")
  jid=$(printf '%s' "$resp" | python3 -c 'import json,sys;d=json.load(sys.stdin);print(d.get("job_id") or "")')
  echo "  $p -> ${jid:-ERR $resp}"
  [ $first -eq 0 ] && echo "," >> "$out"
  first=0
  printf ' "%s": "%s"' "$(basename "$p" .json)" "$jid" >> "$out"
done
echo "" >> "$out"
echo "}" >> "$out"
cat "$out"
