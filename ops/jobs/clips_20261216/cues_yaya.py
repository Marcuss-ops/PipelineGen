#!/usr/bin/env python3
import json, sys, pathlib
HERE = pathlib.Path(__file__).resolve().parent
d = json.load(open(HERE / "transcripts/yaya/eaAHXmTPJEA.json"))

def ts(ms):
    s = ms / 1000
    return f"{int(s // 60):02d}:{s % 60:05.2f}"

ranges = []
for a in sys.argv[1:]:
    x, y = a.split("-")
    ranges.append((float(x), float(y)))
for a, b in ranges:
    print(f"--- {a}-{b}")
    for c in d["cues"]:
        s = c["start_ms"] / 1000
        e = c["end_ms"] / 1000
        if s >= a and e <= b:
            print(f"[{ts(c['start_ms'])}-{ts(c['end_ms'])}] {c['text'].strip()}")
