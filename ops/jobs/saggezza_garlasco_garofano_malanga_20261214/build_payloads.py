#!/usr/bin/env python3
"""Costruisce i payload /api/clips/process dalle selezioni editoriali (2026-12-14).

Ogni file `editorial/<gruppo>-<video>.json` contiene le finestre lette a mano dai
trascritti: `clips` (max 40 s, o `max_clip` se impostato: 15 s per i video Rai),
`hooks` (max 15 s), `micro` (max 15 s, 1-5 frasi).

Questo script:
- aggancia start/end al cue piu' vicino del trascritto (tolleranza 4 s);
- verifica i limiti di durata;
- scrive `payloads/<gruppo>-<video_id>.json` con il blocco `copyright`;
- scrive `output/<gruppo>-<video_id>.json` nello schema editoriale richiesto.

Uso: python3 build_payloads.py [editorial/<file>.json ...]
"""
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
COPYRIGHT = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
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
    path = HERE / "transcripts" / group / f"{vid}.json"
    d = json.load(open(path))
    out = []
    for c in d.get("cues") or []:
        s = (c.get("start_ms") or 0) / 1000.0
        e = (c.get("end_ms") or c.get("start_ms") or 0) / 1000.0
        out.append((s, e))
    return out, (out[-1][1] if out else 0)


def snap(t, starts, ends, duration):
    if not starts:
        return max(t, 0)
    t = min(max(t, 0), duration)
    best = min(starts + ends, key=lambda x: abs(x - t))
    return best if abs(best - t) <= SNAP_TOL else t


def round_end_down(end_s, start_s, limit):
    """Forza il limite anche dopo l'arrotondamento a MM:SS intero."""
    start_r = int(round(start_s))
    end_r = int(round(end_s))
    if end_r - start_r > limit:
        end_r = start_r + limit
    return float(end_r)


def build(path):
    ed = json.load(open(path))
    group = ed["group"]
    vid = ed["video_url"].split("v=")[-1].split("&")[0]
    cue_list, duration = cues(group, vid)
    starts = [c[0] for c in cue_list]
    ends = [c[1] for c in cue_list]
    limits = {"clips": ed.get("max_clip", 40), "hooks": 15, "micro": 15}
    problems = []
    segments = []

    def vec_words(item):
        seen, out = set(), []
        for w in item["vector_description"].replace(",", " ").split():
            key = w.lower().strip(".;:")
            if len(key) <= 2 or key in STOP or key in seen:
                continue
            seen.add(key)
            out.append(w)
        return out[:24]

    def item_id(item, kind):
        return item.get("clip_id") or item.get("hook_id") or item.get("micro_id") or kind

    def add(kind, item, category):
        limit = limits[kind]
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
        end = round_end_down(end, start, limit)
        dur = end - start
        if not cue_list and not ed.get("blind"):
            raise SystemExit(f"{vid}: nessun cue nel trascritto; imposta \"blind\": true nell'editoriale")
        seg = {
            "start": mmss(start),
            "end": mmss(end),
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
        "copyright": COPYRIGHT,
        "segments": segments,
    }
    (HERE / "payloads").mkdir(exist_ok=True)
    (HERE / "output").mkdir(exist_ok=True)
    out_payload = HERE / "payloads" / f"{group}-{vid}.json"
    out_payload.write_text(json.dumps(payload, indent=1, ensure_ascii=False) + "\n")

    n_c, n_h = len(ed["clips"]), len(ed["hooks"])
    output = {
        "video_url": ed["video_url"],
        "title": ed["title"],
        "channel": ed.get("channel", ""),
        "subject": ed["celebrity"],
        "clips": [
            {
                "clip_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": c["topic"],
                "vector_description": c["vector_description"],
                "summary": c["summary"],
            }
            for i, (c, s) in enumerate(zip(ed["clips"], segments[:n_c]))
        ],
        "hook_clips": [
            {
                "hook_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": h["topic"],
                "vector_description": h["vector_description"],
                "summary": h["summary"],
            }
            for i, (h, s) in enumerate(zip(ed["hooks"], segments[n_c: n_c + n_h]))
        ],
        "micro_clips": [
            {
                "micro_id": i + 1,
                "start": s["start"],
                "end": s["end"],
                "topic": m["topic"],
                "vector_description": m["vector_description"],
                "summary": m["summary"],
            }
            for i, (m, s) in enumerate(zip(ed["micro"], segments[n_c + n_h:]))
        ],
    }
    out_output = HERE / "output" / f"{group}-{vid}.json"
    out_output.write_text(json.dumps(output, indent=1, ensure_ascii=False) + "\n")

    print(f"{vid}: {len(segments)} segmenti -> {out_payload.name}")
    for p in problems:
        print(f"  ATTENZIONE {p}")
    return problems


def main():
    files = [pathlib.Path(a) for a in sys.argv[1:]] or sorted((HERE / "editorial").glob("*.json"))
    all_problems = []
    for f in files:
        all_problems += build(f)
    if all_problems:
        print(f"\n{len(all_problems)} problemi di durata (tagli applicati sopra).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
