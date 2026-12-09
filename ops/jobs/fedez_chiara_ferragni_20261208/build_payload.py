#!/usr/bin/env python3
"""Costruisce il payload di POST /api/clips/process da una spec editoriale.

Formato spec (ops/jobs/garlasco_20261204/spec.<video_id>.json):

{
  "video_id": "-B-la8C38wQ",
  "source_title": "Luciano Garofano: ... | Vox ON AIR",
  "source_channel": "Vox ON AIR",
  "folder_id": "1L9l...",
  "clips": [
    {"start": "00:00", "end": "00:14", "topic": "...",
     "vector": "entità parole chiave dense",
     "summary": "Sintesi narrativa del segmento."}
  ]
}

Il payload prodotto segue il contratto documented in
internal/capabilities/assets/youtube/AGENTS.md: un solo `url`, `segments[]` con
`topic` -> `name`, `vector` -> `topics`, `category` derivata dal prefisso
"Hook" del topic, `destination` piatto (folder_id esplicito, niente
sottocartella) e niente campo `clip_id` (è solo editoriale).

Uso:
  python3 ops/jobs/garlasco_20261204/build_payload.py spec.-B-la8C38wQ.json \
      ops/jobs/garlasco_20261204/payload.-B-la8C38wQ.json [--only 1,4,7]
"""
import argparse
import json
import sys

DEFAULTS = {
    "concurrency": 3,
    "force_keyframes": True,
    "keep_audio": True,
    "write_summary": True,
    "require_transcript_ready": True,
    "strategy": "verify",
}


def to_seconds(stamp):
    parts = [int(p) for p in stamp.split(":")]
    if len(parts) == 3:
        h, m, s = parts
    elif len(parts) == 2:
        h, (m, s) = 0, parts
    else:
        raise ValueError(f"timestamp non valido: {stamp}")
    return h * 3600 + m * 60 + s


def build(spec):
    """Ritorna (payload, problems): problems elenca i segmenti scartati."""
    segments, problems = [], []
    duration = spec.get("duration_seconds") or 0
    for idx, clip in enumerate(spec["clips"], start=1):
        start, end = clip["start"], clip["end"]
        try:
            if to_seconds(start) >= to_seconds(end):
                problems.append(f"clip {idx} {start}-{end}: start >= end")
                continue
            # La spec Gemini a volte riporta timestamp oltre la durata reale del
            # video: un segmento così non è tagliabile e va scartato, non
            # accorciato in silenzio.
            if duration and to_seconds(end) > duration:
                problems.append(
                    f"clip {idx} {start}-{end}: end oltre la durata ({duration}s)"
                )
                continue
        except ValueError as exc:
            problems.append(f"clip {idx}: {exc}")
            continue
        topic = clip["topic"].strip()
        segments.append(
            {
                "start": start,
                "end": end,
                "name": topic,
                "category": "hook" if topic.lower().startswith("hook") else "clip",
                "summary": clip["summary"].strip(),
                "topics": [w for w in clip["vector"].split() if w],
                "source_title": spec["source_title"],
                "source_channel": spec["source_channel"],
            }
        )
    payload = {"url": f"https://www.youtube.com/watch?v={spec['video_id']}"}
    payload.update(DEFAULTS)
    payload["concurrency"] = spec.get("concurrency", DEFAULTS["concurrency"])
    payload["segments"] = segments
    payload["destination"] = {
        "folder_id": spec["folder_id"],
        "create_subfolder": False,
    }
    return payload, problems


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("spec")
    ap.add_argument("out")
    ap.add_argument("--only", default="", help="clip_id da tenere, es. 1,4,7")
    args = ap.parse_args()

    spec = json.load(open(args.spec))
    if args.only:
        keep = {int(v) for v in args.only.split(",") if v.strip()}
        spec = dict(spec, clips=[c for c in spec["clips"] if c.get("clip_id") in keep])

    payload, problems = build(spec)
    with open(args.out, "w") as fh:
        json.dump(payload, fh, ensure_ascii=False, indent=2)

    hooks = sum(1 for s in payload["segments"] if s["category"] == "hook")
    print(f"{args.out}: {len(payload['segments'])} segmenti ({hooks} hook)")
    for problem in problems:
        print("SCARTATO:", problem)
    # Uno scarto segnalato non blocca il job (la spec può contenere un
    # timestamp oltre la durata reale); solo una spec senza segmenti validi
    # è un errore che deve fermare la coda.
    if not payload["segments"]:
        sys.exit(2)


if __name__ == "__main__":
    main()
