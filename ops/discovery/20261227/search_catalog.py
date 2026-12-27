#!/usr/bin/env python3
"""Run the canonical ANN clip search for a list of short queries and save raw JSON."""
from __future__ import annotations

import json
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]  # refactored/
OUT = ROOT / "ops" / "discovery" / "20261227" / "catalog"


def slug(text: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")[:60]


def main() -> int:
    queries = [q.strip() for q in sys.argv[1:] if q.strip()]
    if not queries:
        print("usage: search_catalog.py QUERY [QUERY ...]", file=sys.stderr)
        return 2
    OUT.mkdir(parents=True, exist_ok=True)
    for q in queries:
        cmd = [
            str(ROOT / "scripts" / "with-velox-auth"),
            str(ROOT / "bin" / "velox"),
            "clips", "search", "--query", q, "--mode", "ann",
            "--source", "youtube", "--assembly-ready", "--limit", "20", "--json",
        ]
        proc = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True, timeout=180)
        if proc.returncode != 0:
            print(f"FAIL {q!r}: {proc.stderr.strip()[:200]}")
            continue
        try:
            data = json.loads(proc.stdout)
        except json.JSONDecodeError as exc:
            print(f"BAD JSON {q!r}: {exc}")
            continue
        name = slug(q)
        (OUT / f"{name}.json").write_text(json.dumps(data, indent=2), encoding="utf-8")
        items = data.get("items", [])
        print(f"\n### {q}  (total={data.get('total')} returned={len(items)})")
        for it in items[:10]:
            title = (it.get("title") or it.get("name") or "")[:64]
            print(f"  {it['asset_id']:<38} {str(it.get('score', 0))[:5]:>5}  {title}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
