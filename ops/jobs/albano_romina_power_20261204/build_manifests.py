#!/usr/bin/env python3
"""Build one index-drive-clip manifest per editorial clip.

The Drive subfolders are named after their YouTube source video; the sidecar
verify.txt files only carry ffprobe output, so the source titles were resolved
from YouTube oEmbed once and are pinned here. The 2026-12-04 follow-up added
seven source folders with `hook_NN.mp4` clips, handled alongside `clip_NN.mp4`. Nothing in this script
touches Drive: it reads drive-listing.json (recorded by
`admin drive-ls --recursive --json`) and writes manifests/<slug>.json, which
`admin index-drive-clip` consumes one at a time.
"""

import json
import pathlib
import re

JOB_DIR = pathlib.Path(__file__).resolve().parent
LISTING = JOB_DIR / "drive-listing-after.json"
OUT_DIR = JOB_DIR / "manifests"

GROUP = "albano_romina_power"
CATEGORY = "clips"
SUBJECT = "Al Bano e Romina Power"

# Titles resolved from https://www.youtube.com/oembed (2026-12-04). The folder
# name is the YouTube video id, which is the only stable identity the export
# carried over.
SOURCES = {
    "L72x65TMOOc": {
        "title": "Romina Power - L'intervista (Mauritzio Constanzo)",
        "channel": "Anamaria",
        "context": "intervista a Romina Power",
        "tags": ["romina_power", "intervista", "anamaria"],
    },
    "aUTaKrLZCTg": {
        "title": "Intervista ad Al Bano - Domenica In 28/02/2021",
        "channel": "Rai",
        "context": "intervista ad Al Bano a Domenica In",
        "tags": ["al_bano", "intervista", "domenica_in", "rai"],
    },
    "ebSxJ6P_nfk": {
        "title": "Al Bano si racconta, la voce dell'Italia nel mondo - Oggi è un altro giorno 11/01/2022",
        "channel": "Rai",
        "context": "racconto di Al Bano a Oggi è un altro giorno",
        "tags": ["al_bano", "intervista", "oggi_e_un_altro_giorno", "rai"],
    },
    "oOsy3AvyMz8": {
        "title": "L'intervista vip - Al Bano - Citofonare Rai2 31/10/2021",
        "channel": "Rai",
        "context": "intervista vip ad Al Bano a Citofonare Rai2",
        "tags": ["al_bano", "intervista", "citofonare_rai2", "rai"],
    },
    "57RcFueEi_4": {
        "title": "Al Bano risponde all'intervista di Romina Power a \"Belve\" - Domenica In 03/05/2026",
        "channel": "Rai",
        "context": "risposta di Al Bano all'intervista di Romina Power a Belve",
        "tags": ["al_bano", "romina_power", "intervista", "belve", "domenica_in", "rai"],
    },
    "EobNQ1w5Zw8": {
        "title": "Cristel Carrisi: \"Non parlo con mio padre Al Bano da mesi\" - La volta buona 12/10/2026",
        "channel": "Rai",
        "context": "intervista a Cristel Carrisi sul rapporto con il padre Al Bano",
        "tags": ["cristel_carrisi", "al_bano", "intervista", "la_volta_buona", "rai"],
    },
    "fO_epYvtTQ0": {
        "title": "Al Bano contro Romina Power, la reazione dei figli Yari e Cristel - La volta buona 05/05/2026",
        "channel": "Rai",
        "context": "reazione dei figli Yari e Cristel allo scontro tra Al Bano e Romina Power",
        "tags": ["al_bano", "romina_power", "yari_carrisi", "cristel_carrisi", "la_volta_buona", "rai"],
    },
    "nGe5LT2nUbM": {
        "title": "Al Bano, il ricordo della figlia Ylenia scomparsa a New Orleans - Domenica In 03/05/2026",
        "channel": "Rai",
        "context": "ricordo di Ylenia Carrisi, figlia di Al Bano scomparsa a New Orleans",
        "tags": ["al_bano", "ylenia_carrisi", "domenica_in", "rai"],
    },
    "NQk5qS8LiAE": {
        "title": "Al Bano non accetta le scuse di Romina Power: \"È stato un pugno nell'anima\" - La volta buona 06/05/26",
        "channel": "Rai",
        "context": "Al Bano rifiuta le scuse di Romina Power",
        "tags": ["al_bano", "romina_power", "la_volta_buona", "rai"],
    },
    "oAuniRj_3Ws": {
        "title": "Verissimo - Cristel Carrisi: \"Io e papà Al Bano non ci parliamo più\"",
        "channel": "Mediaset Infinity",
        "context": "intervista a Cristel Carrisi sul rapporto con il padre Al Bano a Verissimo",
        "tags": ["cristel_carrisi", "al_bano", "verissimo", "mediaset"],
    },
    "rO5H8EMmuL0": {
        "title": "Al Bano: \"Non parlo più con Romina, Loredana disponibile a incontrarla\" - La volta buona 14/09/2026",
        "channel": "Rai",
        "context": "Al Bano racconta la rottura con Romina Power e la mediazione di Loredana",
        "tags": ["al_bano", "romina_power", "la_volta_buona", "rai"],
    },
}

# Filename prefixes used by the export: full editorial clips and the short
# hook extractions added later. Both live in the same source folder.
CLIP_KINDS = {
    "clip": {"label": "clip", "content_type": "editorial_clip"},
    "hook": {"label": "hook", "content_type": "editorial_clip"},
}


def slug(value: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", value.lower()).strip("-")


def main() -> None:
    listing = json.loads(LISTING.read_text())
    OUT_DIR.mkdir(parents=True, exist_ok=True)

    by_source = {}
    for entry in listing.get("entries", []):
        if entry.get("mime_type") != "video/mp4":
            continue
        parts = entry["path"].split("/")
        if len(parts) != 2:
            raise SystemExit(f"unexpected clip path shape: {entry['path']}")
        source_id, filename = parts
        if source_id not in SOURCES:
            raise SystemExit(f"unknown source folder {source_id!r} for {entry['path']}")
        number = re.match(r"(clip|hook)_(\d+)\.mp4$", filename)
        if not number:
            raise SystemExit(f"unexpected clip filename {filename!r}")
        by_source.setdefault(source_id, []).append(
            (number.group(1), int(number.group(2)), filename, entry["id"], entry.get("size", 0))
        )

    written = 0
    index_rows = []
    for source_id, meta in SOURCES.items():
        clips = sorted(by_source.get(source_id, []))
        if not clips:
            raise SystemExit(f"no clips found for {source_id}")
        for kind, number, filename, drive_id, size in clips:
            kind_meta = CLIP_KINDS[kind]
            clip_label = f"{kind_meta['label']} {number:02d}"
            name = f"{meta['title']} — {clip_label}"
            description = (
                f"Clip editoriale estratto da «{meta['title']}» "
                f"(canale {meta['channel']}, https://www.youtube.com/watch?v={source_id}): "
                f"{meta['context']}, {clip_label} del montaggio. "
                f"Materiale di repertorio su {SUBJECT} per la narrazione e il montaggio."
            )
            manifest = {
                "drive_file_id": drive_id,
                "name": name,
                "description": description,
                "tags": sorted(
                    {
                        "al_bano_romina_power",
                        "clip_editoriale",
                        source_id,
                        f"{kind}_{number:02d}",
                        *(["hook"] if kind == "hook" else []),
                        *meta["tags"],
                    }
                ),
                "source": "youtube",
                "category": CATEGORY,
                "group": GROUP,
                "local_subdir": f"{CATEGORY}/{GROUP}/{source_id}",
                "metadata": {
                    "content_type": kind_meta["content_type"],
                    # Only hooks carry the explicit kind; the 32 clips indexed on
                    # the first pass keep byte-identical manifests.
                    **({"clip_kind": kind} if kind == "hook" else {}),
                    "subject": SUBJECT,
                    "source_video_id": source_id,
                    "source_video_title": meta["title"],
                    "source_channel": meta["channel"],
                    "source_url": f"https://www.youtube.com/watch?v={source_id}",
                    "clip_index": f"{number:02d}",
                    "drive_folder": "Clips/Saggezza/Albano Romina Power",
                    "drive_bytes": str(size),
                },
            }
            out = OUT_DIR / f"{slug(source_id)}-{kind}-{number:02d}.json"
            out.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")
            written += 1
            index_rows.append(
                {
                    "drive_file_id": drive_id,
                    "asset_id": drive_id,
                    "manifest": str(out.relative_to(JOB_DIR)),
                    "name": name,
                    "source_video_id": source_id,
                    "clip_kind": kind,
                }
            )

    (JOB_DIR / "manifest-index.json").write_text(
        json.dumps(
            {
                "drive_folder_id": "1KkkEadIJALzQkyf0jOQKLyh5Bo_1Ebjh",
                "drive_folder_path": "Clips/Saggezza/Albano Romina Power",
                "group": GROUP,
                "category": CATEGORY,
                "clip_count": written,
                "clips": index_rows,
            },
            ensure_ascii=False,
            indent=2,
        )
        + "\n"
    )
    print(f"wrote {written} manifests to {OUT_DIR}")


if __name__ == "__main__":
    main()
