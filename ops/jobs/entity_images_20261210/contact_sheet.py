#!/usr/bin/env python3
"""Build a labelled contact sheet from an entity's materialized CAS images so a
human can decide which candidates show the person."""
import json
import os
import sqlite3
import sys

from PIL import Image, ImageDraw, ImageFont

DB = os.path.join(os.path.dirname(__file__), "..", "..", "..", "data", "media", "media.db.sqlite")
CAS = os.path.join(os.path.dirname(__file__), "..", "..", "..", "data", "cas")
CELL = 320
COLS = 5


def cas_path(sha):
    return os.path.join(CAS, sha[:2], sha[2:4], sha)


def main(entity_id, out):
    conn = sqlite3.connect(DB)
    rows = conn.execute(
        """SELECT c.candidate_id, c.content_sha256, c.width, c.height
           FROM entity_image_catalog_candidates c
           JOIN entity_image_catalog_materializations m USING(candidate_id)
           WHERE c.canonical_entity_id=? AND m.status='materialized'
           ORDER BY c.rank, c.candidate_id""", (entity_id,)).fetchall()
    entries = []
    for cid, sha, w, h in rows:
        path = cas_path(sha or "")
        if sha and os.path.exists(path):
            entries.append((cid, path, w, h))
    if not entries:
        print(json.dumps({"entity": entity_id, "error": "no CAS images"}))
        return
    rows_n = (len(entries) + COLS - 1) // COLS
    sheet = Image.new("RGB", (COLS * CELL, rows_n * (CELL + 26)), "white")
    draw = ImageDraw.Draw(sheet)
    font = ImageFont.load_default(size=18)
    manifest = []
    for i, (cid, path, w, h) in enumerate(entries):
        try:
            with Image.open(path) as img:
                img = img.convert("RGB")
                img.thumbnail((CELL, CELL))
                x = (i % COLS) * CELL + (CELL - img.width) // 2
                y = (i // COLS) * (CELL + 26) + 26 + (CELL - img.height) // 2
                sheet.paste(img, (x, y))
        except Exception as err:  # noqa: BLE001
            print(f"skip {cid}: {err}")
            continue
        label = f"{i}: id={cid} {w}x{h}"
        draw.text(((i % COLS) * CELL + 4, (i // COLS) * (CELL + 26) + 4), label, fill="black", font=font)
        manifest.append({"index": i, "candidate_id": cid, "path": path})
    sheet.save(out)
    print(json.dumps({"entity": entity_id, "sheet": out, "images": len(manifest),
                      "manifest": manifest}, ensure_ascii=False))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
