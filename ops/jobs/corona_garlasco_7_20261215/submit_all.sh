#!/usr/bin/env bash
set -uo pipefail
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
JOB=ops/jobs/corona_garlasco_7_20261215
echo '{}' > $JOB/jobs.json
for p in $JOB/payloads/*.json; do
  base=$(basename "$p" .json); vid="${base#corona-}"
  key="corona-$vid-20261215"
  echo "SUBMIT $base key=$key"
  ack=$(./scripts/with-velox-auth bash $JOB/submit.sh "$p" "$key" 2>&1)
  echo "$ack" > "$JOB/ack-${vid}.json"
  jid=$(echo "$ack" | python3 -c "import sys,json; print(json.load(sys.stdin).get('job_id',''))" 2>/dev/null || true)
  echo " -> $jid"
  python3 - <<PYEOF
import json
d=json.load(open("$JOB/jobs.json")); d["$base"]="$jid"; json.dump(d,open("$JOB/jobs.json","w"),indent=1)
PYEOF
  sleep 5
done
./scripts/with-velox-auth python3 $JOB/poll.py 2>&1 | tee $JOB/poll.log
