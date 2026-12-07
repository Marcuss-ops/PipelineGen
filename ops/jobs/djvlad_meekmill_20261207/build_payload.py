#!/usr/bin/env python3
"""Build the canonical /api/clips/process payload from the editorial JSON.

Rules from internal/capabilities/assets/youtube/AGENTS.md:
  - the editorial JSON is NOT the endpoint payload: url + segments only;
  - topic -> name, summary -> summary, vector_description -> topics/tags;
  - clip_id is editorial only and is not sent;
  - destination stays nested under `destination`.

The target folder is the already-created Clips/Rap/Djvlad_meekMill folder;
create_subfolder=false keeps every clip flat in that folder.
"""

import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "source.json"
OUT = ROOT / "payload.json"

URL = "https://www.youtube.com/watch?v=QrJYPTnRvrU"
DESTINATION = {
    "folder_id": "1loE_sDBtmxss1c4XozteZnCtOkFKvmaO",
    "create_subfolder": False,
}


def parse_ts(value: str) -> int:
    parts = [int(p) for p in value.strip().split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    if len(parts) == 3:
        return parts[0] * 3600 + parts[1] * 60 + parts[2]
    raise ValueError(f"unsupported timestamp: {value!r}")


def keywords(vector_description: str) -> list[str]:
    seen = set()
    out = []
    for raw in re.split(r"[\s,;]+", vector_description.strip()):
        token = raw.strip(".,:;()[]{}\"'")
        if not token:
            continue
        key = token.lower()
        if key in seen:
            continue
        seen.add(key)
        out.append(token)
    return out


def make_segment(item: dict, category: str) -> dict:
    start = item["start"]
    end = item["end"]
    start_sec = parse_ts(start)
    end_sec = parse_ts(end)
    if end_sec <= start_sec:
        raise ValueError(f"clip {item['clip_id']} ({category}): end <= start")
    duration = end_sec - start_sec
    if not (4 <= duration <= 60):
        raise ValueError(
            f"clip {item['clip_id']} ({category}): duration {duration}s outside 4..60s"
        )
    words = keywords(item["vector_description"])
    segment = {
        "start": start,
        "end": end,
        "name": item["topic"],
        "category": category,
        "source_title": SOURCE_TITLE,
        "summary": item["summary"],
        "topics": words,
        "tags": words,
    }
    if category == "hook":
        segment["hook"] = item["summary"]
    return segment


src = json.loads(SOURCE.read_text())
SOURCE_TITLE = src["title"]

segments = []
for item in src["clips"]:
    segments.append(make_segment(item, "main"))
for item in src["hook_clips_max_15s"]:
    segments.append(make_segment(item, "hook"))
for item in src["micro_clips"]:
    segments.append(make_segment(item, "micro"))

payload = {
    "url": URL,
    "segments": segments,
    "destination": DESTINATION,
}

OUT.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")

print(f"wrote {OUT} with {len(segments)} segments")
for seg in segments:
    d = parse_ts(seg["end"]) - parse_ts(seg["start"])
    print(f"  {seg['category']:<5} {seg['start']} -> {seg['end']} ({d:>2}s) {seg['name']}")
