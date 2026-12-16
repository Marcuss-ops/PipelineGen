#!/usr/bin/env python3
import json, os, urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
jobs = json.load(open(os.path.join(HERE, "jobs.json")))


def api_get(path):
    req = urllib.request.Request(BASE + path, headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.loads(r.read().decode())


def media_search(folder_id):
    body = json.dumps({"query": "", "filters": {"folder_id": folder_id, "recursive": True}, "limit": 100}).encode()
    req = urllib.request.Request(BASE + "/api/media/search", data=body, method="POST",
                                 headers={"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.loads(r.read().decode()).get("items") or []


total = 0
bad = []
for name, jid in jobs.items():
    out = json.load(open(os.path.join(HERE, "output", name + ".json")))
    exp = len(out["clips"]) + len(out["hook_clips"]) + len(out["micro_clips"])
    j = api_get(f"/api/jobs/{jid}/full")
    res = j["result"]
    fid = res["drive_folder_id"]
    items = media_search(fid)
    ready = sum(1 for i in items if i.get("assembly_ready") is True)
    indexed_job = res["delivery"]["index"]["indexed"]
    vid = name.split("-", 1)[1]
    # operator inventory filtered by source id substring
    inv = api_get(f"/api/assets/operator/assets?source=youtube&index_state=INDEXED&search={vid}&limit=100")
    inv_items = inv.get("items") or []
    inv_match = [a for a in inv_items if str(a.get("id", "")).startswith("yt_" + vid + "_")]
    ok = len(items) == exp and ready == exp and indexed_job == exp and len(inv_match) >= exp
    if not ok:
        bad.append(name)
    total += len(items)
    print(f"{'OK ' if ok else 'CHK'} {name:28} exp={exp:2} search={len(items):2} ready={ready:2} indexed_job={indexed_job:2} inventory_indexed={len(inv_match):2}")

print(f"TOTAL searchable clips: {total} | bad: {bad}")
