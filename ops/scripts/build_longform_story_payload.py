#!/usr/bin/env python3
"""QT-03 / QT-04 / QT-05: build a story-first longform generation payload.

Episode file (episode.json):
{
  "project": "whack100_goodbye_forever_20261224",
  "title": "...",
  "language": "it",
  "model": "gemma4:e4b",
  "style": "Documentario investigativo, ritmo serrato, lingua parlata.",
  "tone": "Documentaristico, teso, concreto; nessun gergo da redazione.",
  "theme": "Wack 100, l'arresto a DeKalb County e la famiglia",
  "hook": "Apre con la scena: la casa perquisita, la moglie derubata...",
  "thesis": "L'uomo che dice di aver parlato per la famiglia è quello che l'ha esposta.",
  "protagonist": "Wack 100 (Cash Jones)",
  "stakes": "La famiglia fuori, la fama dentro",
  "closing_question": "La famiglia riuscirà mai a stare fuori dalla storia?",
  "beats": [
    {"kind": "cold_open", "topic": "...", "facts": "...", "quote": "«...»",
     "clips": ["yt_..."], "target_words": 180},
    {"kind": "context", "topic": "...", "facts": "...", "quote": "",
     "clips": ["yt_..."], "target_words": 240}
  ]
}

Usage:
  python3 ops/scripts/build_longform_story_payload.py episode.json -o payload.json
  (run inside ./scripts/with-velox-auth when beats omit `clips`, so the media
   search API has the admin token)
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys
import urllib.request

from longform_text_contract import (  # QT-REG-01 SSOT for text hygiene
    normalize_topic,
    validate_source_text,
)

META_RE = re.compile(
    r"(va mantenuta nel suo contesto|va attribuita a chi la propone|"
    r"verificare quale fonte sostiene|resta comprensibile senza promettere|"
    r"the job is simple|a (?:booking|charge) is not a verdict|keep the claims attributed|"
    r"la narrazione deve|il testo deve)",
    re.I,
)
REQUIRED_KINDS = {"cold_open", "context", "escalation", "turn", "closing"}
GUIDELINES = (
    "Write scene-first spoken narrative: a cold open with the human scene and the thesis, then "
    "chronological beats that escalate with cause and effect, quotes and concrete numbers, a turn, "
    "a consequence, and a closing open question. Show attribution with reporting verbs. Never write "
    "about evidence policy, sources, uncertainty rules, the narration or the script. Do not invent "
    "facts, dates, names or quotes beyond the supplied source_text and clips."
)
MIN_BEAT_WORDS = 180
MAX_BEAT_WORDS = 260


def source_text(beat: dict) -> str:
    parts = [beat.get("facts", "").strip()]
    if beat.get("quote"):
        parts.append(beat["quote"].strip())
    return " ".join(p for p in parts if p)


def _tokens(text: str) -> set[str]:
    out = set()
    for w in text.split():
        if len(w) > 3:
            out.add(w.lower().strip(".,:;!?«»\"'()"))
    return out


def clip_matches_beat(clip_meta: dict, beat_text: str) -> bool:
    hay = " ".join(
        str(clip_meta.get(k, ""))
        for k in ("name", "title", "description", "transcript", "source_title")
    )
    return bool(_tokens(beat_text) & _tokens(hay))


def validate(ep: dict) -> list[str]:
    errs: list[str] = []
    beats = ep.get("beats") or []
    kinds = [b.get("kind") for b in beats]
    if not kinds or kinds[0] != "cold_open":
        errs.append("first beat must be kind=cold_open")
    if not kinds or kinds[-1] != "closing":
        errs.append("last beat must be kind=closing")
    for k in sorted(REQUIRED_KINDS):
        if k not in kinds:
            errs.append(f"missing beat kind={k}")
    for field in ("hook", "thesis", "stakes", "closing_question", "project", "title"):
        if not str(ep.get(field, "")).strip():
            errs.append(f"missing {field}")
    if beats:
        for i, b in enumerate(beats):
            if not str(b.get("topic", "")).strip():
                errs.append(f"beat[{i}] missing topic")
            if not str(b.get("facts", "")).strip():
                errs.append(f"beat[{i}] missing facts")
            w = b.get("target_words", 220)
            if not (MIN_BEAT_WORDS <= int(w) <= MAX_BEAT_WORDS):
                errs.append(
                    f"beat[{i}] target_words={w} outside {MIN_BEAT_WORDS}-{MAX_BEAT_WORDS}"
                )
    all_text = " ".join(source_text(b) for b in beats)
    for i, b in enumerate(beats):
        for finding in validate_source_text(source_text(b), f"beat[{i}].source_text"):
            errs.append(finding)
    if META_RE.search(all_text):
        errs.append("a beat contains editorial/meta language; rewrite it as a fact or a quote")
    if len(re.findall(r"\b\d[\d.,]*\b", all_text)) < 3:
        errs.append("story needs at least 3 concrete numbers/dates")
    if "«" not in all_text and "»" not in all_text and '"' not in all_text:
        errs.append("story needs at least one direct quote in a beat")
    seen_clips: dict[str, int] = {}
    last_clip = ""
    for i, b in enumerate(beats):
        for cid in b.get("clips", []):
            if cid == last_clip:
                errs.append(f"beat[{i}] repeats the previous beat's clip {cid}")
            last_clip = cid
            seen_clips[cid] = seen_clips.get(cid, 0) + 1
    dup = [c for c, n in seen_clips.items() if n > 1]
    if dup:
        errs.append("clips reused across beats: " + ", ".join(sorted(dup)))
    return errs


def budget(segments: list[dict]) -> dict:
    total = sum(s["target_words"] for s in segments)
    return {
        "target_words": total,
        "segment_words": max((s["target_words"] for s in segments), default=220),
        "min_total_words": int(total * 0.9),
        "max_total_words": int(total * 1.15),
        "min_words": int(total * 0.85),
    }


def media_search(query: str, limit: int = 20) -> list[dict]:
    """POST /api/media/search, mode=ann — the operative discovery call."""
    base = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
    token = os.environ.get('VELOX' + "_" + "ADMIN" + "_" + "TOKEN", "")
    body = json.dumps(
        {
            "query": query,
            "mode": "ann",
            "filters": {"media_type": "video"},
            "limit": limit,
        }
    ).encode()
    req = urllib.request.Request(
        base + "/api/media/search",
        data=body,
        headers={"Content-Type": "application/json", "X-Velox-Admin-Token": token},
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        data = json.load(r)
    return data.get("results") or data.get("clips") or data.get("items") or []


def pick_clips_for_beat(beat: dict, used: set[str], limit: int = 2) -> list[str]:
    """Pick 1-2 clips that share names/dates with the beat, never reused."""
    query = " ".join(filter(None, [beat.get("topic", ""), beat.get("facts", "")]))[:300]
    picked: list[str] = []
    for clip in media_search(query):
        cid = clip.get("clip_id") or clip.get("id")
        if not cid or cid in used or cid in beat.get("clips", []):
            continue
        if not clip_matches_beat(clip, source_text(beat)):
            continue
        picked.append(cid)
        used.add(cid)
        if len(picked) >= limit:
            break
    return picked


def assign_clips(beats: list[dict]) -> None:
    """QT-04: curated clips win; otherwise search per beat, never reused."""
    used: set[str] = {c for b in beats for c in b.get("clips", [])}
    last = ""
    for b in beats:
        if b.get("clips"):
            b["clips"] = [c for c in b["clips"] if c != last]
            last = b["clips"][-1] if b["clips"] else last
            continue
        picked = pick_clips_for_beat(b, used, limit=2)
        if picked:
            b["clips"] = picked
            last = picked[-1]


def build(ep: dict, auto_clips: bool = False) -> dict:
    beats = ep["beats"]
    if auto_clips:
        assign_clips(beats)
    segments = []
    for i, b in enumerate(beats, 1):
        segments.append(
            {
                "id": f"beats-{i:02d}",
                "kind": "narration",
                "topic": normalize_topic(b["topic"], ep.get("theme", "")),
                "source_text": source_text(b),
                "target_words": int(b.get("target_words", 220)),
                "clip_ids": list(b.get("clips", [])),
            }
        )
    b = budget(segments)
    lang = ep.get("language", "it")
    return {
        "version": 3,
        "preset": "longform",
        "force_refresh": True,
        "items": [
            {
                "id": ep["project"] + "-v1",
                "project": ep["project"],
                "title": ep["title"],
                "language": lang,
                "model": ep.get("model", "gemma4:e4b"),
                "tone": ep["tone"],
                "style": ep["style"],
                "source": {
                    "type": "clips",
                    "topic": ep["theme"],
                    "source_text": (
                        f"Tesi: {ep['thesis']} Hook: {ep['hook']} "
                        f"Domanda finale: {ep['closing_question']}"
                    ),
                    "guidelines": GUIDELINES,
                    "clip_ids": sorted({c for s in segments for c in s["clip_ids"]}),
                },
                "script_params": {
                    **b,
                    "segments": segments,
                    "guidelines": GUIDELINES,
                },
                "output": {"tts_rate": "1.1x"},
                "audio": {"voiceover_languages": [lang]},
            }
        ],
    }


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("episode")
    ap.add_argument("-o", "--out", required=True)
    ap.add_argument(
        "--auto-clips",
        action="store_true",
        help="fill beats without curated clips via /api/media/search (needs admin token)",
    )
    a = ap.parse_args()
    ep = json.load(open(a.episode, encoding="utf-8"))
    if a.auto_clips:
        assign_clips(ep["beats"])
    errs = validate(ep)
    if errs:
        print("INVALID EPISODE:\n - " + "\n - ".join(errs), file=sys.stderr)
        return 2
    payload = build(ep, auto_clips=False)
    with open(a.out, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    print("wrote", a.out)
    return 0


if __name__ == "__main__":
    sys.exit(main())
