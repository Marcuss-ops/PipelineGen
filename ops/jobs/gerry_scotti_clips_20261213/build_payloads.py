#!/usr/bin/env python3
"""Build clips/process payloads for the Gerry Scotti interviews (2026-12-13).

selection.mode=important is NOT usable in this deployment: the resolver fails
closed with "analyzer backend not yet wired". The windows below therefore come
from the interview transcripts (GET /api/clips/transcript, cues with ms
timings), read by hand.

Anti-rematch treatment is ON (copyright block) with the values past jobs used:
zoom 5 percent, mirror, old-TV audio.

Destination: Clips/Saggezza/Gerry Scotti
(1VdNvTotwE6QqjzI54IIZSgDWDzXbGHwE), flat.
Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest).
"""
import json
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1VdNvTotwE6QqjzI54IIZSgDWDzXbGHwE"
COPYRIGHT = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
MIN_S, MAX_S = 4, 600

VIDEOS = [
    {
        "file": "process_vz1t3makAz0.json",
        "id": "vz1t3makAz0",
        "title": "Gerry Scotti, intervista al Festival di Sanremo 2025",
        "channel": "",
        "duration": 189,
        "clips": [
            ("00:02", "00:38", "L'emozione di Sanremo e il sogno nel cassetto",
             "Gerry Scotti racconta l'emozione e lo stupore per il Festival di Sanremo: dice di averlo desiderato per anni, di averlo messo da parte perche come conduttore avrebbero potuto chiamarlo vent'anni prima, e di vivere il palco come un regalo di Carlo Conti.",
             ["Gerry Scotti", "Sanremo 2025", "Carlo Conti", "emozione", "sogno nel cassetto"]),
            ("00:44", "01:14", "Il ritorno in Rai e lo sguardo della sua azienda",
             "Scott i risponde alle voci su un ritorno in Rai: dice che la sua azienda non e interessata e lo ha detto il suo amministratore delegato, poi ammette di essere sempre stato spettatore del Festival e di vedere Sanremo bene sulla Rai, dove il nome e sinonimo del Festival.",
             ["Gerry Scotti", "Rai", "Mediaset", "Sanremo", "ritorno in Rai"]),
            ("01:26", "02:08", "La conduzione, il canto negato e il ricordo di Iva Zanicchi",
             "Scott i spiega che la conduzione di una macchina cosi grande e la parte piu semplice per chi fa il presentatore, scherza sul fatto che non gli lasciano cantare nemmeno nei break pubblicitari e racconta di dover la sua memoria alla madre, al padre e all'amicizia con Iva Zanicchi.",
             ["Gerry Scotti", "conduzione", "Iva Zanicchi", "Sanremo"]),
        ],
        "hooks": [
            ("00:26", "00:38", "Hook: avevo messo da parte Sanremo",
             "Hook in cui Scott i ammette di aver messo da parte il Festival e di viverlo adesso come un regalo di Carlo Conti."),
            ("01:37", "01:49", "Hook: non mi lasciano cantare",
             "Hook ironico in cui Scott i dice che non gli permettono di cantare nemmeno durante i break pubblicitari."),
        ],
        "micros": [
            ("00:44", "00:53", "Micro: la mia azienda non e interessata",
             "Battuta secca sulla sua azienda, che secondo lui non ha alcun interesse a comprarlo o a trattarlo come un test."),
            ("01:54", "02:04", "Micro: la memoria che devo a mia madre e a Iva Zanicchi",
             "Scott i dice a chi deve la sua memoria musicale: la madre, il padre e l'amicizia con Iva Zanicchi."),
        ],
    },
]

PEOPLE = ["Gerry Scotti"]


def sec(ts):
    parts = [int(p) for p in ts.split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


def build(video):
    segs = []
    for start, end, name, summary, tags in video["clips"]:
        segs.append(segment(start, end, name, "celebrity_interview", video, summary, tags))
    for start, end, name, summary in video["hooks"]:
        segs.append(segment(start, end, name, "celebrity_hook", video, summary, ["Gerry Scotti", "Sanremo"]))
    for start, end, name, summary in video["micros"]:
        segs.append(segment(start, end, name, "celebrity_micro", video, summary, ["Gerry Scotti", "Sanremo"]))
    return {
        "url": f"https://www.youtube.com/watch?v={video['id']}",
        "strategy": "verify",
        "concurrency": 2,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {"folder_id": FOLDER, "create_subfolder": False},
        "copyright": COPYRIGHT,
        "segments": segs,
    }


def segment(start, end, name, category, video, summary, tags):
    dur = sec(end) - sec(start)
    assert MIN_S <= dur <= MAX_S, (video["id"], name, dur)
    seg = {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": video["title"],
        "summary": summary,
        "topics": tags,
        "tags": tags,
        "speakers": PEOPLE,
        "mentioned_people": ["Gerry Scotti"],
    }
    if video["channel"]:
        seg["source_channel"] = video["channel"]
    return seg


def main():
    for video in VIDEOS:
        payload = build(video)
        out = HERE / video["file"]
        out.write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        cats = {c: sum(1 for s in payload["segments"] if s["category"] == c)
                for c in ("celebrity_interview", "celebrity_hook", "celebrity_micro")}
        print(f"{video['file']}: {len(payload['segments'])} segmenti {cats}")


if __name__ == "__main__":
    main()
