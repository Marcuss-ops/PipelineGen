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

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from clips_inventory_scope import apply_scope_policy, state_status


class APIError(Exception):
    """Network / HTTP failure talking to the Velox API."""


def _video_id(url_or_name: str) -> str:
    m = re.search(r"[?&]v=([A-Za-z0-9_-]{6,})", url_or_name)
    if m:
        return m.group(1)
    return url_or_name.rsplit("/", 1)[-1]




ASSET_ID_RE = re.compile(r"^yt_(.+)_(\d+)_(\d+)_([A-Za-z0-9_.-]+)$")


def parse_asset_id(asset_id: str):
    """Parse the documented clip identity yt_<video>_<start>_<end>_<policy>.

    The video id is matched greedily so underscores inside a YouTube id are
    kept as one unit (yt_VID_1_2_10_20_v1 -> VID_1_2, 10, 20, v1).
    """
    m = ASSET_ID_RE.match(str(asset_id or ""))
    if not m:
        return None
    return (m.group(1), int(m.group(2)), int(m.group(3)), m.group(4))


def parse_timestamp_sec(value) -> int:
    """Same integer-second contract as pkg/textutil.ParseTimestamp."""
    if isinstance(value, bool):
        raise ValueError(f"timestamp non valido: {value!r}")
    if isinstance(value, (int, float)):
        return int(value)
    text = str(value or "").strip()
    if not text:
        raise ValueError("timestamp vuoto")
    parts = text.split(":")
    try:
        nums = [int(p) for p in parts]
    except Exception as exc:
        raise ValueError(f"timestamp non valido: {value!r}") from exc
    if len(nums) == 1:
        return nums[0]
    if len(nums) == 2:
        return nums[0] * 60 + nums[1]
    if len(nums) == 3:
        return nums[0] * 3600 + nums[1] * 60 + nums[2]
    raise ValueError(f"timestamp non valido: {value!r}")


def segment_key(vid: str, start_sec: int, end_sec: int) -> tuple:
    return (str(vid), int(start_sec), int(end_sec))


def _item_key(item: dict, vid_fallback: str):
    """Identity key observed from a result item or catalog asset."""
    aid = str(item.get("asset_id") or item.get("id") or "")
    parsed = parse_asset_id(aid) if aid else None
    if parsed:
        key = segment_key(parsed[0], parsed[1], parsed[2])
        # cross-check the explicit fields when present
        for field_name, idx in (("start_seconds", 1), ("end_seconds", 2)):
            if item.get(field_name) is not None and int(item[field_name]) != key[idx]:
                raise ValueError(
                    f"{aid}: {field_name}={item[field_name]} discordante da {key}")
        if item.get("start") is not None and item.get("end") is not None:
            s = parse_timestamp_sec(item.get("start"))
            e = parse_timestamp_sec(item.get("end"))
            if (s, e) != (key[1], key[2]):
                raise ValueError(f"{aid}: start/end {item.get('start')}-{item.get('end')} "
                                 f"discordanti da {key[1]}-{key[2]}")
        return key, aid
    if item.get("start_seconds") is not None and item.get("end_seconds") is not None:
        return segment_key(vid_fallback, int(item["start_seconds"]), int(item["end_seconds"])), aid
    if item.get("start") is not None and item.get("end") is not None:
        return segment_key(vid_fallback, parse_timestamp_sec(item["start"]),
                           parse_timestamp_sec(item["end"])), aid
    raise ValueError(f"identità non interpretabile per asset {aid or item!r}")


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

    def asset_detail(self, asset_id: str) -> dict:
        return self._request(f"/api/assets/operator/assets/{urllib.parse.quote(str(asset_id))}")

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


def _payload_expected(payload: dict, vid: str, name: str, issues: list) -> dict:
    """Return {key: segment_info} from payload segments (exact intervals)."""
    expected: dict = {}
    segments = payload.get("segments") or []
    for i, seg in enumerate(segments):
        try:
            start = parse_timestamp_sec(seg.get("start"))
            end = parse_timestamp_sec(seg.get("end"))
        except Exception as exc:
            issues.append(f"{name}[{i}]: timestamp payload non valido: {exc}")
            continue
        if start >= end:
            issues.append(f"{name}[{i}]: intervallo payload non valido {start}-{end}")
            continue
        key = segment_key(vid, start, end)
        if key in expected:
            issues.append(f"{name}[{i}]: chiave duplicata nel payload {key}")
            continue
        expected[key] = {
            "start": seg.get("start"), "end": seg.get("end"),
            "name": seg.get("name", ""), "category": seg.get("category", ""),
            "index": i,
        }
    return expected



def _copyright_policy(payload: dict) -> dict | None:
    c = payload.get("copyright")
    if not isinstance(c, dict):
        return None
    zoom = float(c.get("zoom_percent") or 0)
    mirror = bool(c.get("mirror"))
    old_tv = bool(c.get("old_tv_audio"))
    if zoom <= 0 and not mirror and not old_tv:
        return None
    return {"zoom_percent": zoom, "mirror": mirror, "old_tv_audio": old_tv}


def _check_copyright_receipt(metadata: dict, policy: dict, content_hash: str) -> tuple[str, str]:
    """Return (outcome, detail): verified | missing | mismatch."""
    receipt = metadata.get("copyright_receipt")
    if not isinstance(receipt, dict):
        return "missing", "copyright_receipt assente nei metadati"
    if not receipt.get("profile_revision"):
        return "mismatch", "profile_revision mancante"
    try:
        got_zoom = float(receipt.get("zoom_percent"))
    except (TypeError, ValueError):
        return "mismatch", "zoom_percent non numerico"
    if abs(got_zoom - policy["zoom_percent"]) > 1e-9 or bool(receipt.get("mirror")) != policy["mirror"] or bool(receipt.get("old_tv_audio")) != policy["old_tv_audio"]:
        return "mismatch", (f"policy diversa: ricevuta zoom={got_zoom} mirror={receipt.get('mirror')} "
                            f"old_tv_audio={receipt.get('old_tv_audio')}, richiesta zoom={policy['zoom_percent']} "
                            f"mirror={policy['mirror']} old_tv_audio={policy['old_tv_audio']}")
    if receipt.get("video_filter_applied") is not True:
        return "mismatch", "video_filter_applied non true"
    if policy["old_tv_audio"]:
        if receipt.get("audio_status") != "applied" or receipt.get("audio_filter_applied") is not True:
            return "mismatch", f"audio non applicato: status={receipt.get('audio_status')} applied={receipt.get('audio_filter_applied')}"
    else:
        if receipt.get("audio_filter_applied") is True or receipt.get("audio_status") != "not_requested":
            return "mismatch", f"audio inatteso: status={receipt.get('audio_status')} applied={receipt.get('audio_filter_applied')}"
    sha = str(receipt.get("output_sha256") or "")
    if len(sha) != 64 or any(c not in "0123456789abcdef" for c in sha):
        return "mismatch", f"output_sha256 non canonico: {sha!r}"
    if not content_hash:
        return "mismatch", "content_hash asset assente"
    if sha != content_hash:
        return "mismatch", f"output_sha256 {sha} != content_hash {content_hash}"
    return "verified", ""


def verify_batch(job_dir: pathlib.Path, client, *, sources: dict | None = None,
                 check_drive: bool = False, drive_counter=drive_ls_count,
                 inventory_scope: str = "full_folder",
                 allow_missing_copyright_receipt: bool = False,
                 jobs_path: pathlib.Path | None = None) -> dict:
    """Verify a batch. `jobs_path` may point at an alternate jobs map.

    RJ-04: the CLI has always accepted --jobs-json but main() never forwarded
    it; verification of a second delivery wave silently used the first wave's
    job ids and produced false `missing`/`unexpected` segment issues.
    """
    job_dir = pathlib.Path(job_dir)
    jobs = _load_json(pathlib.Path(jobs_path) if jobs_path else job_dir / "jobs.json")
    payload_dir = job_dir / "payloads"
    source_folders = _sources_folder_map(sources)

    issues: list[str] = []
    jobs_report: dict = {}
    folder_jobs: dict = {}
    video_jobs: dict = {}
    job_returns: dict = {}
    segments_report: list[dict] = []
    copyright_report: list[dict] = []

    if inventory_scope not in ("full_folder", "batch_subset"):
        raise ValueError(f"inventory_scope non valido: {inventory_scope}")

    for name, job_entry in jobs.items():
        # clips_submit.py >= r2 scrive entry dict (idempotency_key/job_id/name/
        # payload_sha256); le versioni precedenti scrivevano il job_id stringa.
        if isinstance(job_entry, dict):
            job_id = job_entry.get("job_id")
            if not job_id:
                issues.append(f"{name}: entry jobs.json senza job_id")
                continue
        else:
            job_id = job_entry
        payload_path = payload_dir / f"{name}.json"
        if not payload_path.exists():
            issues.append(f"{name}: payload mancante ({payload_path})")
            continue
        payload = _load_json(payload_path)
        expected_count = len(payload.get("segments") or [])
        dest = payload.get("destination") or {}
        folder_id = dest.get("folder_id") or ""
        subfolder = dest.get("subfolder_name") or ""
        vid = _video_id(payload.get("url") or name)
        expected = _payload_expected(payload, vid, name, issues)
        policy = _copyright_policy(payload)
        for seg in expected.values():
            seg["copyright"] = policy
        key_folder = (folder_id, subfolder)
        folder_jobs.setdefault(key_folder, []).append({
            "name": name, "job_id": job_id, "expected": expected_count,
            "vid": vid, "expected_keys": expected,
        })
        video_jobs.setdefault(vid, []).append({
            "name": name, "expected": expected_count, "folder_id": folder_id,
            "expected_keys": expected,
        })
        if sources is not None:
            expected_folder = source_folders.get(vid)
            if expected_folder and expected_folder != folder_id:
                issues.append(
                    f"{name}: folder_id {folder_id} != sources {expected_folder} per {vid}"
                )
            elif not expected_folder:
                issues.append(f"{name}: video {vid} non presente in sources.json")

        entry = {
            "job_id": job_id, "video_id": vid, "expected": expected_count,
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
        if drive.get("uploaded") != expected_count:
            issues.append(f"{name}: drive.uploaded={drive.get('uploaded')} != {expected_count}")
        if drive.get("failed", 0) != 0:
            issues.append(f"{name}: drive.failed={drive.get('failed')}")
        if drive.get("pending", 0) != 0:
            issues.append(f"{name}: drive.pending={drive.get('pending')}")
        if idx.get("indexed") != expected_count:
            issues.append(f"{name}: index.indexed={idx.get('indexed')} != {expected_count}")
        if idx.get("failed", 0) != 0:
            issues.append(f"{name}: index.failed={idx.get('failed')}")
        if idx.get("pending", 0) != 0:
            issues.append(f"{name}: index.pending={idx.get('pending')}")

        # Result-level identity matching (exact interval, not just counts).
        result_items = res.get("items")
        result_map: dict = {}
        if not isinstance(result_items, list) or not result_items:
            issues.append(f"{name}: result.items assente: identità dei segmenti non verificabile")
            for key in expected:
                segments_report.append({
                    "job": name, "video_id": vid, "key": list(key),
                    "outcome": "unverifiable",
                    "cause": "result.items assente nel report del job",
                })
        else:
            folder_actual = res.get("drive_folder_id")
            for item in result_items:
                if not isinstance(item, dict):
                    issues.append(f"{name}: result.items contiene una voce non oggetto")
                    continue
                try:
                    ikey, asset_id = _item_key(item, vid)
                except ValueError as exc:
                    issues.append(f"{name}: result item non interpretabile: {exc}")
                    continue
                if ikey[0] != vid:
                    issues.append(f"{name}: result item {asset_id} video {ikey[0]} != {vid}")
                if item.get("drive_folder_id") and folder_actual and item.get("drive_folder_id") != folder_actual:
                    issues.append(
                        f"{name}: result item {asset_id} leaf {item.get('drive_folder_id')} "
                        f"!= cartella job {folder_actual}")
                if ikey in result_map:
                    issues.append(f"{name}: result item duplicato per chiave {ikey}: "
                                  f"{result_map[ikey][1]} e {asset_id}")
                    continue
                result_map[ikey] = (item, asset_id)
            for key, seg in expected.items():
                hit = result_map.get(key)
                if hit is None:
                    issues.append(
                        f"{name}: segmento mancante in result.items {key[0]} "
                        f"{seg['start']}-{seg['end']}")
                    segments_report.append({
                        "job": name, "video_id": vid, "key": list(key),
                        "start": seg["start"], "end": seg["end"],
                        "outcome": "missing", "cause": "nessun item con questa identità",
                    })
                    continue
                item, asset_id = hit
                dedup = bool(item.get("cache_hit"))
                seg_entry = {
                    "job": name, "video_id": vid, "key": list(key),
                    "start": seg["start"], "end": seg["end"],
                    "asset_id": asset_id,
                    "outcome": "dedup" if dedup else "matched",
                    "cause": "cache_hit" if dedup else "processed",
                }
                policy = seg.get("copyright")
                if policy:
                    try:
                        detail = client.asset_detail(asset_id)
                    except APIError:
                        raise
                    except Exception as exc:  # noqa: BLE001
                        raise APIError(str(exc)) from exc
                    metadata = detail.get("metadata") or (detail.get("asset") or {}).get("metadata") or {}
                    content_hash = str(metadata.get("content_hash") or detail.get("content_hash") or (detail.get("asset") or {}).get("content_hash") or "")
                    outcome, cause = _check_copyright_receipt(metadata, policy, content_hash)
                    receipt = metadata.get("copyright_receipt")
                    seg_entry["copyright"] = {
                        "outcome": outcome, "cause": cause,
                        "requested": policy, "receipt": receipt,
                        "asset_id": asset_id,
                    }
                    copyright_report.append({
                        "job": name, "asset_id": asset_id, "key": list(key),
                        "requested": policy, "receipt": receipt,
                        "outcome": outcome, "cause": cause,
                    })
                    if outcome != "verified":
                        if allow_missing_copyright_receipt and outcome == "missing":
                            detail_cause = cause + " (legacy delivery-only audit)"
                            seg_entry["copyright"]["outcome"] = "indeterminate"
                            seg_entry["copyright"]["cause"] = detail_cause
                            copyright_report[-1]["outcome"] = "indeterminate"
                            copyright_report[-1]["cause"] = detail_cause
                        else:
                            issues.append(
                                f"{name}: copyright {outcome} per {asset_id}: {cause} "
                                f"(richiesta zoom={policy['zoom_percent']} mirror={policy['mirror']} "
                                f"old_tv_audio={policy['old_tv_audio']})")
                segments_report.append(seg_entry)
            for ikey, (item, asset_id) in result_map.items():
                if ikey not in expected:
                    issues.append(
                        f"{name}: segmento inatteso in result.items {asset_id} "
                        f"({ikey[1]}-{ikey[2]})")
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
        expected_keys: dict = {}
        duplicate_expected = []
        for r in rows:
            for k, seg in r["expected_keys"].items():
                if k in expected_keys:
                    duplicate_expected.append(k)
                expected_keys[k] = seg
        for k in duplicate_expected:
            issues.append(f"{subfolder}: chiave attesa duplicata tra job {k}")
        exp_by_video: dict = {}
        for k in expected_keys:
            exp_by_video[k[0]] = exp_by_video.get(k[0], 0) + 1
        entry = {
            "folder_id": folder_id, "subfolder_name": subfolder,
            "drive_folder_id": folder_id_actual,
            "expected": expected_folder,
            "inventory_scope": inventory_scope,
            "jobs": [r["name"] for r in rows],
            "expected_keys": len(expected_keys),
        }
        if folder_id_actual:
            items = client.media_search(folder_id_actual)
            ids = [str(i.get("asset_id") or i.get("id") or "") for i in items]
            unique_ids = set(ids)
            ready = sum(1 for i in items if i.get("assembly_ready") is True)
            indexed = sum(1 for i in items
                          if i.get("index_state") in (None, "INDEXED"))
            media_map: dict = {}
            item_keys: list[tuple[dict, tuple]] = []
            for item in items:
                try:
                    ikey, asset_id = _item_key(item, "")
                except ValueError as exc:
                    issues.append(f"folder {folder_id_actual}: asset non interpretabile: {exc}")
                    continue
                media_map.setdefault(ikey, []).append(asset_id or item.get("asset_id") or item.get("id"))
                item_keys.append((item, ikey))
            ambiguous = sorted(k for k, v in media_map.items() if len(v) > 1)
            missing = sorted(set(expected_keys) - set(media_map))
            unexpected = sorted(set(media_map) - set(expected_keys))
            matched_items = [item for item, ikey in item_keys if ikey in expected_keys]
            batch_ready = sum(1 for item in matched_items if item.get("assembly_ready") is True)
            batch_indexed = sum(1 for item in matched_items
                                if item.get("index_state") in (None, "INDEXED"))
            entry.update({
                "search_count": len(items),
                "unique_assets": len(unique_ids),
                "duplicates": len(ids) - len(unique_ids),
                "assembly_ready": batch_ready if inventory_scope == "batch_subset" else ready,
                "search_indexed": batch_indexed if inventory_scope == "batch_subset" else indexed,
                "matched_keys": len(set(expected_keys) & set(media_map)),
                "missing_keys": [list(k) for k in missing],
                "unexpected_keys": [list(k) for k in unexpected],
                "ambiguous_keys": [list(k) for k in ambiguous],
            })
            if inventory_scope == "batch_subset":
                entry["surrounding_asset_count"] = len(unexpected)
            elif len(items) != expected_folder:
                issues.append(
                    f"folder {folder_id_actual} ({subfolder}): "
                    f"search={len(items)} != expected {expected_folder}"
                )
            if len(unique_ids) != len(items):
                issues.append(f"folder {folder_id_actual}: {len(ids)-len(unique_ids)} duplicati")
            if ambiguous:
                issues.append(f"folder {folder_id_actual}: chiavi ambigue {ambiguous}")
            for k in missing:
                issues.append(
                    f"folder {folder_id_actual} ({subfolder}): manca segmento "
                    f"{k[0]} {k[1]}-{k[2]}")
            if unexpected:
                if inventory_scope == "full_folder":
                    for k in unexpected:
                        issues.append(
                            f"folder {folder_id_actual} ({subfolder}): segmento inatteso "
                            f"{k[0]} {k[1]}-{k[2]}")
                else:
                    entry["surrounding_assets"] = [
                        {"key": list(k), "assets": media_map[k]} for k in unexpected
                    ]
            if inventory_scope == "full_folder" and ready != expected_folder:
                issues.append(
                    f"folder {folder_id_actual}: assembly_ready={ready} != {expected_folder}"
                )
            if inventory_scope == "full_folder" and indexed != expected_folder:
                issues.append(
                    f"folder {folder_id_actual}: index_state INDEXED={indexed} != {expected_folder}"
                )
            if inventory_scope == "batch_subset" and batch_ready != len(expected_keys):
                issues.append(
                    f"folder {folder_id_actual}: batch assembly_ready={batch_ready} "
                    f"!= {len(expected_keys)}"
                )
            if inventory_scope == "batch_subset" and batch_indexed != len(expected_keys):
                issues.append(
                    f"folder {folder_id_actual}: batch INDEXED={batch_indexed} "
                    f"!= {len(expected_keys)}"
                )
            per_video: dict = {}
            for vid, exp in exp_by_video.items():
                got = sum(1 for k in media_map if k[0] == vid and k in expected_keys)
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
                elif inventory_scope == "full_folder" and drive_count != expected_folder:
                    issues.append(
                        f"folder {folder_id_actual}: drive_files={drive_count} != {expected_folder}"
                    )
                elif inventory_scope == "batch_subset":
                    entry["drive_files_scope"] = "full_folder_unfiltered"
        else:
            issues.append(f"subfolder {subfolder}: drive_folder_id non disponibile")
        folders_report[f"{folder_id}|{subfolder}"] = entry

    inventory_report: dict = {}
    for vid, rows in video_jobs.items():
        expected_video = sum(r["expected"] for r in rows)
        expected_video_keys = set()
        for r in rows:
            expected_video_keys.update(r["expected_keys"].keys())
        inv = client.inventory_indexed(vid)
        inv_map: dict = {}
        for a in inv:
            # Only canonical clip assets (yt_<vid>_<start>_<end>_<policy>) belong
            # to the clip inventory; render artifacts (cliprender_*), Drive file
            # ids (source=clip_drive) and source-segment assets from older jobs
            # match the free-text search but carry no clip identity.
            if not str(a.get("id") or "").startswith(f"yt_{vid}_"):
                continue
            try:
                ikey, asset_id = _item_key(a, vid)
            except ValueError as exc:
                issues.append(f"inventory {vid}: asset non interpretabile: {exc}")
                continue
            if ikey[0] != vid:
                continue
            inv_map.setdefault(ikey, []).append(asset_id or a.get("id"))
        matched_keys = expected_video_keys & set(inv_map)
        missing_keys = sorted(expected_video_keys - set(inv_map))
        unexpected_keys = sorted(set(inv_map) - expected_video_keys)
        amb = sorted(k for k, v in inv_map.items() if len(v) > 1)
        matched_assets = [a for a in inv if str(a.get("id") or "").startswith(f"yt_{vid}_")]
        bad_state = [a for a in matched_assets
                     if a.get("index_state") not in (None, "INDEXED")]
        not_ready = [a for a in matched_assets if a.get("assembly_ready") is False]
        inventory_entry = {
            "expected": expected_video,
            "matched": len(matched_keys),
            "bad_index_state": len(bad_state),
            "not_ready": len(not_ready),
            "missing_keys": [list(k) for k in missing_keys],
            "unexpected_keys": [list(k) for k in unexpected_keys],
            "ambiguous_keys": [list(k) for k in amb],
        }
        if inventory_scope == "batch_subset" and unexpected_keys:
            inventory_entry["surrounding_assets"] = [
                {"key": list(k), "assets": inv_map[k]} for k in unexpected_keys
            ]
        inventory_report[vid] = inventory_entry
        if len(matched_keys) != expected_video:
            issues.append(f"inventory {vid}: matched={len(matched_keys)} != {expected_video}")
        for k in missing_keys:
            issues.append(f"inventory {vid}: manca segmento {k[1]}-{k[2]}")
        if inventory_scope == "full_folder":
            for k in unexpected_keys:
                issues.append(f"inventory {vid}: segmento inatteso {k[1]}-{k[2]}")
        if amb:
            issues.append(f"inventory {vid}: chiavi ambigue {amb}")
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
        "segments": segments_report,
        "copyright": copyright_report,
        "copyright_indeterminate": [
            c for c in copyright_report
            if c.get("outcome") == "indeterminate" and allow_missing_copyright_receipt
        ],
        "inventory_scope": inventory_scope,
    }

def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clip batch verifier")
    parser.add_argument("--job-dir", default=".")
    parser.add_argument("--jobs-json", default="")
    parser.add_argument("--payload-dir", default="")
    parser.add_argument("--sources", default="")
    parser.add_argument("--output-json", default="")
    parser.add_argument("--drive", action="store_true", help="verify Drive file counts")
    parser.add_argument("--allow-missing-copyright-receipt", action="store_true",
                        help="legacy delivery-only audit: report missing receipt as indeterminate")
    parser.add_argument("--inventory-scope", default="full_folder",
                        choices=("full_folder", "batch_subset"),
                        help="full_folder flags unexpected assets; batch_subset separates surrounding assets")
    parser.add_argument("--inventory-state", default="",
                        help="state.json path used to authorise full_folder unexpected-asset issues")
    parser.add_argument("--api-base", default=(os.environ.get("VELOX_BASE_URL") or "http://127.0.0.1:8000"))
    parser.add_argument("--token", default=os.environ.get("VELOX_ADMIN_TOKEN", ""))
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    # Relative --jobs-json paths resolve inside job_dir; payloads/transcripts
    # still come from job_dir (the alternate file only swaps the job map).
    jobs_path = pathlib.Path(args.jobs_json) if args.jobs_json else None
    if jobs_path is not None and not jobs_path.is_absolute():
        jobs_path = (job_dir / jobs_path).resolve()
    sources_path = pathlib.Path(args.sources) if args.sources else job_dir / "sources.json"
    sources = _load_json(sources_path) if sources_path.exists() else None
    token = args.token
    if not token:
        print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
        return 2
    client = VeloxClient(args.api_base, token)
    try:
        report = verify_batch(job_dir, client, sources=sources,
                              check_drive=args.drive,
                              inventory_scope=args.inventory_scope,
                              allow_missing_copyright_receipt=args.allow_missing_copyright_receipt,
                              jobs_path=jobs_path)
    except APIError as exc:
        print(f"API ERROR: {exc}", file=sys.stderr)
        return 2

    state_path = pathlib.Path(args.inventory_state).resolve() if args.inventory_state else (
        pathlib.Path(__file__).resolve().parents[3] / "ops" / "drive_inventory" / "latest" / "state.json")
    report = apply_scope_policy(
        report, inventory_scope=args.inventory_scope,
        state=state_status(state_path),
    )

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
