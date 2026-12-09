#!/usr/bin/env python3
"""Genera i manifest `index-drive-clip` per la libreria stock Fedez e Chiara Ferragni.

Fonte: snapshot Drive `ops/drive_inventory/latest/stock.json` (read-only).
Cartella: Stock/Saggezza/Fedez e Chiara Ferragni — 14FbolfeT7fku8EUSXM93K_jPypK5qPKg

I 20 file sono clip stock mute della libreria Saggezza. Nessun metadato
editoriale è inventato: nome e descrizione derivano dal nome file e dal path
Drive, le misure (durata, hash, byte) le prende index-drive-clip.

Uso:
  python3 build_stock_manifests.py            # scrive manifests-stock/
"""
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.abspath(__file__))
SNAPSHOT_CANDIDATES = [
    os.path.join(ROOT, "..", "..", "..", "..", "ops", "drive_inventory", "latest", "stock.json"),
    os.path.join(ROOT, "..", "..", "..", "ops", "drive_inventory", "latest", "stock.json"),
]
SNAPSHOT = next((p for p in SNAPSHOT_CANDIDATES if os.path.exists(p)), SNAPSHOT_CANDIDATES[0])
FOLDER_NAME = "Fedez e Chiara Ferragni"
FOLDER_ID = "14FbolfeT7fku8EUSXM93K_jPypK5qPKg"
GROUP = "fedez_e_chiara_ferragni_stock"
SUBJECT = "Fedez e Chiara Ferragni"
LOCAL_SUBDIR = "stock/saggezza/fedez-e-chiara-ferragni"
OUT = os.path.join(ROOT, "manifests-stock")


def find_folder(node, name):
    if (node.get("name") or "") == name:
        return node
    for child in node.get("children") or []:
        found = find_folder(child, name)
        if found:
            return found
    return None


def slug(value):
    return re.sub(r"[^a-z0-9]+", "-", value.lower()).strip("-")


def main():
    snapshot = json.load(open(SNAPSHOT))
    folder = find_folder(snapshot["tree"], FOLDER_NAME)
    if folder is None:
        sys.exit(f"folder {FOLDER_NAME!r} not found in {SNAPSHOT}")
    if folder.get("id") != FOLDER_ID:
        sys.exit(f"unexpected folder id {folder.get('id')} for {FOLDER_NAME!r}")

    files = sorted(folder.get("files") or [], key=lambda f: f.get("name") or "")
    if not files:
        sys.exit("no files in the stock folder")

    os.makedirs(OUT, exist_ok=True)
    for old in os.listdir(OUT):
        if old.endswith(".json"):
            os.remove(os.path.join(OUT, old))

    for index, file in enumerate(files):
        stem = os.path.splitext(file["name"])[0]
        label = stem.replace("_", " ").replace("-", " ").strip()
        manifest = {
            "drive_file_id": file["id"],
            "name": f"{SUBJECT} — {label}",
            "description": (
                f"Clip stock «{label}» della libreria Drive {FOLDER_NAME} "
                f"({FOLDER_ID}), file {file['name']}. Materiale di repertorio "
                f"senza audio usato come base visiva per i soggetti Fedez e "
                f"Chiara Ferragni."
            ),
            "tags": [
                "stock",
                "saggezza",
                "fedez_e_chiara_ferragni",
                slug(label),
            ],
            "source": "stock",
            "category": "stock",
            "group": GROUP,
            "local_subdir": LOCAL_SUBDIR,
            "default_filename": file["name"],
            "metadata": {
                "content_type": "stock_clip",
                "subject": SUBJECT,
                "audio_policy": "silent",
                "drive_folder": f"Stock/Saggezza/{FOLDER_NAME}",
                "drive_file_id": file["id"],
                "drive_bytes": str(file.get("size") or ""),
            },
        }
        out = os.path.join(OUT, f"fedez-chiara-{index + 1:02d}-{slug(label)}.json")
        with open(out, "w", encoding="utf-8") as fh:
            json.dump(manifest, fh, ensure_ascii=False, indent=2)
            fh.write("\n")
        print(f"{out}: {file['name']} -> {SUBJECT} — {label}")

    print(f"{len(files)} manifest in {OUT}")


if __name__ == "__main__":
    main()
