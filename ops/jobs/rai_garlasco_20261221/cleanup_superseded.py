#!/usr/bin/env python3
"""Rimuove i clip v1 superati dal re-submit v2 (strategy=replace).

Legge verify-result-v2.json: per ogni cartella, gli unexpected_keys sono
esattamente i vecchi window id non presenti nel payload v2. Elenca gli asset
con /api/media/search per folder_id e li trasha con
DELETE /api/media/clips/youtube/<asset_id>.
"""
import json
import os
import pathlib
import re
import sys
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
RE = re.compile(r"^yt_(.+?)_(\d+)_(\d+)_v1$")


def api(method, path, payload=None, key=None):
    data = json.dumps(payload).encode() if payload is not None else None
    headers = {"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json"}
    if key:
        headers["Idempotency-Key"] = key
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=60) as r:
        return r.status, json.loads(r.read().decode())


def main():
    apply = "--apply" in sys.argv
    report = json.loads((HERE / "verify-result-v2.json").read_text())
    targets = []
    for folder in (report.get("folders") or {}).values():
        fid = folder.get("drive_folder_id")
        old = {tuple(x) for x in folder.get("unexpected_keys") or []}
        if not fid or not old:
            continue
        _, body = api("POST", "/api/media/search", {
            "query": "garlasco", "mode": "lexical",
            "filters": {"source": "youtube", "folder_id": fid}, "limit": 100})
        for item in body.get("items") or []:
            m = RE.match(str(item.get("asset_id") or ""))
            if not m:
                continue
            key = (m.group(1), int(m.group(2)), int(m.group(3)))
            if key in old:
                targets.append((item["asset_id"], key, fid))
    targets.sort()
    print(f"target superseded: {len(targets)}")
    for aid, key, fid in targets:
        print(" ", aid, key)
    if not apply:
        print("DRY-RUN: nessuna eliminazione")
        return
    done = 0
    for aid, key, fid in targets:
        try:
            status, body = api("DELETE", f"/api/media/clips/youtube/{aid}",
                               key=f"rai-garlasco-v2-cleanup-{aid}")
            print("TRASH", aid, status, body.get("action"))
            done += 1
        except Exception as exc:
            print("ERR", aid, exc)
    print(f"trashati {done}/{len(targets)}")


if __name__ == "__main__":
    main()
