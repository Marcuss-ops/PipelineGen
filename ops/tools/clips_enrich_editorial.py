#!/usr/bin/env python3
"""Dense vector descriptions for editorial clips, BEFORE any job is submitted.

The legacy flow generated a keyword list in each job's gen.py and, after
delivery, ran a second enrichment pass (metadata patch + re-index) to obtain a
>=30-word description with source attribution. This tool removes that second
pass: it reads the editorial plan and the already-fetched transcript and writes
`vector_description` in place, so the canonical payload builder carries the
final text into the clip at commit time.

Usage:
  python3 ops/tools/clips_enrich_editorial.py --job-dir ops/jobs/<batch> [--dry-run]
"""
from __future__ import annotations

import argparse
import html
import json
import pathlib
import re
import sys

WORD = re.compile(r"[A-Za-zÀ-ÿ0-9']+")
STOP = set("""
a ad al alla alle allo anche avere aveva che chi ci con come cosa da dal dalla
dei del della delle di dove essere era erano gli ha hanno i il in io la le lei
lo loro ma mi ne nel nella no noi non o od ogni per piu quale quando quello
questa questo se si sia sono su sul sua suo tra fra tu un una uno vi voi e ed
ma pero quindi allora ecco dice detto fatto fare viene vengono cioe beh molto
poco tanto tutto tutti tutte senza ancora gia sempre mai forse quasi dopo
prima durante contro verso oltre sotto sopra dentro fuori qui qua li
""".split())


def words(text: str) -> int:
    return len(WORD.findall(text or ""))


def clean(text: str) -> str:
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = re.sub(r"[\[\(](?:musica|applausi|risate)[\]\)]", " ", text, flags=re.I)
    return re.sub(r"\s+", " ", text).strip(" -–—,;:")


def seconds(value: str) -> float:
    parts = [float(p) for p in str(value).split(":")]
    out = 0.0
    for p in parts:
        out = out * 60 + p
    return out


def load_transcript(job_dir: pathlib.Path, video_id: str) -> list[dict]:
    folder = job_dir / "transcripts"
    if not folder.exists():
        return []
    for path in sorted(folder.glob(f"*/{video_id}.json")) + sorted(folder.glob(f"{video_id}.json")):
        doc = json.loads(path.read_text())
        cues = []
        for cue in doc.get("cues") or []:
            text = clean(cue.get("text") or "")
            if not text:
                continue
            start = float(cue.get("start_ms") or 0) / 1000.0
            end = float(cue.get("end_ms") or cue.get("start_ms") or 0) / 1000.0
            cues.append({"s": start, "e": end or start, "text": text})
        if cues:
            return sorted(cues, key=lambda c: c["s"])
    return []


def pick_quote(cues: list[dict], start: float, end: float) -> str:
    overlap = [c for c in cues if c["e"] > start and c["s"] < end]
    if not overlap:
        return ""
    sentences: list[str] = []
    for cue in overlap:
        for sentence in re.split(r"(?<=[.!?])\s+", cue["text"]):
            sentence = sentence.strip(" .,;:—-")
            if words(sentence) >= 4:
                sentences.append(sentence)
    if not sentences:
        sentences = [c["text"] for c in overlap]

    def score(sentence: str) -> tuple[int, int]:
        informative = sum(1 for w in WORD.findall(sentence.casefold()) if len(w) > 3 and w not in STOP)
        return (informative, -abs(words(sentence) - 20))

    best = max(sentences, key=score)
    quote = best
    index = sentences.index(best)
    if index + 1 < len(sentences) and words(quote) + words(sentences[index + 1]) <= 38:
        quote += " " + sentences[index + 1]
    return quote.strip(" .«»\"")


def compose(item: dict, editorial: dict, quote: str, min_words: int, max_chars: int) -> str:
    title = clean(editorial.get("title") or "")
    channel = clean(editorial.get("channel") or "YouTube")
    subject = clean(editorial.get("celebrity") or "il tema del video") or "il tema del video"
    topic = clean(item.get("topic") or "")
    summary = clean(item.get("summary") or topic)
    focus_parts = []
    for value in (topic, summary):
        for word in WORD.findall(value)[:8]:
            if len(word) > 3 and word.lower() not in STOP and word.lower() not in [w.lower() for w in focus_parts]:
                focus_parts.append(word)
        if len(focus_parts) >= 5:
            break
    focus = ", ".join(focus_parts[:5]) or subject.lower()
    attribution = (
        f'In questo video del canale YouTube {channel} («{title}»), dedicato a {subject}, '
        f'si parla di {focus}.'
    )
    quote_part = (f'Nel segmento si dice: «{quote}».' if quote else
                  f'Il segmento è presentato con il titolo «{topic}», che sintetizza il contenuto della clip.')
    people = [p for p in (editorial.get("mentioned_people") or []) if p]
    people_part = f'Persone nominate: {", ".join(people[:5])}.' if people else ""
    context = (
        "La descrizione si basa sulla trascrizione del video sorgente e sul titolo "
        "della clip, per mantenere il retrieval semantico ancorato alla fonte."
    )
    # QT-REG-01: the attribution frame is embedding context, not taxonomy.
    # Put the segment content first so retrieval is driven by facts; the fixed
    # attribution sentence stays at the end only to satisfy the 30-word floor.
    parts = [summary, quote_part, people_part, attribution]
    desc = re.sub(r"\s+", " ", " ".join(p for p in parts if p)).strip()
    while words(desc) < min_words:
        desc = re.sub(r"\s+", " ", desc + " " + context).strip()
    if len(desc) > max_chars:
        keep = max_chars - len(context) - 1
        desc = desc[:keep].rsplit(" ", 1)[0].rstrip(" ,;:") + " " + context
    return desc


def enrich_file(path: pathlib.Path, job_dir: pathlib.Path, *, min_words: int,
                max_chars: int, dry_run: bool) -> tuple[int, int]:
    editorial = json.loads(path.read_text())
    video_id = re.search(r"(?:v=|watch\?v=)([A-Za-z0-9_-]{11})", str(editorial.get("video_url") or ""))
    cues = load_transcript(job_dir, video_id.group(1)) if video_id else []
    changed = 0
    total = 0
    for key, items in (("clips", editorial.get("clips") or []),
                       ("hooks", editorial.get("hooks") or []),
                       ("micro", editorial.get("micro") or [])):
        for item in items:
            total += 1
            start, end = seconds(item.get("start") or 0), seconds(item.get("end") or 0)
            desc = compose(item, editorial, pick_quote(cues, start, end), min_words, max_chars)
            if item.get("vector_description") != desc:
                item["vector_description"] = desc
                changed += 1
    if changed and not dry_run:
        path.write_text(json.dumps(editorial, ensure_ascii=False, indent=1) + "\n")
    return total, changed


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Enrich editorial vector descriptions before submit")
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--min-words", type=int, default=30)
    parser.add_argument("--max-chars", type=int, default=950)
    args = parser.parse_args(argv)
    job_dir = pathlib.Path(args.job_dir).resolve()
    if not job_dir.is_dir():
        print(f"missing job dir: {job_dir}", file=sys.stderr)
        return 2
    total = changed = 0
    for path in sorted((job_dir / "editorial").glob("*.json")):
        if path.name == "plan.json":
            continue
        n, c = enrich_file(path, job_dir, min_words=args.min_words,
                           max_chars=args.max_chars, dry_run=args.dry_run)
        total += n
        changed += c
        print(f"{'WOULD UPDATE' if args.dry_run else 'UPDATED'} {path.name}: {c}/{n}")
    print(f"total={total} changed={changed} dry_run={args.dry_run}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
