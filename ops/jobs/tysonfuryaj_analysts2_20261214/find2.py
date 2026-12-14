#!/usr/bin/env python3
"""Trova una frase e adatta la finestra a una durata [min,max] allineata ai cue.

Uso: find2.py <videoId> <min> <max> "<frase>" ["<frase>" ...]
Stampa: start end durata | testo della finestra
"""
import json
import re
import sys


def norm(s: str) -> str:
    return re.sub(r"[^a-z0-9 ]+", "", s.lower())


vid, lo, hi = sys.argv[1], float(sys.argv[2]), float(sys.argv[3])
d = json.load(open(f"ops/jobs/tysonfuryaj_analysts2_20261214/tx/{vid}.json"))
cues = d["cues"]
starts = [c["start_ms"] / 1000 for c in cues]
ends = [c["end_ms"] / 1000 for c in cues]
blob = ""
spans = []
for c in cues:
    t = norm(c["text"]) + " "
    spans.append((len(blob), len(blob) + len(t)))
    blob += t

for p in sys.argv[4:]:
    q = norm(p).strip()
    idx = blob.find(q)
    if idx < 0:
        print(f"MISS  {p}")
        continue
    first = next(i for i, s in enumerate(spans) if s[0] <= idx < s[1])
    a = starts[first]
    j = first
    while ends[j] - a < lo:
        j += 1
    while ends[j] - a > hi and j > first:
        j -= 1
    b = ends[j]
    text = " ".join(c["text"].strip() for c in cues[first:j + 1])
    flag = "" if lo <= b - a <= hi else "  <<FUORI RANGE>>"
    print(f"{a:7.1f} {b:7.1f} ({b - a:4.1f}s) idx {first}-{j}{flag}\n    | {p}\n    > {text}\n")
