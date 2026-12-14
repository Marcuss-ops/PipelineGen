#!/usr/bin/env python3
"""Costruisce i payload /api/clips/process dalle selezioni editoriali (2026-12-13).

Ogni file `editorial/<gruppo>.json` contiene le finestre lette a mano dai
trascritti: `clips` (max 40 s), `hooks` (max 15 s), `micro` (max 15 s).

Questo script:
- aggancia start/end al cue piu' vicino del trascritto (tolleranza 4 s);
- verifica i limiti di durata e la copertura del video;
- scrive `payloads/<gruppo>-<video_id>.json` con il blocco `copyright`;
- scrive `output/<gruppo>-<video_id>.json` nello schema editoriale richiesto.

Uso: python3 build_payloads.py [gruppo ...]
"""
import glob
import json
import os
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
COPYRIGHT = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
LIMITS = {"clips": 40, "hooks": 15, "micro": 15}
MIN_S = 4
SNAP_TOL = 4.0
STOP = set("""
di del della dei delle che con per tra fra sul sulla nel nella non una uno gli le lo il
and come piu piu' anche dove quando essere stato stata sono era erano suo sua loro
""".split())


def sec(ts):
    p = [int(x) for x in ts.split(":")]
    return p[0] * 60 + p[1] if len(p) == 2 else p[0] * 3600 + p[1] * 60 + p[2]


def mmss(s):
    s = int(round(s))
    return f"{s // 60:02d}:{s % 60:02d}"


def cues(group, vid):
    base = group.split("-")[0]  # batch 2 usa "gerry-2", i trascritti stanno in "gerry"
    path = HERE / "transcripts" / base / f"{vid}.json"
    d = json.load(open(path))
    out = []
    for c in d["cues"]:
        s = (c.get("start_ms") or 0) / 1000.0
        e = (c.get("end_ms") or c.get("start_ms") or 0) / 1000.0
        out.append((s, e))
    return out, (out[-1][1] if out else 0)


def snap(t, starts, ends, duration):
    """Sposta t sul confine di cue piu' vicino entro SNAP_TOL."""
    t = min(max(t, 0), duration)
    best = min(starts + ends, key=lambda x: abs(x - t))
    return best if abs(best - t) <= SNAP_TOL else t


def build(group, ed, verbose=True):
    vid = ed["video_url"].split("v=")[-1]
    cue_list, duration = cues(group, vid)
    starts = [c[0] for c in cue_list]
    ends = [c[1] for c in cue_list]
    problems = []
    segments = []

    def add(kind, item, category):
        limit = LIMITS[kind]
        start = snap(sec(item["start"]), starts, ends, duration)
        end = snap(sec(item["end"]), starts, ends, duration)
        dur = end - start
        if dur < MIN_S:
            problems.append(f"{item_id(item, kind)} durata {dur:.0f}s sotto il minimo")
            end = start + MIN_S
            dur = MIN_S
        if dur > limit:
            cap = start + limit
            inner = [e for e in ends if start + MIN_S <= e <= cap + 0.5]
            end = max(inner) if inner else cap
            dur = end - start
            problems.append(
                f"{item_id(item, kind)} dichiarata {sec(item['end']) - sec(item['start'])}s, "
                f"tagliata a {dur:.0f}s (max {limit}s)"
            )
        seg = {
            "start": mmss(start),
            "end": mmss(end),
            "name": item["topic"],
            "category": category,
            "source_title": ed["title"],
            "source_channel": ed.get("channel", ""),
            "summary": item["summary"],
            "topics": [item["topic"].strip("«» ")][:1] + vec_words(item),
            "tags": vec_words(item),
            "speakers": [ed["celebrity"]],
            "mentioned_people": [ed["celebrity"]],
        }
        segments.append(seg)
        return seg

    def item_id(item, kind):
        return item.get("clip_id") or item.get("hook_id") or item.get("micro_id") or kind

    def vec_words(item):
        """Parole chiave dense senza stop words, per il testo di ricerca."""
        seen, out = set(), []
        for w in item["vector_description"].replace(",", " ").split():
            key = w.lower().strip(".;:")
            if len(key) <= 2 or key in STOP:
                continue
            if key in seen:
                continue
            seen.add(key)
            out.append(w)
        return out[:24]

    for c in ed["clips"]:
        add("clips", c, "celebrity_interview")
    for h in ed["hooks"]:
        add("hooks", h, "celebrity_hook")
    for m in ed["micro"]:
        add("micro", m, "celebrity_micro")

    payload = {
        "url": ed["video_url"],
        "strategy": "verify",
        "concurrency": 4,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {
            "folder_id": ed["folder_id"],
            "subfolder_name": f"20261213-interviste-{vid}",
            "create_subfolder": True,
        },
        "copyright": COPYRIGHT,
        "segments": segments,
    }
    out_payload = HERE / "payloads" / f"{group}-{vid}.json"
    out_payload.parent.mkdir(exist_ok=True)
    out_payload.write_text(json.dumps(payload, indent=1, ensure_ascii=False) + "\n")

    # schema editoriale richiesto dall'utente
    output = {
        "video_url": ed["video_url"],
        "title": ed["title"],
        "celebrity": ed["celebrity"],
        "clips": [
            {
                "clip_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": c["topic"],
                "vector_description": c["vector_description"],
                "summary": c["summary"],
            }
            for i, (c, s) in enumerate(zip(ed["clips"], segments[: len(ed["clips"])]))
        ],
        "hooks": [
            {
                "hook_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": h["topic"],
                "vector_description": h["vector_description"],
                "summary": h["summary"],
            }
            for i, (h, s) in enumerate(
                zip(ed["hooks"], segments[len(ed["clips"]): len(ed["clips"]) + len(ed["hooks"])])
            )
        ],
        "micro": [
            {
                "micro_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": m["topic"],
                "vector_description": m["vector_description"],
                "summary": m["summary"],
            }
            for i, (m, s) in enumerate(
                zip(ed["micro"], segments[len(ed["clips"]) + len(ed["hooks"]):])
            )
        ],
    }
    out_json = HERE / "output" / f"{group}-{vid}.json"
    out_json.parent.mkdir(exist_ok=True)
    out_json.write_text(json.dumps(output, indent=1, ensure_ascii=False) + "\n")

    if verbose:
        total = sum(sec(s["end"]) - sec(s["start"]) for s in segments)
        print(f"{group}/{vid}: {len(segments)} segmenti, {total}s, durata video {mmss(duration)}")
        for p in problems:
            print("   ATTENZIONE", p)
    return payload, problems


def main():
    only = sys.argv[1:]
    files = sorted(glob.glob(str(HERE / "editorial" / "*.json")))
    allp = []
    for f in files:
        group = os.path.basename(f)[:-5]
        if only and group not in only:
            continue
        ed = json.load(open(f))
        _, problems = build(group, ed)
        allp.extend(problems)
    if allp:
        print(f"problemi: {len(allp)}")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
