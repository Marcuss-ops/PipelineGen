#!/usr/bin/env python3
"""Verify the 2026-12-05 Saggezza ingest against the media PostgreSQL SSOT.

Read-only. For every planned manifest drive_file_id it checks that the asset
exists, is ACTIVE/INDEXED, has a pgvector embedding and a Drive location.
Writes `verify.json` next to this script.
"""

from __future__ import annotations

import json
import os
import subprocess
import urllib.parse
from collections import Counter, defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
INDEX = HERE / "manifest-index.json"
OUT = HERE / "verify.json"
CONTAINER = "pipelinegen-postgres-test"


def psql(sql: str) -> str:
    env = dict(os.environ)
    if not env.get("PIPELINEGEN_MEDIA_POSTGRES_DSN"):
        text = (REPO / ".env").read_text()
        for line in text.splitlines():
            if line.startswith("PIPELINEGEN_MEDIA_POSTGRES_DSN="):
                env["PIPELINEGEN_MEDIA_POSTGRES_DSN"] = line.split("=", 1)[1].strip().strip('"')
                break
    dsn = urllib.parse.urlparse(env["PIPELINEGEN_MEDIA_POSTGRES_DSN"])
    cmd = [
        "docker", "exec", "-e", f"PGPASSWORD={urllib.parse.unquote(dsn.password or '')}",
        CONTAINER, "psql", "-U", dsn.username or "", "-d", (dsn.path or "/").lstrip("/"),
        "-Atc", sql,
    ]
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


def main() -> None:
    index = json.loads(INDEX.read_text())
    trash_path = HERE / "trash-duplicates.tsv"
    trashed_ids: set[str] = set()
    if trash_path.exists():
        lines = trash_path.read_text().splitlines()
        trashed_ids = {line.split("\t")[0] for line in lines[1:] if line.strip()}
    clips = index["clips"]
    active = [c for c in clips if c["drive_file_id"] not in trashed_ids]
    ids = [c["drive_file_id"] for c in clips]
    in_list = ",".join(f"'{i}'" for i in ids)
    rows = psql(
        "SELECT m.id, m.lifecycle_state, m.index_state, m.category, "
        "COALESCE(m.duration_ms,0), "
        "(SELECT COUNT(*) FROM media_embeddings e WHERE e.asset_id=m.id), "
        "(SELECT COUNT(*) FROM asset_locations l WHERE l.asset_id=m.id AND l.location_kind='drive') "
        f"FROM media_assets m WHERE m.id IN ({in_list})"
    )
    found = {}
    for line in rows.splitlines():
        if not line.strip():
            continue
        parts = line.split("|")
        found[parts[0]] = {
            "lifecycle_state": parts[1],
            "index_state": parts[2],
            "category": parts[3],
            "duration_ms": int(parts[4] or 0),
            "embeddings": int(parts[5] or 0),
            "drive_locations": int(parts[6] or 0),
        }

    missing = [c for c in active if c["drive_file_id"] not in found]
    not_active = [c for c in active if c["drive_file_id"] in found and found[c["drive_file_id"]]["lifecycle_state"] != "ACTIVE"]
    not_indexed = [c for c in active if c["drive_file_id"] in found and found[c["drive_file_id"]]["index_state"] != "INDEXED"]
    no_embedding = [c for c in active if c["drive_file_id"] in found and found[c["drive_file_id"]]["embeddings"] == 0]
    no_drive = [c for c in active if c["drive_file_id"] in found and found[c["drive_file_id"]]["drive_locations"] == 0]
    zero_duration = [c for c in active if c["drive_file_id"] in found and found[c["drive_file_id"]]["duration_ms"] <= 0]

    per_group = defaultdict(lambda: {"planned": 0, "indexed": 0})
    for clip in active:
        bucket = per_group[clip["group"]]
        bucket["planned"] += 1
        state = found.get(clip["drive_file_id"])
        if state and state["lifecycle_state"] == "ACTIVE" and state["index_state"] == "INDEXED":
            bucket["indexed"] += 1

    report = {
        "batch": "saggezza_clips_backlog_20261205",
        "planned": len(clips),
        "active_planned": len(active),
        "trashed_duplicates": len(trashed_ids),
        "found": len(found),
        "missing": len(missing),
        "not_active": len(not_active),
        "not_indexed": len(not_indexed),
        "no_embedding": len(no_embedding),
        "no_drive_location": len(no_drive),
        "zero_duration": len(zero_duration),
        "index_states": dict(Counter(v["index_state"] for v in found.values())),
        "lifecycle_states": dict(Counter(v["lifecycle_state"] for v in found.values())),
        "per_group": dict(sorted(per_group.items())),
        "problems": {
            "missing": [c["path"] for c in missing],
            "not_active": [c["path"] for c in not_active],
            "not_indexed": [c["path"] for c in not_indexed],
            "no_embedding": [c["path"] for c in no_embedding],
            "no_drive_location": [c["path"] for c in no_drive],
        },
    }
    OUT.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    keys = ["planned", "active_planned", "trashed_duplicates", "found", "missing", "not_active", "not_indexed", "no_embedding", "no_drive_location", "zero_duration"]
    print(" ".join(f"{k}={report[k]}" for k in keys))
    print("index_states:", report["index_states"])


if __name__ == "__main__":
    main()
