#!/usr/bin/env python3
"""Thin wrapper: the canonical builder is ops/tools/clips_payload_builder.py."""
import pathlib
import sys

TOOLS = pathlib.Path(__file__).resolve().parents[2] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_payload_builder import main  # noqa: E402

if __name__ == "__main__":
    sys.exit(main(default_job_dir=pathlib.Path(__file__).resolve().parent))
