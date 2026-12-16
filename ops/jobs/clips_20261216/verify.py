#!/usr/bin/env python3
import json, os, urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
jobs = json.load(open(os.path.join(HERE, "jobs.json")))
total_ok = 0
for name, jid in jobs.items():
    out = json.load(open(os.path.join(HERE, "output", name + ".json")))
    expected = len(out["clips"]) + len(out["hook_clips"]) + len(out["micro_clips"])
    req = urllib.request.Request(f"{BASE}/api/jobs/{jid}/full", headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=60) as r:
        d = json.loads(r.read().decode())
    res = d.get("result") or {}
    dl = res.get("delivery") or {}
    drive = dl.get("drive") or {}
    idx = dl.get("index") or {}
    status = d.get("status")
    ok = status == "SUCCEEDED" and dl.get("terminal") and drive.get("uploaded") == expected and drive.get("failed", 0) == 0 and idx.get("indexed") == expected
    total_ok += 1 if ok else 0
    print(f"{'OK ' if ok else 'CHK'} {name:28} {status:10} exp={expected:2} upl={drive.get('uploaded')} fail={drive.get('failed')} idx={idx.get('indexed')} folder={res.get('drive_folder_id','')} path={res.get('drive_folder_path','')[:60]}")
print(f"TOTAL OK {total_ok}/{len(jobs)}")
