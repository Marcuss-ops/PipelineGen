#!/usr/bin/env python3
"""Recupera il payload della fase A dall'archivio job_results dell'API."""
import json, os, urllib.request
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
ack = json.load(open("ops/jobs/sibaldi_saggezza_20261221/ack-sibaldi-cNzh3m_h5qA.json"))
req = urllib.request.Request(f"{BASE}/api/jobs/{ack['job_id']}", headers={"X-Velox-Admin-Token": TOKEN})
with urllib.request.urlopen(req, timeout=60) as r:
    job = json.loads(r.read())
# il result contiene il payload o i segmenti; stampiamo le chiavi
print("keys:", list(job.keys()))
res = job.get("result") or job.get("job_result") or {}
print("result keys:", list(res.keys())[:20] if isinstance(res, dict) else type(res))
req2 = urllib.request.Request(f"{BASE}/api/jobs/{ack['job_id']}/result", headers={"X-Velox-Admin-Token": TOKEN})
try:
    with urllib.request.urlopen(req2, timeout=60) as r:
        result = json.loads(r.read())
    print("result keys:", list(result.keys())[:20])
    json.dump(result, open("ops/jobs/sibaldi_saggezza_20261221/phase-a-result.json","w"), indent=1)
except Exception as e:
    print("result endpoint:", e)
