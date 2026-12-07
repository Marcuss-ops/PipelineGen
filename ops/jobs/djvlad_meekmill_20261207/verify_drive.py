#!/usr/bin/env python3
"""Verify the Drive folder holds every clip referenced by clip_index.json.

Lists the destination folder through GET /api/drive/files and compares the
Drive file ids of the newly indexed clips with what Drive actually reports.
Exits 0 only when every new clip is present and the folder total matches.
"""

import json
import os
import sys
import unicodedata
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
FOLDER_ID = "1loE_sDBtmxss1c4XozteZnCtOkFKvmaO"
NEW_VIDEOS = {
    "QKQkF_pCcJM",
    "SmQVtzHoU0U",
    "Ynj_oBtqHpo",
    "nJEvj5lXRzw",
    "o7KfV7Z7Lfc",
    "tG31FKjAhh4",
}
FILE_MIME_PREFIX = "video/"


def fold(name):
    """Drive drops non-ASCII characters entirely, so compare ASCII-only names."""
    return "".join(ch for ch in name if ch.isascii())


def list_files():
    req = urllib.request.Request(
        f"{BASE}/api/drive/files?folder_id={FOLDER_ID}",
        headers={"X-Velox-Admin-Token": TOKEN},
    )
    with urllib.request.urlopen(req, timeout=120) as resp:
        return json.loads(resp.read().decode())


def main():
    index = json.loads((ROOT / "clip_index.json").read_text())
    new_entries = [
        entry
        for video in index["videos"]
        if video["video_id"] in NEW_VIDEOS
        for entry in video["entries"]
    ]

    body = list_files()
    files = body.get("files") or []
    by_id = {f["id"]: f for f in files}
    videos = [f for f in files if str(f.get("mime_type", "")).startswith(FILE_MIME_PREFIX)]

    missing = [e for e in new_entries if e["drive_file_id"] not in by_id]
    wrong_name = [
        e
        for e in new_entries
        if e["drive_file_id"] in by_id and fold(by_id[e["drive_file_id"]]["name"]) != fold(e["filename"])
    ]
    sanitized = [
        e
        for e in new_entries
        if e["drive_file_id"] in by_id and by_id[e["drive_file_id"]]["name"] != e["filename"]
    ]

    indexed_ids = {e["drive_file_id"] for e in new_entries}
    previous_ids = {
        entry["drive_file_id"]
        for video in index["videos"]
        if video["video_id"] not in NEW_VIDEOS
        for entry in video["entries"]
    }
    unrelated = [f for f in videos if f["id"] not in indexed_ids | previous_ids]

    print(f"drive folder {FOLDER_ID}: {len(files)} entries, {len(videos)} video files")
    print(f"new clips indexed: {len(new_entries)}")
    print(f"new clips found on Drive: {len(new_entries) - len(missing)}")
    print(f"previous batch clips on Drive: {len(previous_ids - set(by_id)) == 0 and len(previous_ids) or 'partial'}")
    if unrelated:
        print(f"other video files in folder: {len(unrelated)}")
        for f in unrelated[:10]:
            print(f"  other: {f['name']}")
    if missing:
        print(f"MISSING ON DRIVE ({len(missing)}):")
        for e in missing:
            print(f"  {e['video_id']} {e['start']}-{e['end']} {e['name']}")
    if sanitized:
        print(f"names sanitized by Drive (accents stripped): {len(sanitized)}")
    if wrong_name:
        print(f"NAME MISMATCH ({len(wrong_name)}):")
        for e in wrong_name:
            print(f"  {e['drive_file_id']} expected {e['filename']} got {by_id[e['drive_file_id']]['name']}")

    expected = len(new_entries) + len(previous_ids)
    if len(videos) != expected:
        print(f"WARN folder video count {len(videos)} != expected {expected}")
        return 3
    if missing or wrong_name:
        return 2
    print("OK: every indexed clip is present in the Drive folder")
    return 0


if __name__ == "__main__":
    sys.exit(main())
