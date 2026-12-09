#!/usr/bin/env python3
"""Verify the 40 Sauce Walka segments: Drive + catalog + index + search."""
from __future__ import annotations

import json
import os
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
DEST = "1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l"
VID = "RbqkMSu2Si4"


def secs(ts: str) -> int:
    parts = [int(p) for p in ts.strip().split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


def get(path: str):
    req = urllib.request.Request(BASE + path, headers={"X-Velox-Admin-Token": TOKEN})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, {}


def post(path: str, body: dict):
    req = urllib.request.Request(
        BASE + path, data=json.dumps(body).encode(),
        headers={"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, {}


def inspect(aid: str) -> dict:
    code, d = get(f"/api/assets/operator/assets/{aid}")
    return {
        "id": aid, "http": code, "exists": code == 200,
        "lifecycle": d.get("lifecycle_state"),
        "index_state": d.get("index_state"),
        "health": (d.get("index_health") or {}).get("code"),
        "has_embedding": bool(d.get("has_embedding")),
        "has_drive_file": bool(d.get("has_drive_file")),
    }


def main() -> int:
    payload = json.loads((ROOT / "payloads" / f"{VID}.json").read_text())
    expected = [f"yt_{VID}_{secs(s['start'])}_{secs(s['end'])}_v1" for s in payload["segments"]]
    with ThreadPoolExecutor(max_workers=8) as pool:
        rows = list(pool.map(inspect, expected))
    missing = [r["id"] for r in rows if not r["exists"]]
    bad = [r["id"] for r in rows if not (
        r["lifecycle"] == "ACTIVE" and r["index_state"] == "INDEXED"
        and r["health"] == "INDEXED" and r["has_embedding"] and r["has_drive_file"])]

    code, listing = get(f"/api/drive/files?folder_id={DEST}")
    names = {f.get("name") for f in listing.get("files", [])}
    drive_missing = [aid for aid in expected
                     if not any(n and n.startswith(aid + "_") for n in names)]

    scode, sres = post("/api/media/search", {"query": "", "filters": {"source_id": VID}, "limit": 200})
    hit_ids = {it.get("asset_id") for it in (sres.get("items") or [])}
    search_missing = [aid for aid in expected if aid not in hit_ids]

    print(f"expected={len(expected)} exists={len(expected)-len(missing)} "
          f"indexed={len(expected)-len(bad)} drive={listing.get('count')} "
          f"drive_missing={len(drive_missing)} search_hits={len(hit_ids)} "
          f"search_missing={len(search_missing)}")
    if missing:
        print("missing:", missing)
    if bad:
        print("bad_state:", [(r["id"], r["lifecycle"], r["index_state"], r["health"],
                              r["has_embedding"], r["has_drive_file"]) for r in rows if r["id"] in bad])
    if drive_missing:
        print("drive_missing:", drive_missing)
    if search_missing:
        print("search_missing:", search_missing)
    ok = not (missing or bad or drive_missing or search_missing)
    print("VERDICT:", "OK" if ok else "PROBLEMS")
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
