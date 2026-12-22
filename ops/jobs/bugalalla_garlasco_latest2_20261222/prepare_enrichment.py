#!/usr/bin/env python3
"""Prepare dense vector enrichment for the 40 new Bugalalla/Garlasco clips.

Uses the canonical clip-job result (asset IDs + exact window) and the editorial
output (topic/summary) as payload metadata, then the shared Garlasco builder
produces the enrichment manifest in enrich/.
"""
from __future__ import annotations

import json
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
OUT = HERE / "enrich"
OUT.mkdir(exist_ok=True)


def main() -> None:
    result = json.loads((HERE / "job-result.json").read_text())["result"]
    ed = json.loads((HERE / "output" / "bugalalla-RcxlPOdvvXY.json").read_text())
    segments = ed["clips"] + ed["hook_clips"] + ed["micro_clips"]
    by_range = {(s["start"], s["end"]): s for s in segments}
    title = ed["title"]
    channel = ed["channel"] or "Bugalalla Crime"
    vid = ed["video_url"].split("v=")[-1]

    snapshot, payload_meta = [], {}
    found = 0
    for item in result["items"]:
        key = (item["start"], item["end"])
        seg = by_range.get(key)
        if not seg:
            print("WARN no editorial for", item["id"], key)
            continue
        found += 1
        topic = seg.get("topic") or item.get("name") or ""
        summary = seg.get("summary") or topic
        people = ed.get("mentioned_people") or []
        snapshot.append({
            "id": item["id"],
            "title": topic,
            "source_channel": channel,
            "source_title": title,
            "summary": summary,
        })
        payload_meta[item["id"]] = {
            "summary": summary,
            "topics": (seg.get("vector_description") or "").split(),
            "mentioned_people": people,
            "speakers": [],
            "source_channel": channel,
            "source_title": title,
            "name": topic,
        }

    def dump(name: str, obj) -> None:
        (OUT / name).write_text(json.dumps(obj, ensure_ascii=False) + "\n")

    dump("analysis-snapshot.json", snapshot)
    dump("payload_meta.json", payload_meta)
    dump("video_meta.json", {vid: {"source_channel": channel, "source_title": title}})
    dump("garlasco_videos.json", {"videos": [{"id": vid}]})
    print("prepared", found, "clips of", len(result["items"]))


if __name__ == "__main__":
    main()
