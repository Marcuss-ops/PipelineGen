#!/usr/bin/env python3
"""CLI for the editorial coverage audit (ticket 05).

Usage:
  python3 ops/tools/clips_audit_coverage.py --job-dir ops/jobs/<job> \
      --video-id eaAHXmTPJEA --editorial editorial/yaya-eaAHXmTPJEA.json [--json]

Exit code 0 when the coverage status is OK, 1 otherwise.
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from clips_payload_builder import (  # noqa: E402
    audit_coverage,
    find_transcript,
    video_duration,
    video_id_from_url,
)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Audit clip editorial coverage")
    parser.add_argument("--job-dir", default=".")
    parser.add_argument("--video-id", default="")
    parser.add_argument("--editorial", default="")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    ed_path = pathlib.Path(args.editorial)
    if not ed_path.is_absolute():
        candidate = job_dir / ed_path
        ed_path = candidate if candidate.exists() else ed_path.resolve()
    if not ed_path.exists():
        print(f"editoriale non trovato: {ed_path}", file=sys.stderr)
        return 2
    ed = json.loads(ed_path.read_text())
    vid = args.video_id or video_id_from_url(ed.get("video_url", ""))
    if vid:
        ed.setdefault("video_url", ed.get("video_url") or f"https://www.youtube.com/watch?v={vid}")
    duration = video_duration(job_dir, ed, vid)
    if duration <= 0:
        transcript = find_transcript(job_dir, vid, ed.get("group"))
        print(f"durata non determinabile per {vid} (transcript={transcript})", file=sys.stderr)
        return 2
    report = audit_coverage(ed, duration)
    if args.json:
        print(json.dumps(report, indent=1, ensure_ascii=False))
    else:
        print(
            f"{report['video_id']} durata={report['duration_s']}s "
            f"clips={report['clips']}/{report['min_clips']} "
            f"hooks={report['hooks']}/{report['min_hooks']} "
            f"micro={report['micros']}/{report['min_micro']} "
            f"buckets={report['buckets_covered']}/{report['min_buckets']} "
            f"max_gap={report['max_gap_min']}m status={report['status']}"
        )
        if report["missing_buckets"]:
            print("  missing_buckets:", ", ".join(report["missing_buckets"]))
        if report["duplicate_topics"]:
            print("  duplicate_topics:", len(report["duplicate_topics"]))
        for failure in report["failures"]:
            print("  FAIL", failure)
    return 0 if report["status"] == "OK" else 1


if __name__ == "__main__":
    sys.exit(main())
