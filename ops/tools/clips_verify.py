#!/usr/bin/env python3
"""Canonical verification for clip batches (ticket 08).

Checks, for every job in `jobs.json`:
- job status SUCCEEDED and delivery terminal;
- drive.uploaded / index.indexed == payload segment count, failed/pending == 0;
- aggregated Drive folder (jobs sharing folder_id + subfolder_name) count,
  unicity and per-video counts;
- catalog search (POST /api/media/search, recursive, paginated): count,
  assembly_ready, index_state;
- operator inventory (GET /api/assets/operator/assets, INDEXED): count per video;
- optional Drive file count via `bin/admin drive-ls` (never silently green).

Exit codes: 0 all green, 1 mismatch, 2 API/network error.

Usage:
  ./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
    --job-dir ops/jobs/<job> [--drive] [--output-json result.json]
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request


class APIError(Exception):
    """Network / HTTP failure talking to the Velox API."""


def _video_id(url_or_name: str) -> str:
    m = re.search(r"[?&]v=([A-Za-z0-9_-]{6,})", url_or_name)
    if m:
        return m.group(1)
    return url_or_name.rsplit("/", 1)[-1]


class VeloxClient:
    """Minimal API client used by the verifier (injectable for tests)."""

    def __init__(self, base: str, token: str, timeout: int = 60):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout

    def _request(self, path: str, *, method: str = "GET", body: dict | None = None):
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
        except Exception as exc:  # noqa: BLE001 - network/timeout
            raise APIError(f"{type(exc).__name__} {path}: {exc}") from exc

    def job_full(self, job_id: str) -> dict:
        return self._request(f"/api/jobs/{job_id}/full")

    def media_search(self, folder_id: str) -> list:
        items: list = []
        cursor = None
        seen_cursors = set()
        while True:
            body = {
                "query": "",
                "filters": {"folder_id": folder_id, "recursive": True},
                "limit": 200,
            }
            if cursor:
                body["cursor"] = cursor
            res = self._request("/api/media/search", body=body)
            items.extend(res.get("items") or [])
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen_cursors:
                break
            seen_cursors.add(cursor)
        return items

    def inventory_indexed(self, vid: str) -> list:
        items: list = []
        cursor = None
        seen_cursors = set()
        while True:
            q = {
                "source": "youtube",
                "index_state": "INDEXED",
                "search": vid,
                "limit": 200,
            }
            if cursor:
                q["cursor"] = cursor
            res = self._request("/api/assets/operator/assets?" + urllib.parse.urlencode(q))
            items.extend(res.get("items") or [])
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen_cursors:
                break
            seen_cursors.add(cursor)
        return items


def drive_ls_count(folder_id: str, repo_root: pathlib.Path | None = None) -> int | None:
    """Count files in a Drive folder using `bin/admin drive-ls`."""
    root = repo_root or pathlib.Path(__file__).resolve().parents[2]
    admin = root / "bin" / "admin"
    if not admin.exists():
        return None
    try:
        proc = subprocess.run(
            [str(admin), "drive-ls", "-folder", folder_id, "-recursive", "-files-only"],
            capture_output=True, text=True, timeout=120,
        )
    except Exception:
        return None
    if proc.returncode != 0:
        return None
    m = re.search(r"Total:\s*(\d+)\s+entries.*?(\d+)\s+file\(s\)", proc.stdout)
    if m:
        return int(m.group(2))
    return None


def _load_json(path: pathlib.Path):
    return json.loads(path.read_text())


def _sources_folder_map(sources: dict | None) -> dict:
    """Return {video_id: folder_id} when sources.json describes folders."""
    out: dict = {}
    if not isinstance(sources, dict):
        return out
    for value in sources.values():
        if not isinstance(value, dict):
            continue
        folders = value.get("folders")
        if isinstance(folders, dict):
            for vid, meta in folders.items():
                if isinstance(meta, dict) and meta.get("folder_id"):
                    out[vid] = meta["folder_id"]
            continue
        fid = value.get("folder_id")
        if not fid:
            continue
        for url in value.get("urls") or []:
            vid = _video_id(str(url))
            if vid:
                out[vid] = fid
    return out


def verify_batch(job_dir: pathlib.Path, client, *, sources: dict | None = None,
                 check_drive: bool = False, drive_counter=drive_ls_count) -> dict:
    job_dir = pathlib.Path(job_dir)
    jobs = _load_json(job_dir / "jobs.json")
    payload_dir = job_dir / "payloads"
    source_folders = _sources_folder_map(sources)

    issues: list[str] = []
    jobs_report: dict = {}
    folder_jobs: dict = {}
    video_jobs: dict = {}
    job_returns: dict = {}

    for name, job_id in jobs.items():
        payload_path = payload_dir / f"{name}.json"
        if not payload_path.exists():
            issues.append(f"{name}: payload mancante ({payload_path})")
            continue
        payload = _load_json(payload_path)
        expected = len(payload.get("segments") or [])
        dest = payload.get("destination") or {}
        folder_id = dest.get("folder_id") or ""
        subfolder = dest.get("subfolder_name") or ""
        vid = _video_id(payload.get("url") or name)
        key = (folder_id, subfolder)
        folder_jobs.setdefault(key, []).append({"name": name, "job_id": job_id,
                                                "expected": expected, "vid": vid})
        video_jobs.setdefault(vid, []).append({"name": name, "expected": expected,
                                               "folder_id": folder_id})
        if sources is not None:
            expected_folder = source_folders.get(vid)
            if expected_folder and expected_folder != folder_id:
                issues.append(
                    f"{name}: folder_id {folder_id} != sources {expected_folder} per {vid}"
                )
            elif not expected_folder:
                issues.append(f"{name}: video {vid} non presente in sources.json")

        entry = {
            "job_id": job_id, "video_id": vid, "expected": expected,
            "folder_id": folder_id, "subfolder_name": subfolder,
        }
        try:
            data = client.job_full(job_id)
        except Exception as exc:  # noqa: BLE001 - surfaced as issue / exit 2
            if isinstance(exc, APIError):
                raise
            raise APIError(str(exc)) from exc
        res = data.get("result") or {}
        dl = res.get("delivery") or {}
        drive = dl.get("drive") or {}
        idx = dl.get("index") or {}
        status = data.get("status")
        entry.update({
            "status": status,
            "drive_uploaded": drive.get("uploaded"),
            "drive_failed": drive.get("failed", 0),
            "drive_pending": drive.get("pending", 0),
            "index_indexed": idx.get("indexed"),
            "index_failed": idx.get("failed", 0),
            "index_pending": idx.get("pending", 0),
            "terminal": bool(dl.get("terminal")),
            "drive_folder_id": res.get("drive_folder_id"),
            "drive_folder_path": res.get("drive_folder_path"),
        })
        if status != "SUCCEEDED":
            issues.append(f"{name}: status {status}")
        if not dl.get("terminal"):
            issues.append(f"{name}: delivery non terminale")
        if drive.get("uploaded") != expected:
            issues.append(f"{name}: drive.uploaded={drive.get('uploaded')} != {expected}")
        if drive.get("failed", 0) != 0:
            issues.append(f"{name}: drive.failed={drive.get('failed')}")
        if drive.get("pending", 0) != 0:
            issues.append(f"{name}: drive.pending={drive.get('pending')}")
        if idx.get("indexed") != expected:
            issues.append(f"{name}: index.indexed={idx.get('indexed')} != {expected}")
        if idx.get("failed", 0) != 0:
            issues.append(f"{name}: index.failed={idx.get('failed')}")
        if idx.get("pending", 0) != 0:
            issues.append(f"{name}: index.pending={idx.get('pending')}")
        job_returns[name] = res.get("drive_folder_id")
        jobs_report[name] = entry

    # same video must map to one destination configuration
    for vid, rows in video_jobs.items():
        folder_ids = {r["folder_id"] for r in rows}
        if len(folder_ids) > 1:
            issues.append(f"{vid}: job multipli con folder_id diversi: {sorted(folder_ids)}")

    folders_report: dict = {}
    total_assets = 0
    for key, rows in folder_jobs.items():
        folder_id, subfolder = key
        expected_folder = sum(r["expected"] for r in rows)
        returned_ids = {job_returns.get(r["name"]) for r in rows if job_returns.get(r["name"])}
        folder_id_actual = next(iter(returned_ids)) if len(returned_ids) == 1 else ""
        if len(returned_ids) > 1:
            issues.append(
                f"{subfolder}: job stessa destinazione ma drive_folder_id diversi: "
                f"{sorted(returned_ids)}"
            )
        entry = {
            "folder_id": folder_id, "subfolder_name": subfolder,
            "drive_folder_id": folder_id_actual,
            "expected": expected_folder,
            "jobs": [r["name"] for r in rows],
        }
        if folder_id_actual:
            items = client.media_search(folder_id_actual)
            ids = [str(i.get("asset_id") or i.get("id") or "") for i in items]
            unique_ids = set(ids)
            ready = sum(1 for i in items if i.get("assembly_ready") is True)
            indexed = sum(1 for i in items
                          if i.get("index_state") in (None, "INDEXED"))
            entry.update({
                "search_count": len(items),
                "unique_assets": len(unique_ids),
                "duplicates": len(ids) - len(unique_ids),
                "assembly_ready": ready,
                "search_indexed": indexed,
            })
            if len(items) != expected_folder:
                issues.append(
                    f"folder {folder_id_actual} ({subfolder}): "
                    f"search={len(items)} != expected {expected_folder}"
                )
            if len(unique_ids) != len(items):
                issues.append(f"folder {folder_id_actual}: {len(ids)-len(unique_ids)} duplicati")
            if ready != expected_folder:
                issues.append(
                    f"folder {folder_id_actual}: assembly_ready={ready} != {expected_folder}"
                )
            if indexed != expected_folder:
                issues.append(
                    f"folder {folder_id_actual}: index_state INDEXED={indexed} != {expected_folder}"
                )
            # per-video count by prefix (video ids may contain underscores)
            expected_by_video: dict = {}
            for r in rows:
                expected_by_video[r["vid"]] = expected_by_video.get(r["vid"], 0) + r["expected"]
            per_video: dict = {}
            for vid, exp in expected_by_video.items():
                got = sum(1 for aid in unique_ids if aid.startswith(f"yt_{vid}_"))
                per_video[vid] = got
                if got != exp:
                    issues.append(f"folder {folder_id_actual} {vid}: assets={got} != {exp}")
            entry["per_video"] = per_video
            total_assets += len(items)
            if check_drive:
                drive_count = drive_counter(folder_id_actual)
                entry["drive_files"] = drive_count
                if drive_count is None:
                    issues.append(f"folder {folder_id_actual}: SKIPPED_DRIVE (drive-ls indisponibile)")
                elif drive_count != expected_folder:
                    issues.append(
                        f"folder {folder_id_actual}: drive_files={drive_count} != {expected_folder}"
                    )
        else:
            issues.append(f"subfolder {subfolder}: drive_folder_id non disponibile")
        folders_report[f"{folder_id}|{subfolder}"] = entry

    inventory_report: dict = {}
    for vid, rows in video_jobs.items():
        expected_video = sum(r["expected"] for r in rows)
        inv = client.inventory_indexed(vid)
        matched = [a for a in inv if str(a.get("id") or "").startswith(f"yt_{vid}_")]
        bad_state = [a for a in matched
                     if a.get("index_state") not in (None, "INDEXED")]
        not_ready = [a for a in matched if a.get("assembly_ready") is False]
        inventory_report[vid] = {
            "expected": expected_video,
            "matched": len(matched),
            "bad_index_state": len(bad_state),
            "not_ready": len(not_ready),
        }
        if len(matched) != expected_video:
            issues.append(f"inventory {vid}: matched={len(matched)} != {expected_video}")
        if bad_state:
            issues.append(f"inventory {vid}: {len(bad_state)} asset non INDEXED")
        if not_ready:
            issues.append(f"inventory {vid}: {len(not_ready)} asset non assembly_ready")

    ok_jobs = sum(
        1 for e in jobs_report.values()
        if e.get("status") == "SUCCEEDED" and e.get("drive_uploaded") == e.get("expected")
        and e.get("index_indexed") == e.get("expected")
    )
    return {
        "ok": not issues,
        "jobs_total": len(jobs),
        "jobs_ok": ok_jobs,
        "segments_total": total_assets,
        "issues": issues,
        "jobs": jobs_report,
        "folders": folders_report,
        "inventory": inventory_report,
    }


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clip batch verifier")
    parser.add_argument("--job-dir", default=".")
    parser.add_argument("--jobs-json", default="")
    parser.add_argument("--payload-dir", default="")
    parser.add_argument("--sources", default="")
    parser.add_argument("--output-json", default="")
    parser.add_argument("--drive", action="store_true", help="verify Drive file counts")
    parser.add_argument("--api-base", default=os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000"))
    parser.add_argument("--token", default=os.environ.get("VELOX_ADMIN_TOKEN", ""))
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    if args.jobs_json:
        # jobs.json lives in job_dir; we keep job_dir as base for payloads
        pass
    sources_path = pathlib.Path(args.sources) if args.sources else job_dir / "sources.json"
    sources = _load_json(sources_path) if sources_path.exists() else None
    token = args.token
    if not token:
        print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
        return 2
    client = VeloxClient(args.api_base, token)
    try:
        report = verify_batch(job_dir, client, sources=sources,
                              check_drive=args.drive)
    except APIError as exc:
        print(f"API ERROR: {exc}", file=sys.stderr)
        return 2

    for name, e in report["jobs"].items():
        flag = "OK " if (
            e.get("status") == "SUCCEEDED" and e.get("drive_uploaded") == e.get("expected")
            and e.get("index_indexed") == e.get("expected")
        ) else "CHK"
        print(f"{flag} {name:32} {e.get('status')} exp={e.get('expected')} "
              f"up={e.get('drive_uploaded')} idx={e.get('index_indexed')} "
              f"folder={e.get('drive_folder_id')}")
    for key, f in report["folders"].items():
        print(f"FOLDER {f.get('drive_folder_id')}: search={f.get('search_count')} "
              f"unique={f.get('unique_assets')} ready={f.get('assembly_ready')} "
              f"expected={f.get('expected')} drive={f.get('drive_files')}")
    for vid, inv in report["inventory"].items():
        print(f"INV {vid}: matched={inv['matched']} expected={inv['expected']}")
    print(f"TOTAL jobs {report['jobs_ok']}/{report['jobs_total']} "
          f"segments={report['segments_total']} issues={len(report['issues'])}")
    for issue in report["issues"]:
        print("  ISSUE", issue)
    if args.output_json:
        out = pathlib.Path(args.output_json)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(json.dumps(report, indent=1, ensure_ascii=False) + "\n")
    return 0 if report["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
