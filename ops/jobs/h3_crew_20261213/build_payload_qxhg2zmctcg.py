#!/usr/bin/env python3
"""Build clips/process payload for H3 Cheating Situation (QXHG2Zmctcg, 2026-12-13).

Destination: Clip/PierTv/EthanMo3 (1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME), flat.
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME"
CHANNEL = "penguinz0"
PEOPLE = ["Ethan Klein", "Hila Klein", "MoistCr1TiKaL"]

VIDEO = {
    "file": "process_qxhg2zmctcg.json",
    "id": "QXHG2Zmctcg",
    "title": "H3 Cheating Situation",
    "clips": [
        ("00:43", "02:05", "Il comunicato di Hila Klein: la scoperta della relazione durata oltre 6 mesi",
         "MoistCr1TiKaL legge la dichiarazione ufficiale con cui Hila Klein annuncia la fine del matrimonio ventennale dopo aver scoperto che il marito Ethan ha portato avanti una relazione extraconiugale per oltre sei mesi."),
        ("02:47", "04:33", "L'ipocrisia di Ethan Klein: vecchie clip contro i traditori e le relazioni coi dipendenti",
         "Vengono riproposti spezzoni d'archivio in cui lo stesso Ethan Klein condannava duramente gli uomini sposati con figli che tradiscono le mogli e definiva doppiamente immorale avere relazioni con una propria dipendente."),
        ("05:34", "06:45", "La risposta di Ethan: richiesta di privacy e rinuncia alle quote di H3 e Teddy Fresh",
         "Ethan Klein pubblica due comunicati in cui chiede di rispettare la privacy della famiglia e annuncia di voler cedere tutte le sue quote e partecipazioni finanziarie nel podcast, in Teddy Fresh e Teddy Glow a favore di Hila e della crew."),
        ("08:35", "09:15", "L'ammutinamento della crew e la sospensione a tempo indeterminato dell'H3 Podcast",
         "I membri dello staff dell'H3 Podcast prendono ufficialmente le distanze da Ethan Klein rifiutandosi di continuare a lavorare con lui, decretando la sospensione a tempo indeterminato dello show."),
    ],
    "hooks": [
        ("00:47", "01:01", "Dal comunicato di Hila Klein: sto vivendo un incubo da cui non riesco a svegliarmi, mio marito ha una relazione e mi ha mentito per mesi.", "Hook: incubo di Hila Klein"),
        ("01:19", "01:33", "Prima era 'solo un bacio', poi un 'tradimento emotivo', finche ha ammesso una relazione durata oltre sei mesi: vent'anni di fiducia svaniti in una notte.", "Hook: da bacio a sei mesi"),
        ("04:17", "04:30", "Ethan Klein in una vecchia clip: la persona con cui ha tradito la moglie era una sua dipendente, e un doppio colpo basso etico, chi fa cose del genere?", "Hook: doppio colpo basso etico"),
        ("06:01", "06:15", "Sto lavorando con Hila per rimuovere con urgenza ogni mia proprieta e quota finanziaria dal podcast, da Teddy Fresh e Teddy Glow.", "Hook: rimuovo le mie quote"),
    ],
    "micros": [
        ("02:49", "03:05", "Ethan Klein in passato: odio gli uomini che fanno affrontare il parto alle proprie mogli per avere due splendidi figli e poi vanno a tradirle."),
        ("03:47", "03:58", "Non fidatevi mai di chi ostenta una relazione perfetta: divorzieranno di sicuro, uno dei due sta gia andando con qualcun altro."),
        ("08:06", "08:20", "Avere una relazione per sei mesi non e un errore impulsivo: e un tradimento ripetuto e sistematico di un legame lungo vent'anni."),
        ("08:40", "08:54", "I dipendenti dell'H3 Podcast hanno dichiarato che non lo sosterranno, non lavoreranno piu con lui e che lo show e sospeso a tempo indeterminato."),
    ],
}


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
        "texts": [{"language_code": "it", "title": name, "summary": summary, "description": summary}],
    }


def to_seconds(value):
    parts = [int(p) for p in value.split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


segs = []
for start, end, name, summary in VIDEO["clips"]:
    segs.append(segment(start, end, name, "news_clip", VIDEO, summary))
for start, end, quote, name in VIDEO["hooks"]:
    segs.append(segment(start, end, name, "news_hook", VIDEO, quote))
for start, end, quote in VIDEO["micros"]:
    name = "Micro: " + quote[:60].rstrip()
    segs.append(segment(start, end, name, "news_micro", VIDEO, quote))

for seg in segs:
    dur = to_seconds(seg["end"]) - to_seconds(seg["start"])
    assert 4 <= dur <= 600, (seg["name"], dur)

payload = {
    "url": "https://www.youtube.com/watch?v=" + VIDEO["id"],
    "strategy": "verify",
    "concurrency": 3,
    "force_keyframes": True,
    "keep_audio": True,
    "destination": {"folder_id": FOLDER, "create_subfolder": False},
    "segments": segs,
}

out = os.path.join(HERE, VIDEO["file"])
with open(out, "w", encoding="utf-8") as fh:
    json.dump(payload, fh, indent=2, ensure_ascii=False)
    fh.write("\n")
print(VIDEO["file"], len(segs), "segments")
