#!/usr/bin/env python3
"""Build one index-drive-clip manifest per clip of the Al Bano stock library.

The library (`Stock/Saggezza/Albano E Romina`, Drive folder
19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2) was registered in `clip_folders` on
2026-12-04 but never ingested: the folder held 132 video files and zero
`media_assets` rows, so a stock pool bound to it could not be certified by the
preflight gate and the Master shuffle would have failed in
PUBLISHING_DOCUMENTS. This script turns the recorded listing
(`stock-drive-listing.json`, written by `admin drive-ls --recursive --json`)
into manifests for `admin index-drive-clip`, one file at a time.

Nothing here touches Drive: titles were resolved from YouTube oEmbed once and
are pinned in SOURCES, exactly like the editorial manifest builder.

Usage:
  python3 ops/jobs/albano_romina_20261206/build_stock_manifests.py
"""

from __future__ import annotations

import json
import pathlib
import re

JOB_DIR = pathlib.Path(__file__).resolve().parent
LISTING = JOB_DIR / "stock-drive-listing.json"
OUT_DIR = JOB_DIR / "manifests-stock"

DRIVE_FOLDER_ID = "19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2"
DRIVE_FOLDER_PATH = "Stock/Saggezza/Albano E Romina"
GROUP = "albano_romina_power_stock"
CATEGORY = "stock"
SUBJECT = "Al Bano e Romina Power"

# Titles resolved from https://www.youtube.com/oembed (2026-12-06).
SOURCES = {
    "5mi4ZM_kKPU": ("Al Bano & Romina Power - Canzone blu (Der Montagsmaler, 30.10.1984)", "AlBanoVEVO", "esibizione televisiva di Canzone blu"),
    "9PZGRJrLerI": ("Al Bano & Romina Power - Ci sarà (Euro-Show 12.05.1984)", "AlBanoVEVO", "esibizione televisiva di Ci sarà"),
    "D5mWWim_LXQ": ("Le Invasioni Barbariche - L'intervista barbarica ad Albano Carrisi", "La7", "intervista televisiva ad Albano Carrisi"),
    "FDoSs3bS0Fg": ("Al Bano & Romina Power - Tu soltanto tu (Mi hai fatto innamorare) (ZDF Disco 22.11.1982)", "AlBanoVEVO", "esibizione televisiva di Tu soltanto tu"),
    "mQfIrh50SfY": ("Al Bano & Romina Power - Àngel Casas Show (09.07.1985)", "Daniela Gherman", "esibizione televisiva al programma spagnolo Àngel Casas Show"),
    "pnY0NfDxyio": ("AL BANO, IL CANTANTE CONTADINO | Perfide Interviste", "Perfide Interviste", "intervista satirica ad Al Bano"),
    "QSYafEIkQOQ": ("AL BANO: «ROMINA ESAGERA: QUEI SUOI ATTACCHI CONTRO DI ME NON DOVREBBERO ESISTERE» (4 di 4)", "Franco Bagnasco", "intervista ad Al Bano sul rapporto con Romina Power"),
    "v_4TiA3fqc8": ("In ESCLUSIVA Video Intervista 2009 con Al Bano a Zurigo per www.tuttoitalia.ch", "Tuttoitalia", "intervista ad Al Bano a Zurigo"),
    "xUj-lfx6vbo": ("Al Bano & Romina Power - Felicità (Musikladen 11.03.1982)", "AlBanoVEVO", "esibizione televisiva di Felicità"),
    "YY4DVtE4irg": ("PUTIN, SANREMO, MICHAEL JACKSON E TRAP - con Albano Carrisi", "Gurulandia - Il Podcast", "intervista podcast ad Albano Carrisi"),
    "zbZ-fSBqCK4": ("Al Bano & Romina Power - Sharazan (ZDF Disco 04.01.1982)", "AlBanoVEVO", "esibizione televisiva di Sharazan"),
}

TAGS_BY_SOURCE = {
    "5mi4ZM_kKPU": ["canzone_blu"],
    "9PZGRJrLerI": ["ci_sara"],
    "D5mWWim_LXQ": ["intervista", "la7"],
    "FDoSs3bS0Fg": ["tu_soltanto_tu"],
    "mQfIrh50SfY": ["angel_casas_show"],
    "pnY0NfDxyio": ["intervista", "satira"],
    "QSYafEIkQOQ": ["intervista", "romina_power"],
    "v_4TiA3fqc8": ["intervista", "zurigo"],
    "xUj-lfx6vbo": ["felicita"],
    "YY4DVtE4irg": ["intervista", "podcast"],
    "zbZ-fSBqCK4": ["sharazan"],
}


def slug(value: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", value.lower()).strip("-")


def main() -> None:
    listing = json.loads(LISTING.read_text())
    OUT_DIR.mkdir(parents=True, exist_ok=True)

    by_source: dict[str, list[tuple[int, str, str, int]]] = {}
    for entry in listing.get("entries", []):
        if entry.get("mime_type") != "video/mp4":
            continue
        parts = entry["path"].split("/")
        if len(parts) != 2:
            raise SystemExit(f"unexpected clip path shape: {entry['path']}")
        source_id, filename = parts
        if source_id not in SOURCES:
            raise SystemExit(f"unknown source folder {source_id!r} for {entry['path']}")
        match = re.match(r"clip_(\d+)\.mp4$", filename)
        if not match:
            raise SystemExit(f"unexpected clip filename {filename!r}")
        by_source.setdefault(source_id, []).append(
            (int(match.group(1)), filename, entry["id"], entry.get("size", 0))
        )

    rows = []
    for source_id, (title, channel, context) in SOURCES.items():
        clips = sorted(by_source.get(source_id, []))
        if not clips:
            raise SystemExit(f"no clips found for {source_id}")
        for number, filename, drive_id, size in clips:
            clip_label = f"clip {number:02d}"
            name = f"{title} — {clip_label}"
            description = (
                f"Clip stock senza audio estratto dai primi secondi di «{title}» "
                f"(canale {channel}, https://www.youtube.com/watch?v={source_id}): "
                f"{context}, {clip_label} della libreria. "
                f"Materiale di repertorio su {SUBJECT} usato come base visiva della narrazione."
            )
            manifest = {
                "drive_file_id": drive_id,
                "name": name,
                "description": description,
                "tags": sorted(
                    {
                        "al_bano_romina_power",
                        "al_bano",
                        "romina_power",
                        "clip_stock",
                        "stock",
                        source_id,
                        f"clip_{number:02d}",
                        *TAGS_BY_SOURCE.get(source_id, []),
                    }
                ),
                "source": "stock",
                "category": CATEGORY,
                "group": GROUP,
                "local_subdir": f"{CATEGORY}/{GROUP}/{source_id}",
                "default_filename": filename,
                "metadata": {
                    "content_type": "stock_clip",
                    "subject": SUBJECT,
                    "source_video_id": source_id,
                    "source_video_title": title,
                    "source_channel": channel,
                    "source_url": f"https://www.youtube.com/watch?v={source_id}",
                    "clip_index": f"{number:02d}",
                    "audio_policy": "silent",  # the library export carries no audio track
                    "drive_folder": DRIVE_FOLDER_PATH,
                    "drive_bytes": str(size),
                },
            }
            out = OUT_DIR / f"{slug(source_id)}-stock-{number:02d}.json"
            out.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")
            rows.append(
                {
                    "drive_file_id": drive_id,
                    "asset_id": drive_id,
                    "manifest": str(out.relative_to(JOB_DIR)),
                    "name": name,
                    "source_video_id": source_id,
                    "clip_index": f"{number:02d}",
                }
            )

    (JOB_DIR / "stock-manifest-index.json").write_text(
        json.dumps(
            {
                "drive_folder_id": DRIVE_FOLDER_ID,
                "drive_folder_path": DRIVE_FOLDER_PATH,
                "group": GROUP,
                "category": CATEGORY,
                "clip_count": len(rows),
                "clips": rows,
            },
            ensure_ascii=False,
            indent=2,
        )
        + "\n"
    )
    print(f"wrote {len(rows)} manifests to {OUT_DIR}")


if __name__ == "__main__":
    main()
