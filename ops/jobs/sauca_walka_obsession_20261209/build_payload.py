#!/usr/bin/env python3
"""Build the /api/clips/process payload for RbqkMSu2Si4.

Destination is the EXISTING Sauca Walka folder inside Clips/Rap
(1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l); no per-video subfolder.
"""
from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "output"
SEG = ROOT / "segments"
PAY = ROOT / "payloads"
SEG.mkdir(exist_ok=True)
PAY.mkdir(exist_ok=True)

VID = "RbqkMSu2Si4"
DEST = "1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l"  # Clips/Rap/Sauca Walka
TITLE = "Sauce Walka’s Obsession With Pimping Might Cost Him Everything"
CHANNEL = "Trap Lore Clips"

PEOPLE = [
    "Sauce Walka", "Albert Walker", "Sancho Saucy", "Papa Sauce", "GoYayo",
    "Bran Bran", "Seso P", "Latorian Hunt", "Jayden Dandridge", "Kevin Brown",
    "Drake", "Jay-Z", "Travis Scott", "ASAP Rocky", "Bun B", "Pimp C",
    "DJ Screw", "OG Ron C", "Boy Wonder", "Tupac", "Migos", "Kylie",
    "Bambi", "Trae the Truth", "Kendrick Lamar",
]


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


def people_for(text: str) -> list[str]:
    low = text.lower()
    found = []
    for name in PEOPLE:
        if name.lower() in low and name not in found:
            found.append(name)
    return found


def segment(kind: str, item: dict) -> dict:
    desc = item["vector_description"]
    topic = item["topic"]
    seg = {
        "start": fmt(item["start"]),
        "end": fmt(item["end"]),
        "name": topic,
        "category": {"moment": "celebrity_interview", "hook": "hook", "micro": "micro_clip"}[kind],
        "summary": item["summary"],
        "tags": ["sauce walka", "tsf", VID, kind],
        "topics": [topic],
        "mentioned_people": people_for(topic + " " + desc + " " + item["summary"]),
        "source_title": TITLE,
        "source_channel": CHANNEL,
        "description": desc,
        "texts": [{
            "language_code": "it",
            "source_type": "provided",
            "is_original": True,
            "description": desc,
            "summary": item["summary"],
            "title": topic,
        }],
    }
    if kind == "hook":
        seg["kind"] = "hook"
    return seg


def main() -> None:
    data = json.loads((OUT / f"{VID}.json").read_text())
    segs, windows = [], set()
    for key, kind in (("clips", "moment"), ("hooks", "hook"), ("microclips", "micro")):
        for item in data[key]:
            dur = secs(item["end"]) - secs(item["start"])
            limits = {"moment": (4, 60), "hook": (4, 15), "micro": (4, 20)}[kind]
            if not (limits[0] <= dur <= limits[1]):
                raise SystemExit(f"{key} {item['clip_id']} duration {dur}s outside {limits}")
            w = (item["start"], item["end"])
            if w in windows:
                raise SystemExit(f"duplicate window {w}")
            windows.add(w)
            segs.append(segment(kind, item))
    (SEG / f"{VID}.json").write_text(json.dumps(segs, ensure_ascii=False, indent=2) + "\n")
    payload = {
        "url": data["video_url"],
        "strategy": "verify",
        "concurrency": 3,
        "keep_audio": True,
        "write_summary": True,
        "destination": {
            "folder_id": DEST,
            "create_subfolder": False,
        },
        "segments": segs,
    }
    (PAY / f"{VID}.json").write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    print(f"{VID}: clips={len(data['clips'])} hooks={len(data['hooks'])} "
          f"micro={len(data['microclips'])} total={len(segs)}")


if __name__ == "__main__":
    main()
