#!/usr/bin/env python3
"""Scarica le trascrizioni dal servizio clips e le salva in tx/<videoId>.json."""
import json
import os
import subprocess
import sys

IDS = [
    "xLjTBNoJFeM",  # The Ariel Helwani Show
    "vRHFfpKgPtg",  # BBC Sport
    "96f2X79xp-g",  # Rummy's Corner
    "R8V0tTB57tw",  # Every Clean Shot
    "he5WCMd21SY",  # talkSPORT Boxing / Gareth A Davies
    "Pv--19bZJpQ",  # Cloister
]

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "tx")
os.makedirs(OUT, exist_ok=True)

for vid in IDS:
    dest = os.path.join(OUT, vid + ".json")
    url = f"https://www.youtube.com/watch?v={vid}"
    cmd = (
        'curl -sS -m 300 -G "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/transcript"'
        f' --data-urlencode "url={url}" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'
    )
    r = subprocess.run(
        ["scripts/with-velox-auth", "bash", "-c", cmd + f" -o {dest}"],
        cwd=os.path.join(HERE, "..", "..", ".."),
    )
    if r.returncode != 0 or not os.path.exists(dest):
        print(vid, "ERR", r.returncode)
        continue
    d = json.load(open(dest))
    if not d.get("ok"):
        print(vid, "NOT OK", str(d)[:200])
        continue
    cues = d.get("cues") or []
    print(vid, "ok", len(cues), "cues", (cues[-1]["end_ms"] // 1000) if cues else 0, "s",
          d.get("source_type"), d.get("language"))
