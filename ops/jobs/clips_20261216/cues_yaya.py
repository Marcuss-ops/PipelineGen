#!/usr/bin/env python3
"""Thin legacy wrapper -> ops/tools/clip_cues.py (Yaya transcript)."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clip_cues import main as cue_main  # noqa: E402

if __name__ == "__main__":
    tpath = HERE / "transcripts/yaya/eaAHXmTPJEA.json"
    rc = 0
    for rng in sys.argv[1:]:
        rc = max(rc, cue_main(["--transcript", str(tpath), "range", rng]))
    sys.exit(rc)
