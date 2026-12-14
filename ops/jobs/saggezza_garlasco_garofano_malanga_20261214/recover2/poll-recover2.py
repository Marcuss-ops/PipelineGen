#!/usr/bin/env python3
"""Interroga lo stato dei job del batch. Uso: python3 poll.py [--wait 2400]"""
import json
import os
import sys
import time
import urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
jobs = json.load(open(os.path.join(HERE, "jobs-recover2.json")))
wait_s = int(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[1] == "--wait" else 0
deadline = time.time() + wait_s


def state(jid):
    req = urllib.request.Request(f"{BASE}/api/jobs/{jid}/full", headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=60) as r:
        d = json.loads(r.read().decode())
    res = d.get("result") or {}
    deliv = res.get("delivery") or {}
    return {
        "status": d.get("status"),
        "progress": d.get("progress"),
        "terminal": deliv.get("terminal"),
        "drive": deliv.get("drive_pending"),
        "index": deliv.get("index_pending"),
        "detail": (d.get("current_detail") or "")[:80],
        "error": (d.get("error") or "")[:80],
    }


while True:
    rows = {}
    for k, jid in jobs.items():
        try:
            rows[k] = state(jid)
        except Exception as e:  # noqa: BLE001
            rows[k] = {"status": f"poll-error {type(e).__name__}"}
    for k, v in rows.items():
        print(f"{k:26s} {v['status']:10s} prog={v['progress']} term={v['terminal']} "
              f"drive={v['drive']} index={v['index']} {v['detail']} {v['error']}")
    done = all(v["status"] in ("SUCCEEDED", "FAILED", "CANCELLED") for v in rows.values())
    if done or time.time() > deadline:
        print("done" if done else "timeout")
        break
    time.sleep(45)
