#!/usr/bin/env python3
"""Resolve missing YouTube channel/title for enriched Garlasco clips.

The first manifest pass could not resolve a few videos through YouTube oEmbed
(HTTP 401) even though the clips are in the catalog. yt-dlp with the operator
cookies can still read their metadata. This script:

  * re-resolves every video in video_meta_errors.json with yt-dlp;
  * updates video_meta.json with the resolved channel/title;
  * builds attribution-fix-manifest.json for the live clips whose
    metadata.source_channel is empty but whose video is now resolved.

The manifest is consumed by cmd/enrichclips, exactly like the main one.
"""
from __future__ import annotations

import json
import pathlib
import re
import subprocess

HERE = pathlib.Path(__file__).resolve().parent


def fetch(video_id: str) -> tuple[str, str]:
    url = f"https://www.youtube.com/watch?v={video_id}"
    proc = subprocess.run(
        ["yt-dlp", "--skip-download", "--print", "%(channel)s|%(title)s", url],
        capture_output=True, text=True, timeout=40, check=False,
    )
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or "yt-dlp failed").strip().splitlines()[-1])
    channel, _, title = proc.stdout.strip().partition("|")
    if not channel or not title:
        raise RuntimeError("yt-dlp returned empty channel/title")
    return channel.strip(), title.strip()


def main() -> None:
    errors = json.loads((HERE / "video_meta_errors.json").read_text())
    meta = json.loads((HERE / "video_meta.json").read_text())
    verify = json.loads((HERE / "verify-final.json").read_text())["rows"]
    resolved: dict[str, dict[str, str]] = {}
    still_failed: dict[str, str] = {}
    for vid in errors:
        try:
            channel, title = fetch(vid)
        except Exception as exc:  # noqa: BLE001 - operator report, keep going
            still_failed[vid] = str(exc)
            continue
        resolved[vid] = {"source_channel": channel, "source_title": title}
        meta[vid] = {**meta.get(vid, {}), **resolved[vid]}

    (HERE / "video_meta.json").write_text(json.dumps(meta, ensure_ascii=False, indent=1) + "\n")
    (HERE / "attribution-fix-video-meta.json").write_text(
        json.dumps({"resolved": resolved, "still_failed": still_failed}, ensure_ascii=False, indent=1) + "\n")

    prefix = re.compile(
        r"^Clip tratta da un video pubblicato su YouTube e oggi non pi[uù] disponibile, "
        r"dedicata al caso Garlasco e all'omicidio di Chiara Poggi: si parla di "
    )
    rows = []
    for row in verify:
        if row["index_state"] == "DELETED" or row["source_channel"]:
            continue
        vid = next((v for v in resolved if row["id"].startswith(f"yt_{v}_")), "")
        if not vid:
            continue
        desc = row["description"] or ""
        rest = prefix.sub("", desc)
        if rest == desc:
            # already attributed: only patch source fields
            new_desc = desc
        else:
            ch = resolved[vid]["source_channel"]
            title = resolved[vid]["source_title"]
            new_desc = (
                f"In questo video del canale YouTube {ch} («{title}»), dedicato al caso Garlasco "
                f"e all'omicidio di Chiara Poggi, si parla di {rest}"
            )
        patch = {
            "description": new_desc,
            "vector_description": new_desc,
            "source_channel": resolved[vid]["source_channel"],
            "source_title": resolved[vid]["source_title"],
        }
        rows.append({
            "asset_id": row["id"],
            "metadata": patch,
            "tags": json.loads(row["tags"] or "[]"),
        })

    manifest = {"schema_version": 1, "job": "garlasco_attribution_fix_20261222", "rows": rows}
    (HERE / "attribution-fix-manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False) + "\n")
    print("resolved videos:", json.dumps(resolved, ensure_ascii=False))
    print("still failed:", json.dumps(still_failed, ensure_ascii=False))
    print("manifest rows:", len(rows))
    for r in rows[:2]:
        print("\n--", r["asset_id"])
        print(r["metadata"]["vector_description"][:450])


if __name__ == "__main__":
    main()
