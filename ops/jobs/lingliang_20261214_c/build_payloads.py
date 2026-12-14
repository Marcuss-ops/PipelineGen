#!/usr/bin/env python3
"""Build batch 3 of the Ling Liang POST /api/clips/process payload.

Destination: Clip/Crime/LingLiang (1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR), flat.
Wire shape: internal/capabilities/youtube/dto/types.go::ExtractRequest.
"""
import json
import pathlib

DESTINATION = "1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR"
CATEGORY = "crime"
VIDEO_ID = "DVZfTnNtLis"
TITLE = "New Video PROVES Jacky Liang Was KILLED For FUN"

CLIPS = [
    ("00:00:46", "00:01:23", "Aggressione non provocata sul treno D dopo un turno di 11 ore",
     "Il conduttore ricostruisce come Jacky Liang, rientrando dopo un turno di 11 ore alla vigilia del Ringraziamento, sia stato avvicinato e derubato senza motivo dal dodicenne Christopher Rodriguez, smentendo i video tagliati circolati sui social."),
    ("00:01:54", "00:02:29", "Due video esclusivi del New York Post svelano il movente e i precedenti",
     "Due filmati esclusivi ottenuti dal New York Post dimostrano che il gruppo agiva per puro divertimento sul treno prima di colpire Liang e rivelano una precedente aggressione in cui Rodriguez aveva rotto il naso a una ragazza."),
    ("00:03:27", "00:04:05", "Analisi dei due minuti precedenti all'attacco sul treno",
     "Nei due minuti di video integrale prima della colluttazione si vede il gruppo schiamazzare e infastidire i passeggeri mentre Liang resta seduto a distanza senza alcuna provocazione, prima di essere preso di mira per divertimento."),
    ("00:05:00", "00:05:39", "Derubricazione delle accuse per Jana Jackson nonostante il video",
     "Viene criticata la decisione del giudice di derubricare le accuse contro Jana Jackson da concorso in omicidio a tentata aggressione, nonostante il filmato mostri la ragazza rientrare nella colluttazione riaccendendo lo scontro fatale."),
    ("00:05:56", "00:06:31", "Pena massima di 18 mesi e accusa pendente per tentato omicidio",
     "A pochi giorni dal tredicesimo compleanno, Rodriguez rischia al massimo 18 mesi di detenzione nonostante abbia già un'accusa pendente per tentato omicidio ai danni di un senzatetto ridotto in fin di vita con un'emorragia cerebrale."),
    ("00:06:37", "00:07:11", "Mancata custodia cautelare dopo l'assenza in tribunale",
     "Nonostante Rodriguez non si fosse presentato in tribunale, il giudice lo ha lasciato in una casa famiglia non blindata senza restrizioni, una scelta che secondo l'autore è costata la vita a Jacky Liang."),
    ("00:08:29", "00:09:05", "Il filmato del pestaggio di una ragazza gettata tra i rifiuti",
     "Le immagini della precedente aggressione mostrano Rodriguez scagliarsi contro una ragazza circondata da una folla, atterrarla su un cumulo di spazzatura e continuare a colpirla ripetutamente mentre è indifesa."),
    ("00:09:23", "00:09:54", "Solo 34 giorni di sospensione scolastica per il naso rotto",
     "Per aver fratturato il naso e tumefatto il volto della ragazza in un episodio documentato da video e noto alla scuola, Rodriguez ha ricevuto soltanto 34 giorni di sospensione scolastica senza alcuna sanzione detentiva."),
    ("00:13:41", "00:14:18", "Calcolo della scarcerazione anticipata e riforme penali di New York",
     "Tra riduzione della pena al 66% e computo della permanenza in casa famiglia, Rodriguez potrebbe tornare libero entro un anno grazie alle riforme minorili e penali approvate nello Stato di New York dal 2019 al 2022."),
    ("00:14:45", "00:15:21", "Occasioni mancate per fermarlo e ritardo della politica",
     "Secondo il commentatore, fermare il dodicenne dopo il brutale pestaggio della ragazza avrebbe evitato sia il tentato omicidio del senzatetto sia la morte di Liang, mentre i politici locali hanno reagito solo dopo nove giorni di pressioni."),
]

HOOKS = [
    ("00:01:54", "00:02:07", "Hook: Due video esclusivi provano che lo hanno ucciso per divertimento",
     "La rivelazione di due nuovi filmati esclusivi del New York Post che documentano cosa è accaduto prima della colluttazione."),
    ("00:05:56", "00:06:06", "Hook: A pochi giorni dai 13 anni rischia al massimo 18 mesi",
     "Il paradosso anagrafico che limita a 18 mesi la pena massima per il principale accusato dell'omicidio."),
    ("00:06:12", "00:06:24", "Hook: Già accusato di tentato omicidio per aver causato un'emorragia cerebrale",
     "Il precedente gravissimo: un'aggressione gratuita ai danni di un senzatetto finito in ospedale con un'emorragia cerebrale."),
    ("00:09:23", "00:09:36", "Hook: Per aver rotto il naso a una ragazza ha preso solo 34 giorni di sospensione",
     "L'unica conseguenza subita dopo aver picchiato selvaggiamente una coetanea davanti alle telecamere."),
    ("00:13:41", "00:13:54", "Hook: Christopher Rodriguez potrebbe essere già fuori l'anno prossimo",
     "Il calcolo dei tempi di detenzione e degli sconti di pena che potrebbero riportarlo in libertà entro un anno."),
]

MICRO = [
    ("00:01:06", "00:01:17", "MicroClip: Un lavoratore dopo 11 ore di turno non cerca rissa",
     "La smentita netta della narrativa social secondo cui un uomo stremato dopo 11 ore di lavoro avrebbe provocato dei ragazzi."),
    ("00:03:53", "00:04:05", "MicroClip: Zero provocazioni, lo ha colpito solo per continuare a divertirsi",
     "La sintesi dei due minuti di filmato: Liang non ha fatto nulla e Rodriguez lo ha preso di mira solo per proseguire il gioco."),
    ("00:06:31", "00:06:37", "MicroClip: Se fosse stato rinchiuso prima, Jacky Liang sarebbe vivo",
     "Una frase lapidaria sul nesso diretto tra la mancata detenzione dopo il primo tentato omicidio e la morte di Liang."),
    ("00:09:36", "00:09:47", "MicroClip: La punizione gli ha regalato 34 giorni liberi per colpire ancora",
     "Il paradosso della sospensione scolastica trasformata in oltre un mese di tempo libero per commettere nuovi reati."),
    ("00:13:54", "00:14:05", "MicroClip: Tutto questo è stato una precisa scelta legislativa",
     "L'accusa diretta alle riforme approvate nello Stato di New York che impediscono di perseguire adeguatamente i dodicenni violenti."),
]


def to_seconds(value: str) -> int:
    seconds = 0
    for part in value.split(":"):
        seconds = seconds * 60 + int(part)
    return seconds


def build() -> dict:
    segments = []
    for start, end, name, summary in CLIPS + HOOKS + MICRO:
        assert to_seconds(end) - to_seconds(start) >= 4, name
        segments.append({
            "start": start,
            "end": end,
            "name": name,
            "category": CATEGORY,
            "source_title": TITLE,
            "summary": summary,
            "topics": [name],
        })
    return {
        "url": f"https://www.youtube.com/watch?v={VIDEO_ID}",
        "segments": segments,
        "force_keyframes": True,
        "concurrency": 4,
        "destination": {"folder_id": DESTINATION},
    }


def main() -> None:
    out = pathlib.Path(__file__).resolve().parent
    payload = build()
    path = out / f"payload.{VIDEO_ID}.json"
    path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    print(f"{path.name}: {len(payload['segments'])} segments")


if __name__ == "__main__":
    main()
