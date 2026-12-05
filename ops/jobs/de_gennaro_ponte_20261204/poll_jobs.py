#!/usr/bin/env python3
"""Poll the three De Gennaro 2026-12-04 clip jobs until terminal.

Writes `job.<videoId>.latest.json`, appends to `poll.log`, and writes
`results.<videoId>.json` as soon as each job reaches a terminal state.
Safe to re-run: terminal jobs are read back from their latest snapshot.
"""

from __future__ import annotations

import argparse
import json
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import build_payloads as bp  # noqa: E402

TERMINAL = {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}


def status_of(body: dict) -> str:
    return body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--timeout", type=int, default=540)
    parser.add_argument("--interval", type=int, default=15)
    args = parser.parse_args()

    pending: dict[str, str] = {}
    for src in bp.SPECS:
        vid = src["id"]
        submission = bp.load(HERE / f"submission.{vid}.json") or {}
        job_id = submission.get("job_id")
        if not job_id:
            print(f"{vid}: no submission file, skipping", file=sys.stderr)
            continue
        existing = bp.load(HERE / f"job.{vid}.latest.json") or {}
        if status_of(existing) in TERMINAL:
            bp.write_results(src, existing)
            continue
        pending[vid] = job_id

    deadline = time.time() + args.timeout
    last: dict[str, str] = {}
    log_path = HERE / "poll.log"
    while pending and time.time() < deadline:
        for vid in list(pending):
            body = bp.http("GET", f"/api/jobs/{pending[vid]}/full")
            status = status_of(body)
            line = f"{time.strftime('%H:%M:%S')} {vid} {status} {body.get('progress')} {body.get('current_detail', '')}"
            if last.get(vid) != line:
                with log_path.open("a") as fh:
                    fh.write(line + "\n")
                last[vid] = line
            bp.save(HERE / f"job.{vid}.latest.json", body)
            if status in TERMINAL:
                src = next(s for s in bp.SPECS if s["id"] == vid)
                bp.write_results(src, body)
                print(f"{vid}: {status}")
                del pending[vid]
        if pending:
            time.sleep(args.interval)

    for vid in pending:
        print(f"{vid}: still running after {args.timeout}s", file=sys.stderr)

    manifest = {
        "date": "2026-12-04",
        "project": "De Gennaro",
        "kind": "clip_extract",
        "destination_folder_id": bp.FOLDER_ID,
        "sources": [],
    }
    for src in bp.SPECS:
        vid = src["id"]
        sub = bp.load(HERE / f"submission.{vid}.json") or {}
        res = bp.load(HERE / f"results.{vid}.json") or {}
        job = bp.load(HERE / f"job.{vid}.latest.json") or {}
        manifest["sources"].append({
            "video_id": vid,
            "title": src["title"],
            "url": f"https://www.youtube.com/watch?v={vid}",
            "requested": res.get("requested", sub.get("requested")),
            "processed": res.get("processed"),
            "failed": res.get("failed"),
            "with_drive_file": res.get("with_drive_file"),
            "job_id": sub.get("job_id"),
            "job_status": res.get("job_status") or status_of(job),
        })
    for key in ("requested", "processed", "failed", "with_drive_file"):
        vals = [s.get(key) for s in manifest["sources"] if s.get(key) is not None]
        manifest[key] = sum(vals) if vals else None
    bp.save(HERE / "manifest.json", manifest)
    print(json.dumps(manifest, indent=2, ensure_ascii=False))
    return 0 if not pending else 1


if __name__ == "__main__":
    raise SystemExit(main())
