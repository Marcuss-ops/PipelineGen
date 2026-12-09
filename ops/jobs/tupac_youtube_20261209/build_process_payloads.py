#!/usr/bin/env python3
"""Build /api/clips/process payloads from the 10 editorial JSON files.

- clips[]      -> kind=moment, category=celebrity_interview (4-60s)
- hooks[]      -> kind=hook,   category=hook                (4-15s)
- microclips[] -> kind=micro,  category=micro_clip          (4-20s)
"""
from __future__ import annotations

import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "output"
SEG = ROOT / "segments"
PAY = ROOT / "payloads"
SEG.mkdir(exist_ok=True)
PAY.mkdir(exist_ok=True)

DEST = "1LuECuZcd8kSU42_76vARm1b4JoeVt5cH"  # Clips/Rap/Tupac Files

META = {
    "a1tHoalGgso": ("ANGIE MARTINEZ FULL 2PAC INTERVIEW, MAY 19, 1996", "2Pac Unlimited", "Angie Martinez 1996"),
    "P4KzhCY8QhE": ("Suge Knight Says Tupac Tapes May Have Brought Him, Biggie and Diddy Together | TMZ", "TMZ", "Suge Knight TMZ"),
    "AVcf0lcchlc": ("2Pac Was Getting At Jay-Z | Napoleon | The Art Of Dialogue", "The Art Of Dialogue", "Napoleon Jay-Z"),
    "5f-EFWtN4fs": ("Nas Speaks Out on Tupac's Angie Martinez Interview | ViralMedia", "ViralMedia", "Nas Angie Tapes"),
    "Lavj5n6flPw": ("Spice 1: Tupac Told Me What He Heard Lil Cease Say | Cam Capone News", "Cam Capone News", "Spice 1 Lil Cease"),
    "PHchdmmJi5k": ("Angie Martinez Panics After Getting Exposed For Betraying Tupac | Poetik Flakko", "Poetik Flakko", "Poetik Flakko Angie"),
    "CUZuSqH14WY": ("Tony Yayo & Uncle Murda break down Tupac's LEAKED interview | The Real Report Uncensored", "The Real Report Uncensored", "Yayo Murda 2Pac"),
    "CYmH2mEFZPQ": ("Angie Martinez Releases The Full 2-Hour Interview With 2Pac | Breakfast Club", "Breakfast Club Power 105.1 FM", "Breakfast Club Tapes"),
    "GaYUNYiDXH8": ("Eyewitness Who Saw Faith Evans Enter 2Pac Bedroom | The Art Of Dialogue", "The Art Of Dialogue", "Faith Evans Eyewitness"),
    "glKKFn8XyyE": ("2pac Tapes BREAKDOWN | Joe Budden | JBTV After Hours", "JBTV After Hours", "Joe Budden Tapes"),
}

PEOPLE = [
    "Tupac", "2Pac", "Biggie", "Notorious B.I.G.", "Puffy", "Diddy", "Suge Knight",
    "Faith Evans", "Angie Martinez", "Nas", "Jay-Z", "Lil Cease", "Mobb Deep",
    "Napoleon", "Spice 1", "Joe Budden", "Charlamagne", "Wallo", "DJ Vlad",
    "Dream Hampton", "Monie Love", "Stretch", "Haitian Jack", "Jimmy Henchman",
    "Snoop Dogg", "Dr. Dre", "Method Man", "Redman", "Tony Yayo", "Uncle Murda",
    "Big Syke", "Allen Iverson", "Black Rob", "Ed Lover", "Wendy Williams",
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


def segment(kind: str, item: dict, video_id: str, title: str, channel: str) -> dict:
    desc = item["vector_description"]
    topic = item["topic"]
    seg = {
        "start": fmt(item["start"]),
        "end": fmt(item["end"]),
        "name": topic,
        "category": {"moment": "celebrity_interview", "hook": "hook", "micro": "micro_clip"}[kind],
        "summary": item["summary"],
        "tags": ["tupac", "2pac", video_id, kind],
        "topics": [topic],
        "mentioned_people": people_for(topic + " " + desc + " " + item["summary"]),
        "source_title": title,
        "source_channel": channel,
        # Optional human description; the canonical vector text is texts[].description.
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
    ids = [v.strip() for v in (ROOT / "ids.txt").read_text().splitlines() if v.strip()]
    report = []
    for vid in ids:
        data = json.loads((OUT / f"{vid}.json").read_text())
        title, channel, subfolder = META[vid]
        segs, windows = [], set()
        for key, kind in (("clips", "moment"), ("hooks", "hook"), ("microclips", "micro")):
            for item in data[key]:
                dur = secs(item["end"]) - secs(item["start"])
                limits = {"moment": (4, 60), "hook": (4, 15), "micro": (4, 20)}[kind]
                if not (limits[0] <= dur <= limits[1]):
                    raise SystemExit(f"{vid} {key} {item['clip_id']} duration {dur}s outside {limits}")
                if dur <= 0:
                    raise SystemExit(f"{vid} {key} {item['clip_id']} non-positive duration")
                w = (item["start"], item["end"])
                if w in windows:
                    raise SystemExit(f"{vid} duplicate window {w}")
                windows.add(w)
                segs.append(segment(kind, item, vid, title, channel))
        (SEG / f"{vid}.json").write_text(json.dumps(segs, ensure_ascii=False, indent=2) + "\n")
        payload = {
            "url": data["video_url"],
            "strategy": "verify",
            "concurrency": 3,
            "keep_audio": True,
            "write_summary": True,
            "destination": {
                "folder_id": DEST,
                "create_subfolder": True,
                "subfolder_name": subfolder,
            },
            "segments": segs,
        }
        (PAY / f"{vid}.json").write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        report.append((vid, len(data["clips"]), len(data["hooks"]), len(data["microclips"]), len(segs)))
    print(f"{'video':14} {'mom':>4} {'hook':>5} {'micro':>6} {'total':>6}")
    for row in report:
        print(f"{row[0]:14} {row[1]:>4} {row[2]:>5} {row[3]:>6} {row[4]:>6}")
    print(f"TOTAL segments: {sum(r[4] for r in report)}")


if __name__ == "__main__":
    main()
