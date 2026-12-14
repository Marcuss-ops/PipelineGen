#!/usr/bin/env python3
"""Controlla le finestre del piano contro le trascrizioni: inizio, fine, durata."""
import json
import pathlib
import re


def secs(v: str) -> int:
    s = 0
    for p in v.split(":"):
        s = s * 60 + int(p)
    return s


here = pathlib.Path(__file__).resolve().parent
plan = json.loads((here / "plan.analysts.json").read_text())

for v in plan["videos"]:
    vid = v["video_url"].split("v=")[1]
    tx = json.loads((here / "tx" / f"{vid}.json").read_text())
    cues = [(c["start_ms"] / 1000, c["end_ms"] / 1000, c["text"].strip()) for c in tx["cues"]]
    print(f"=== {vid} {v['channel']} ({v['subscribers']} iscritti) ===")
    rows = []
    for key in ("clips", "hook_clips", "micro_clips"):
        for s in v[key]:
            rows.append((secs(s["start"]), secs(s["end"]), key[0], s["topic"]))
    rows.sort()
    for a, b, k, topic in rows:
        inside = [t for (cs, ce, t) in cues if cs >= a - 0.5 and ce <= b + 0.5]
        text = " ".join(inside)
        words = re.sub(r"\s+", " ", text).split()
        head = " ".join(words[:12])
        tail = " ".join(words[-7:])
        print(f"[{k}] {a//60:02d}:{a%60:02d}-{b//60:02d}:{b%60:02d} ({b-a}s) {topic}")
        print(f"    INIZIO: {head} ...")
        print(f"    FINE:   ... {tail}")
    print()
