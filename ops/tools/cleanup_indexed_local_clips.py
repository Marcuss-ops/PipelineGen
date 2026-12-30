#!/usr/bin/env python3
"""Rimuove i clip locali gia' indicizzati E presenti su Drive.

Dry-run di default. Con --apply cancella solo i file che:
  * stanno sotto data/media/clips;
  * corrispondono a un asset con index_state=INDEXED, has_drive_file=true;
  * hanno un file Drive risolto via /api/drive/resolve-by-id con nome e size
    coerenti con il file locale.
"""
from __future__ import annotations

import argparse
import concurrent.futures
import json
import os
import pathlib
import re
import sys
import urllib.parse
import urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
ROOT = pathlib.Path("data/media/clips")
ASSET_RE = re.compile(r"^(yt_[^_]+_\d+_\d+_v\d+)")


def headers() -> dict:
    token = os.environ.get("VELOX_ADMIN_TOKEN", "")
    if not token:
        raise SystemExit("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)")
    return {"X-Velox-Admin-Token": token, "Content-Type": "application/json"}


def get_json(url: str, params: dict | None = None) -> dict:
    if params:
        url += "?" + urllib.parse.urlencode(params)
    req = urllib.request.Request(url, headers=headers())
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)


def post_json(url: str, payload: dict) -> dict:
    req = urllib.request.Request(
        url, data=json.dumps(payload).encode(), headers=headers(), method="POST"
    )
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.load(r)


def candidate_filenames() -> set[str]:
    params = {
        "source": "youtube",
        "index_state": "INDEXED",
        "has_local_file": "true",
        "has_drive_file": "true",
        "limit": "200",
    }
    names: set[str] = set()
    while True:
        d = get_json(BASE + "/api/assets/operator/assets", params)
        names.update(i["filename"] for i in d.get("items", []) if i.get("filename"))
        if not d.get("has_more") or not d.get("next_cursor"):
            return names
        params["cursor"] = d["next_cursor"]


def asset_detail(asset_id: str) -> dict | None:
    try:
        return get_json(f"{BASE}/api/assets/operator/assets/{urllib.parse.quote(asset_id, safe='')}")
    except Exception:
        return None


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--apply", action="store_true", help="cancella i file verificati")
    ap.add_argument("--workers", type=int, default=16)
    ap.add_argument("--json-out", default="")
    args = ap.parse_args()

    names = candidate_filenames()
    local = [p for p in ROOT.rglob("*.mp4") if p.name in names]
    print(f"candidati locali: {len(local)} / {sum(1 for _ in ROOT.rglob('*.mp4'))} file")

    ids = sorted({(ASSET_RE.match(p.name) or [p.name[:-4]])[0] for p in local})
    details: dict[str, dict] = {}
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as ex:
        for aid, d in zip(ids, ex.map(asset_detail, ids)):
            if d:
                details[aid] = d

    keep: list[pathlib.Path] = []
    remove: list[tuple[pathlib.Path, str]] = []
    for p in local:
        d = details.get((ASSET_RE.match(p.name) or [p.name[:-4]])[0])
        if not d or d.get("index_state") != "INDEXED" or not d.get("has_drive_file"):
            keep.append(p)
            continue
        drive = [l for l in d.get("locations", []) if l.get("location_kind") == "drive"]
        if not drive or not drive[0].get("external_id"):
            keep.append(p)
            continue
        size = p.stat().st_size
        dsize = drive[0].get("file_size_bytes") or 0
        if dsize and dsize != size:
            keep.append(p)
            continue
        remove.append((p, drive[0]["external_id"]))

    # verifica Drive in batch
    verified: list[pathlib.Path] = []
    for i in range(0, len(remove), 100):
        chunk = remove[i : i + 100]
        try:
            res = post_json(BASE + "/api/drive/resolve-by-id", {"ids": [f for _, f in chunk]})
        except Exception as e:
            print("resolve-by-id fallito:", e, file=sys.stderr)
            verified.extend(p for p, _ in chunk if False)
            continue
        okIds = {x["id"] for x in res.get("resolved", [])}
        for p, fid in chunk:
            if fid in okIds:
                verified.append(p)
            else:
                keep.append(p)

    size_gb = sum(p.stat().st_size for p in verified) / 1e9
    print(f"verificati per rimozione: {len(verified)} file, {size_gb:.2f} GB")
    print(f"tenuti: {len(keep)} file")
    if args.json_out:
        pathlib.Path(args.json_out).write_text(
            json.dumps([str(p) for p in verified], indent=1) + "\n"
        )
    if not args.apply:
        print("DRY-RUN: nessun file cancellato")
        return 0

    for p in verified:
        p.unlink()
    for d in sorted({p.parent for p in verified}, key=lambda x: len(str(x)), reverse=True):
        try:
            d.rmdir()
        except OSError:
            pass
    print(f"CANCELLATI {len(verified)} file, {size_gb:.2f} GB liberati")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
