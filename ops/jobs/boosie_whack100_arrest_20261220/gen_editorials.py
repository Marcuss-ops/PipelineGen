#!/usr/bin/env python3
"""Generate editorial JSONs (<=14s copyright-safe clips, hooks, microclips) from the 14
English transcripts for Wack 100 arrest (DeKalb County) and the Wack 100 vs Boosie beef."""

import html
import json
import re
from pathlib import Path

JOB_DIR = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/boosie_whack100_arrest_20261220")
SOURCES = json.loads((JOB_DIR / "sources.json").read_text(encoding="utf-8"))
ED_DIR = JOB_DIR / "editorial"
ED_DIR.mkdir(parents=True, exist_ok=True)

STOP = {
    "the", "and", "for", "that", "this", "with", "you", "your", "are", "was", "were", "have",
    "has", "had", "not", "but", "they", "them", "their", "from", "about", "what", "when",
    "where", "who", "how", "why", "can", "could", "would", "should", "will", "just", "like",
    "know", "yeah", "right", "here", "there", "then", "than", "into", "out", "all", "one",
    "two", "been", "being", "some", "more", "very", "also", "get", "got", "going", "gonna",
    "dont", "didn", "can", "ain", "its", "him", "his", "her", "she", "our", "say", "said",
    "really", "actually", "literally", "thing", "things", "something", "nothing", "everything",
}

BOOST_BEEF = {
    "wack": 5, "boosie": 5, "vlad": 4, "snitch": 6, "snitching": 6, "snitched": 6, "paperwork": 6,
    "bg": 4, "clown": 4, "rat": 5, "gun": 4, "case": 4, "interrogation": 6, "feds": 4,
    "jail": 4, "prison": 4, "reputation": 4, "career": 4, "adam": 3, "podcast": 3, "deal": 3,
    "contract": 4, "loon": 4, "money": 3, "million": 3, "guilty": 4, "plea": 4, "pleaded": 4,
    "served": 3, "exposed": 4, "beef": 4, "hands": 3, "threat": 3, "threatening": 4,
    "baton": 3, "rouge": 3, "trump": 3, "pardon": 4, "600": 4, "interview": 2, "police": 4,
    "tapes": 5, "recording": 4, "recorded": 4, "phone": 3, "call": 3, "gangster": 3,
}

BOOST_ARREST = {
    "wack": 5, "arrested": 6, "arrest": 6, "dekalb": 6, "county": 5, "felony": 6,
    "terroristic": 6, "threats": 6, "threatening": 5, "aaron": 6, "plumber": 6, "bond": 5,
    "jail": 5, "booked": 5, "georgia": 5, "atlanta": 4, "warrant": 5, "charges": 5,
    "charge": 5, "charleston": 4, "white": 3, "police": 4, "recorded": 5, "recording": 5,
    "phone": 4, "call": 3, "surrendered": 5, "turned": 3, "himself": 3, "110": 4,
    "career": 3, "end": 2, "prank": 3, "celebrity": 3, "online": 3, "video": 2,
    "snitch": 4, "boosie": 3, "million": 3, "lawyer": 3, "court": 4, "released": 4,
}


def fmt_mmss(sec: int) -> str:
    return f"{sec // 60:02d}:{sec % 60:02d}"


def clean_text(s: str) -> str:
    s = html.unescape(str(s or "")).replace(">>", " ")
    s = re.sub(r"\[[^\]]+\]", " ", s)
    return re.sub(r"\s+", " ", s).strip()


def score_window(text: str, boost: dict[str, int]) -> int:
    words = re.findall(r"[a-zA-Z0-9']+", text.lower())
    sc = sum(boost.get(w, 0) for w in words)
    if "$" in text or re.search(r"\b\d+\b", text):
        sc += 3
    if "?" in text:
        sc += 1
    return sc


def vec_desc(text: str, base_tags: list[str]) -> str:
    words = re.findall(r"[A-Za-z0-9']{3,}", text.lower())
    seen = set()
    out = []
    for w in words + [t.lower() for t in base_tags]:
        w = w.strip("'")
        if len(w) < 3 or w in STOP or w in seen:
            continue
        seen.add(w)
        out.append(w)
        if len(out) >= 18:
            break
    return " ".join(out)


def short_topic(text: str, fallback: str) -> str:
    s = text.strip()
    if len(s) > 72:
        s = s[:69].rsplit(" ", 1)[0]
    s = s.strip(" ,;:-.")
    return s or fallback


def pick_windows(cues: list[dict], max_dur_s: int, min_dur_s: int, target_count: int, boost: dict[str, int], used_ranges: list[tuple[int, int]]) -> list[tuple[int, int, str, int]]:
    if not cues:
        return []
    total_end_s = max(int((c.get("end_ms") or 0) / 1000) for c in cues)
    candidates = []
    n = len(cues)
    for i in range(n):
        s_s = int((cues[i].get("start_ms") or 0) / 1000)
        parts = []
        e_s = s_s
        for j in range(i, n):
            txt = clean_text(cues[j].get("text"))
            if txt:
                parts.append(txt)
            ce = int((cues[j].get("end_ms") or 0) / 1000)
            if ce - s_s > max_dur_s:
                break
            e_s = ce
        dur = e_s - s_s
        if dur < min_dur_s or dur > max_dur_s or e_s > total_end_s:
            continue
        joined = re.sub(r"\s+", " ", " ".join(parts)).strip()
        if len(joined.split()) < 8:
            continue
        candidates.append((score_window(joined, boost), s_s, e_s, joined))

    candidates.sort(key=lambda x: (x[0], -(x[2] - x[1])), reverse=True)
    picked = []
    for sc, s_s, e_s, txt in candidates:
        if any(not (e_s <= us - 2 or s_s >= ue + 2) for us, ue in used_ranges):
            continue
        used_ranges.append((s_s, e_s))
        picked.append((s_s, e_s, txt, sc))
        if len(picked) >= target_count:
            break
    picked.sort(key=lambda x: x[0])
    return picked


def main() -> None:
    total_segs = 0
    for grp, gcfg in SOURCES.items():
        tx_dir = JOB_DIR / "transcripts" / grp
        boost = BOOST_BEEF if grp == "whack100_beef" else BOOST_ARREST
        base_tags = gcfg["editorial_topics"]
        for idx, url in enumerate(gcfg["urls"]):
            vid = url.split("v=")[-1]
            title = gcfg["titles"][idx]
            channel = gcfg["channels"][idx]
            dur_s = gcfg["durations"][idx]
            tx_path = tx_dir / f"{vid}.json"
            if not tx_path.exists():
                print(f"MISSING transcript: {tx_path}")
                continue
            tx = json.loads(tx_path.read_text(encoding="utf-8"))
            cues = tx.get("cues") or []
            used: list[tuple[int, int]] = []

            if dur_s <= 60:
                n_clips, n_hooks, n_micro = 2, 1, 0
            elif dur_s <= 180:
                n_clips, n_hooks, n_micro = 5, 2, 1
            elif dur_s <= 450:
                n_clips, n_hooks, n_micro = 8, 2, 2
            else:
                n_clips, n_hooks, n_micro = 11, 3, 2

            clips_w = pick_windows(cues, max_dur_s=13, min_dur_s=8, target_count=n_clips, boost=boost, used_ranges=used)
            hooks_w = pick_windows(cues, max_dur_s=12, min_dur_s=6, target_count=n_hooks, boost=boost, used_ranges=used)
            micro_w = pick_windows(cues, max_dur_s=10, min_dur_s=5, target_count=n_micro, boost=boost, used_ranges=used)

            def to_items(windows, start_id=1):
                out = []
                for k, (s_s, e_s, txt, _) in enumerate(windows, start=start_id):
                    summary = txt if len(txt) <= 220 else txt[:217].rsplit(" ", 1)[0] + "..."
                    out.append({
                        "clip_id": k,
                        "start": fmt_mmss(s_s),
                        "end": fmt_mmss(e_s),
                        "topic": short_topic(txt, title),
                        "vector_description": vec_desc(txt, base_tags),
                        "summary": summary,
                        "speakers": gcfg["appearances"][:2],
                    })
                return out

            clips_items = to_items(clips_w, 1)
            hooks_items = to_items(hooks_w, len(clips_items) + 1)
            micro_items = to_items(micro_w, len(clips_items) + len(hooks_items) + 1)

            ed = {
                "group": grp,
                "video_url": url,
                "title": title,
                "channel": channel,
                "celebrity": gcfg["celebrity"],
                "editorial_topics": base_tags,
                "speakers": gcfg["appearances"],
                "mentioned_people": gcfg["appearances"],
                "folder_id": gcfg["folder_id"],
                "subfolder_name": f"20261220-clips-{vid}",
                "max_clip": 14,
                "clips": clips_items,
                "hooks": hooks_items,
                "micro": micro_items,
            }
            out_path = ED_DIR / f"{grp}-{vid}.json"
            out_path.write_text(json.dumps(ed, indent=2, ensure_ascii=False), encoding="utf-8")
            cnt = len(clips_items) + len(hooks_items) + len(micro_items)
            total_segs += cnt
            print(f"OK {out_path.name:32s} | clips={len(clips_items):2d} hooks={len(hooks_items)} micro={len(micro_items)} total={cnt:2d} | {channel}")
    print(f"TOTAL segments planned across 14 videos: {total_segs}")


if __name__ == "__main__":
    main()
