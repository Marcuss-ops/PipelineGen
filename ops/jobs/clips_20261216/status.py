#!/usr/bin/env python3
import json, os, sys, urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
jobs = json.load(open(os.path.join(HERE, "jobs.json")))
detail = "--detail" in sys.argv
for name, jid in jobs.items():
    req = urllib.request.Request(f"{BASE}/api/jobs/{jid}/full", headers={"X-Velox-Admin-Token": TOKEN})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            d = json.loads(r.read().decode())
    except Exception as e:
        print(name, "ERR", e)
        continue
    dl = d.get("delivery") or {}
    err = (d.get("error") or "")[:110]
    print(f"{name:28} {str(d.get('status') or d.get('state')):10} prog={d.get('progress')} term={dl.get('terminal')} drive={dl.get('drive')} idx={dl.get('indexed')} err={err}")
    if detail:
        for k in ("segments", "clips", "outputs", "items"):
            v = d.get(k)
            if isinstance(v, list) and v:
                print("  ", k, len(v), json.dumps(v[0])[:300])
