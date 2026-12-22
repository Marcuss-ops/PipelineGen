#!/usr/bin/env python3
"""Build payload_meta.json + video_meta.json (fallback) for the 195 Garlasco
source videos.

Scans every clip payload under ops/jobs (dict with url + segments) whose
YouTube video id is one of the Garlasco corpus videos and keys the segment
metadata by asset ID (yt_<video_id>_<start>_<end>_v1).

Then run fetch_video_meta.py to complete title/channel through YouTube oEmbed.
"""
from __future__ import annotations

import glob
import json
import pathlib
import re

HERE = pathlib.Path(__file__).resolve().parent
JOBS_DIR = HERE.parent


def sec(ts) -> int:
    parts = [int(x) for x in str(ts).split(":")]
    return parts[0] * 60 + parts[1] if len(parts) == 2 else parts[0] * 3600 + parts[1] * 60 + parts[2]


def main() -> None:
    vids = {v["id"] for v in json.loads((HERE / "garlasco_videos.json").read_text())["videos"]}
    meta: dict[str, dict] = {}
    video_meta: dict[str, dict] = {}
    seen_jobs: dict[str, str] = {}
    for path in glob.glob(str(JOBS_DIR / "**" / "payloads" / "*.json"), recursive=True):
        job = pathlib.Path(path).parent.parent.name
        try:
            payload = json.loads(pathlib.Path(path).read_text())
        except Exception:
            continue
        if not isinstance(payload, dict) or not payload.get("segments"):
            continue
        urls = [payload.get("url")] if isinstance(payload.get("url"), str) else []
        for seg in payload.get("segments") or []:
            if isinstance(seg, dict) and isinstance(seg.get("url"), str):
                urls.append(seg["url"])
        found_vid = None
        for u in urls:
            m = re.search(r"[?&]v=([A-Za-z0-9_-]{11})|youtu\.be/([A-Za-z0-9_-]{11})", u)
            if m and (m.group(1) or m.group(2)) in vids:
                found_vid = m.group(1) or m.group(2)
                break
        if not found_vid:
            continue
        vid = found_vid
        seen_jobs[vid] = job
        for seg in payload.get("segments") or []:
            if not isinstance(seg, dict):
                continue
            try:
                asset_id = f"yt_{vid}_{sec(seg['start'])}_{sec(seg['end'])}_v1"
            except Exception:
                continue
            rec = {
                "name": seg.get("name", ""),
                "summary": seg.get("summary", ""),
                "topics": seg.get("topics") or [],
                "tags": seg.get("tags") or [],
                "source_title": seg.get("source_title", ""),
                "source_channel": seg.get("source_channel", ""),
                "speakers": seg.get("speakers") or [],
                "mentioned_people": seg.get("mentioned_people") or [],
                "job": job,
            }
            prev = meta.get(asset_id)
            if prev is None or (len(rec["summary"]) + 60 * bool(rec["source_channel"])
                                > len(prev["summary"]) + 60 * bool(prev["source_channel"])):
                meta[asset_id] = rec
            vm = video_meta.setdefault(vid, {"source_title": "", "source_channel": "", "clips": 0, "job": job})
            vm["clips"] += 1
            if not vm["source_title"] and rec["source_title"]:
                vm["source_title"] = rec["source_title"]
            if not vm["source_channel"] and rec["source_channel"]:
                vm["source_channel"] = rec["source_channel"]
    (HERE / "payload_meta.json").write_text(json.dumps(meta, ensure_ascii=False, indent=0) + "\n")
    (HERE / "video_meta_payload.json").write_text(json.dumps(video_meta, ensure_ascii=False, indent=1) + "\n")
    missing = sorted(vid for vid in vids if vid not in video_meta)
    no_channel = sorted(vid for vid, v in video_meta.items() if not v["source_channel"])
    print(f"payload assets={len(meta)} videos={len(video_meta)}/{len(vids)} "
          f"missing={len(missing)} no_channel={len(no_channel)}")


if __name__ == "__main__":
    main()
