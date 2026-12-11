#!/usr/bin/env python3
"""Audit one longform wave from the Producer job DB.

Ticket belen-stefano-postmortem/14: the wave produced 65 jobs for 3 videos and
nobody could answer "how many are infrastructure failures vs editorial
cancellations" without ad-hoc SQL. This report groups the terminal states and
the error classes, and names the ticket that owns each class.

Usage:
    python3 scripts/wave-audit.py --wave belen-stefano [--db PATH] [--json]
"""

from __future__ import annotations

import argparse
import collections
import json
import os
import sqlite3
import sys

DEFAULT_DB = "data/jobs/jobs.db.sqlite"

# Error class -> owning ticket. Extend the map when a new class appears; an
# unmapped class is surfaced as UNOWNED so the audit cannot silently accept it.
OWNERS = {
    "CANCELLED": "incident-2026-12-10/03 + belen-stefano-postmortem/05-06",
    "lane busy": "belen-stefano-postmortem/09 + 14",
    "SOURCE_CERTIFICATION_INCOMPATIBLE": "belen-stefano-postmortem/01",
    "timestamp_origin": "belen-stefano-postmortem/01",
    "range offset no longer valid": "belen-stefano-postmortem/03 + 04",
    "conflicting identity": "belen-stefano-postmortem/03",
    "stock binding index": "belen-stefano-postmortem/07",
    "entity images": "belen-stefano-postmortem/08",
    "image overlays": "belen-stefano-postmortem/08",
    "context canceled": "belen-stefano-postmortem/05-06 + 09",
    "NO_ERROR_CODE": "belen-stefano-postmortem/09 + 10",
    "SQLITE_BUSY": "belen-stefano-postmortem/09",
    "PROVIDER_TIMEOUT": "incident-2026-12-09/07 + triage #45",
    "PROVIDER_UNAVAILABLE": "incident-2026-12-09/07 + triage #45",
    "TEXT_GENERATION_FAILED": "incident-2026-12-09/07 + triage #45",
    "ENQUEUE_FAILED": "belen-stefano-postmortem/09",
    "EMPTY_ERROR": "belen-stefano-postmortem/05-06",
}


def classify(status: str, error: str) -> str:
    text = (error or "").strip()
    if not text:
        return "SUCCEEDED" if str(status).upper() == "SUCCEEDED" else "EMPTY_ERROR"
    lowered = text.lower()
    for key in OWNERS:
        if key.lower() in lowered:
            return key
    return "UNOWNED"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--wave", required=True, help="video_name prefix, e.g. belen-stefano")
    parser.add_argument("--db", default=DEFAULT_DB)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args()

    if not os.path.exists(args.db):
        print(f"database not found: {args.db}", file=sys.stderr)
        return 2
    conn = sqlite3.connect(f"file:{args.db}?mode=ro", uri=True)
    try:
        rows = conn.execute(
            """
            SELECT j.status, j.error, COUNT(*)
            FROM jobs j
            WHERE j.video_name LIKE ?
            GROUP BY j.status, j.error
            ORDER BY COUNT(*) DESC
            """,
            (args.wave + "%",),
        ).fetchall()
        total = conn.execute(
            "SELECT COUNT(*) FROM jobs WHERE video_name LIKE ?", (args.wave + "%",)
        ).fetchone()[0]
    finally:
        conn.close()

    by_status = collections.Counter()
    by_class = collections.Counter()
    detail = []
    for status, error, count in rows:
        by_status[status] += count
        klass = classify(status, error)
        by_class[klass] += count
        detail.append({
            "status": status,
            "class": klass,
            "count": count,
            "error": (error or "").strip()[:240],
            "owner": OWNERS.get(klass, "UNOWNED"),
        })

    report = {
        "wave": args.wave,
        "total_jobs": total,
        "by_status": dict(by_status),
        "by_class": dict(by_class),
        "detail": detail,
    }
    if args.json:
        print(json.dumps(report, indent=2, ensure_ascii=False))
        return 0

    print(f"wave: {args.wave}")
    print(f"jobs: {total}")
    for status, count in by_status.most_common():
        print(f"  {status:12s} {count}")
    print("error classes:")
    for klass, count in by_class.most_common():
        print(f"  {klass:36s} {count:4d}  owner={OWNERS.get(klass, 'UNOWNED')}")
    unowned = by_class.get("UNOWNED", 0)
    if unowned:
        print(f"WARNING: {unowned} job(s) have an unmapped or empty error class", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
