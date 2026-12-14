#!/usr/bin/env python3
"""Print one compact status line for a job (used by run_all.sh)."""
import json
import sys

raw = sys.stdin.read().strip()
try:
    doc = json.loads(raw)
except Exception:
    print("parse_error")
    raise SystemExit(0)

job = doc.get("job") or doc
result = job.get("result") or {}
delivery = result.get("delivery") or {}
drive = delivery.get("drive") or {}
index = delivery.get("index") or {}
items = result.get("items") or []
artifacts = result.get("artifacts") or []
clips = ""
for art in artifacts:
    meta = art.get("artifact_metadata") or {}
    if meta.get("total_clips"):
        clips = " clips=%s" % meta["total_clips"]
status = job.get("status") or "?"
err = (job.get("error") or "").replace("\n", " ")[:80]
print("%s items=%d%s drive=%s/%s idx=%s term=%s err=%s" % (
    status, len(items), clips,
    drive.get("uploaded"), drive.get("failed"), index.get("indexed"),
    delivery.get("terminal"), err))
