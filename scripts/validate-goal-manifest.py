#!/usr/bin/env python3
"""VS-24 validator for GOAL-MANIFEST.json.

The manifest is a DERIVED view of job receipts: it must never contain two
active revisions for one episode, a completed goal with a non-empty queue, or
a payload SHA that no longer matches the file on disk.

Usage: python3 scripts/validate-goal-manifest.py [path]
Exit: 0 ok, 1 validation failure, 2 unreadable input.
"""
from __future__ import annotations

import hashlib
import json
import os
import re
import sys
from collections import defaultdict

REVISION = re.compile(r"-v(\d+)(?:-|$)")


def revision_of(slug: str) -> str:
    m = REVISION.search(slug)
    return "v" + m.group(1) if m else ""


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def validate(doc: dict) -> list[str]:
    errors: list[str] = []
    delivered = doc.get("delivered", [])
    queue = doc.get("queue_ready_preflight_ok_1p1x", [])
    if not isinstance(delivered, list) or not isinstance(queue, list):
        return ["delivered and queue_ready_preflight_ok_1p1x must be arrays"]

    by_episode: dict[str, list[str]] = defaultdict(list)
    seen_slugs: set[str] = set()
    for entry in delivered + queue:
        slug = entry.get("slug", "")
        if not slug:
            errors.append("entry without slug")
            continue
        if slug in seen_slugs:
            errors.append(f"duplicate slug {slug}")
        seen_slugs.add(slug)
        # The episode key removes the trailing revision, so v2/v3/v4 of one
        # episode cannot all be treated as active.
        episode = REVISION.sub("", slug)
        by_episode[episode].append(revision_of(slug))

    for episode, revisions in by_episode.items():
        if len(set(revisions)) > 1:
            errors.append(f"{episode} has multiple active revisions: {revisions}")

    if doc.get("goal_status", "").startswith("COMPLETED") and queue:
        errors.append(f"goal is COMPLETED but queue has {len(queue)} entries")

    for entry in queue:
        payload = entry.get("payload", "")
        expected = entry.get("payload_sha256", "")
        if not payload:
            errors.append(f"{entry.get('slug')}: queue entry has no payload")
            continue
        path = payload if os.path.isabs(payload) else os.path.join(
            os.path.dirname(os.path.abspath(sys.argv[1]) if len(sys.argv) > 1 else "GOAL-MANIFEST.json"),
            "..", "..", "..", payload,
        )
        path = os.path.normpath(path)
        if not os.path.exists(path):
            errors.append(f"{entry.get('slug')}: payload missing: {payload}")
        elif expected and sha256_file(path) != expected:
            errors.append(f"{entry.get('slug')}: payload_sha256 mismatch")
    return errors


def main() -> int:
    path = sys.argv[1] if len(sys.argv) > 1 else "GOAL-MANIFEST.json"
    try:
        with open(path, encoding="utf-8") as fh:
            doc = json.load(fh)
    except (OSError, ValueError) as exc:
        print(f"unreadable manifest {path}: {exc}", file=sys.stderr)
        return 2
    errors = validate(doc)
    if errors:
        for err in errors:
            print("FAIL", err)
        return 1
    print(f"OK {path}: {len(doc.get('delivered', []))} delivered, {len(doc.get('queue_ready_preflight_ok_1p1x', []))} queued")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
