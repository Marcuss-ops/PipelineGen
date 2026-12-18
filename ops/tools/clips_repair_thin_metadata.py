#!/usr/bin/env python3
"""Repair thin clip metadata lost to a read-modify-write race in clip jobs.

A clip job normally stores on each produced asset:
  * copyright_receipt (from the payload copyright profile, output_sha256 = content hash)
  * delivery_status / drive_file_id / drive_link
  * clip_start_sec / clip_end_sec / clip_duration_sec
  * indexed_content_hash / indexed_at

Under concurrent job load some assets keep only the enrich/probe fields (thin
metadata).  This tool rebuilds the deterministic patch from the payload, the
asset detail API and its real Drive location, writes an
`apply-asset-metadata-batch` manifest, and prints a summary.

Usage (inside scripts/with-velox-auth):
  python3 ops/tools/clips_repair_thin_metadata.py \
      --manifest-out ops/jobs/<job>/receipt-repair-manifest.json \
      ops/jobs/<job> [ops/jobs/<other> ...]

Only missing or mismatched fields are included in the patch; existing values
are never overwritten.  Apply the manifest with:
  ./scripts/admin-service-env ./bin/admin apply-asset-metadata-batch \
      --manifest ops/jobs/<job>/receipt-repair-manifest.json
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import sys
import urllib.request

DEFAULT_BASE = "http://127.0.0.1:8000"


def api_get(base: str, token: str, path: str) -> dict:
    req = urllib.request.Request(
        base + path,
        headers={"X-Velox-Admin-Token": token},
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        return json.loads(resp.read().decode())


def to_sec(value: str) -> int:
    parts = str(value).strip().split(":")
    if len(parts) == 2:
        return int(parts[0]) * 60 + int(parts[1])
    if len(parts) == 3:
        return int(parts[0]) * 3600 + int(parts[1]) * 60 + int(parts[2])
    return int(float(value))


def video_id_from_url(url: str) -> str:
    m = re.search(r"[?&]v=([A-Za-z0-9_-]+)", url or "")
    if m:
        return m.group(1)
    return str(url).rstrip("/").rsplit("/", 1)[-1]


def expected_receipt(meta: dict, copyright_profile: dict) -> dict:
    zoom = float(copyright_profile.get("zoom_percent", 5))
    if zoom.is_integer():
        zoom = int(zoom)
    return {
        "audio_filter_applied": True,
        "audio_status": "applied",
        "mirror": bool(copyright_profile.get("mirror", True)),
        "old_tv_audio": bool(copyright_profile.get("old_tv_audio", True)),
        "output_sha256": str(meta.get("content_hash") or ""),
        "profile_revision": "copyright.v1",
        "video_filter_applied": True,
        "zoom_percent": zoom,
    }


def receipt_matches(receipt: dict | None, wanted: dict) -> bool:
    if not isinstance(receipt, dict):
        return False
    for key in ("audio_filter_applied", "audio_status", "mirror", "old_tv_audio",
                "output_sha256", "profile_revision", "video_filter_applied"):
        if receipt.get(key) != wanted.get(key):
            return False
    try:
        if float(receipt.get("zoom_percent")) != float(wanted.get("zoom_percent")):
            return False
    except (TypeError, ValueError):
        return False
    return True


def payload_asset_ids(payload_path: pathlib.Path):
    payload = json.loads(payload_path.read_text())
    vid = video_id_from_url(payload.get("url", ""))
    copyright_profile = payload.get("copyright") or {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
    for seg in payload.get("segments", []):
        start = to_sec(seg["start"])
        end = to_sec(seg["end"])
        yield f"yt_{vid}_{start}_{end}_v1", start, end, copyright_profile, vid


def build_patch(detail: dict, start: int, end: int, copyright_profile: dict) -> dict:
    meta = detail.get("metadata") or {}
    patch: dict = {}

    if not str(detail.get("content_hash") or "").strip():
        raise SystemExit(f"asset {detail.get('id')} has no content_hash")

    wanted = expected_receipt(detail, copyright_profile)
    if not receipt_matches(meta.get("copyright_receipt"), wanted):
        patch["copyright_receipt"] = wanted

    if meta.get("clip_start_sec") is None:
        patch["clip_start_sec"] = start
    if meta.get("clip_end_sec") is None:
        patch["clip_end_sec"] = end
    if meta.get("clip_duration_sec") is None:
        patch["clip_duration_sec"] = max(0, end - start)

    drive_locs = [l for l in (detail.get("locations") or []) if l.get("location_kind") == "drive"]
    if drive_locs:
        loc = sorted(drive_locs, key=lambda l: str(l.get("created_at") or ""))[0]
        fid = loc.get("external_id") or ""
        if not fid:
            uri = str(loc.get("uri") or "")
            if uri.startswith("drive://"):
                fid = uri[len("drive://"):]
        link = loc.get("access_url") or (f"https://drive.google.com/file/d/{fid}/view?usp=drivesdk" if fid else "")
        if meta.get("delivery_status") != "completed":
            patch["delivery_status"] = "completed"
        if fid and meta.get("drive_file_id") != fid:
            patch["drive_file_id"] = fid
        if link and meta.get("drive_link") != link:
            patch["drive_link"] = link

    if not meta.get("indexed_content_hash"):
        patch["indexed_content_hash"] = str(detail.get("content_hash"))

    return patch


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--manifest-out", required=True)
    ap.add_argument("--report-out", default="")
    ap.add_argument("--base-url", default=os.environ.get("VELOX_BASE_URL", DEFAULT_BASE))
    ap.add_argument("jobs", nargs="+", help="job directories with payloads/*.json")
    args = ap.parse_args()

    base = args.base_url.rstrip("/")
    token = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
    if not token:
        print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
        return 2

    manifests = []
    report = {"jobs": {}, "assets_total": 0, "assets_patched": 0, "assets_ok": 0, "missing_assets": []}
    seen = set()
    for job_dir_raw in args.jobs:
        job_dir = pathlib.Path(job_dir_raw).resolve()
        job_report = {"payloads": 0, "assets": 0, "patched": 0, "ok": 0}
        for payload_path in sorted((job_dir / "payloads").glob("*.json")):
            job_report["payloads"] += 1
            for asset_id, start, end, copyright_profile, _vid in payload_asset_ids(payload_path):
                if asset_id in seen:
                    continue
                seen.add(asset_id)
                job_report["assets"] += 1
                report["assets_total"] += 1
                try:
                    detail = api_get(base, token, f"/api/assets/operator/assets/{asset_id}")
                except Exception as exc:  # noqa: BLE001
                    report["missing_assets"].append({"asset_id": asset_id, "error": str(exc)})
                    continue
                if detail.get("_err") or not detail.get("id"):
                    report["missing_assets"].append({"asset_id": asset_id, "error": str(detail)[:200]})
                    continue
                if detail.get("id") != asset_id:
                    report["missing_assets"].append({"asset_id": asset_id, "error": "id mismatch"})
                    continue
                patch = build_patch(detail, start, end, copyright_profile)
                if patch:
                    manifests.append({"clip_id": asset_id, "metadata": patch})
                    job_report["patched"] += 1
                    report["assets_patched"] += 1
                else:
                    job_report["ok"] += 1
                    report["assets_ok"] += 1
        report["jobs"][str(job_dir)] = job_report
        print(f"{job_dir.name}: payloads={job_report['payloads']} assets={job_report['assets']} "
              f"patched={job_report['patched']} ok={job_report['ok']}")

    out = pathlib.Path(args.manifest_out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(manifests, ensure_ascii=False, indent=1) + "\n")
    if args.report_out:
        rp = pathlib.Path(args.report_out)
        rp.parent.mkdir(parents=True, exist_ok=True)
        rp.write_text(json.dumps(report, ensure_ascii=False, indent=1) + "\n")
    print(f"manifest: {out} ({len(manifests)} assets to patch, {report['assets_ok']} already ok, "
          f"{len(report['missing_assets'])} missing)")
    return 0 if not report["missing_assets"] else 1


if __name__ == "__main__":
    sys.exit(main())
