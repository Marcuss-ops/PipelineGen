#!/usr/bin/env python3
"""Trash the delivered Garlasco video folders that must be replaced.

Uses the repo token.json refresh token, then the Drive REST API directly (no
google-api-python-client in this environment). Folders go to the Drive trash:
they disappear from the destination folder, and the delete stays reversible.

Usage: python3 drive_cleanup.py [folder-name ...]
"""

from __future__ import annotations

import json
import sys
import urllib.parse
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
CREDENTIALS = ROOT / "credentials.json"
TOKEN = ROOT / "token.json"
FOLDER_MIME = "application/vnd.google-apps.folder"


def access_token() -> str:
    token = json.loads(TOKEN.read_text())
    creds = json.loads(CREDENTIALS.read_text()).get("installed") or {}
    body = urllib.parse.urlencode(
        {
            "client_id": creds["client_id"],
            "client_secret": creds["client_secret"],
            "refresh_token": token["refresh_token"],
            "grant_type": "refresh_token",
        }
    ).encode()
    req = urllib.request.Request(
        "https://oauth2.googleapis.com/token",
        data=body,
        headers={"Content-Type": "application/x-www-form-urlencoded"},
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        return json.loads(resp.read().decode())["access_token"]


def find_folders(token: str, name: str) -> list[dict]:
    query = (
        f"name = '{name}' and mimeType = '{FOLDER_MIME}' and trashed = false"
    )
    url = (
        "https://www.googleapis.com/drive/v3/files?"
        + urllib.parse.urlencode(
            {
                "q": query,
                "fields": "files(id,name,parents,webViewLink)",
                "supportsAllDrives": "true",
                "includeItemsFromAllDrives": "true",
            }
        )
    )
    req = urllib.request.Request(url, headers={"Authorization": f"Bearer {token}"})
    with urllib.request.urlopen(req, timeout=120) as resp:
        return json.loads(resp.read().decode()).get("files", [])


def trash_folder(token: str, folder_id: str) -> None:
    url = (
        f"https://www.googleapis.com/drive/v3/files/{folder_id}"
        "?supportsAllDrives=true"
    )
    req = urllib.request.Request(
        url,
        data=json.dumps({"trashed": True}).encode(),
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        },
        method="PATCH",
    )
    with urllib.request.urlopen(req, timeout=120) as resp:
        resp.read()


def main() -> int:
    names = sys.argv[1:]
    if not names:
        print("no folder name given", file=sys.stderr)
        return 2
    token = access_token()
    rc = 0
    for name in names:
        found = find_folders(token, name)
        if not found:
            print(f"{name}: not found (already gone?)")
            continue
        for folder in found:
            trash_folder(token, folder["id"])
            print(f"{name}: trashed {folder['id']} {folder.get('webViewLink', '')}")
    return rc


if __name__ == "__main__":
    raise SystemExit(main())
