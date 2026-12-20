#!/usr/bin/env python3
"""Scarica metadati e scrive sources.json.

Batch De Gennaro 2026-12-19: nuovi video YouTube su Gianni De Gennaro e su
cosa dicono pentiti, mafiosi ed esperti (esclusi i video già in catalogo,
incluso `_L1Nv60gnJA` già processato in `clips_20261216`).
"""
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI"
PATH = "Clips/Saggezza/De Gennaro"
GROUP = "de_gennaro"

# (video_id, requested_for)
VIDEOS = [
    ("4yDAcjAaJCY", "De Gennaro / Ingroia ex capo polizia"),
    ("XB7F2nWTIXM", "De Gennaro / Gratteri e Saviano reagiscono"),
    ("9nFfnNAT0nQ", "De Gennaro / Saviano e esperti di mafia"),
    ("MTr2-0rhF3s", "De Gennaro / pentiti e Contorno"),
    ("IDdam6rPvDA", "De Gennaro / uomo dello Stato indagato"),
    ("bdcsvKwgsqs", "De Gennaro / via D'Amelio e Antimafia"),
    ("pjoeCiQmkCo", "De Gennaro / morte e misteri mafia e Stato"),
    ("DkpHwFm8INA", "De Gennaro / suicidio reportage"),
    ("i8GdWh0hz8Y", "De Gennaro / Travaglio Passaparola"),
    ("gn7SO4Vxq4Y", "De Gennaro / borsa sparita carte bruciate"),
    ("bj2cijE3IEk", "De Gennaro / Tg1 carte nel PC"),
    ("IMdeqK2qQv8", "De Gennaro / Caselli Patu"),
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
            "celebrity": "De Gennaro",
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
