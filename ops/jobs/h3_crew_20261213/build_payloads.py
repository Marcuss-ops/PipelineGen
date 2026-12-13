#!/usr/bin/env python3
"""Build clips/process payload for the H3 crew batch (2026-12-13).

Destination: Clip/PierTv/EthanMo3 (1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME), flat.
Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest/Segment).
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME"
CHANNEL = "H3 crew got EXPOSED"
PEOPLE = ["Ethan Klein", "Hila Klein", "AB", "Harley", "Tamara", "Lena", "Olivia"]

VIDEOS = [
    {
        "file": "process_idbhyqublpu.json",
        "id": "idBHYQubLpU",
        "title": "H3 crew got EXPOSED...(tamara speaking out soon)",
        "clips": [
            ("00:25", "03:20", "Il licenziamento di Lena incinta e il mistero dello spot di Olivia per Teddy Glow",
             "Si discute del licenziamento di Lena (incinta) dal suo nuovo ruolo marketing subito prima del crollo dello show e dell'apparizione di Olivia in un TikTok di Teddy Glow, probabilmente legato a una sponsorizzazione preregistrata con Netflix."),
            ("04:14", "06:46", "Le rivelazioni di Harley: chi sapeva della relazione e l'indagine HR su Ethan Klein",
             "L'ex membro della crew Harley conferma che Love (e forse altri due) sapevano della relazione prima di Hila, spiegando di aver cambiato idea su Tamara solo dopo aver visto i messaggi dell'indagine HR e lo squilibrio di potere con Ethan."),
            ("06:47", "08:28", "Voci su un'intervista di Tamara con Andrew Callaghan e i contatti con la crew",
             "Circolano voci secondo cui Tamara avrebbe registrato un'intervista-verita a Los Angeles con Andrew Callaghan di Channel 5, mentre emerge che ha gia contattato privatamente sia Girl with a Microphone che Harley."),
            ("08:29", "10:25", "AB chiama Tamara per errore in diretta e la verita sull'ultimo episodio H3",
             "Mentre legge un messaggio provocatorio in diretta, AB fa partire per errore una telefonata a Tamara; infine Harley smentisce che nell'ultima puntata stessero leggendo notizie sullo scandalo, chiarendo che si trattava di un Amber Alert."),
        ],
        "hooks": [
            ("00:38", "00:52", "Solo un giorno prima che tutto crollasse, Lena aveva appena iniziato un nuovo ruolo marketing a Teddy Fresh e Teddy Glow, ed era entusiasta.", "Hook: Lena assume prima del crollo"),
            ("04:46", "05:00", "Harley confessa: si, glielo aveva detto lei, e credo lo sapessero anche altre due persone. Abbiamo fatto un'intera riunione su questo.", "Hook: lo sapevano altre due persone"),
            ("06:22", "06:35", "Quando finalmente ho visto come parla davvero lui e ho letto quei messaggi, ho capito: pensavo fossero innamorati, invece lei e una vittima.", "Hook: pensavo innamorati, e una vittima"),
            ("09:07", "09:16", "Panico in diretta per AB: ho appena fatto partire per sbaglio una chiamata a Tamara! Ho riattaccato subito, come diavolo e successo?", "Hook: chiamata per sbaglio a Tamara"),
        ],
        "micros": [
            ("03:34", "03:42", "Fare uno shooting fotografico con le mie dipendenti pochi giorni prima di licenziarle: che vera 'girl boss'."),
            ("06:36", "06:45", "Non era solo un capo: era un milionario che lei idolatrava e lui lo sapeva. C'e un'indagine delle risorse umane, nessuna scusa."),
            ("09:49", "10:01", "Volete sapere perche guardavamo tutti il telefono nell'ultima puntata di H3? Era solo un Amber Alert."),
        ],
    },
]


def segment(start, end, name, category, video, summary):
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": video["title"],
        "source_channel": CHANNEL,
        "summary": summary,
        "topics": [summary],
        "tags": ["H3", "Ethan Klein", "Hila Klein", category],
        "speakers": PEOPLE,
        "mentioned_people": PEOPLE,
        "hook": summary,
        "texts": [
            {
                "language_code": "it",
                "title": name,
                "summary": summary,
                "description": summary,
            }
        ],
    }


def build(video):
    segs = []
    for start, end, name, summary in video["clips"]:
        segs.append(segment(start, end, name, "news_clip", video, summary))
    for start, end, quote, name in video["hooks"]:
        segs.append(segment(start, end, name, "news_hook", video, quote))
    for start, end, quote in video["micros"]:
        name = "Micro: " + quote[:60].rstrip()
        segs.append(segment(start, end, name, "news_micro", video, quote))
    return {
        "url": "https://www.youtube.com/watch?v=" + video["id"],
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {"folder_id": FOLDER, "create_subfolder": False},
        "segments": segs,
    }


def to_seconds(value):
    parts = [int(p) for p in value.split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


for video in VIDEOS:
    payload = build(video)
    for seg in payload["segments"]:
        dur = to_seconds(seg["end"]) - to_seconds(seg["start"])
        assert 4 <= dur <= 600, (video["id"], seg["name"], dur)
    out = os.path.join(HERE, video["file"])
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    print(video["file"], len(payload["segments"]), "segments")
