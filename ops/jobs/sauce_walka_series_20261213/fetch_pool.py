#!/usr/bin/env python3
"""Fetch catalog facts for every assembly-ready Sauce Walka clip.

Reads the cached search dumps in /tmp (written by the discovery step) and
writes clips_pool.json with id, duration, source title and the catalog summary.
Run inside scripts/with-velox-auth.
"""
from __future__ import annotations

import glob
import json
import os
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
if not TOKEN:
    raise SystemExit("needs VELOX_ADMIN_TOKEN (use scripts/with-velox-auth)")


def main() -> None:
    ids: set[str] = set()
    for path in glob.glob("/tmp/sw_*.json"):
        if "stock" in path or "search" in path:
            continue
        try:
            data = json.loads(Path(path).read_text())
        except Exception:
            continue
        for item in data.get("items", []):
            if item.get("assembly_ready") is True:
                ids.add(item["asset_id"])

    pool: dict[str, dict] = {}
    for asset_id in sorted(ids):
        req = urllib.request.Request(
            f"{BASE}/api/assets/operator/assets/{asset_id}",
            headers={"X-Velox-Admin-Token": TOKEN},
        )
        with urllib.request.urlopen(req, timeout=30) as response:
            data = json.load(response)
        meta = data.get("metadata") or {}
        pool[asset_id] = {
            "duration_ms": int(data.get("duration_ms") or 0),
            "source_title": meta.get("source_title") or "",
            "source_video_id": meta.get("source_video_id") or "",
            "title": meta.get("title") or "",
            "summary": meta.get("summary") or data.get("name") or "",
            "assembly_ready": data.get("assembly_ready"),
            "index_state": data.get("index_state"),
            "has_drive_file": data.get("has_drive_file"),
            "has_speech": data.get("has_speech"),
        }
    out = HERE / "clips_pool.json"
    out.write_text(json.dumps(pool, ensure_ascii=False, indent=1) + "\n")
    by_source: dict[str, int] = {}
    for row in pool.values():
        by_source[row["source_video_id"]] = by_source.get(row["source_video_id"], 0) + 1
    print(f"wrote {out} with {len(pool)} clips")
    for source, count in sorted(by_source.items(), key=lambda kv: -kv[1]):
        print(f"  {source}: {count}")


if __name__ == "__main__":
    main()
