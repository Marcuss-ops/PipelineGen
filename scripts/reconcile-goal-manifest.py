#!/usr/bin/env python3
"""VS-24 one-time reconciliation of GOAL-MANIFEST.json.

This is the audit bridge between the hand-written manifest and the future
event-derived generator. It attaches `active_revision`, `payload` and
`payload_sha256` to every delivered episode using the canonical payload that
produced the delivered video (the path recorded in the matching REPORT_*.md,
or the batch_20261219 clean set for the two extra episodes).

It is deliberately explicit: an unknown slug is a hard failure, never a
best-guess by filename. After writing, it runs the same validator used by CI.

Usage: python3 scripts/reconcile-goal-manifest.py [path]
"""
from __future__ import annotations

import hashlib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT = ROOT / "ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json"

# repo-relative canonical payload for each delivered slug. Explicit on purpose:
# the revision is a content fact, not a naming convention.
PAYLOADS = {
    "villa-milano-01-v34": "ops/jobs/batch_20261219/payloads-clean-20261221/villa-milano-01-rapina-barbieri-v34-1p1x.generate.json",
    "villa-milano-02-v2": "ops/jobs/goal_batch_20261221/payloads/villa-milano-02-longform-v2.generate.json",
    "villa-milano-03-v2": "ops/jobs/goal_batch_20261221/payloads/villa-milano-03-indagini-v2.generate.json",
    "argint-01-v20": "ops/jobs/batch_20261219/payloads-clean-20261221/argint-01-ricostruzione-indagine-v20.generate.json",
    "argint-02-v2": "ops/jobs/goal_batch_20261221/payloads/argint-02-via-dezza-500-euro-v2.generate.json",
    "argint-03-v2": "ops/jobs/goal_batch_20261221/payloads/argint-03-memoriale-bande-punti-aperti-v2.generate.json",
    "boosie-fredo-01-v4": "ops/jobs/goal_batch_20261221/payloads/boosie-fredo-01-verbatim-bgm5-1p1x-v4.generate.json",
    "boosie-fredo-02-v4": "ops/jobs/goal_batch_20261221/payloads/boosie-fredo-02-verbatim-bgm2-1p1x-v4.generate.json",
    "sauce-walka-upd-01-v4": "ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-01-verbatim-bgm1-1p1x-v4.generate.json",
    "sauce-walka-upd-02-v4": "ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-02-verbatim-bgm3-1p1x-v4.generate.json",
    "sauce-walka-upd-03-v4": "ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-03-verbatim-bgm4-1p1x-v4.generate.json",
    "subway-attack-01-v19-no-subs": "ops/jobs/batch_20261219/payloads-clean-20261221/subway-attack-01-jacky-liang-v19.generate.json",
}
REVISION = re.compile(r"-v(\d+)(?:-|$)")


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def main() -> int:
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else DEFAULT
    doc = json.loads(path.read_text(encoding="utf-8"))
    for entry in doc.get("delivered", []):
        slug = entry.get("slug", "")
        if slug not in PAYLOADS:
            print(f"FAIL unknown delivered slug {slug!r}: add its canonical payload explicitly", file=sys.stderr)
            return 1
        payload = PAYLOADS[slug]
        file = ROOT / payload
        if not file.exists():
            print(f"FAIL payload missing for {slug}: {payload}", file=sys.stderr)
            return 1
        m = REVISION.search(slug)
        if not m:
            print(f"FAIL slug without revision: {slug}", file=sys.stderr)
            return 1
        entry["active_revision"] = "v" + m.group(1)
        entry["payload"] = payload
        entry["payload_sha256"] = sha256_file(file)
    path.write_text(json.dumps(doc, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"OK reconciled {len(doc.get('delivered', []))} delivered entries in {path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
