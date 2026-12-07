#!/usr/bin/env python3
"""Poll every submission.<videoID>.json job and print status transitions."""

import glob
import json
import os
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
TERMINAL = {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}
deadline = time.time() + float(os.environ.get("POLL_SECONDS", "480"))

jobs = {}
for path in sorted(glob.glob(str(ROOT / "submission.*.json"))):
    sub = json.loads(Path(path).read_text())
    jobs[sub["job_id"]] = {"video_id": sub["video_id"], "status": "UNKNOWN",
                           "progress": None, "detail": ""}

def get(job_id):
    req = urllib.request.Request(BASE + f"/api/jobs/{job_id}/full",
                                 headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=60) as resp:
        return json.loads(resp.read().decode())

last = {}
while True:
    pending = 0
    for job_id, meta in jobs.items():
        body = get(job_id)
        meta["status"] = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        meta["progress"] = body.get("progress")
        meta["detail"] = body.get("current_detail", "")
        (ROOT / f"job.{meta['video_id']}.latest.json").write_text(
            json.dumps(body, indent=2, ensure_ascii=False) + "\n")
        line = f"{meta['video_id']} {meta['status']} {meta['progress']} {meta['detail']}"
        if last.get(job_id) != line:
            print(time.strftime("%H:%M:%S"), line, flush=True)
            last[job_id] = line
        if meta["status"] not in TERMINAL:
            pending += 1
    if pending == 0 or time.time() >= deadline:
        break
    time.sleep(20)

print("\nfinal:")
for job_id, meta in sorted(jobs.items(), key=lambda kv: kv[1]["video_id"]):
    print(f"  {meta['video_id']}  {meta['status']:<12} {meta['progress']}  {job_id}")
pending = sum(1 for m in jobs.values() if m["status"] not in TERMINAL)
print(f"pending={pending}")
