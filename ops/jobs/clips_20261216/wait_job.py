#!/usr/bin/env python3
"""Thin wrapper: legacy `wait_job.py <job_id> [timeout_s]` -> clips_wait."""
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "tools"))
from clips_wait import main  # noqa: E402

if __name__ == "__main__":
    args = sys.argv[1:]
    translated = []
    if args:
        translated += ["--job-id", args[0]]
    if len(args) > 1:
        translated += ["--timeout-s", args[1]]
    sys.exit(main(["--job-dir", str(HERE), "--payload-dir", str(HERE / "payloads")]
                  + translated + args[2:]))
