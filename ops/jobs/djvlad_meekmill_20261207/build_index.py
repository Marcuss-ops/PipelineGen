#!/usr/bin/env python3
"""Build a cutting-room index of the new clips, grouped by video and category.

Reads videos/<vid>.json (editorial source), payload.<vid>.json (submitted
segments) and job.<vid>.latest.json (job result with Drive ids) for every
video in NEW_VIDEOS, plus the previous batch (PREVIOUS_VIDEOS) as an appendix.

Outputs:
  CLIP-INDEX.md    human-readable index grouped by video -> hook/main/micro
  clip_index.json  machine-readable version of the same data
"""

import glob
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
NEW_VIDEOS = [
    "QKQkF_pCcJM",
    "SmQVtzHoU0U",
    "Ynj_oBtqHpo",
    "nJEvj5lXRzw",
    "o7KfV7Z7Lfc",
    "tG31FKjAhh4",
]
PREVIOUS_VIDEOS = ["QrJYPTnRvrU"]
CATEGORY_LABEL = {"main": "Clip principali", "hook": "Hook (max 15s)", "micro": "Micro-clip"}
CATEGORY_ORDER = ["hook", "main", "micro"]
DRIVE_FOLDER = "1loE_sDBtmxss1c4XozteZnCtOkFKvmaO"


def hhmmss(seconds):
    seconds = int(seconds)
    return f"{seconds // 3600:02d}:{seconds % 3600 // 60:02d}:{seconds % 60:02d}"


def to_seconds(value):
    parts = [int(p) for p in str(value).split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


def load_video(vid):
    editorial = json.loads((ROOT / "videos" / f"{vid}.json").read_text())
    payload_files = sorted(ROOT.glob(f"payload.{vid}.json"))
    payload = json.loads(payload_files[0].read_text()) if payload_files else None
    job_path = ROOT / f"job.{vid}.latest.json"
    if not job_path.exists():
        return None
    body = json.loads(job_path.read_text())
    job = body.get("job", body)
    result = job.get("result") or {}
    items = result.get("items") or []
    if payload:
        segments = payload["segments"]
        if len(segments) != len(items):
            print(f"WARN {vid}: {len(segments)} segments vs {len(items)} items", file=sys.stderr)
        for seg, item in zip(segments, items):
            if seg["start"] != item["start"] or seg["end"] != item["end"]:
                print(
                    f"WARN {vid}: positional mismatch at {seg['start']}-{seg['end']} "
                    f"vs {item['start']}-{item['end']}",
                    file=sys.stderr,
                )
    else:
        # Previous batch: derive categories from the editorial file order.
        segments = []
        for category, key in (("main", "clips"), ("hook", "hook_clips_max_15s"), ("micro", "micro_clips")):
            for clip in editorial.get(key) or []:
                segments.append({**clip, "category": category})

    entries = []
    for index, (seg, item) in enumerate(zip(segments, items)):
        entries.append(
            {
                "index": index,
                "video_id": vid,
                "category": seg["category"],
                "start": item["start"],
                "end": item["end"],
                "start_seconds": to_seconds(item["start"]),
                "end_seconds": to_seconds(item["end"]),
                "duration_seconds": item.get("duration_seconds")
                or to_seconds(item["end"]) - to_seconds(item["start"]),
                "name": item.get("name") or seg.get("name"),
                "summary": seg.get("summary") or item.get("summary") or "",
                "hook": seg.get("hook", ""),
                "filename": item.get("filename"),
                "drive_file_id": item.get("drive_file_id"),
                "drive_link": item.get("drive_link"),
                "local_path": item.get("local_path"),
                "status": item.get("status"),
            }
        )
    return {
        "video_id": vid,
        "title": editorial["title"],
        "video_url": editorial["video_url"],
        "job_id": job.get("id") or job.get("job_id"),
        "job_status": job.get("status"),
        "entries": entries,
        "segments_submitted": len(segments),
        "items_delivered": len(items),
    }


def main():
    videos = []
    for vid in NEW_VIDEOS + PREVIOUS_VIDEOS:
        data = load_video(vid)
        if data is None:
            print(f"ERROR missing job result for {vid}", file=sys.stderr)
            return 1
        videos.append(data)

    new_videos = [v for v in videos if v["video_id"] in NEW_VIDEOS]
    previous_videos = [v for v in videos if v["video_id"] in PREVIOUS_VIDEOS]

    missing = []
    total_new = 0
    for video in new_videos:
        total_new += len(video["entries"])
        if video["items_delivered"] != video["segments_submitted"]:
            missing.append(
                {
                    "video_id": video["video_id"],
                    "submitted": video["segments_submitted"],
                    "delivered": video["items_delivered"],
                    "failed": [e for e in video["entries"] if e["status"] != "processed"],
                }
            )

    lines = []
    lines.append("# Indice clip - Djvlad / Meek Mill")
    lines.append("")
    lines.append(
        f"Nuove clip indicizzate: **{total_new}** su 166 attese, da {len(new_videos)} video. "
        f"Cartella Drive: [Djvlad_meekMill](https://drive.google.com/drive/folders/{DRIVE_FOLDER})."
    )
    lines.append("")
    lines.append("## Riepilogo")
    lines.append("")
    lines.append("| Video | Titolo | Job | Principali | Hook | Micro | Totale |")
    lines.append("| --- | --- | --- | ---: | ---: | ---: | ---: |")
    for video in new_videos:
        counts = {c: sum(1 for e in video["entries"] if e["category"] == c) for c in CATEGORY_ORDER}
        lines.append(
            f"| `{video['video_id']}` | {video['title']} | `{video['job_id']}` "
            f"| {counts['main']} | {counts['hook']} | {counts['micro']} | {len(video['entries'])} |"
        )
    lines.append("")

    for video in new_videos:
        lines.append(f"## {video['title']}")
        lines.append("")
        lines.append(f"- Video: {video['video_url']}")
        lines.append(f"- Job: `{video['job_id']}` ({video['job_status']})")
        lines.append("")

        hooks = [e for e in video["entries"] if e["category"] == "hook"]
        mains = [e for e in video["entries"] if e["category"] == "main"]

        lines.append("### Hook e clip principale di riferimento")
        lines.append("")
        lines.append("| Hook | Durata | Usa con (clip principale che lo contiene) |")
        lines.append("| --- | --- | --- |")
        for hook in hooks:
            contained = [
                m
                for m in mains
                if m["start_seconds"] <= hook["start_seconds"] and hook["end_seconds"] <= m["end_seconds"]
            ]
            if contained:
                parent_text = "<br>".join(
                    f"[{m['name']}]({m['drive_link']}) ({m['duration_seconds']}s)" for m in contained
                )
            else:
                overlapping = [
                    m
                    for m in mains
                    if min(m["end_seconds"], hook["end_seconds"])
                    > max(m["start_seconds"], hook["start_seconds"])
                ]
                overlapping.sort(
                    key=lambda m: min(m["end_seconds"], hook["end_seconds"])
                    - max(m["start_seconds"], hook["start_seconds"]),
                    reverse=True,
                )
                if overlapping:
                    parent_text = "<br>".join(
                        f"[{m['name']}]({m['drive_link']}) ({m['duration_seconds']}s, overlap parziale)"
                        for m in overlapping[:1]
                    )
                elif mains:
                    nearest = min(
                        mains,
                        key=lambda m: min(
                            abs(m["start_seconds"] - hook["end_seconds"]),
                            abs(hook["start_seconds"] - m["end_seconds"]),
                        ),
                    )
                    parent_text = (
                        f"[{nearest['name']}]({nearest['drive_link']}) "
                        f"({nearest['duration_seconds']}s, clip adiacente)"
                    )
                else:
                    parent_text = "-"
            lines.append(
                f"| [{hook['name']}]({hook['drive_link']}) `{hook['start']}-{hook['end']}` "
                f"| {hook['duration_seconds']}s | {parent_text} |"
            )
        lines.append("")

        for category in ("main", "micro"):
            entries = [e for e in video["entries"] if e["category"] == category]
            if not entries:
                continue
            lines.append(f"### {CATEGORY_LABEL[category]} ({len(entries)})")
            lines.append("")
            lines.append("| # | In/Out | Durata | Titolo | File |")
            lines.append("| ---: | --- | ---: | --- | --- |")
            for number, entry in enumerate(entries, 1):
                lines.append(
                    f"| {number} | `{entry['start']}` - `{entry['end']}` | {entry['duration_seconds']}s "
                    f"| {entry['name']} | [mp4]({entry['drive_link']}) |"
                )
            lines.append("")

    if previous_videos:
        lines.append("## Appendice - batch precedente")
        lines.append("")
        for video in previous_videos:
            counts = {c: sum(1 for e in video["entries"] if e["category"] == c) for c in CATEGORY_ORDER}
            lines.append(
                f"- `{video['video_id']}` - {video['title']}: {len(video['entries'])} clip "
                f"({counts['main']} principali, {counts['hook']} hook, {counts['micro']} micro), "
                f"job `{video['job_id']}`."
            )
        lines.append("")

    (ROOT / "CLIP-INDEX.md").write_text("\n".join(lines) + "\n")
    (ROOT / "clip_index.json").write_text(
        json.dumps(
            {
                "drive_folder_id": DRIVE_FOLDER,
                "total_new_clips": total_new,
                "expected_new_clips": 166,
                "videos": videos,
                "missing": missing,
            },
            indent=2,
            ensure_ascii=False,
        )
        + "\n"
    )

    print(f"new clips indexed: {total_new}/166")
    for video in new_videos:
        counts = {c: sum(1 for e in video["entries"] if e["category"] == c) for c in CATEGORY_ORDER}
        print(
            f"  {video['video_id']} main={counts['main']} hook={counts['hook']} "
            f"micro={counts['micro']} total={len(video['entries'])}"
        )
    if missing:
        print("MISSING:", json.dumps(missing, ensure_ascii=False))
        return 2
    print("all 166 new clips present and processed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
