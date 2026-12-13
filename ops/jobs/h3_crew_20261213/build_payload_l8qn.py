#!/usr/bin/env python3
"""Build clips/process payloads for the Ethan Klein leak batch (2026-12-13).

Destination: Clip/PierTv/EthanMo3 (1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME), flat.
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME"

VIDEOS = [
    {
        "file": "process_l8qnm2kzgmy.json",
        "id": "l8QnM2KzGMY",
        "title": "He just leaked everything..",
        "channel": "Asmongold Clips",
        "people": ["Ethan Klein", "Hila Klein", "Tamara"],
        "clips": [
            ("00:00", "01:02", "Il ritorno in diretta di Ethan Klein: ammissione del tradimento, divorzio e futuro dello show",
             "Ethan Klein torna in diretta da solo dopo lo scandalo ammettendo di aver tradito Hila, di essere divorziato e di voler ripartire quasi in solitaria dopo che l'intera crew ha lasciato lo show."),
            ("01:03", "01:45", "Le critiche alla crew per le dichiarazioni pubbliche e il leak accidentale su Google Drive",
             "Ethan accusa alcuni membri della crew di aver alimentato il caos mediatico come fossero in 'Game of Thrones', prima di mostrare per errore sul proprio schermo una cartella di Google Drive piena di prove e chat private."),
            ("01:46", "03:05", "Il contenuto degli screenshot trapelati: la richiesta di 1 milione di dollari e le minacce",
             "Asmongold legge i messaggi mostrati per sbaglio da Ethan: emergono chat con Tamara in cui si parla di un presunto tentativo di bacio, della minaccia di rivelare tutto alla crew in caso di licenziamento e della richiesta di un milione di dollari per mantenere il segreto."),
        ],
        "hooks": [
            ("00:00", "00:13", "Ethan Klein in diretta: ho tradito Hila e questo ha avuto conseguenze terribili: ho perso praticamente tutto, la crew se n'e andata e sto divorziando.", "Hook: ho perso praticamente tutto"),
            ("01:21", "01:35", "Alcuni membri della crew pensavano di essere stati scritturati per Game of Thrones invece che per un podcast comico, diffondendo informazioni private.", "Hook: scritturati per Game of Thrones"),
            ("02:43", "02:56", "Dai messaggi trapelati sullo schermo di Ethan: se vuole davvero che resti un segreto, allora voglio un milione.", "Hook: voglio un milione"),
        ],
        "micros": [
            ("00:26", "00:34", "Nessuno di loro voleva piu lavorare con me, comprensibilmente: in pratica sono stato licenziato dalla mia stessa azienda."),
            ("02:33", "02:42", "Spero davvero che tu non gli abbia detto che ho provato a baciarti e poi ti ho licenziata. Ti odio, non licenziarmi per favore, amo il mio lavoro."),
            ("03:06", "03:20", "Ethan si accorge del disastro in diretta: ora sono senza freni, non crederete a quello che ho in programma per voi."),
        ],
    },
    {
        "file": "process_lrp2qj2pcs.json",
        "id": "LrP2qj2-pcs",
        "title": "Ethan Klein Just Made The Worst Mistake of His Life",
        "channel": "Atozy",
        "people": ["Ethan Klein", "Hila Klein", "Tamara", "Jensen Huang", "Atozy"],
        "clips": [
            ("00:00", "01:35", "Il disastroso ritorno in streaming di Ethan Klein e la battuta sull'ukulele",
             "Atozy analizza il ritorno in diretta di Ethan Klein dopo sei settimane di silenzio, criticando la scelta di aprire il video con una battuta fuori luogo sull'ukulele in stile Colleen Ballinger mentre affronta il divorzio da Hila."),
            ("01:51", "03:05", "Il paragone fuori luogo con il CEO di Nvidia Jensen Huang",
             "Durante la diretta, Ethan guarda un video del ritorno in ufficio del CEO di Nvidia Jensen Huang, accolto con fiori e applausi nonostante uno scandalo personale, paragonando surreamente la propria situazione a quella del magnate."),
            ("07:30", "09:45", "L'assunzione di responsabilita e le frecciate all'ex crew dell'H3 Podcast",
             "Pur dichiarandosi unico responsabile per aver oltrepassato i limiti da capo e marito, Ethan punzecchia la sua ex crew sostenendo che, dopo averlo cacciato per evitare drammi, si siano rivelati ancora piu caotici di lui."),
            ("15:13", "18:05", "Analisi dettagliata degli screenshot trapelati: il ricatto da 1 milione e la reazione di Hila",
             "Atozy ingrandisce e legge gli screenshot trapelati prima che Ethan tagliasse il VOD: emergono la richiesta di un milione di dollari per il silenzio, la risposta categorica di Hila ('sul mio cadavere') e le minacce di informare l'intero staff."),
            ("18:30", "21:05", "La scaletta segreta su Google Drive: le battute contro la crew e Jensen Huang erano preparate",
             "Dallo stesso errore su OBS emerge anche il documento con la scaletta scritta da Ethan prima della diretta, dimostrando che sia le frecciate contro gli ex dipendenti sia il paragone con Jensen Huang erano stati pianificati a tavolino."),
        ],
        "hooks": [
            ("00:09", "00:23", "E andato in diretta e ha mostrato per sbaglio gli screenshot principali del tradimento, incluso il motivo per cui Hila ha reso tutto pubblico.", "Hook: screenshot mostrati per sbaglio"),
            ("03:30", "03:43", "Ethan Klein in apertura di live con un ukulele in mano: non credo che mi servira questo, scusate, era una battuta stupida, l'ho comprato apposta.", "Hook: battuta sull'ukulele"),
            ("15:52", "16:05", "Dagli screenshot trapelati: se lo dici alla crew e un rischio; se lei vuole davvero che resti un segreto, allora voglio un milione.", "Hook: voglio un milione per il segreto"),
            ("19:32", "19:46", "Nel copione scritto da Ethan prima della live: pensavano di eliminare il drama licenziandomi, ma si sono rivelati piu incasinati di me.", "Hook: piu incasinati di me"),
        ],
        "micros": [
            ("02:11", "02:23", "Immagina di guardare un video mentre la tua vita va a rotoli e dire: cavolo, avrei dovuto fare esattamente come ha fatto lui."),
            ("16:46", "17:00", "Ho coinvolto l'avvocato, ma quando e stato presentato il piano lei ha risposto praticamente: sul mio cadavere."),
            ("18:40", "18:54", "Ethan ha cliccato per sbaglio sul suo Google Drive in diretta, mostrando note, cartelle e screenshot compromettenti per colpa di OBS."),
            ("20:53", "21:04", "Non e Jensen Huang, non ha fondato un'azienda da mille miliardi di dollari, e la moglie di Jensen e ancora con lui."),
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
        "source_channel": video["channel"],
        "summary": summary,
        "topics": [summary],
        "tags": ["H3", "Ethan Klein", "Hila Klein", category],
        "speakers": video["people"],
        "mentioned_people": video["people"],
        "hook": summary,
        "texts": [{"language_code": "it", "title": name, "summary": summary, "description": summary}],
    }


def to_seconds(value):
    parts = [int(p) for p in value.split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


for video in VIDEOS:
    segs = []
    for start, end, name, summary in video["clips"]:
        segs.append(segment(start, end, name, "news_clip", video, summary))
    for start, end, quote, name in video["hooks"]:
        segs.append(segment(start, end, name, "news_hook", video, quote))
    for start, end, quote in video["micros"]:
        name = "Micro: " + quote[:60].rstrip()
        segs.append(segment(start, end, name, "news_micro", video, quote))
    for seg in segs:
        dur = to_seconds(seg["end"]) - to_seconds(seg["start"])
        assert 4 <= dur <= 600, (seg["name"], dur)
    payload = {
        "url": "https://www.youtube.com/watch?v=" + video["id"],
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {"folder_id": FOLDER, "create_subfolder": False},
        "segments": segs,
    }
    out = os.path.join(HERE, video["file"])
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    print(video["file"], len(segs), "segments")
