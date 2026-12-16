#!/usr/bin/env python3
import json, os, time, urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
jobs = json.load(open(os.path.join(HERE, "jobs.json")))
log = open(os.path.join(HERE, "monitor.log"), "a", buffering=1)
start = time.time()
last = {}
while True:
    done = 0
    for name, jid in jobs.items():
        try:
            req = urllib.request.Request(f"{BASE}/api/jobs/{jid}/full", headers={"X-Velox-Admin-Token": TOKEN})
            with urllib.request.urlopen(req, timeout=60) as r:
                d = json.loads(r.read().decode())
            st = str(d.get("status") or d.get("state"))
            dl = d.get("delivery") or {}
            key = (st, d.get("progress"), dl.get("terminal"), dl.get("drive"), dl.get("indexed"))
            if last.get(name) != key:
                log.write(f"{time.strftime('%H:%M:%S')} {name} {st} prog={d.get('progress')} term={dl.get('terminal')} drive={dl.get('drive')} idx={dl.get('indexed')} err={(d.get('error') or '')[:100]}\n")
                last[name] = key
            if st in ("SUCCEEDED", "FAILED", "CANCELLED") or dl.get("terminal"):
                done += 1
        except Exception as e:
            log.write(f"{time.strftime('%H:%M:%S')} {name} ERR {e}\n")
    if done == len(jobs):
        log.write(f"DONE all {done} at {time.strftime('%H:%M:%S')}\n")
        break
    if time.time() - start > 3900:
        log.write("TIMEOUT monitor\n")
        break
    time.sleep(20)
