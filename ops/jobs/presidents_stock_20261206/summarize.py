#!/usr/bin/env python3
"""Summarize state.json files for the presidents stock batch."""
import json
import os
import time

HERE = os.path.dirname(os.path.abspath(__file__))
subjects = json.load(open(os.path.join(HERE, "subjects.json")))
rows, counts = [], {}
for subject in subjects:
    path = os.path.join(HERE, subject["key"], "state.json")
    state = {}
    if os.path.exists(path):
        try:
            state = json.load(open(path))
        except Exception:
            state = {}
    status = state.get("status", "pending")
    counts[status] = counts.get(status, 0) + 1
    rows.append((subject, state, status))

with open(os.path.join(HERE, "SUMMARY.md"), "w") as fh:
    fh.write("# Presidents stock — stato batch\n\n")
    fh.write(f"Aggiornato: {time.strftime('%Y-%m-%d %H:%M')}\n\n")
    fh.write("| Stato | Soggetti |\n|---|---|\n")
    for status in sorted(counts, key=lambda s: (-counts[s], s)):
        fh.write(f"| {status} | {counts[status]} |\n")
    fh.write("\n| Presidente | Soggetto | Stato | Foto | Clip | Shortfall |\n")
    fh.write("|---|---|---|---|---|---|\n")
    for subject, state, status in rows:
        fh.write(f"| {subject['president']} | {subject['name']} | {status} | "
                 f"{state.get('images', '')} | {state.get('clips', '')} | "
                 f"{state.get('shortfall', '')} |\n")

print(" ".join(f"{k}={v}" for k, v in sorted(counts.items())))
