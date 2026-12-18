#!/usr/bin/env python3
"""Crea le subdir Drive per ogni artista sotto Clips/Saggezza (idempotente)."""
import json, subprocess, pathlib, sys
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from manifest import ARTISTS, SAGGEZZA

HERE = pathlib.Path(__file__).resolve().parent
folders_path = HERE / "folders.json"
folders = json.loads(folders_path.read_text()) if folders_path.exists() else {}

# snapshot existing subfolders of Saggezza
out = subprocess.run(["./bin/admin", "drive-ls", "-folder", SAGGEZZA, "-json"],
                     capture_output=True, text=True, check=True).stdout
existing = {e["name"]: e["id"] for e in json.loads(out)["entries"] if e.get("type") == "folder"}
alias = {"Al Bano & Romina Power": "Albano Romina Power"}

for slug, artist, folder_name in ARTISTS:
    if slug in folders and folders[slug].get("folder_id"):
        continue
    if folder_name is None:
        name = alias[artist]
        fid = existing.get(name)
        if not fid:
            raise SystemExit(f"cartella esistente non trovata: {name}")
        folders[slug] = {"artist": artist, "folder_name": name, "folder_id": fid, "reused": True}
        print("REUSE", slug, name, fid, flush=True)
    else:
        fid = existing.get(folder_name)
        if fid:
            folders[slug] = {"artist": artist, "folder_name": folder_name, "folder_id": fid, "reused": True}
            print("EXISTS", slug, folder_name, fid, flush=True)
        else:
            res = subprocess.run(["./bin/admin", "drive-create-folder", "-parent", SAGGEZZA, "-name", folder_name],
                                 capture_output=True, text=True, check=True).stdout
            fid = ""
            for line in res.splitlines():
                if line.startswith("folder_id="):
                    fid = line.split("=",1)[1].strip()
            if not fid:
                raise SystemExit(f"creazione fallita per {folder_name}: {res}")
            folders[slug] = {"artist": artist, "folder_name": folder_name, "folder_id": fid, "reused": False}
            print("CREATE", slug, folder_name, fid, flush=True)
    folders_path.write_text(json.dumps(folders, ensure_ascii=False, indent=1) + "\n")
print("folders", len(folders))
