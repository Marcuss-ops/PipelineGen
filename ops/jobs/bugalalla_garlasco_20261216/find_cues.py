#!/usr/bin/env python3
"""Thin legacy wrapper -> ops/tools/clip_cues.py find."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clip_cues import main as cue_main  # noqa: E402

if __name__ == "__main__":
    queries = sys.argv[1:]
    if not queries:
        print("uso: find_cues.py <testo>...", file=sys.stderr)
        sys.exit(2)
    files = sorted(HERE.glob("transcripts/bugalalla/*.json"))
    rc = 0
    for tpath in files:
        for q in queries:
            print(f"-- {tpath.stem} {q}")
            rc = max(rc, cue_main(["--transcript", str(tpath), "find", q]))
    sys.exit(rc)
