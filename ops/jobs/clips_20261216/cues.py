#!/usr/bin/env python3
"""Thin legacy wrapper -> ops/tools/clip_cues.py."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clip_cues import main as cue_main  # noqa: E402

if __name__ == "__main__":
    if len(sys.argv) < 3:
        print("uso: cues.py <group> <video_id> <range>...", file=sys.stderr)
        sys.exit(2)
    group, vid = sys.argv[1], sys.argv[2]
    tpath = HERE / "transcripts" / group / f"{vid}.json"
    rc = 0
    for rng in sys.argv[3:]:
        rc = max(rc, cue_main(["--transcript", str(tpath), "range", rng]))
    sys.exit(rc)
