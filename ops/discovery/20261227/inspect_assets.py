#!/usr/bin/env python3
"""Inspect selected catalog assets and print source/seriousness details."""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]


def main() -> int:
    ids = [x.strip() for x in sys.argv[1:] if x.strip()]
    results = []
    for asset_id in ids:
        cmd = [str(ROOT / "scripts" / "with-velox-auth"), str(ROOT / "bin" / "velox"),
               "clips", "get", asset_id, "--json"]
        proc = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True, timeout=120)
        if proc.returncode != 0:
            print(f"FAIL {asset_id}: {proc.stderr.strip()[:120]}")
            continue
        d = json.loads(proc.stdout)
        m = d.get("metadata", {}) or {}
        row = {
            "asset_id": asset_id,
            "channel": m.get("source_channel", ""),
            "source_title": m.get("source_title", ""),
            "source_url": m.get("source_url", ""),
            "window": f"{m.get('start_sec', '?')}-{m.get('end_sec', '?')}s",
            "duration_s": round(d.get("duration_ms", 0) / 1000, 1),
            "assembly_ready": d.get("assembly_ready"),
            "drive_link": m.get("drive_link", ""),
            "people": ", ".join((m.get("mentioned_people") or [])[:6]),
        }
        results.append(row)
        print(f"{asset_id}\n  fonte: {row['channel']} | {row['source_title'][:90]}\n"
              f"  url: {row['source_url']}  finestra {row['window']} ({row['duration_s']}s) "
              f"ready={row['assembly_ready']}\n  people: {row['people']}\n  {row['drive_link']}")
    out = ROOT / "ops" / "discovery" / "20261227" / "inspected.json"
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(results, indent=2), encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
