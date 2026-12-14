#!/usr/bin/env python3
"""Trova una frase nella trascrizione e stampa la finestra in secondi.

Uso: find.py <videoId> "frase" ["frase" ...]
"""
import json
import re
import sys


def norm(s: str) -> str:
    return re.sub(r"[^a-z0-9 ]+", "", s.lower())


def main() -> None:
    vid = sys.argv[1]
    phrases = sys.argv[2:]
    d = json.load(open(f"ops/jobs/tysonfuryaj_analysts2_20261214/tx/{vid}.json"))
    cues = d["cues"]
    flat = []
    spans = []
    pos = 0
    for i, c in enumerate(cues):
        t = norm(c["text"]) + " "
        flat.append(t)
        spans.append((pos, pos + len(t), i))
        pos += len(t)
    blob = "".join(flat)
    for p in phrases:
        q = norm(p).strip()
        idx = blob.find(q)
        if idx < 0:
            print(f"MISS  {p}")
            continue
        end_pos = idx + len(q) - 1
        first = next(s for s in spans if s[0] <= idx < s[1]) if True else None
        last = next(s for s in spans if s[0] <= end_pos < s[1])
        a = cues[first[2]]["start_ms"] / 1000
        b = cues[last[2]]["end_ms"] / 1000
        print(f"{a:7.1f} {b:7.1f}  ({b - a:4.1f}s)  idx {first[2]}-{last[2]}  | {p}")


if __name__ == "__main__":
    main()
