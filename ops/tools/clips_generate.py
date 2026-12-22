#!/usr/bin/env python3
"""Single configurable editorial generator for clip batches (CP-08).

The job directory owns configuration and data; logic lives in ops/tools.
This tool validates batch.json, loads the preflighted sources.json and writes
an editorial plan consumed by clips_payload_builder.py. It never mutates
payloads, jobs or historical reports.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import pathlib
import re
import sys

SUPPORTED_SCHEMA = 1


def canonical_json(value) -> str:
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def validate_config(cfg: dict) -> list[str]:
    errors = []
    if cfg.get("schema_version") != SUPPORTED_SCHEMA:
        errors.append("schema_version must be 1")
    if not str(cfg.get("batch_id", "")).strip():
        errors.append("batch_id is required")
    editorial = cfg.get("editorial") or {}
    if not str(editorial.get("subject", "")).strip():
        errors.append("editorial.subject is required")
    if not str(editorial.get("language", "")).strip():
        errors.append("editorial.language is required")
    limits = cfg.get("limits") or {}
    for key in ("clip_max_s", "hook_max_s", "micro_max_s"):
        value = limits.get(key)
        if not isinstance(value, (int, float)) or value <= 0:
            errors.append(f"limits.{key} must be positive")
    if limits.get("hook_max_s", 0) > limits.get("clip_max_s", 0):
        errors.append("hook_max_s cannot exceed clip_max_s")
    # The canonical builder rejects any hook/micro segment over 15 s.
    for key in ("hook_max_s", "micro_max_s"):
        if limits.get(key, 0) > 15:
            errors.append(f"limits.{key} exceeds the canonical 15s cap")
    copyright = cfg.get("copyright") or {}
    if not isinstance(copyright.get("zoom_percent"), (int, float)):
        errors.append("copyright.zoom_percent is required")
    for key in ("mirror", "old_tv_audio"):
        if not isinstance(copyright.get(key), bool):
            errors.append(f"copyright.{key} is required")
    verification = cfg.get("verification") or {}
    if verification.get("inventory_scope") not in ("batch_subset", "full_folder"):
        errors.append("verification.inventory_scope must be batch_subset or full_folder")
    if verification.get("allow_missing_receipt", False):
        errors.append("verification.allow_missing_receipt must be false in production")
    return errors


def load_sources(job_dir: pathlib.Path) -> list[dict]:
    path = job_dir / "sources.json"
    if not path.exists():
        return []
    payload = json.loads(path.read_text())
    if isinstance(payload, list):
        return [item for item in payload if isinstance(item, dict)]
    if not isinstance(payload, dict):
        return []
    values = payload.get("sources")
    if values:
        return [item for item in values if isinstance(item, dict)]
    # Historical sources.json groups: one array per channel, with parallel
    # urls/titles/durations. Convert them instead of forcing a manual rewrite.
    out = []
    for group in payload.values():
        if not isinstance(group, dict) or not group.get("urls"):
            continue
        urls = group.get("urls") or []
        titles = group.get("titles") or []
        for index, url in enumerate(urls):
            match = re.search(r"(?:v=|watch\?v=)([A-Za-z0-9_-]{11})", str(url))
            out.append({
                "video_id": match.group(1) if match else str(url),
                "url": url,
                "title": titles[index] if index < len(titles) else "",
                "status": "USABLE_ORIGINAL",
            })
    return out


def subfolder_name_for(video_id: str, title: str, prefix: str = "") -> str:
    """Drive leaf folder: stable ID prefix + readable video title (CP-08)."""
    base = f"{prefix}{video_id}".strip()
    safe = re.sub(r"[\\/]+", "-", str(title or "")).strip()
    return f"{base} - {safe}" if safe else base


def usable_sources(sources: list[dict], cfg: dict) -> list[dict]:
    discovery = cfg.get("discovery") or {}
    require_original = bool(discovery.get("require_original_transcript", False))
    out = []
    for item in sources:
        status = str(item.get("status") or "USABLE_ORIGINAL").upper()
        if status == "USABLE_ORIGINAL":
            out.append(item)
        elif status == "USABLE_TRANSLATED" and not require_original:
            out.append(item)
    return out


def build_plan(job_dir: pathlib.Path, cfg: dict, sources: list[dict]) -> dict:
    selected = usable_sources(sources, cfg)
    limits = cfg.get("limits") or {}
    max_segments = int(limits.get("max_segments_per_video", 40))
    items = []
    for source in selected:
        video_id = str(source.get("video_id") or "")
        if not video_id:
            continue
        items.append({
            "video_id": video_id,
            "url": source.get("url") or f"https://www.youtube.com/watch?v={video_id}",
            "subfolder_name": subfolder_name_for(
                video_id, source.get("title") or "", str(limits.get("subfolder_prefix") or "")),
            "language": source.get("language_detected") or (cfg.get("editorial") or {}).get("language", "it"),
            "max_segments": max_segments,
            "config_sha256": hashlib.sha256(canonical_json(cfg).encode()).hexdigest(),
        })
    return {
        "schema_version": 1,
        "batch_id": cfg["batch_id"],
        "config_sha256": hashlib.sha256(canonical_json(cfg).encode()).hexdigest(),
        "revision": int(cfg.get("revision", 1)),
        "items": items,
    }


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Generate a validated editorial plan")
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--dry-run", action="store_true", help="validate only, do not write the plan")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    cfg_path = job_dir / "batch.json"
    if not cfg_path.exists():
        print(f"missing batch.json in {job_dir}", file=sys.stderr)
        return 2
    cfg = json.loads(cfg_path.read_text())
    errors = validate_config(cfg)
    if errors:
        for error in errors:
            print("BAD", error, file=sys.stderr)
        return 1
    plan = build_plan(job_dir, cfg, load_sources(job_dir))
    if not plan["items"]:
        print("no usable sources in sources.json", file=sys.stderr)
        return 1
    if args.dry_run:
        print(f"validated batch={cfg['batch_id']} sources={len(plan['items'])}")
        return 0
    output = job_dir / "editorial" / "plan.json"
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(plan, indent=2, sort_keys=True) + "\n")
    print(f"plan written: {output} sources={len(plan['items'])}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
