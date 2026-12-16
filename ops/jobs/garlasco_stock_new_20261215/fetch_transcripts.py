#!/usr/bin/env python3
"""Thin wrapper: canonical transcript client is ops/tools/clips_fetch_transcripts.py."""
import pathlib
import sys

TOOLS = pathlib.Path(__file__).resolve().parents[2] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_fetch_transcripts import main  # noqa: E402

if __name__ == "__main__":
    sys.exit(main(default_job_dir=pathlib.Path(__file__).resolve().parent))
