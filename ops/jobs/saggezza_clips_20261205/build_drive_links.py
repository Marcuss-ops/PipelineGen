#!/usr/bin/env python3
"""Emit drive-links.tsv for the 2026-12-05 Saggezza batch.

One row per indexed clip: asset id (= Drive file id), group, subject, clip
index, source window, title, one-line summary, Drive id/link and the current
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
        CONTAINER, "psql", "-U", dsn.username or "", "-d", (dsn.path or "/").lstrip("/"), "-Atc", sql,
    ]
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


def main() -> None:
    index = json.loads((HERE / "manifest-index.json").read_text())
    states: dict[str, str] = {}
    ids = [row["drive_file_id"] for row in index["clips"]]
    for chunk in range(0, len(ids), 500):
        part = ids[chunk : chunk + 500]
        query = ",".join(f"'{i}'" for i in part)
        for line in psql(f"SELECT id || '|' || index_state FROM media_assets WHERE id IN ({query})").splitlines():
            if "|" in line:
                asset_id, state = line.split("|", 1)
                states[asset_id] = state

    lines = [
        "\t".join(
            [
                "asset_id", "group", "subject", "clip_index", "start", "end",
                "title", "summary", "drive_file_id", "drive_link", "index_state",
            ]
        )
    ]
    for row in index["clips"]:
        manifest = json.loads((HERE / row["manifest"]).read_text())
        meta = manifest.get("metadata", {})
        summary = manifest["description"].split(" Clip editoriale ")[0].strip()
        lines.append(
            "\t".join(
                [
                    row["drive_file_id"],
                    row["group"],
                    meta.get("subject", row["subject"]),
                    meta.get("clip_index", ""),
                    meta.get("clip_start", ""),
                    meta.get("clip_end", ""),
                    manifest["name"],
                    summary,
                    row["drive_file_id"],
                    manifest["drive_file_id"] and f"https://drive.google.com/file/d/{row['drive_file_id']}/view",
                    states.get(row["drive_file_id"], "MISSING"),
                ]
            )
        )
    out = HERE / "drive-links.tsv"
    out.write_text("\n".join(lines) + "\n")
    print(f"wrote {out} rows={len(lines) - 1}")


if __name__ == "__main__":
    main()
