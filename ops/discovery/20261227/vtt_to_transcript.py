#!/usr/bin/env python3
"""Convert a YouTube auto-caption VTT into the canonical clips transcript JSON shape."""
from __future__ import annotations

import argparse
import json
import re
from pathlib import Path


def parse_ts(value: str) -> float:
    hours, minutes, rest = value.split(":")
    seconds, millis = rest.split(".")
    return int(hours) * 3600 + int(minutes) * 60 + int(seconds) + int(millis) / 1000


def clean_cues(path: Path) -> list[dict]:
    raw: list[tuple[float, float, str]] = []
    for block in re.split(r"\n\s*\n", path.read_text(encoding="utf-8")):
        lines = block.strip().splitlines()
        if len(lines) < 2 or "-->" not in lines[0]:
            continue
        left, right = lines[0].split(" --> ")[:2]
        start = parse_ts(left.strip())
        end = parse_ts(right.strip().split()[0])
        text = " ".join(
            re.sub(r"<[^>]+>", "", line.strip())
            for line in lines[1:]
            if line.strip()
        )
        text = re.sub(r"\s+", " ", text).strip()
        if text:
            raw.append((start, end, text))

    out: list[dict] = []
    last = ""
    for start, end, text in raw:
        if text == last:
            continue
        overlap = 0
        for size in range(min(len(last), len(text)), 0, -1):
            if last[-size:] == text[:size]:
                overlap = size
                break
        if overlap:
            text = text[overlap:]
        text = text.strip()
        if text:
            out.append({"start_ms": round(start * 1000), "end_ms": round(end * 1000), "text": text})
        last = (last + text).strip()
    return out


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--vtt", required=True)
    parser.add_argument("--video-id", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--language", default="en")
    args = parser.parse_args()

    cues = clean_cues(Path(args.vtt))
    data = {
        "ok": True,
        "video_id": args.video_id,
        "language": args.language,
        "source_language": args.language,
        "source_type": "auto_caption",
        "is_original": True,
        "translated": False,
        "provenance": "yt-dlp:auto-original",
        "attempts": 1,
        "provider": "yt-dlp:cookie-wrapper",
        "text": " ".join(c["text"] for c in cues),
        "cues": cues,
        "cue_count": len(cues),
        "window": {"start_sec": 0, "end_sec": 0},
    }
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(data, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"{args.video_id}: cues={len(cues)} out={out}")


if __name__ == "__main__":
    main()
