#!/usr/bin/env python3
"""Build POST /api/clips/process payloads from plan.analysts.json.

Destination: Clip/Boxe/Tyson Fury/TysonFuryAj (1Vyr9l8m8CZYPsV9FR8GQK3HP3UWRVAiy), flat.
Wire shape: internal/capabilities/youtube/dto/types.go::ExtractRequest.
Every clip/hook/micro entry becomes one segment; the caller's topic stays the
segment name so the Hook/MicroClip prefixes survive into the clip files.
"""
import json
import pathlib

DESTINATION = "1Vyr9l8m8CZYPsV9FR8GQK3HP3UWRVAiy"
CATEGORY = "boxe"


def to_seconds(value: str) -> int:
    seconds = 0
    for part in value.split(":"):
        seconds = seconds * 60 + int(part)
    return seconds


def main() -> None:
    here = pathlib.Path(__file__).resolve().parent
    plan = json.loads((here / "plan.analysts.json").read_text())
    for video in plan["videos"]:
        segments = []
        for key in ("clips", "hook_clips", "micro_clips"):
            for item in video[key]:
                assert to_seconds(item["end"]) - to_seconds(item["start"]) >= 4, item
                segments.append({
                    "start": item["start"],
                    "end": item["end"],
                    "name": item["topic"],
                    "category": CATEGORY,
                    "source_title": video["title"],
                    "summary": item["summary"],
                    "topics": [item["topic"]],
                })
        payload = {
            "url": video["video_url"],
            "segments": segments,
            "force_keyframes": True,
            "concurrency": 4,
            "destination": {"folder_id": DESTINATION},
        }
        vid = video["video_url"].split("v=")[1]
        path = here / f"payload.{vid}.json"
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        print(f"{path.name}: {len(segments)} segments")


if __name__ == "__main__":
    main()
