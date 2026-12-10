#!/usr/bin/env python3
"""Build the /api/clips/process payload for Q3FOSF662C0 (OTF Jam / Lil Durk).

Destination is the new Lil Durk folder inside Clips/Rap
(1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL); no per-video subfolder.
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

VID = "Q3FOSF662C0"
DEST = "1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL"  # Clips/Rap/Lil Durk
TITLE = "OTF Jam Explains How They Bullied Atlanta Rappers"
CHANNEL = "Trap Lore Ross"
SOURCE_DURATION = 995

PEOPLE = [
    "OTF Jam", "Lil Durk", "Young Thug", "21 Savage", "Lil Baby", "Future",
    "Lil Uzi Vert", "Key Glock", "Yo Gotti", "Moneybagg Yo", "Meek Mill",
    "Tee Grizzley", "Booker", "Gucci Mane", "Pooh Shiesty", "Big Scarr",
    "Big30", "Diddy", "Drake",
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
        "tags": ["lil durk", "otf jam", "rap", VID, kind],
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
    groups = (
        ("clips", "moment", (4, 120)),
        ("hook_clips_max_15s", "hook", (4, 15)),
        ("micro_clips", "micro", (4, 20)),
    )
    for key, kind, limits in groups:
        previous = -1
        for item in data[key]:
            start, end = secs(item["start"]), secs(item["end"])
            dur = end - start
            if not (limits[0] <= dur <= limits[1]):
                raise SystemExit(f"{key} {item['clip_id']} duration {dur}s outside {limits}")
            if start < previous:
                raise SystemExit(f"{key} {item['clip_id']} is out of order at {item['start']}")
            if end > SOURCE_DURATION:
                raise SystemExit(f"{key} {item['clip_id']} ends after source duration")
            previous = start
            if kind == "moment" and dur > 60:
                print(f"WARN: moment {item['clip_id']} is {dur}s (>60s editorial target), kept as provided")
            w = (kind, item["start"], item["end"])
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
    print(f"{VID}: clips={len(data['clips'])} hooks={len(data['hook_clips_max_15s'])} "
          f"micro={len(data['micro_clips'])} total={len(segs)}")


if __name__ == "__main__":
    main()
