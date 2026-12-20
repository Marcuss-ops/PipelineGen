#!/usr/bin/env python3
"""Scarica metadati (titolo, canale, durata, data) e scrive sources.json.

Batch Garlasco 2026-12-19: video YouTube recenti sul caso Garlasco non presenti
nel catalogo (verificato con youtube_search_videos.py --exclude-known), più il
servizio Storie italiane 18/12/2026 con l'avvocato Bocellari richiesto
esplicitamente (GPdIulkvPTo).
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
    ("GPdIulkvPTo", "Garlasco / Storie italiane 18-12 Bocellari"),
    ("xtW4k4GvJW0", "Garlasco / Storie italiane 18-12 ora del delitto"),
    ("f7eiAYfVgtI", "Garlasco / Storie italiane 18-12 Garofano sotto accusa"),
    ("Ebq8OM03UQs", "Garlasco / Ore 14 18-12 Garofano in Procura"),
    ("YSSEx-9Zmeo", "Garlasco / Patu 16-12 colpi di scena"),
    ("n6T3XXUkZtI", "Garlasco / Patu 16-12 parole Garofano"),
    ("eiiI0Mfadvw", "Garlasco / TG La7 Soldani cellulare"),
    ("5mTDifNHBqM", "Garlasco / La7 Attualita ultime notizie"),
    ("kbjhBdsNkKE", "Garlasco / Tg1 intercettato ex avvocato Sempio"),
    ("yGmiQweCXls", "Garlasco / Tg1 indagati falsa perizia DNA"),
    ("2zR6T7tA0_k", "Garlasco / La7 Attualita perito Ricci"),
    ("jYlmNTO3dl4", "Garlasco / Fanpage Garofano"),
    ("JQcQsGYAkWI", "Garlasco / The Social Post testimone"),
    ("pD6XHFkgaCQ", "Garlasco / intercettazioni ex legali Sempio"),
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
