#!/usr/bin/env python3
"""Thin wrapper: canonical verifier (catalog + inventory + Drive)."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clips_verify import main  # noqa: E402

if __name__ == "__main__":
    sys.exit(main(["--job-dir", str(HERE), "--drive"] + sys.argv[1:]))
