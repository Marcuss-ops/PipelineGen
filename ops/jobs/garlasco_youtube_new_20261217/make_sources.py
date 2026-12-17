#!/usr/bin/env python3
"""Scarica metadati (titolo, canale, durata, data) e scrive sources.json.

Video scelti dalla ricerca YouTube "garlasco" del 2026-12-17, non presenti
nel catalogo (verificato con `velox clips search --source-id`).
"""
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp"
PATH = "Clips/Saggezza/Garlasco"
GROUP = "garlasco"

# (video_id, requested_for)
VIDEOS = [
    ("TXHrtibkGfs", "Garlasco / Luciano Garofano"),
    ("ZC-FebEjcL4", "Garlasco / Luciano Garofano"),
    ("VY-2RNagvJM", "Garlasco / Luciano Garofano"),
    ("hgT-uhf1iNM", "Garlasco / Luciano Garofano"),
    ("g3Rft3UMqP4", "Garlasco / RIS Palmegiani Taormina"),
    ("GZwkAV_1u7Q", "Garlasco / prove RIS"),
    ("Gz_gebKfn4Q", "Garlasco / errori RIS 2007"),
    ("QtQ2n5_QjL0", "Garlasco / perito De Stefano"),
    ("09OQepWLPwA", "Garlasco / De Stefano Capra"),
    ("NnaoioJ0yIc", "Garlasco / Giletti Garofano"),
]


def meta(vid):
    url = f"https://www.youtube.com/watch?v={vid}"
    cmd = ["yt-dlp", "--extractor-args", "youtube:lang=it", "--skip-download",
           "--print", "%(title)s\t%(channel)s\t%(duration)s\t%(upload_date)s", url]
    out = subprocess.run(cmd, capture_output=True, text=True, timeout=120)
    if out.returncode != 0:
        raise SystemExit(f"yt-dlp failed for {vid}: {out.stderr[-300:]}")
    line = out.stdout.strip().splitlines()[-1]
    title, channel, duration, upload = line.split("\t")
    return title, channel, int(float(duration)), upload


def main():
    urls, titles, channels, durations, uploads, requested = [], [], [], [], [], []
    for vid, req in VIDEOS:
        title, channel, duration, upload = meta(vid)
        if upload == "NA" or duration <= 0:
            raise SystemExit(f"metadata incompleti per {vid}: {upload}/{duration}")
        urls.append(f"https://www.youtube.com/watch?v={vid}")
        titles.append(title)
        channels.append(channel)
        durations.append(duration)
        uploads.append(upload)
        requested.append(req)
        print(f"{vid}\t{upload}\t{duration}s\t{channel}\t{title[:80]}")
    sources = {
        GROUP: {
            "celebrity": "Garlasco",
            "channel": "YouTube / TV",
            "folder_id": FOLDER,
            "path": PATH,
            "urls": urls,
            "titles": titles,
            "channels": channels,
            "durations": durations,
            "upload_dates": uploads,
            "requested_for": requested,
        }
    }
    (HERE / "sources.json").write_text(json.dumps(sources, indent=1, ensure_ascii=False) + "\n")
    print(f"wrote sources.json ({len(urls)} video)")


if __name__ == "__main__":
    main()
