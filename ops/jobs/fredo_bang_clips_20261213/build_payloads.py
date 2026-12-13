#!/usr/bin/env python3
"""Build the /api/clips/process payloads for the Fredo Bang interviews.

Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest).
Categories follow the rap-job convention used in
ops/jobs/djvlad_meekmill_20261207: main / hook / micro.
Run from refactored/: python3 ops/jobs/fredo_bang_clips_20261213/build_payloads.py
"""
import json
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD"  # Rap/Fredo Bang (canonical tree A)
MIN_S, MAX_S = 4, 600  # production VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS=600

COMMON_TAGS = ["Fredo Bang", "DJ Vlad", "djvlad", "YNW Melly", "Boosie Badazz"]


def sec(ts):
    parts = [int(p) for p in ts.split(":")]
    if len(parts) == 2:  # MM:SS
        h, m, s = 0, parts[0], parts[1]
    else:  # HH:MM:SS
        h, m, s = parts
    return h * 3600 + m * 60 + s


def seg(start, end, name, category, source_title, summary, tags, hook=""):
    assert MIN_S <= sec(end) - sec(start) <= MAX_S, (name, start, end)
    out = {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": source_title,
        "source_channel": "djvlad",
        "summary": summary,
        "topics": tags,
        "tags": tags,
        "speakers": ["Fredo Bang", "DJ Vlad"],
        "mentioned_people": ["Fredo Bang", "DJ Vlad", "YNW Melly", "Boosie Badazz"],
    }
    if hook:
        out["hook"] = hook
    return out


def payload(video_id, title, segments):
    return {
        "url": f"https://www.youtube.com/watch?v={video_id}",
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {"folder_id": FOLDER, "create_subfolder": False},
        "segments": segments,
    }


P6_TITLE = "Fredo Bang on Detectives Harassing Him to Testify in YNW Melly Murder Trial (Part 6)"
P6 = [
    seg("00:05", "01:22",
        "Il metodo di registrazione di YNW Melly: tre freestyle e taglio delle parti migliori",
        "main", P6_TITLE,
        "Fredo Bang racconta di aver appreso un metodo creativo osservando YNW Melly in studio: registrare tre diverse versioni freestyle della stessa strofa per poi tagliare e assemblare le parti migliori.",
        COMMON_TAGS + ["registrazione", "studio", "freestyle", "12 bar", "Lil Shimmie"]),
    seg("01:25", "03:06",
        "Il processo a YNW Melly, il nuovo dibattimento del 6 gennaio e le pressioni dei detective",
        "main", P6_TITLE,
        "Commentando l'annullamento del primo processo per giuria in stallo, Fredo Bang sostiene che Melly avrebbe dovuto essere assolto in base alle prove e denuncia le continue pressioni dei detective che cercano di coinvolgerlo senza mai averlo citato in giudizio.",
        COMMON_TAGS + ["processo", "giuria in stallo", "6 gennaio", "detective", "citazione"]),
    seg("03:08", "05:06",
        "Sette anni di custodia cautelare senza telefono e la trappola dei patteggiamenti",
        "main", P6_TITLE,
        "Fredo Bang spiega come anni di detenzione preventiva spingano anche gli innocenti a patteggiare pur di uscire prima, rivelando che Melly e privo di privilegi telefonici da circa cinque anni.",
        COMMON_TAGS + ["custodia cautelare", "patteggiamento", "telefono", "isolamento"]),
    seg("05:08", "09:01",
        "L'isolamento, il carcere di Angola e il confronto con le prigioni europee",
        "main", P6_TITLE,
        "Partendo dalla propria esperienza di 12 giorni in isolamento, Fredo Bang e DJ Vlad discutono i traumi mentali del carcere, citando un episodio estremo raccontato da Lil Diesel ad Angola, e criticano il sistema penitenziario americano confrontandolo con quello riabilitativo di Svizzera e Svezia.",
        COMMON_TAGS + ["isolamento", "Angola", "Lil Diesel", "Terrance Gangsta Williams", "Svizzera", "Svezia"]),
    seg("01:46", "01:58",
        "Hook: Avrebbe dovuto essere dichiarato non colpevole",
        "hook", P6_TITLE,
        "Fredo Bang, sul caso YNW Melly: credo davvero che avrebbe dovuto essere dichiarato non colpevole in base alle prove che hanno mostrato.",
        COMMON_TAGS + ["assoluzione", "prove", "processo"],
        "Credo davvero che avrebbe dovuto essere dichiarato non colpevole in base alle prove che hanno mostrato."),
    seg("03:24", "03:38",
        "Hook: Il tasso di condanne e chi ha regalato sette anni al sistema",
        "hook", P6_TITLE,
        "Ecco perche il tasso di condanne e cosi alto: immagina di essere completamente innocente ma di aver gia regalato sette anni della tua vita al sistema.",
        COMMON_TAGS + ["tasso di condanne", "innocenza", "sistema"],
        "Ecco perche il tasso di condanne e cosi alto: immagina di essere completamente innocente ma di aver gia regalato sette anni della tua vita al sistema."),
    seg("04:50", "05:03",
        "Hook: Melly senza telefono da cinque anni",
        "hook", P6_TITLE,
        "Per quanto ne so, Melly non ha il permesso di usare il telefono da almeno cinque anni: immagina vivere in quell'isolamento cosi a lungo.",
        COMMON_TAGS + ["telefono", "isolamento", "carcere"],
        "Per quanto ne so, Melly non ha il permesso di usare il telefono da almeno cinque anni: immagina vivere in quell'isolamento cosi a lungo."),
    seg("06:05", "06:18",
        "Hook: Dodici giorni in isolamento senza capire se sognava",
        "hook", P6_TITLE,
        "Sono stato in cella d'isolamento per 12 giorni e non riuscivo piu a capire se stessi sognando o fossi sveglio.",
        COMMON_TAGS + ["cella d'isolamento", "salute mentale"],
        "Sono stato in cella d'isolamento per 12 giorni e non riuscivo piu a capire se stessi sognando o fossi sveglio."),
    seg("02:38", "02:50",
        "Nessuna notifica per la testimonianza",
        "micro", P6_TITLE,
        "Non sei mai stato citato in giudizio ne hai collaborato; hanno provato a metterti sul banco dei testimoni all'ultimo processo ma non sono riusciti a notificarti nulla.",
        COMMON_TAGS + ["citazione", "testimone", "processo"]),
    seg("04:01", "04:15",
        "Il patteggiamento a dieci anni per uscire",
        "micro", P6_TITLE,
        "Hai gia scontato sette anni e ti dicono: dichiarati colpevole a dieci ed esci subito in liberta vigilata. Sei innocente, ti rovini la fedina penale, ma vuoi solo uscire.",
        COMMON_TAGS + ["patteggiamento", "liberta vigilata", "fedina penale"]),
    seg("08:43", "09:01",
        "Le prigioni europee riabilitano, le americane no",
        "micro", P6_TITLE,
        "In Svizzera o Svezia le prigioni sono fatte per riabilitare e reinserire nella societa; le nostre carceri sono costruite per gli animali.",
        COMMON_TAGS + ["Svizzera", "Svezia", "riabilitazione", "careceri"]),
]

P5_TITLE = "Fredo Bang: I Handle My Own Business, Boosie Needs a Manager (Part 5)"
P5 = [
    seg("00:05", "00:49",
        "Quattro album nella Top 10 di Apple Music e i dischi d'oro",
        "main", P5_TITLE,
        "DJ Vlad elenca i quattro progetti di Fredo Bang entrati nella Top 10 di Apple Music, mentre il rapper rivendica i suoi recenti dischi d'oro lanciando una frecciata a Boosie.",
        COMMON_TAGS + ["Eight Legged Gorilla", "The Big Bang", "Creature Music", "Laugh Now Cry Later", "Apple Music", "Baseball", "Say Please remix"]),
    seg("00:50", "02:20",
        "L'uscita anticipata da Def Jam prima della fusione e l'accordo con EMPIRE",
        "main", P5_TITLE,
        "Fredo Bang spiega di aver chiesto e ottenuto la rescissione da Def Jam avendo intuito in anticipo i rischi della fusione societaria, passando poi a collaborare con EMPIRE.",
        COMMON_TAGS + ["Def Jam", "fusione", "Tunji Balogun", "EMPIRE", "Ghazi", "major", "artista indipendente"]),
    seg("02:22", "04:03",
        "Perche Fredo Bang non ha mai avuto un manager tradizionale",
        "main", P5_TITLE,
        "Il rapper spiega di gestire personalmente viaggi, contratti e concerti con l'aiuto di un assistente, dichiarando di essere disposto ad assumere un manager solo se capace di portargli grandi sponsorizzazioni aziendali senza intaccare i guadagni gia generati.",
        COMMON_TAGS + ["management", "sponsorizzazioni", "Walmart", "booking", "profitti"]),
    seg("04:04", "05:40",
        "Il confronto con Boosie Badazz e il bisogno di un filtro",
        "main", P5_TITLE,
        "DJ Vlad racconta le difficolta nel contattare direttamente Boosie Badazz, contrapponendo la sua disorganizzazione alla puntualita e alla gestione diretta degli affari di Fredo Bang.",
        COMMON_TAGS + ["Boosie Badazz", "professionalita", "interviste", "booking"]),
    seg("00:34", "00:48",
        "Hook: Baseball e Say Please diventano dischi d'oro",
        "hook", P5_TITLE,
        "Baseball sta per diventare disco d'oro e anche il remix di Say Please e oro: lo dico perche so che Boosie quest'anno non ha preso nessuna targa.",
        COMMON_TAGS + ["Baseball", "Say Please", "disco d'oro", "Boosie"],
        "Baseball sta per diventare disco d'oro e anche il remix di Say Please e oro: lo dico perche so che Boosie quest'anno non ha preso nessuna targa."),
    seg("01:22", "01:36",
        "Hook: La fusione di Def Jam vista in anticipo",
        "hook", P5_TITLE,
        "Ho visto arrivare la fusione di Def Jam e ho capito subito che sarebbe finita male: quando una major finisce sotto un'altra, scoppiano conflitti d'interesse.",
        COMMON_TAGS + ["Def Jam", "fusione", "major", "conflitto d'interesse"],
        "Ho visto arrivare la fusione di Def Jam e ho capito subito che sarebbe finita male: quando una major finisce sotto un'altra, scoppiano conflitti d'interesse."),
    seg("03:52", "04:03",
        "Hook: Devi mangiare cio che cacci",
        "hook", P5_TITLE,
        "Devi mangiare cio che cacci: non faccio entrare nessuno nel team solo per fargli prendere una fetta di cio che ho gia costruito da solo.",
        COMMON_TAGS + ["manager", "team", "profitti"],
        "Devi mangiare cio che cacci: non faccio entrare nessuno nel team solo per fargli prendere una fetta di cio che ho gia costruito da solo."),
    seg("01:55", "02:06",
        "Un artista redditizio che spende poco",
        "micro", P5_TITLE,
        "Mi ha lasciato andare, cosa che nessun altro avrebbe fatto: sono un artista molto redditizio e spendo pochissimo per generare profitti.",
        COMMON_TAGS + ["Def Jam", "profitti", "costi"]),
    seg("02:39", "02:52",
        "I manager vogliono subito la percentuale",
        "micro", P5_TITLE,
        "Molti manager vogliono subito la percentuale su tutto cio che trovano; a me serve qualcuno che mi porti sponsorizzazioni che non ho ancora.",
        COMMON_TAGS + ["manager", "percentuale", "sponsorizzazioni"]),
    seg("05:22", "05:34",
        "Chi sa gestire la propria vita non ha bisogno di un manager",
        "micro", P5_TITLE,
        "Quando scrivo a te mi rispondi subito e organizziamo tutto senza storie: c'e chi sa gestire la propria vita e chi ha bisogno di un manager.",
        COMMON_TAGS + ["manager", "organizzazione", "Boosie"]),
]


def main():
    files = {
        "process_dba-HEVuRlE.json": payload("dba-HEVuRlE", P6_TITLE, P6),
        "process_Z18GZtnnINM.json": payload("Z18GZtnnINM", P5_TITLE, P5),
    }
    for name, doc in files.items():
        p = HERE / name
        p.write_text(json.dumps(doc, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        cats = {c: sum(1 for s in doc["segments"] if s["category"] == c) for c in ("main", "hook", "micro")}
        print(f"{name}: {len(doc['segments'])} segmenti {cats}")


if __name__ == "__main__":
    main()
