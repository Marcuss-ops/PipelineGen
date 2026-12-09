#!/usr/bin/env python3
"""Verify the 195 Tupac clip segments exist AND are indexed.

Checks, for every segment in payloads/*.json:
  - catalog asset GET /api/assets/operator/assets/<id> exists
  - lifecycle_state == ACTIVE, index_state == INDEXED, index_health.code == INDEXED
  - has_embedding == true, has_drive_file == true
  - the source video's clips are retrievable via POST /api/media/search
  - Drive subfolder file count matches the expected number of segments

Usage:
  VELOX_ADMIN_TOKEN=... python3 verify_indexing.py
"""
from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
DEST = "1LuECuZcd8kSU42_76vARm1b4JoeVt5cH"  # Clips/Rap/Tupac Files
OUT = ROOT / "verification"

META = {
    "a1tHoalGgso": "Angie Martinez 1996",
    "P4KzhCY8QhE": "Suge Knight TMZ",
    "AVcf0lcchlc": "Napoleon Jay-Z",
    "5f-EFWtN4fs": "Nas Angie Tapes",
    "Lavj5n6flPw": "Spice 1 Lil Cease",
    "PHchdmmJi5k": "Poetik Flakko Angie",
    "CUZuSqH14WY": "Yayo Murda 2Pac",
    "CYmH2mEFZPQ": "Breakfast Club Tapes",
    "GaYUNYiDXH8": "Faith Evans Eyewitness",
    "glKKFn8XyyE": "Joe Budden Tapes",
}


def secs(ts: str) -> int:
    parts = [int(p) for p in ts.strip().split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


def get(path: str) -> tuple[int, dict]:
    req = urllib.request.Request(BASE + path, headers={"X-Velox-Admin-Token": TOKEN})
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return resp.status, json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, {}


def post(path: str, body: dict) -> tuple[int, dict]:
    req = urllib.request.Request(
        BASE + path,
        data=json.dumps(body).encode(),
        headers={"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            return resp.status, json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, {}


def load_expected() -> tuple[dict[str, list[str]], dict[str, str]]:
    """video_id -> ordered expected asset ids, and id -> topic."""
    per_video: dict[str, list[str]] = {}
    topics: dict[str, str] = {}
    for path in sorted((ROOT / "payloads").glob("*.json")):
        vid = path.stem
        payload = json.loads(path.read_text())
        ids = []
        for seg in payload["segments"]:
            aid = f"yt_{vid}_{secs(seg['start'])}_{secs(seg['end'])}_v1"
            ids.append(aid)
            topics[aid] = seg.get("name", "")
        per_video[vid] = ids
    return per_video, topics


def inspect(aid: str) -> dict:
    code, d = get(f"/api/assets/operator/assets/{aid}")
    if code != 200:
        return {"id": aid, "http": code, "exists": False}
    health = (d.get("index_health") or {}).get("code")
    return {
        "id": aid,
        "http": code,
        "exists": True,
        "lifecycle": d.get("lifecycle_state"),
        "index_state": d.get("index_state"),
        "index_health": health,
        "asset_state": d.get("asset_state"),
        "has_embedding": bool(d.get("has_embedding")),
        "has_drive_file": bool(d.get("has_drive_file")),
        "has_local_file": bool(d.get("has_local_file")),
        "embedding_version": d.get("embedding_version"),
        "drive_id": (d.get("metadata") or {}).get("drive_file_id"),
    }


def main() -> int:
    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing", file=sys.stderr)
        return 2
    OUT.mkdir(exist_ok=True)
    per_video, topics = load_expected()
    all_ids = [aid for ids in per_video.values() for aid in ids]
    print(f"expected assets: {len(all_ids)} across {len(per_video)} videos")

    with ThreadPoolExecutor(max_workers=8) as pool:
        results = list(pool.map(inspect, all_ids))
    by_id = {r["id"]: r for r in results}

    # Drive: subfolder -> file count
    code, root = get(f"/api/drive/files?folder_id={DEST}")
    if code != 200:
        print(f"drive root listing failed: HTTP {code}", file=sys.stderr)
        return 2
    folders = {
        f["name"]: f["id"]
        for f in root.get("files", [])
        if f.get("mime_type") == "application/vnd.google-apps.folder"
    }
    drive_counts = {}
    for name, fid in folders.items():
        c, listing = get(f"/api/drive/files?folder_id={fid}")
        drive_counts[name] = listing.get("count") if c == 200 else None

    report = []
    totals = {
        "expected": len(all_ids),
        "exists": 0,
        "indexed": 0,
        "active": 0,
        "has_embedding": 0,
        "has_drive_file": 0,
        "missing": 0,
        "bad_state": 0,
        "search_verified": 0,
        "search_missing_ids": 0,
    }
    for vid, ids in per_video.items():
        rows = [by_id[aid] for aid in ids]
        missing = [r["id"] for r in rows if not r["exists"]]
        indexed = [r["id"] for r in rows if r.get("index_state") == "INDEXED" and r.get("index_health") == "INDEXED"]
        active = [r["id"] for r in rows if r.get("lifecycle") == "ACTIVE"]
        embedded = [r["id"] for r in rows if r.get("has_embedding")]
        on_drive = [r["id"] for r in rows if r.get("has_drive_file")]
        states: dict[str, int] = {}
        for r in rows:
            key = f"{r.get('lifecycle')}/{r.get('index_state')}/{r.get('index_health')}"
            states[key] = states.get(key, 0) + 1

        # Retrievability: source_id with an empty query is the catalog
        # enumeration of exactly this source video's clips (the text-query
        # path does not apply source_id, so it must stay empty here).
        scode, sres = post(
            "/api/media/search",
            {"query": "", "filters": {"source_id": vid}, "limit": 200},
        )
        hit_ids = [it.get("asset_id") for it in (sres.get("items") or [])]
        hit_set = set(hit_ids)
        search_missing = [aid for aid in ids if aid not in hit_set]

        totals["exists"] += len(ids) - len(missing)
        totals["indexed"] += len(indexed)
        totals["active"] += len(active)
        totals["has_embedding"] += len(embedded)
        totals["has_drive_file"] += len(on_drive)
        totals["missing"] += len(missing)
        totals["bad_state"] += len(ids) - len(indexed)
        totals["search_verified"] += len(ids) - len(search_missing)
        totals["search_missing_ids"] += len(search_missing)

        row = {
            "video_id": vid,
            "subfolder": META.get(vid),
            "expected": len(ids),
            "exists": len(ids) - len(missing),
            "indexed": len(indexed),
            "active": len(active),
            "has_embedding": len(embedded),
            "has_drive_file": len(on_drive),
            "states": states,
            "missing_assets": missing,
            "not_indexed": [aid for aid in ids if by_id[aid].get("index_state") != "INDEXED"],
            "drive_files": drive_counts.get(META.get(vid, "")),
            "search_http": scode,
            "search_total": sres.get("total"),
            "search_hits": len(hit_ids),
            "search_missing": search_missing,
        }
        report.append(row)
        print(
            f"{vid:14} exp={len(ids):3} cat={row['exists']:3} idx={len(indexed):3} "
            f"emb={len(embedded):3} drive={row['drive_files']!s:>4} "
            f"search={len(ids) - len(search_missing):3}/{len(ids):3} states={states}"
        )

    (OUT / "index_report.json").write_text(
        json.dumps({"generated_at": __import__("datetime").datetime.now().isoformat(timespec="seconds"),
                    "totals": totals, "videos": report}, ensure_ascii=False, indent=2) + "\n"
    )
    print("totals:", json.dumps(totals))
    ok = (
        totals["missing"] == 0
        and totals["bad_state"] == 0
        and totals["has_embedding"] == totals["expected"]
        and totals["has_drive_file"] == totals["expected"]
        and totals["search_missing_ids"] == 0
        and all(r["drive_files"] == r["expected"] for r in report)
    )
    print("VERDICT:", "OK" if ok else "PROBLEMS FOUND")
    if not ok:
        for r in report:
            if r["missing_assets"] or r["not_indexed"] or r["search_missing"] or r["drive_files"] != r["expected"]:
                print("  issue:", json.dumps({k: v for k, v in r.items() if k not in ("states",)}))
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
