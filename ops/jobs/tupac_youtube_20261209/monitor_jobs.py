#!/usr/bin/env python3
"""Poll the Tupac clip jobs and print a compact status snapshot.

Usage:
  VELOX_ADMIN_TOKEN=... python3 monitor_jobs.py --once
  VELOX_ADMIN_TOKEN=... python3 monitor_jobs.py --timeout 540 --interval 30
"""
from __future__ import annotations

import argparse
import json
import os
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
DEST = "1LuECuZcd8kSU42_76vARm1b4JoeVt5cH"  # Clips/Rap/Tupac Files

TEST_JOB = ("P4KzhCY8QhE", "job_1796839173773748310_f38cdedb")
TERMINAL = {"SUCCEEDED", "COMPLETED", "SUCCESS", "DONE", "FAILED", "ERROR", "CANCELLED", "REJECTED", "DEAD_LETTER"}


def get(path: str) -> dict:
    req = urllib.request.Request(BASE + path, headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.loads(resp.read().decode())


def jobs() -> list[tuple[str, str]]:
    rows = [TEST_JOB]
    for line in (ROOT / "jobs.tsv").read_text().splitlines():
        if line.strip():
            vid, job = line.split("\t")
            rows.append((vid, job))
    return rows


def snapshot() -> bool:
    all_done = True
    counts: dict[str, int] = {}
    for vid, job in jobs():
        d = get(f"/api/jobs/{job}/full")
        j = d.get("job", d)
        st = (j.get("status") or d.get("status") or "UNKNOWN").upper()
        counts[st] = counts.get(st, 0) + 1
        if st not in TERMINAL:
            all_done = False
        detail = j.get("current_detail") or d.get("current_detail") or ""
        print(f"{vid:14} {st:10} {detail[:95]}")
    print("counts:", counts, "| all_terminal:", all_done)
    return all_done


def drive() -> None:
    root = get(f"/api/drive/files?folder_id={DEST}")
    folders = [f for f in root.get("files", []) if f.get("mime_type") == "application/vnd.google-apps.folder"]
    print(f"Tupac Files: {root.get('count')} entries, {len(folders)} subfolders")
    for f in sorted(folders, key=lambda x: x.get("name", "")):
        listing = get(f"/api/drive/files?folder_id={f['id']}")
        print(f"  {f['name']}: {listing.get('count')} files")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--once", action="store_true")
    ap.add_argument("--timeout", type=int, default=540)
    ap.add_argument("--interval", type=int, default=30)
    ap.add_argument("--drive", action="store_true")
    a = ap.parse_args()
    deadline = time.time() + a.timeout
    while True:
        done = snapshot()
        if a.once or done or time.time() >= deadline:
            break
        time.sleep(a.interval)
    if a.drive:
        drive()


if __name__ == "__main__":
    main()
