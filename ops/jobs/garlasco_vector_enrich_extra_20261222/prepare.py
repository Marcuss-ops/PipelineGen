#!/usr/bin/env python3
"""Prepare the leftover Garlasco clip enrichment (older job IDs and Drive aliases).

Input: assets-raw.json dumped from media_assets with dbsql.go.
Output:
  * copy-manifest.json          aliases whose catalog_asset is already enriched
  * analysis-snapshot.json      clips that need a new description
  * payload_meta.json           metadata reconstructed from the catalog
  * video_meta.json             exact source title/channel per video
  * garlasco_videos.json        video list for the shared builder
  * prepare-summary.json        audit of the classification
"""
from __future__ import annotations

import json
import pathlib
import re
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
PREV = HERE.parent / "garlasco_vector_enrich_20261222"


def as_dict(raw: str) -> dict:
    try:
        obj = json.loads(raw)
        return obj if isinstance(obj, dict) else {}
    except Exception:
        return {}


def video_id_from(asset_id: str, meta: dict, source_url: str) -> str:
    vid = str(meta.get("video_id") or meta.get("source_video") or "")
    if not vid:
        m = re.search(r"(?:v=|watch\?v=)([A-Za-z0-9_-]{11})", source_url or "")
        if m:
            vid = m.group(1)
    if not vid:
        m = re.match(r"yt_([A-Za-z0-9_-]{11})_", asset_id)
        if m:
            vid = m.group(1)
    if not vid and len(asset_id) > 11:
        # legacy IDs such as yt_qkp1IwW7vvQ__... or <drive>_<youtube>
        for token in asset_id.split("_"):
            if len(token) == 11 and re.fullmatch(r"[A-Za-z0-9_-]{11}", token):
                vid = token
                break
    return vid


def fetch_meta(vid: str) -> tuple[str, str]:
    if not vid:
        return "", ""
    proc = subprocess.run(
        ["yt-dlp", "--skip-download", "--print", "%(channel)s|%(title)s",
         f"https://www.youtube.com/watch?v={vid}"],
        capture_output=True, text=True, timeout=45, check=False,
    )
    if proc.returncode != 0:
        return "", ""
    channel, _, title = proc.stdout.strip().partition("|")
    return channel.strip(), title.strip()


def main() -> None:
    rows = json.loads((HERE / "assets-raw.json").read_text())
    miss = [r for r in rows if r["kind"] == "miss"]
    targets = {r["id"]: as_dict(r["meta"]) for r in rows if r["kind"] == "target"}
    enriched = {
        r["id"]: r for r in json.loads((PREV / "verify-final.json").read_text())["rows"]
        if r["index_state"] != "DELETED"
    }

    copy_rows, snapshot, payload_meta, video_meta, vids = [], [], {}, {}, set()
    unresolved: list[dict] = []
    for row in miss:
        aid = row["id"]
        meta = as_dict(row["meta"])
        cat = row.get("cat") or ""
        target = targets.get(cat) or {}
        if target.get("vector_description"):
            patch = {k: target[k] for k in (
                "description", "vector_description", "topics", "tags", "summary",
                "source_title", "source_channel", "mentioned_people",
            ) if k in target}
            tags = (enriched.get(cat) or {}).get("tags") or ""
            copy_rows.append({
                "asset_id": aid,
                "metadata": patch,
                **({"tags": json.loads(tags)} if tags else {}),
            })
            continue

        vid = video_id_from(aid, meta, str(meta.get("source_url") or ""))
        if vid:
            vids.add(vid)
        channel = str(meta.get("source_channel") or target.get("source_channel") or (video_meta.get(vid) or {}).get("source_channel") or "")
        title = str(meta.get("source_title") or target.get("source_title") or (video_meta.get(vid) or {}).get("source_title") or "")
        if vid and (not channel or not title):
            ch, ti = fetch_meta(vid)
            channel = channel or ch
            title = title or ti
            video_meta[vid] = {
                "source_channel": channel, "source_title": title,
                **(video_meta.get(vid) or {}),
            }
        if not channel or not title:
            unresolved.append({"asset_id": aid, "video_id": vid})

        summary = str(meta.get("summary") or target.get("summary") or row.get("name") or "")
        topics = meta.get("topics") or target.get("topics") or []
        if isinstance(topics, str):
            try:
                topics = json.loads(topics)
            except Exception:
                topics = [topics]
        payload_meta[aid] = {
            "summary": summary,
            "topics": topics,
            "mentioned_people": meta.get("mentioned_people") or [],
            "speakers": meta.get("speakers") or [],
            "source_channel": channel,
            "source_title": title,
            "name": row.get("name") or "",
            "source_url": meta.get("source_url") or "",
        }
        snapshot.append({
            "id": aid,
            "title": row.get("name") or "",
            "source_channel": channel,
            "source_title": title,
            "summary": summary,
        })

    def dump(name: str, obj) -> None:
        (HERE / name).write_text(json.dumps(obj, ensure_ascii=False) + "\n")

    dump("copy-manifest.json", {"schema_version": 1, "job": "garlasco_extra_copy_20261222", "rows": copy_rows})
    dump("analysis-snapshot.json", snapshot)
    dump("payload_meta.json", payload_meta)
    dump("video_meta.json", video_meta)
    dump("garlasco_videos.json", {"videos": [{"id": v} for v in sorted(vids)]})
    dump("prepare-summary.json", {
        "miss_total": len(miss),
        "copy_rows": len(copy_rows),
        "builder_rows": len(snapshot),
        "videos": len(vids),
        "unresolved_source": unresolved,
    })
    print(json.dumps({k: v for k, v in json.loads((HERE / "prepare-summary.json").read_text()).items()
                      if k != "unresolved_source"}, indent=1))
    print("unresolved source:", len(unresolved))


if __name__ == "__main__":
    main()
