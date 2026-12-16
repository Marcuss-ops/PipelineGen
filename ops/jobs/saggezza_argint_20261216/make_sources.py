#!/usr/bin/env python3
"""Scarica i metadati (titolo/it, canale, durata, data) e scrive sources.json."""
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "19iZzC393RVVm7Mtcg2rBL7J_SEh4yVn2"
PATH = "Clips/Saggezza/Riccardo Argint"
GROUP = "argint"

# (video_id, requested_for)
VIDEOS = [
    ("OykoWBpNl8Y", "Riccardo Argint / Ritratto / Milan / Vita in diretta"),
    ("s74W8XTuHQA", "Riccardo Argint / Omicidio / casa / Tg1"),
    ("QZwqmrqwYYI", "Riccardo Argint / Quartiere / residente / La Repubblica"),
    ("ZPF-qfd4QBM", "Riccardo Argint / Ritratto / Il Mattino"),
    ("AH6f4zdvwSw", "Riccardo Argint / Omicidio / TG2000"),
    ("y6HkVn8S1aQ", "Riccardo Argint / Dolore amici / 1mattina News"),
    ("bavrZm3ct4E", "Riccardo Argint / Veglia funebre / La Repubblica"),
    ("ME-Re5MmGYg", "Riccardo Argint / Testimone / Il Mattino"),
    ("Z_imhsa1WeY", "Riccardo Argint / Pianoforte / Milan / Corriere della Sera"),
    ("2oI7RL8N624", "Riccardo Argint / Fiori e candele / Tgcom24"),
    ("t1S6z1jSqHY", "Riccardo Argint / Movente 500 euro / Porta a porta"),
    ("MERSAkzrB8Y", "Riccardo Argint / Confessione Gatti / 1mattina News"),
    ("b5CIaevlmsg", "Riccardo Argint / Confessione Gatti / Ore 14"),
    ("3trnXjZqqLQ", "Riccardo Argint / David Gatti / Tgcom24"),
    ("Gc5-cWVRwO0", "Riccardo Argint / Secondo fermato / Il Mattino"),
    ("Ejvz9ODOJKI", "Riccardo Argint / Violenza / 1Mattina News"),
    ("5quWTY--32o", "Riccardo Argint / Complice fermato / Ore 14"),
    ("LIi3P-8ocSI", "Riccardo Argint / Interrogatorio / Vita in Diretta"),
    ("LgpL082E5k8", "Riccardo Argint / Tufano / alanews"),
    ("fsKH2nZwHMo", "Riccardo Argint / Legale Gatti / Milano Pavia NEWS"),
    ("zCVMjmFU3RA", "Riccardo Argint / Gatti in carcere / Leggo"),
    ("jGdDQNw8vD4", "Riccardo Argint / Accuse due fermati / 1mattina News"),
    ("m2mrrwdnuaY", "Riccardo Argint / Legali indagati / Il Mattino"),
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
        urls.append(f"https://www.youtube.com/watch?v={vid}")
        titles.append(title)
        channels.append(channel)
        durations.append(duration)
        uploads.append(upload)
        requested.append(req)
        print(vid, duration, upload, channel, "|", title)
    doc = {GROUP: {
        "celebrity": "Riccardo Argint",
        "channel": "YouTube / TV",
        "folder_id": FOLDER,
        "path": PATH,
        "urls": urls,
        "titles": titles,
        "channels": channels,
        "durations": durations,
        "upload_dates": uploads,
        "requested_for": requested,
    }}
    (HERE / "sources.json").write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
    print("wrote sources.json", len(urls))


if __name__ == "__main__":
    main()
