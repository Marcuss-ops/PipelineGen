#!/usr/bin/env python3
"""Download an entity's already-materialized web candidates for visual review.

Writes <entity>/<candidate_id>.<ext> plus a labelled contact sheet, so the
operator can re-certify the rows whose source URL still serves the image.
"""
import io
import json
import os
import sqlite3
import sys
import urllib.request

from PIL import Image, ImageDraw, ImageFont

DB = os.path.join(os.path.dirname(__file__), "..", "..", "..", "data", "media", "media.db.sqlite")
UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126 Safari/537.36"
CELL = 320
COLS = 5
MIN_SIDE = 800
MIN_PIXELS = 400_000


def main(entity_id, outdir):
    os.makedirs(outdir, exist_ok=True)
    conn = sqlite3.connect(DB)
    rows = conn.execute(
        """SELECT c.candidate_id, c.source_url FROM entity_image_catalog_candidates c
           JOIN entity_image_catalog_materializations m USING(candidate_id)
           WHERE c.canonical_entity_id=? AND m.status='materialized'
             AND c.provider IN ('duckduckgo','wikipedia','wikimedia_commons')
             AND c.status IN ('fresh','stale','active')
           ORDER BY c.rank, c.candidate_id""", (entity_id,)).fetchall()
    saved = []
    for cid, url in rows:
        try:
            req = urllib.request.Request(url, headers={"User-Agent": UA})
            with urllib.request.urlopen(req, timeout=25) as resp:
                body = resp.read()
            with Image.open(io.BytesIO(body)) as img:
                fmt = img.format
                width, height = img.size
                img = img.convert("RGB")
        except Exception as err:  # noqa: BLE001
            print(f"skip {cid}: {str(err)[:90]}", file=sys.stderr)
            continue
        if fmt not in ("JPEG", "PNG", "WEBP"):
            print(f"skip {cid}: format {fmt}", file=sys.stderr)
            continue
        if max(width, height) < MIN_SIDE or width * height < MIN_PIXELS:
            print(f"skip {cid}: {width}x{height}", file=sys.stderr)
            continue
        ext = {"JPEG": "jpg", "PNG": "png", "WEBP": "webp"}[fmt]
        path = os.path.join(outdir, f"{cid}.{ext}")
        with open(path, "wb") as handle:
            handle.write(body)
        saved.append({"candidate_id": cid, "path": path, "width": width, "height": height,
                      "sha256": __import__("hashlib").sha256(body).hexdigest()})
    if not saved:
        print(json.dumps({"entity": entity_id, "error": "no reachable image"}))
        return
    rows_n = (len(saved) + COLS - 1) // COLS
    sheet = Image.new("RGB", (COLS * CELL, rows_n * (CELL + 26)), "white")
    draw = ImageDraw.Draw(sheet)
    font = ImageFont.load_default(size=18)
    for i, entry in enumerate(saved):
        with Image.open(entry["path"]) as img:
            img = img.convert("RGB")
            img.thumbnail((CELL, CELL))
            x = (i % COLS) * CELL + (CELL - img.width) // 2
            y = (i // COLS) * (CELL + 26) + 26 + (CELL - img.height) // 2
            sheet.paste(img, (x, y))
        draw.text(((i % COLS) * CELL + 4, (i // COLS) * (CELL + 26) + 4),
                  f"{i}: id={entry['candidate_id']}", fill="black", font=font)
    sheet_path = os.path.join(outdir, "contact-sheet.png")
    sheet.save(sheet_path)
    print(json.dumps({"entity": entity_id, "sheet": sheet_path, "images": saved}, ensure_ascii=False))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
