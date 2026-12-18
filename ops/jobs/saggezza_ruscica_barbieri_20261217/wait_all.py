#!/usr/bin/env python3
"""Thin wrapper: canonical monitor is ops/tools/clips_wait.py."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clips_wait import main  # noqa: E402

if __name__ == "__main__":
    sys.exit(main(["--job-dir", str(HERE)] + sys.argv[1:]))
