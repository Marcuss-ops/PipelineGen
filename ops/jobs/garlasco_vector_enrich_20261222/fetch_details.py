#!/usr/bin/env python3
"""Download the operator read model (text_tracks + metadata) for every
Garlasco clip listed in analysis-snapshot.json and cache it locally.

Run inside scripts/with-velox-auth:
  python3 ops/jobs/garlasco_vector_enrich_20261222/fetch_details.py
"""
from __future__ import annotations

import concurrent.futures
import json
import os
import pathlib
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]


def get_detail(asset_id: str) -> dict:
    req = urllib.request.Request(
        f"{BASE}/api/assets/operator/assets/{asset_id}",
        headers={"X-Velox-Admin-Token": TOKEN},
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        d = json.loads(resp.read().decode())
    tracks = []
    for t in d.get("text_tracks") or []:
        tracks.append({
            "language_code": t.get("language_code"),
            "text_kind": t.get("text_kind"),
            "status": t.get("status"),
            "is_original": t.get("is_original"),
            "text": t.get("text_content") or "",
            "cues": [
                {"s": c.get("start"), "e": c.get("end"), "text": c.get("text")}
                for c in (t.get("cues") or [])
            ],
        })
    return {
        "id": d.get("id"),
        "name": d.get("name"),
        "metadata": d.get("metadata") or {},
        "text_tracks": tracks,
        "index_state": d.get("index_state"),
        "embedding_version": d.get("embedding_version"),
    }


def main() -> int:
    snap = json.loads((HERE / "analysis-snapshot.json").read_text())
    ids = [r["id"] for r in snap]
    out_path = HERE / "asset_details.json"
    cache = {}
    if out_path.exists():
        try:
            for row in json.loads(out_path.read_text()):
                cache[row["id"]] = row
        except Exception:
            cache = {}
    todo = [i for i in ids if i not in cache]
    print(f"assets={len(ids)} cached={len(cache)} todo={len(todo)}", flush=True)
    errors = {}
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
        futs = {pool.submit(get_detail, aid): aid for aid in todo}
        done = 0
        for fut in concurrent.futures.as_completed(futs):
            aid = futs[fut]
            try:
                cache[aid] = fut.result()
            except Exception as exc:  # noqa: BLE001
                errors[aid] = f"{type(exc).__name__}: {exc}"
            done += 1
            if done % 50 == 0:
                print(f"fetched {done}/{len(todo)} errors={len(errors)}", flush=True)
    rows = [cache[i] for i in ids if i in cache]
    out_path.write_text(json.dumps(rows, ensure_ascii=False) + "\n")
    print(f"saved {len(rows)} details -> {out_path} errors={len(errors)}")
    if errors:
        (HERE / "fetch-details-errors.json").write_text(json.dumps(errors, indent=1))
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
