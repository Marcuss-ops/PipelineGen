#!/usr/bin/env python3
"""Build the /api/clips/process payload for a Coronasland editorial JSON.

The editorial JSON carries three groups:
  * clips               -> main clips
  * hook_clips_max_15s  -> hooks (<= 15s)
  * micro_clips         -> micro clips

Output: payload.<videoID>.json with a flat Drive destination.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
VID = "cWFPXuq0JiA"
CHANNEL = "Fabrizio Corona"

# (json key, segment category, min seconds, max seconds)
GROUPS = (
    ("clips", "clip", 4, 600),
    ("hook_clips_max_15s", "hook", 4, 15),
    ("micro_clips", "micro_clip", 4, 20),
)


def secs(ts: str) -> int:
    parts = [int(p) for p in ts.strip().split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


def fmt(ts: str) -> str:
    parts = [int(p) for p in ts.strip().split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return f"{parts[0]:02d}:{parts[1]:02d}:{parts[2]:02d}"


def segment(kind: str, item: dict, title: str, vid: str) -> dict:
    desc = item["vector_description"]
    topic = item["topic"]
    name = f"Hook: {topic}" if kind == "hook" and not topic.startswith("Hook") else topic
    return {
        "start": fmt(item["start"]),
        "end": fmt(item["end"]),
        "name": name,
        "category": kind,
        "source_title": title,
        "source_channel": CHANNEL,
        "summary": item["summary"],
        "description": desc,
        "tags": ["coronasland", "fabrizio corona", "saggezza", vid, kind],
        "topics": [topic],
        "texts": [
            {
                "language_code": "it",
                "source_language_code": "it",
                "source_type": "provided",
                "is_original": True,
                "title": topic,
                "description": desc,
                "summary": item["summary"],
            }
        ],
    }


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--folder-id", required=True, help="Drive destination folder id")
    ap.add_argument("--video", default=VID, help="YouTube video id / editorial json stem")
    ap.add_argument("--out", help="output path (default payload.<video>.json)")
    args = ap.parse_args()

    source = HERE / f"{args.video}.json"
    out = Path(args.out) if args.out else HERE / f"payload.{args.video}.json"
    data = json.loads(source.read_text())
    segments = []
    windows = set()
    for key, kind, min_s, max_s in GROUPS:
        for item in data[key]:
            dur = secs(item["end"]) - secs(item["start"])
            if not (min_s <= dur <= max_s):
                raise SystemExit(f"{key} clip {item['clip_id']}: {dur}s outside [{min_s},{max_s}]")
            window = (item["start"], item["end"])
            if window in windows:
                raise SystemExit(f"duplicate window {window}")
            windows.add(window)
            segments.append(segment(kind, item, data["title"], args.video))

    payload = {
        "url": data["video_url"],
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "destination": {"folder_id": args.folder_id, "create_subfolder": False},
        "segments": segments,
    }
    out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    counts = {k: len(data[k]) for k, *_ in GROUPS}
    print(f"{args.video}: {counts} total={len(segments)} -> {out}")


if __name__ == "__main__":
    main()
