#!/usr/bin/env python3
"""Stampa i cue (indice, inizio, fine, testo) in una finestra di secondi."""
import json
import sys

vid, a, b = sys.argv[1], float(sys.argv[2]), float(sys.argv[3])
d = json.load(open(f"ops/jobs/tysonfuryaj_analysts2_20261214/tx/{vid}.json"))
for i, c in enumerate(d["cues"]):
    s, e = c["start_ms"] / 1000, c["end_ms"] / 1000
    if e >= a and s <= b:
        print(f"{i:4d} {s:7.1f} {e:7.1f}  {c['text'].strip()}")
