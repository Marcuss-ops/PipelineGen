#!/usr/bin/env python3
"""Thin legacy wrapper -> ops/tools/clip_cues.py (range overlap)."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clip_cues import main as cue_main  # noqa: E402

if __name__ == "__main__":
    args = sys.argv[1:]
    if not args:
        print("uso: show_cues.py <video_id> <range>...", file=sys.stderr)
        sys.exit(2)
    vid, ranges = args[0], args[1:]
    tpath = HERE / "transcripts" / "bugalalla" / f"{vid}.json"
    rc = 0
    for rng in ranges:
        print(f"--- {vid} {rng}")
        rc = max(rc, cue_main(["--transcript", str(tpath), "range", rng]))
    sys.exit(rc)
