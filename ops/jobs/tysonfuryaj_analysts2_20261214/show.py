#!/usr/bin/env python3
"""Stampa la trascrizione con marcatori ogni ~20 s per scegliere i tagli."""
import json
import sys

vid = sys.argv[1]
step = int(sys.argv[2]) if len(sys.argv) > 2 else 20
d = json.load(open(f"ops/jobs/tysonfuryaj_analysts2_20261214/tx/{vid}.json"))
buf, mark = [], 0
for c in d["cues"]:
    t = c["start_ms"] / 1000.0
    if buf and t - mark >= step:
        print(f"[{int(mark)}] " + " ".join(buf))
        buf, mark = [], t
    if not buf:
        mark = t
    buf.append(c["text"].strip())
if buf:
    print(f"[{int(mark)}] " + " ".join(buf))
