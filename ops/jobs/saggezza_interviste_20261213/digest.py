#!/usr/bin/env python3
"""Trasforma le trascrizioni in digest compatti per la selezione editoriale.

Ogni riga e' un blocco di ~10 s con il timestamp di inizio in MM:SS.
Uso: python3 digest.py <gruppo> [--max-lines N]
"""
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))


def mmss(ms: int) -> str:
    s = ms // 1000
    return f"{s // 60:02d}:{s % 60:02d}"


def digest(path: str, block_ms: int = 12000) -> list[str]:
    d = json.load(open(path))
    cues = d.get("cues") or []
    out, cur, start = [], [], None
    for c in cues:
        t0 = c.get("start_ms") or 0
        if start is None:
            start = t0
        cur.append((c.get("text") or "").strip())
        if t0 - start >= block_ms:
            out.append(f"[{mmss(start)}] {' '.join(cur)}")
            cur, start = [], None
    if cur:
        out.append(f"[{mmss(start or 0)}] {' '.join(cur)}")
    return [l.replace("&nbsp;", " ") for l in out]


def main() -> int:
    group = sys.argv[1]
    only = sys.argv[2] if len(sys.argv) > 2 and not sys.argv[2].startswith("-") else None
    base = os.path.join(HERE, "transcripts", group)
    for f in sorted(os.listdir(base)):
        vid = f[:-5]
        if only and vid != only:
            continue
        lines = digest(os.path.join(base, f))
        meta = json.load(open(os.path.join(HERE, "transcripts-index.json")))
        title = next((m["title"] for m in meta if m["video_id"] == vid), "")
        print(f"### {group}/{vid} | {title} | righe {len(lines)}")
        for l in lines:
            print(l)
        print()
    return 0


if __name__ == "__main__":
    sys.exit(main())
