#!/usr/bin/env python3
"""Build the extra Yaya clips payload (same destination folder) and merge outputs."""
import json
import pathlib
import shutil
import build_payloads as bp

HERE = pathlib.Path(__file__).resolve().parent
ED = HERE / "editorial" / "yaya-eaAHXmTPJEA-more.json"
VID = "eaAHXmTPJEA"


def main():
    ed = json.load(open(ED))
    group = ed["group"]
    duration = bp.cues(group, VID)[1]
    cue_list, _ = bp.cues(group, VID)
    starts = [c[0] for c in cue_list]
    ends = [c[1] for c in cue_list]
    limits = {"clips": 40, "hooks": 15, "micro": 15}
    problems = []
    segments = []

    def vec_words(item):
        seen, out = set(), []
        for w in item["vector_description"].replace(",", " ").split():
            key = w.lower().strip(".;:")
            if len(key) <= 2 or key in bp.STOP or key in seen:
                continue
            seen.add(key)
            out.append(w)
        return out[:24]

    def add(kind, item, category):
        limit = limits[kind]
        start = bp.snap(bp.sec(item["start"]), starts, ends, duration)
        end = bp.snap(bp.sec(item["end"]), starts, ends, duration)
        dur = end - start
        if dur < bp.MIN_S:
            problems.append(f"{kind}-{item.get('clip_id') or item.get('hook_id') or item.get('micro_id')} durata {dur:.0f}s sotto il minimo")
            end = start + bp.MIN_S
            dur = bp.MIN_S
        if dur > limit:
            cap = start + limit
            inner = [e for e in ends if start + bp.MIN_S <= e <= cap + 0.5]
            end = max(inner) if inner else cap
            dur = end - start
            problems.append(
                f"{kind}-{item.get('clip_id') or item.get('hook_id') or item.get('micro_id')} dichiarata {bp.sec(item['end']) - bp.sec(item['start'])}s, "
                f"tagliata a {dur:.0f}s (max {limit}s)"
            )
        end = bp.round_end_down(end, start, limit)
        seg = {
            "start": bp.mmss(start),
            "end": bp.mmss(end),
            "name": item["topic"],
            "category": category,
            "source_title": ed["title"],
            "source_channel": ed.get("channel", ""),
            "summary": item["summary"],
            "topics": [item["topic"].strip("«» ")] + vec_words(item),
            "tags": vec_words(item),
            "speakers": ed["speakers"],
            "mentioned_people": ed.get("mentioned_people", []),
        }
        segments.append(seg)
        return seg

    for c in ed["clips"]:
        add("clips", c, "interview")
    for h in ed["hooks"]:
        add("hooks", h, "hook")
    for m in ed["micro"]:
        add("micro", m, "micro")

    payload = {
        "url": ed["video_url"],
        "strategy": "verify",
        "concurrency": 4,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {
            "folder_id": ed["folder_id"],
            "subfolder_name": ed["subfolder_name"],
            "create_subfolder": True,
        },
        "copyright": bp.COPYRIGHT,
        "segments": segments,
    }
    (HERE / "payloads").mkdir(exist_ok=True)
    (HERE / "output").mkdir(exist_ok=True)
    payload_path = HERE / "payloads" / f"{group}-{VID}-more.json"
    payload_path.write_text(json.dumps(payload, indent=1, ensure_ascii=False) + "\n")

    n_c, n_h = len(ed["clips"]), len(ed["hooks"])
    new_output = {
        "video_url": ed["video_url"],
        "title": ed["title"],
        "channel": ed.get("channel", ""),
        "subject": ed["celebrity"],
        "clips": [
            {
                "clip_id": c["clip_id"],
                "start": s["start"],
                "end": s["end"],
                "topic": c["topic"],
                "vector_description": c["vector_description"],
                "summary": c["summary"],
            }
            for c, s in zip(ed["clips"], segments[:n_c])
        ],
        "hook_clips": [
            {
                "hook_id": h["hook_id"],
                "start": s["start"],
                "end": s["end"],
                "topic": h["topic"],
                "vector_description": h["vector_description"],
                "summary": h["summary"],
            }
            for h, s in zip(ed["hooks"], segments[n_c:n_c + n_h])
        ],
        "micro_clips": [
            {
                "micro_id": m["micro_id"],
                "start": s["start"],
                "end": s["end"],
                "topic": m["topic"],
                "vector_description": m["vector_description"],
                "summary": m["summary"],
            }
            for m, s in zip(ed["micro"], segments[n_c + n_h:])
        ],
    }
    more_out = HERE / "output" / f"{group}-{VID}-more.json"
    more_out.write_text(json.dumps(new_output, indent=1, ensure_ascii=False) + "\n")

    # Keep original output as base; merge original + extra into the canonical output.
    base_path = HERE / "output" / f"{group}-{VID}.base.json"
    canonical = HERE / "output" / f"{group}-{VID}.json"
    if not base_path.exists():
        shutil.copy2(canonical, base_path)
    base = json.load(open(base_path))
    merged = dict(base)
    merged["clips"] = base["clips"] + new_output["clips"]
    merged["hook_clips"] = base["hook_clips"] + new_output["hook_clips"]
    merged["micro_clips"] = base["micro_clips"] + new_output["micro_clips"]
    canonical.write_text(json.dumps(merged, indent=1, ensure_ascii=False) + "\n")

    print(f"{VID} more: {len(segments)} segmenti -> {payload_path.name} (clips={n_c}, hooks={n_h}, micro={len(ed['micro'])})")
    for s in segments:
        d = bp.sec(s["end"]) - bp.sec(s["start"])
        print(f"  {s['category']:9} {s['start']}-{s['end']} ({d:2}s) {s['name'][:70]}")
    for p in problems:
        print("  ATTENZIONE", p)
    print(f"merged output: {len(merged['clips'])} clips, {len(merged['hook_clips'])} hooks, {len(merged['micro_clips'])} micro")


if __name__ == "__main__":
    main()
