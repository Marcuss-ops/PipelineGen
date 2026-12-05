#!/usr/bin/env python3
"""Emit drive-links.tsv for the pre-2026-12-05 Saggezza backlog.

One row per indexed clip: asset id (= Drive file id), group, subject, kind,
source window, title, description, Drive link, metadata source and the current
index_state read from the media PostgreSQL SSOT.
"""

from __future__ import annotations

import json
import os
import subprocess
import urllib.parse
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
CONTAINER = "pipelinegen-postgres-test"


def psql(sql: str) -> str:
    env = dict(os.environ)
    if not env.get("PIPELINEGEN_MEDIA_POSTGRES_DSN"):
        for line in (REPO / ".env").read_text().splitlines():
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
    index = json.loads((HERE / "manifest-index.json").read_text())
    states: dict[str, str] = {}
    ids = [row["drive_file_id"] for row in index["clips"]]
    for chunk in range(0, len(ids), 500):
        part = ids[chunk : chunk + 500]
        lit = ",".join("'" + i.replace("'", "''") + "'" for i in part)
        for line in psql(f"select id || '|' || index_state from media_assets where id in ({lit})").splitlines():
            if "|" in line:
                asset_id, state = line.split("|", 1)
                states[asset_id] = state

    header = [
        "asset_id", "group", "subject", "kind", "start", "end",
        "title", "description", "drive_file_id", "drive_link",
        "metadata_source", "index_state",
    ]
    lines = ["\t".join(header)]
    for row in index["clips"]:
        manifest = json.loads((HERE / row["manifest"]).read_text())
        meta = manifest.get("metadata", {})
        subject = meta.get("subject", "")
        if not subject:
            tail = manifest["local_subdir"].rsplit("/", 1)[-1]
            subject = "" if tail == manifest["group"] else tail
        lines.append(
            "\t".join(
                [
                    row["drive_file_id"],
                    row["group"],
                    subject,
                    meta.get("clip_kind", row["kind"]),
                    meta.get("clip_start", row["clip_start"]),
                    meta.get("clip_end", row["clip_end"]),
                    manifest["name"],
                    manifest["description"],
                    row["drive_file_id"],
                    f"https://drive.google.com/file/d/{row['drive_file_id']}/view",
                    meta.get("metadata_source", ""),
                    states.get(row["drive_file_id"], "MISSING"),
                ]
            )
        )
    out = HERE / "drive-links.tsv"
    out.write_text("\n".join(lines) + "\n")
    indexed = sum(1 for row in index["clips"] if states.get(row["drive_file_id"]) == "INDEXED")
    print(f"wrote {out} rows={len(index['clips'])} indexed={indexed}")


if __name__ == "__main__":
    main()
