#!/usr/bin/env python3
"""Esporta il JSON editoriale finale del batch 2026-12-08.

Legge spec.<video>.json e produce clips-20261208.json con lo schema richiesto:
video_url, title, clips[{clip_id,start,end,topic,vector_description,summary}].
I timestamp sono MM:SS con i minuti totali (es. 63:30 per 1:03:30).
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
BLOCKED = {
    "video_url": "https://www.youtube.com/watch?v=yb2SMVgbs1g",
    "title": "Titolo non disponibile (video geo-bloccato in Italia)",
    "clips": [],
    "note": (
        "Video non scaricabile: YouTube risponde «The uploader has not made this "
        "video available in your country. This video is available in Italy». "
        "Nessuna clip inventata; serve una VPN/proxy italiano per elaborarlo."
    ),
}


def sec(stamp):
    p = [int(x) for x in stamp.split(":")]
    return p[0] * 3600 + p[1] * 60 + p[2] if len(p) == 3 else p[0] * 60 + p[1]


def mmss(stamp):
    s = sec(stamp)
    return f"{s // 60:02d}:{s % 60:02d}"


def video(vid):
    spec = json.load(open(os.path.join(HERE, f"spec.{vid}.json")))
    clips = []
    for i, c in enumerate(spec["clips"], start=1):
        clips.append({
            "clip_id": i,
            "start": mmss(c["start"]),
            "end": mmss(c["end"]),
            "topic": c["topic"],
            "vector_description": c["vector"],
            "summary": c["summary"],
        })
    return {
        "video_url": f"https://www.youtube.com/watch?v={vid}",
        "title": spec["source_title"],
        "clips": clips,
    }


def main():
    out = [video("86bZE_HwGn8"), video("ZOn-lIJ9Dic"), BLOCKED]
    path = os.path.join(HERE, "clips-20261208.json")
    with open(path, "w") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=2)
    print(path, sum(len(v["clips"]) for v in out), "clip")


if __name__ == "__main__":
    main()
