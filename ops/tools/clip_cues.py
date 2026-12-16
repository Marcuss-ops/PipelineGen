#!/usr/bin/env python3
"""Canonical cue inspector and editorial validator (ticket 07).

Commands:
  clip_cues.py --transcript T.json range A-B [--contained]
  clip_cues.py --transcript T.json find "phrase"
  clip_cues.py --transcript T.json around MM:SS [--window 15]
  clip_cues.py --transcript T.json validate-editorial editorial.json

- Timestamps accept SS, SS.s, MM:SS, HH:MM:SS. Without `:` the value is
  seconds; CLI ranges should use MM:SS / HH:MM:SS.
- `range` returns cues that OVERLAP [a, b] (start < b and end > a); with
  `--contained` only cues fully inside [a, b].
- Exit 1 on no match or validation violations.
"""
from __future__ import annotations

import argparse
import json
import pathlib
import re
import sys


def parse_ts(value) -> float:
    if isinstance(value, (int, float)):
        return float(value)
    text = str(value).strip()
    if ":" not in text:
        return float(text)
    parts = [float(p) for p in text.split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    if len(parts) == 3:
        return parts[0] * 3600 + parts[1] * 60 + parts[2]
    raise ValueError(f"timestamp non valido: {value!r}")


def fmt_ts(seconds: float) -> str:
    if seconds < 0:
        seconds = 0
    m = int(seconds // 60)
    s = seconds - m * 60
    return f"{m:02d}:{s:05.2f}"


def parse_range(text: str) -> tuple[float, float]:
    if "-" not in text:
        raise ValueError(f"range non valido (atteso A-B): {text!r}")
    a, b = text.split("-", 1)
    start, end = parse_ts(a), parse_ts(b)
    if end < start:
        raise ValueError(f"range invertito: {text!r}")
    return start, end


def load_transcript(path: pathlib.Path):
    doc = json.loads(pathlib.Path(path).read_text())
    cues = []
    for c in doc.get("cues") or []:
        start = (c.get("start_ms") or 0) / 1000.0
        end = (c.get("end_ms") or c.get("start_ms") or 0) / 1000.0
        cues.append({
            "start": start, "end": end,
            "text": str(c.get("text") or "").strip(),
        })
    return doc, cues


def _row(cue: dict) -> str:
    return f"[{fmt_ts(cue['start'])}-{fmt_ts(cue['end'])}] {cue['text']}"


def select_range(cues, start: float, end: float, contained: bool = False):
    if contained:
        return [c for c in cues if c["start"] >= start and c["end"] <= end]
    return [c for c in cues if c["start"] < end and c["end"] > start]


def validate_editorial(doc: dict, cues, duration: float) -> list[str]:
    violations = []
    if not isinstance(doc, dict):
        return ["editoriale non oggetto"]
    max_clip = int(doc.get("max_clip", 40))
    groups = [
        ("clips", "clip_id", max_clip),
        ("hooks", "hook_id", 15),
        ("micro", "micro_id", 15),
        ("hook_clips", "hook_id", 15),
        ("micro_clips", "micro_id", 15),
    ]
    seen_groups = set()
    for key, id_key, limit in groups:
        items = doc.get(key)
        if items is None:
            continue
        if key in ("hook_clips", "micro_clips"):
            if ("hooks" if key == "hook_clips" else "micro") in doc:
                continue
        kind = "clips" if key == "clips" else ("hooks" if "hook" in key else "micro")
        if kind in seen_groups:
            continue
        seen_groups.add(kind)
        spans = []
        for i, item in enumerate(items or []):
            ident = item.get(id_key) or item.get("clip_id") or i + 1
            try:
                s = parse_ts(item["start"])
                e = parse_ts(item["end"])
            except Exception as exc:
                violations.append(f"{kind} {ident}: timestamp non valido: {exc}")
                continue
            if s >= e:
                violations.append(f"{kind} {ident}: start {item['start']} >= end {item['end']}")
            if s < 0:
                violations.append(f"{kind} {ident}: start negativo")
            if duration and e > duration + 0.5:
                violations.append(
                    f"{kind} {ident}: end {item['end']} oltre durata trascritto {fmt_ts(duration)}"
                )
            dur = e - s
            if dur > limit:
                violations.append(
                    f"{kind} {ident}: durata {dur:.1f}s > limite {limit}s"
                )
            if dur < 4 and dur > 0:
                violations.append(f"{kind} {ident}: durata {dur:.1f}s < minimo 4s")
            spans.append((s, e, ident, item.get("topic", "")))
        # overlap check within the kind (hooks/micro may legitimately overlap
        # main clips; overlap inside the same kind is flagged)
        spans.sort()
        for a, b in zip(spans, spans[1:]):
            if b[0] < a[1] - 0.01:
                violations.append(
                    f"{kind} {a[2]} e {b[2]} sovrapposte ({fmt_ts(a[0])}-{fmt_ts(a[1])} / "
                    f"{fmt_ts(b[0])}-{fmt_ts(b[1])})"
                )
    return violations


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clip cue tool")
    parser.add_argument("--transcript", default="", help="transcript JSON with cues")
    parser.add_argument("--json", action="store_true")
    sub = parser.add_subparsers(dest="command", required=True)

    p_range = sub.add_parser("range")
    p_range.add_argument("range")
    p_range.add_argument("--contained", action="store_true")

    p_find = sub.add_parser("find")
    p_find.add_argument("text")

    p_around = sub.add_parser("around")
    p_around.add_argument("timestamp")
    p_around.add_argument("--window", type=float, default=15.0)

    p_validate = sub.add_parser("validate-editorial")
    p_validate.add_argument("editorial")

    args = parser.parse_args(argv)
    if not args.transcript:
        print("--transcript è obbligatorio", file=sys.stderr)
        return 2
    tpath = pathlib.Path(args.transcript)
    if not tpath.exists():
        print(f"trascritto non trovato: {tpath}", file=sys.stderr)
        return 2
    doc, cues = load_transcript(tpath)
    duration = cues[-1]["end"] if cues else 0.0

    if args.command == "range":
        try:
            a, b = parse_range(args.range)
        except ValueError as exc:
            print(f"ERRORE: {exc}", file=sys.stderr)
            return 2
        hits = select_range(cues, a, b, contained=args.contained)
        if args.json:
            print(json.dumps({"range": [a, b], "cues": hits}, indent=1, ensure_ascii=False))
        else:
            for c in hits:
                print(_row(c))
        if not hits:
            print(f"nessuna cue in {args.range}", file=sys.stderr)
            return 1
        return 0

    if args.command == "find":
        needle = args.text.casefold()
        hits = [c for c in cues if needle in c["text"].casefold()]
        if args.json:
            print(json.dumps({"query": args.text, "cues": hits}, indent=1, ensure_ascii=False))
        else:
            for c in hits:
                print(_row(c))
        if not hits:
            print(f"nessun match per {args.text!r}", file=sys.stderr)
            return 1
        return 0

    if args.command == "around":
        try:
            center = parse_ts(args.timestamp)
        except ValueError as exc:
            print(f"ERRORE: {exc}", file=sys.stderr)
            return 2
        a, b = max(0.0, center - args.window), center + args.window
        hits = select_range(cues, a, b)
        if args.json:
            print(json.dumps({"center": center, "window": args.window, "cues": hits},
                             indent=1, ensure_ascii=False))
        else:
            for c in hits:
                print(_row(c))
        if not hits:
            print(f"nessuna cue intorno a {args.timestamp}", file=sys.stderr)
            return 1
        return 0

    if args.command == "validate-editorial":
        epath = pathlib.Path(args.editorial)
        if not epath.exists():
            print(f"editoriale non trovato: {epath}", file=sys.stderr)
            return 2
        ed = json.loads(epath.read_text())
        violations = validate_editorial(ed, cues, duration)
        if args.json:
            print(json.dumps({"editorial": str(epath), "duration": duration,
                              "ok": not violations, "violations": violations},
                             indent=1, ensure_ascii=False))
        else:
            for v in violations:
                print("BAD", v)
            print(f"validate {epath.name}: {'OK' if not violations else f'{len(violations)} violazioni'}")
        return 0 if not violations else 1

    return 2


if __name__ == "__main__":
    sys.exit(main())
