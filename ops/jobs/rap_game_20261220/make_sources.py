#!/usr/bin/env python3
"""Scarica metadati (titolo, canale, durata, data) e scrive sources.json.

Batch rap game 2026-12-20: i topic caldi della settimana (Whack 100 arrestato,
Boosie vs Fredo Bang, Lil Durk bond condizionale, YNW Melly retrial, Yella
Beezy Mo3, Sauce Walka arresto federale, Chrisean Rock/Blueface CPS, Gervonta
Davis). Solo canali legit come fonti primarie (djvlad, SAY CHEESE!, Cam Capone
News, Tab the Lawyer, Wayno, Hip-Hop Daily, ALL URBAN CENTRAL, ...).

Le subdir Drive di destinazione esistono già; qui si scrivono solo i JSON.
"""
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent

# group -> (celebrity, folder_id, path, [(video_id, requested_for)])
GROUPS = {
    "wack100": (
        "Wack 100", "12Xm2djLK3Tw5ZDuRJ2FEHPHXqQI5qMTn", "Clips/Rap/Whack 100",
        [
            ("J9bTv6KRVco", "Wack 100 / VladTV full interview Boosie Meek Durk"),
            ("TisMqEBmxdc", "Wack 100 / court papers DeKalb felony"),
            ("7QlYOj4ks1A", "Wack 100 / arrest Aaron the Plumber recorded threats"),
            ("hfb4BJwZgPo", "Wack 100 / Charleston White reacts arrest"),
        ],
    ),
    "fredo_bang": (
        "Fredo Bang", "1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD", "Clips/Rap/Fredo Bang",
        [
            ("GuTIgZ61ipo", "Fredo Bang / VladTV part 1 Boosie pulled from show"),
            ("DfjYnBXXjug", "Fredo Bang / VladTV part 2 Frito knock diabetes out"),
            ("dZsZ-khIKcE", "Fredo Bang / VladTV part 3 They Hate My diss"),
            ("P1jVRunwo5E", "Fredo Bang / VladTV part 4 Boosie scavenger Vlad beef"),
            ("Z18GZtnnINM", "Fredo Bang / VladTV part 5"),
            ("uEi9H4iLiJo", "Fredo Bang / Vlad rumor Vlad contacting Marlo Mike"),
        ],
    ),
    "boosie": (
        "Boosie", "14QmS0wk49bzpR2eArmwcYyGNRSdgGyZS", "Clips/Rap/DjValdVS Boosie",
        [
            ("1aUF1KFwQKw", "Boosie / reacts Foxx on Fredo Bang new album"),
            ("3K_tRSYpq8A", "Boosie / son sends Fredo Bang warning new song"),
        ],
    ),
    "lil_durk": (
        "Lil Durk", "1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL", "Clips/Rap/Lil Durk",
        [
            ("tmZGzsi83so", "Lil Durk / still in prison after bond granted"),
            ("ICGud_ktNfM", "Lil Durk / Tab the Lawyer Sony risking $1M bond"),
            ("S_3aNefUv4g", "Lil Durk / Big Homie CC on conditional bond"),
            ("eA1Ydcc7zUM", "Lil Durk / Fredo Bang on why Durk beat his case"),
        ],
    ),
    "ynw_melly": (
        "YNW Melly", "1H_7jp5Ecke_tuhzE470s5z46kooI-ovR", "Clips/Rap/YNW Melly",
        [
            ("y6uV2v6y9F4", "YNW Melly / huge win lead detective grilled"),
            ("HRpbQUwk54Q", "YNW Melly / judge forcing Fredo Bang to testify"),
            ("U3twXVmTKAc", "YNW Melly / Fredo Bang could send Melly to prison"),
        ],
    ),
    "yella_beezy": (
        "Yella Beezy", "1kUJVzULZtQyjLBZ6QbE9w9RtGhqkAyBZ", "Clips/Rap/YellaBezzy",
        [
            ("DCHoE8wRSyk", "Yella Beezy / Jose Bodega cooperated Mo3 murder"),
            ("tUZhTkE65v4", "Yella Beezy / Wack100 on life without parole"),
            ("tTQoKwmpFbk", "Yella Beezy / Ralo Yella Beezy vs Mo3"),
        ],
    ),
    "sauce_walka": (
        "Sauce Walka", "1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l", "Clips/Rap/Sauca Walka",
        [
            ("nfUh17LiT-0", "Sauce Walka / Fredo Bang on human trafficking arrest"),
            ("amxdyJaTeZQ", "Sauce Walka / HoneyKomb Brazy Houston died"),
            ("_1X2CikgbME", "Sauce Walka / why the FBI arrested"),
            ("tHHJWRSgE6Q", "Sauce Walka / girlfriend arrested by the feds"),
        ],
    ),
    "blueface": (
        "Blueface", "1o16k1CDMK4FpSVM0zlcnMzyxJ-Ggpf1H", "Clips/Rap/Blueface",
        [
            ("8kkYh3wGRK8", "Blueface / Chrisean Rock taken things too far"),
            ("eEuSISp9R3E", "Blueface / Chrisean refuses surrender Jr CPS"),
        ],
    ),
    "gervonta_davis": (
        "Gervonta Davis", "1ouvQMrjxd8Tttz4ypLgsUCEW96T5nnvg", "Clips/Boxe/Gervonta Davis",
        [
            ("5FWnpZnxy0U", "Gervonta Davis / trashes Nicki Minaj after exposure"),
            ("EepRnWe88qY", "Gervonta Davis / responds Yaya Mayweather"),
        ],
    ),
}


def meta(vid):
    url = f"https://www.youtube.com/watch?v={vid}"
    cmd = ["yt-dlp", "--extractor-args", "youtube:lang=it", "--skip-download",
           "--print", "%(title)s\t%(channel)s\t%(duration)s\t%(upload_date)s", url]
    out = subprocess.run(cmd, capture_output=True, text=True, timeout=180)
    if out.returncode != 0:
        raise SystemExit(f"yt-dlp failed for {vid}: {out.stderr[-300:]}")
    line = out.stdout.strip().splitlines()[-1]
    title, channel, duration, upload = line.split("\t")
    return title, channel, int(float(duration)), upload


def main():
    sources = {}
    total = 0
    for group, (celebrity, folder_id, path, videos) in GROUPS.items():
        urls, titles, channels, durations, uploads, requested = [], [], [], [], [], []
        for vid, req in videos:
            title, channel, duration, upload = meta(vid)
            if upload == "NA" or duration <= 0:
                raise SystemExit(f"metadata incompleti per {vid}: {upload}/{duration}")
            urls.append(f"https://www.youtube.com/watch?v={vid}")
            titles.append(title)
            channels.append(channel)
            durations.append(duration)
            uploads.append(upload)
            requested.append(req)
            total += 1
            print(f"{group:14s} {vid:12s} {upload} {duration:6d}s {channel[:24]:24s} {title[:60]}")
        sources[group] = {
            "celebrity": celebrity,
            "channel": "YouTube / Hip-Hop media",
            "folder_id": folder_id,
            "path": path,
            "urls": urls,
            "titles": titles,
            "channels": channels,
            "durations": durations,
            "upload_dates": uploads,
            "requested_for": requested,
        }
    (HERE / "sources.json").write_text(json.dumps(sources, indent=1, ensure_ascii=False) + "\n")
    print(f"wrote sources.json ({total} video, {len(sources)} gruppi)")


if __name__ == "__main__":
    main()
