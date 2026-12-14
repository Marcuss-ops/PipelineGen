#!/usr/bin/env bash
# Stato compatto di tutti i job delle interviste.
set -uo pipefail
base="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
for row in \
  "gerry job_1797180803091207546_bfeb9751" \
  "fedez job_1797180809367335377_e4ace3c9" \
  "briatore job_1797180812397503831_0cfae8a2" \
  "bonolis job_1797180815419798437_a8738b7f" \
  "costanzo job_1797180818456701328_c8a17bd5" \
  "berlusconi job_1797180822268371746_8022e282"; do
  set -- $row
  printf '%-11s ' "$1"
  curl -sS "$base/api/jobs/$2/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | python3 -c '
import json,sys
d=json.loads(sys.stdin.read() or "{}")
j=d.get("job") or {}
items=d.get("items") or []
done=sum(1 for i in items if i.get("status")=="SUCCEEDED")
print(j.get("status"), f"items={len(items)} done={done}", str(j.get("error") or "")[:110])
'
done
