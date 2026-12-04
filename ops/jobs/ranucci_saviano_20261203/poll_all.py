#!/usr/bin/env python3
"""Poll all submitted Saviano/Ranucci jobs until terminal (or deadline)."""
import glob
import json
import os
import sys
import time
import urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
HERE = os.path.dirname(os.path.abspath(__file__))
TERMINAL = {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}

subs = {}
for path in glob.glob(os.path.join(HERE, "submission.*.json")):
    d = json.load(open(path))
    subs[path.split("submission.")[1].split(".json")[0]] = d["job_id"]

deadline = time.time() + float(sys.argv[1] if len(sys.argv) > 1 else "560")
while time.time() < deadline:
    parts = []
    states = []
    for slug, jid in sorted(subs.items()):
        req = urllib.request.Request(f"{BASE}/api/jobs/{jid}/full",
                                     headers={"X-Velox-Admin-Token": TOKEN})
        try:
            body = json.load(urllib.request.urlopen(req, timeout=30))
        except Exception:
            parts.append(f"{slug}:ERR")
            states.append("ERR")
            continue
        status = body.get("status") or "?"
        states.append(status)
        detail = (body.get("current_detail") or "")[:48]
        parts.append(f"{slug}:{status}:{body.get('progress')}%:{detail}")
    print(time.strftime("%H:%M:%S"), " | ".join(parts), flush=True)
    if all(s in TERMINAL for s in states):
        print("ALL_TERMINAL")
        break
    time.sleep(30)
