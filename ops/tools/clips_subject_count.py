#!/usr/bin/env python3
"""Canonical "how many clips do we have for subject X?" counter.

Reconciles the four places a clip count can come from and answers with ONE number:

  1. CLIP TOTALI   - indexed assets per source video id (the authoritative count)
  2. catalogo      - media rows reachable through folder_id (folder-scoped search)
  3. Drive         - mp4 files under the subject root (recursive drive-ls)
  4. indice        - operator inventory with index_state=INDEXED

Exit codes: 0 = all sources agree, 1 = mismatch (prints the repair), 2 = API/network error.

Usage:
  ./scripts/with-velox-auth python3 ops/tools/clips_subject_count.py \
      --folder-id <DRIVE_ROOT_OF_SUBJECT> --name "Whack 100"
"""
from __future__ import annotations

import argparse
import collections
import json
import os
import pathlib
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]


class APIError(RuntimeError):
    pass


class Client:
    def __init__(self, base: str, token: str, timeout: int = 60):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout

    def _req(self, path: str, *, method: str = "GET", body: dict | None = None):
        url = self.base + path
        data = None
        headers = {"X-Velox-Admin-Token": self.token}
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
            method = "POST"
        req = urllib.request.Request(url, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as r:
                return json.loads(r.read().decode())
        except urllib.error.HTTPError as exc:
            detail = exc.read().decode(errors="replace")[:300]
            raise APIError(f"HTTP {exc.code} {path}: {detail}") from exc
        except Exception as exc:  # noqa: BLE001
            raise APIError(f"{type(exc).__name__} {path}: {exc}") from exc

    def search_folder(self, folder_id: str) -> list:
        """Every catalog asset reachable from folder_id (recursive, paginated)."""
        items: list = []
        cursor = None
        seen = set()
        while True:
            body = {
                "query": "",
                "filters": {"folder_id": folder_id, "recursive": True},
                "limit": 200,
            }
            if cursor:
                body["cursor"] = cursor
            res = self._req("/api/media/search", body=body)
            items.extend(res.get("items") or [])
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen:
                break
            seen.add(cursor)
        return items

    def non_recursive_leaves(self, folder_id: str) -> set:
        """Catalog folder_ids directly reachable from folder_id (non recursive)."""
        seen = set()
        cursor = None
        out = set()
        while True:
            body = {
                "query": "",
                "filters": {"folder_id": folder_id, "recursive": False},
                "limit": 200,
            }
            if cursor:
                body["cursor"] = cursor
            res = self._req("/api/media/search", body=body)
            for it in res.get("items") or []:
                fid = it.get("folder_id")
                if fid:
                    out.add(fid)
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen:
                break
            seen.add(cursor)
        return out

    def indexed_count(self, vid: str) -> int:
        total = 0
        cursor = None
        seen = set()
        while True:
            q = {"source": "youtube", "index_state": "INDEXED", "search": vid, "limit": 200}
            if cursor:
                q["cursor"] = cursor
            res = self._req("/api/assets/operator/assets?" + urllib.parse.urlencode(q))
            for it in res.get("items") or []:
                aid = str(it.get("asset_id") or it.get("id") or "")
                if vid_of(aid) == vid:
                    total += 1
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen:
                break
            seen.add(cursor)
        return total


def vid_of(asset_id: str) -> str:
    m = re.match(r"yt_([A-Za-z0-9_-]{11})_", asset_id or "")
    return m.group(1) if m else "?"


def vid_from_folder_name(name: str) -> str:
    """Video id out of a clip subfolder name (…-clips-<vid> …)."""
    m = re.search(r"clips-([A-Za-z0-9_-]{11})(?:\b|$| )", name or "")
    return m.group(1) if m else ""


def drive_children(folder_id: str) -> list:
    """Direct subfolders of a Drive folder: [(folder_id, name)]."""
    admin = REPO_ROOT / "bin" / "admin"
    try:
        proc = subprocess.run(
            [str(admin), "drive-ls", "-folder", folder_id],
            capture_output=True, text=True, timeout=180,
        )
    except Exception:
        return []
    if proc.returncode != 0:
        return []
    out = []
    for line in proc.stdout.splitlines():
        m = re.match(r"^\s*([A-Za-z0-9_-]{20,})\s+(.+?)\s*$", line)
        if not m:
            continue
        fid, name = m.group(1), m.group(2)
        if fid == folder_id:
            continue
        out.append((fid, name))
    return out


def drive_file_count(folder_id: str) -> int | None:
    admin = REPO_ROOT / "bin" / "admin"
    try:
        proc = subprocess.run(
            [str(admin), "drive-ls", "-folder", folder_id, "-recursive", "-files-only"],
            capture_output=True, text=True, timeout=300,
        )
    except Exception:
        return None
    if proc.returncode != 0:
        return None
    m = re.search(r"Total:\s*(\d+)\s+entries.*?(\d+)\s+file\(s\)", proc.stdout)
    return int(m.group(2)) if m else None


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--folder-id", required=True)
    ap.add_argument("--name", default="")
    ap.add_argument("--json", action="store_true")
    ap.add_argument("--skip-index", action="store_true")
    ap.add_argument("--skip-drive", action="store_true")
    args = ap.parse_args()
    label = args.name or args.folder_id

    token = os.environ.get("VELOX_ADMIN_TOKEN")
    if not token:
        print("VELOX_ADMIN_TOKEN mancante: usa ./scripts/with-velox-auth", file=sys.stderr)
        return 2
    client = Client((os.environ.get("VELOX_BASE_URL") or "http://127.0.0.1:8000").rstrip("/"), token)

    try:
        all_items = client.search_folder(args.folder_id)
    except APIError as exc:
        print(f"errore API: {exc}", file=sys.stderr)
        return 2

    all_assets = {}
    for it in all_items:
        aid = it.get("asset_id") or it.get("id")
        if aid and str(aid).startswith("yt_"):
            all_assets[str(aid)] = it
    edge_total = len(all_assets)

    per_leaf = collections.defaultdict(lambda: {"clips": 0, "ready": 0})
    for aid, it in all_assets.items():
        key = it.get("folder_id") or "(nessuna cartella)"
        per_leaf[key]["clips"] += 1
        per_leaf[key]["ready"] += 1 if it.get("assembly_ready") else 0
    leaf_total = len(all_assets)

    per_video = collections.defaultdict(lambda: {"clips": 0, "ready": 0})
    for aid, it in all_assets.items():
        row = per_video[vid_of(aid)]
        row["clips"] += 1
        row["ready"] += 1 if it.get("assembly_ready") else 0

    # Video ids also come from the Drive subfolder names: they survive a
    # missing folder_id in the catalog, which is how older batches become
    # invisible to every folder-scoped search.
    children = [] if args.skip_drive else drive_children(args.folder_id)
    folder_vids = {}
    for fid, fname in children:
        vid = vid_from_folder_name(fname)
        if vid:
            folder_vids[vid] = fid

    indexed = {}
    if not args.skip_index:
        try:
            for vid in sorted(set(per_video) | set(folder_vids)):
                indexed[vid] = client.indexed_count(vid)
        except APIError as exc:
            print(f"errore API: {exc}", file=sys.stderr)
            return 2

    drive_files = None if args.skip_drive else drive_file_count(args.folder_id)
    per_folder_drive = {}
    if not args.skip_drive:
        for fid, _name in children:
            n = drive_file_count(fid)
            if n is not None:
                per_folder_drive[fid] = n
    orphan_folders = []
    for fid, n in per_folder_drive.items():
        cat = per_leaf.get(fid, {}).get("clips", 0)
        if n != cat:
            orphan_folders.append({
                "folder_id": fid, "drive_files": n, "catalog_clips": cat,
                "folder_path": next((i.get("folder_path") for i in
                                     (x for x in all_items if x.get("folder_id") == fid) if i.get("folder_path")), ""),
            })

    all_vids = sorted(set(per_video) | set(folder_vids))
    by_video_total = sum(indexed.get(v, 0) for v in all_vids) if indexed else None
    unlinked = []
    if indexed:
        for vid in all_vids:
            linked = per_video.get(vid, {}).get("clips", 0)
            got = indexed.get(vid, 0)
            if got != linked:
                unlinked.append({"video": vid, "indexed": got, "linked_to_folder": linked,
                                 "drive_folder": folder_vids.get(vid, "")})

    leaves = collections.defaultdict(list)
    for fid, it in ((x.get("folder_id"), x) for x in all_items):
        if fid:
            leaves[fid].append(it)

    report = {
        "subject": label,
        "folder_id": args.folder_id,
        "leaf_folders": len([f for f in per_leaf if per_leaf[f]["clips"] > 0]),
        "videos": len(per_video),
        "clips_total": by_video_total if by_video_total is not None else leaf_total,
        "videos_total": len(all_vids),
        "clips_catalog_by_leaf": leaf_total,
        "clips_catalog_by_edges": edge_total,
        "clips_drive": drive_files,
        "clips_ready": sum(v["ready"] for v in per_video.values()),
        "clips_indexed": sum(indexed.values()) if indexed else None,
        "clips_unlinked_from_folder": unlinked,
        "per_video": {v: {"clips": per_video[v]["clips"], "ready": per_video[v]["ready"],
                          "indexed": indexed.get(v)} for v in sorted(per_video)},
        "per_folder": dict(per_leaf),
        "per_folder_drive": per_folder_drive,
        "folders_drive_vs_catalog": orphan_folders,
    }

    issues = []
    if drive_files is not None and by_video_total is not None and drive_files != by_video_total:
        issues.append(f"Drive={drive_files} != clip per video_id={by_video_total}")
    if unlinked:
        n = sum(row["indexed"] - row["linked_to_folder"] for row in unlinked)
        issues.append(f"{len(unlinked)} video con {n} clip nel catalogo ma NON collegate a una cartella "
                      "(folder_id NULL: invisibili a ogni ricerca per folder_id)")
    if drive_files is not None and drive_files != leaf_total and not unlinked:
        issues.append(f"Drive={drive_files} != catalogo={leaf_total}")
    if by_video_total is not None and by_video_total != leaf_total:
        issues.append(f"indice={by_video_total} != catalogo={leaf_total}")
    for row in orphan_folders:
        issues.append(f"cartella {row['folder_id']} ({row['folder_path'] or 'senza path'}): "
                      f"Drive={row['drive_files']} vs catalogo={row['catalog_clips']}")
    report["issues"] = issues
    report["ok"] = not issues

    if args.json:
        print(json.dumps(report, indent=2, ensure_ascii=False))
    else:
        print(f"Soggetto: {label}  (folder {args.folder_id})")
        print(f"  CLIP TOTALI       : {report['clips_total']}   su {report['videos_total']} video sorgente")
        print(f"  CLIP in catalogo   : {leaf_total}   (assembly_ready {report['clips_ready']}, collegate a cartella)")
        print(f"  CLIP su Drive      : {drive_files if drive_files is not None else 'n/d'}")
        print(f"  CLIP indicizzate   : {report['clips_indexed'] if report['clips_indexed'] is not None else 'n/d'}")
        print(f"  via folder_id ric. : {edge_total}")
        if unlinked:
            print("  video fuori dalle cartelle:")
            for row in unlinked:
                print(f"    {row['video']}  indexed={row['indexed']}  linked={row['linked_to_folder']}  folder={row['drive_folder'] or 'n/d'}")
        if orphan_folders:
            print("  cartelle con Drive != catalogo:")
            for row in orphan_folders:
                print(f"    {row['folder_id']}  drive={row['drive_files']:<3} catalogo={row['catalog_clips']:<3} {row['folder_path']}")
        print("  per video:")
        for vid, row in report["per_video"].items():
            print(f"    {vid}  clips={row['clips']:<4} ready={row['ready']:<4} indexed={row['indexed']}")
        if issues:
            print("\n  PROBLEMI:")
            for m in issues:
                print(f"   - {m}")
            if any("media_folder_edges" in m for m in issues):
                print("   fix: go run ./cmd/folderhierarchy --jobs-dir ops/jobs --apply "
                      f"--root {args.folder_id}   (poi ripetere questo conteggio)")
            if unlinked:
                print("   fix: bin/admin backfill-clip-folder-path --root <Clips root> --apply (dry-run prima)")
        else:
            print("\n  OK: catalogo, Drive e indice concordano.")
    return 0 if not issues else 1


if __name__ == "__main__":
    sys.exit(main())
