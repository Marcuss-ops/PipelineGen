#!/usr/bin/env python3
"""Build clips/process payloads for the Ethan Klein return batch (2026-12-13).

Destination: Clip/PierTv/EthanMo3 (1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME), flat.
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1UU_1Zh2C5TJT5-scqBQWp2Xf3uOkfOME"

VIDEOS = [
    {
        "file": "process_m0agfpk5pr4.json",
        "id": "m0AgFpK5pr4",
        "title": "Ethan Klein RETURNS to h3...(he just leaked everything)",
        "channel": "Tea Spill",
        "people": ["Ethan Klein", "Hila Klein", "Tamara", "Ned Fulmer"],
        "clips": [
            ("00:35", "02:53", "Il ritorno in diretta su H3: la battuta sull'ukulele, l'ammissione del tradimento e il divorzio",
             "Tea Spill riassume il ritorno live di Ethan Klein, aperto da un riferimento all'ukulele di Colleen Ballinger e seguito dall'ammissione esplicita di aver tradito Hila, perdendo matrimonio, casa e collaboratori."),
            ("03:05", "04:46", "Le frecciate contro Ned Fulmer e la battuta fuori luogo sulla sclerosi multipla",
             "Invece di concentrarsi sulle scuse, Ethan attacca Ned Fulmer (ex Try Guys, protagonista di uno scandalo analogo) arrivando a fare una battuta infelice sulla sclerosi multipla di quest'ultimo."),
            ("04:47", "08:55", "Assunzione di colpa verso Tamara e commenti sarcastici sul fallimento della ex crew",
             "Pur dichiarandosi unico responsabile per lo squilibrio di potere con la dipendente Tamara, Ethan punzecchia gli ex membri della crew affermando che il loro tentativo di portare avanti uno show senza di lui e fallito perche 'piu incasinati' di lui."),
            ("11:43", "15:48", "Il leak dello schermo su Google Drive: i messaggi di Tamara e la richiesta di 1 milione di dollari",
             "Durante la condivisione schermo, Ethan mostra per errore documenti e chat private con Tamara in cui si parla di minacce di rivelare tutto alla crew e di una richiesta da un milione di dollari per mantenere il segreto; Tea Spill ipotizza che il leak possa essere stato intenzionale."),
        ],
        "hooks": [
            ("00:44", "00:58", "Ethan Klein apre la diretta con un ukulele in mano: non credo che mi servira questo, mettetelo via, scusate, era una battuta stupida.", "Hook: battuta sull'ukulele"),
            ("03:56", "04:08", "Parlando di Ned Fulmer, Ethan lancia una frecciata shock: almeno io non ho la sclerosi multipla, amico.", "Hook: frecciata a Ned Fulmer"),
            ("06:41", "06:56", "Pensavano: Ethan se n'e andato, niente piu drama, finalmente facciamo lo show. E invece si sono rivelati piu incasinati di me.", "Hook: piu incasinati di me"),
            ("13:28", "13:41", "Dagli screenshot mostrati in diretta: se vuole davvero che resti un segreto assoluto, allora voglio un milione.", "Hook: voglio un milione"),
        ],
        "micros": [
            ("01:28", "01:42", "Si, ho tradito Hila e questo ha avuto conseguenze terribili: e stata una decisione autodistruttiva che mi ha devastato la vita."),
            ("08:21", "08:30", "Se un tuo amico avesse una relazione extraconiugale, resteresti comunque suo amico, no? Non e mica che ha ucciso qualcuno."),
            ("11:15", "11:26", "Fanno una standing ovation a un CEO che ha avuto una relazione con una spia cinese, e a me niente? Dove e la mia standing ovation?"),
            ("15:11", "15:26", "Se mi seguite sapete che in diretta da solo sono un disastro: ho gia mostrato il mio numero di telefono e la mia carta di credito, e ora non ho nemmeno il pulsante di taglio."),
        ],
    },
    {
        "file": "process_wdxpspgzyk.json",
        "id": "-WdXPSPgZyk",
        "title": "ETHAN KLEIN ADDRESSES AFFAIR (leaks tamara texts + more?!)",
        "channel": "Spill Sesh",
        "people": ["Ethan Klein", "Hila Klein", "Tamara", "Andrew Callaghan", "Ned Fulmer", "Jensen Huang"],
        "clips": [
            ("00:18", "02:25", "Il ritorno a sorpresa su YouTube e le voci sull'intervista di Tamara con Andrew Callaghan",
             "Spill Sesh racconta il ritorno improvviso in diretta di Ethan Klein, avvenuto mentre circolano voci su un'imminente intervista di Tamara con Andrew Callaghan, riportando le sue ammissioni sul divorzio e sulla terapia."),
            ("02:26", "06:57", "La scaletta segreta e gli screenshot trapelati da Google Drive: 'Era l'unica via d'uscita dal podcast'",
             "Mostrando per errore i suoi appunti e il Google Drive in diretta, Ethan svela un paragrafo non letto in cui si chiedeva se il tradimento fosse l'unico modo per liberarsi dal peso del podcast, oltre alle chat con Tamara sulla richiesta di un milione di dollari."),
            ("07:00", "11:36", "La difesa della crew sulle voci di complicita e i piani per il nuovo H3 solista",
             "Ethan smentisce categoricamente le voci diffuse da Harley secondo cui alcuni membri dello staff sapevano della relazione in anticipo, spiegando poi di voler rilanciare il podcast in formato solista con forse un solo ex collaboratore."),
            ("11:37", "16:22", "Il confronto con Jensen Huang e Ned Fulmer, lo stato sentimentale e i problemi tecnici in live",
             "Vengono analizzate le battute su Jensen Huang e Ned Fulmer, la conferma di Ethan di essere single (smentendo i falsi profili sulle app di incontri) e la sua dichiarazione di sentirsi finalmente 'senza catene' senza una crew a frenarlo."),
        ],
        "hooks": [
            ("03:08", "03:21", "Dal documento mostrato per errore da Ethan: mi chiedo se questa non fosse l'unica via d'uscita dal podcast, sentendomi in trappola.", "Hook: unica via d'uscita dal podcast"),
            ("05:13", "05:27", "Ci sono screenshot in cui Tamara chiede un milione di dollari per mantenere il segreto e minaccia di dire tutto alla crew se viene licenziata.", "Hook: un milione per il segreto"),
            ("14:13", "14:25", "Ethan Klein chiarisce la sua situazione sentimentale: io e l'altra persona non stiamo insieme, sono single, ed e una sensazione molto strana.", "Hook: sono single"),
            ("15:25", "15:36", "Ora che ci sono solo io, siamo senza catene: non crederete alle cose che ho in programma per voi.", "Hook: senza catene"),
        ],
        "micros": [
            ("06:06", "06:16", "Dai messaggi trapelati: continui a mentire per ferirmi e salvare te stesso. Ethan, io non ho mentito."),
            ("10:11", "10:25", "Tutto cio che avete sentito sul fatto che i membri della crew sapessero qualcosa e una bugia crudele, inutile e confusa."),
            ("13:02", "13:13", "Dico solo questo su Ned Fulmer: almeno io non ho la sclerosi multipla."),
            ("13:23", "13:33", "Potrei avere il lupus o la sclerosi multipla in realta: sarebbe il karma se mi venisse davvero."),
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
