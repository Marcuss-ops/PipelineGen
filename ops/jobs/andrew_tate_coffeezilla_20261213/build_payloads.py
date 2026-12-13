#!/usr/bin/env python3
"""Build clips/process payloads for the Andrew Tate / Coffeezilla batch (2026-12-13).

Destination: Clip/PierTv/AndrewTate (1ER4nVLS2Pp23bgLFpKSt6LHT44uFj1i7), flat.
Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest/Segment).
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1ER4nVLS2Pp23bgLFpKSt6LHT44uFj1i7"
CHANNEL = "Coffeezilla"
PEOPLE = ["Andrew Tate", "Coffeezilla", "Tristan Tate"]

VIDEOS = [
    {
        "file": "process_e4uje8xbrus.json",
        "id": "e4UJE8XbrUs",
        "title": "Exposing Andrew Tate's Crypto Grift",
        "clips": [
            ("00:00", "01:36", "Il cambio di rotta di Andrew Tate: dalle critiche alle crypto ai propri token",
             "Coffeezilla mostra come Andrew Tate, un tempo suo estimatore e feroce critico delle criptovalute definite un modo per arricchire senza alcun beneficio per la societa, abbia cambiato idea iniziando a promuovere diversi token."),
            ("01:42", "04:01", "Dal business delle webcam alle accuse di traffico di esseri umani e il 'Rebrand'",
             "Viene ripercorsa l'evoluzione economica dei fratelli Tate, dai guadagni con le webcam all'accusa di traffico di esseri umani in Romania, fino alla strategia del 'Rebrand' con cui oggi condannano proprio la pornografia che li ha arricchiti."),
            ("05:06", "06:55", "I token promossi dai Tate crollati del 90%: Roost, Venom, F Madonna e Daddy",
             "Coffeezilla analizza i progetti crypto sponsorizzati dai fratelli Tate, tra cui Roost, Venom e Daddy, evidenziando crolli superiori al 90%, presunti accordi per gonfiare i prezzi e portafogli violati."),
            ("06:56", "09:24", "Il Real World Token, i Power Points e la struttura piramidale con la SEC",
             "Tate lega il lancio del suo token ufficiale 'Real World' alla permanenza nell'abbonamento mensile da 49 dollari tramite un sistema a punti, sostenendo di collaborare con la SEC ma dichiarando altrove di essere intoccabile in Romania."),
            ("09:25", "12:38", "La fuga dell'email di Coffeezilla, gli attacchi della War Room e l'ironia sugli scacchi",
             "Invece di rispondere alle domande giornalistiche, Tate pubblica l'email di Coffeezilla promettendo di comprare Daddy coin a chi lo insulta; Coffeezilla ribatte smascherando la natura 'nerd' della gerarchia a scacchi del loro gruppo."),
        ],
        "hooks": [
            ("01:09", "01:22", "Andrew Tate in passato: le crypto sono l'unico scenario in cui puoi fare un sacco di soldi portando zero benefici alla societa.", "Hook: zero benefici alla societa"),
            ("05:25", "05:38", "Finita la promozione, Roost e crollata di oltre il 90%, e il portafoglio della tesoreria e stato hackerato: la community e stata truffata.", "Hook: Roost crollata del 90%"),
            ("09:11", "09:21", "Tate in diretta: la SEC puo venirmi a prendere? Sono in Romania, non c'e nessuna SEC qui: gonfiero una moneta, faro 10 milioni e incassero.", "Hook: nessuna SEC in Romania"),
            ("09:53", "10:04", "Per ogni singola persona che dimostrera di aver scritto un'email a Coffeezilla dandogli del gay, io comproero Daddy coin.", "Hook: compro Daddy per ogni insulto"),
        ],
        "micros": [
            ("00:13", "00:25", "Questa e la mia dichiarazione per te, Coffeezilla: nessuno ha paura della tua indagine, non me ne frega niente del tuo video."),
            ("10:29", "10:41", "Da un'email ricevuta da Coffeezilla: niente di personale, ma ho comprato un sacco di Daddy coin e devo farlo per farne salire il prezzo, perdonami."),
            ("12:07", "12:18", "Chiunque abbia un consiglio segreto e dia alle persone titoli come Alfieri, Torri e Cavalli perde il diritto di dare del nerd agli altri."),
            ("12:48", "13:04", "Tate contro se stesso: non esistono soldi gratis, compri a 1 dollaro e vendi a 10, ma chi compra a 10 perde tutto quando crolla."),
        ],
    },
    {
        "file": "process_iix6mio-jvk.json",
        "id": "IIx6mio-Jvk",
        "title": "andrew tate is having a meltdown (and it's my fault)",
        "clips": [
            ("00:00", "01:24", "Il diritto di replica prima dell'inchiesta e l'esplosione di rabbia di Tate",
             "Coffeezilla spiega di non aver ancora pubblicato la sua inchiesta, ma di aver semplicemente inviato ad Andrew Tate alcune domande preliminari sui token crollati del 90% per raccogliere la sua versione dei fatti."),
            ("01:25", "02:49", "La diffusione dell'email e la promessa di comprare Daddy coin in cambio di insulti",
             "Nel video-sfogo di due minuti, Tate ammette di aver 'accidentalmente' diffuso l'email del giornalista e promette ai suoi seguaci di acquistare il token Daddy per ogni insulto inviato e per ogni 'non mi piace' al futuro video."),
            ("02:50", "04:15", "Centinaia di email d'odio dalla War Room e l'intervento di Tristan Tate",
             "Coffeezilla mostra la casella di posta invasa da centinaia di insulti inviati dai membri della 'War Room' per compiacere Tate, ironizzando sul fatto che anche Tristan Tate si sia unito agli attacchi invece di rispondere nel merito."),
        ],
        "hooks": [
            ("00:00", "00:12", "Sono nei guai: Andrew Tate e la sua War Room mi stanno dando la caccia dopo che ho iniziato a indagare su di lui.", "Hook: la War Room mi da la caccia"),
            ("02:21", "02:35", "Tate: ho diffuso per sbaglio il tuo indirizzo email e ora tutti ti chiamano gay, non mi pento di nulla, portero Daddy sulla luna!", "Hook: ho diffuso la tua email"),
            ("02:36", "02:49", "Per ogni singolo dislike al suo prossimo video d'inchiesta, comproero ancora piu Daddy coin.", "Hook: compro Daddy per ogni dislike"),
        ],
        "micros": [
            ("00:16", "00:26", "Coffeezilla, che prima rispettavo e pensavo avesse un cervello, ora non rispetto piu il tuo giornalismo."),
            ("03:27", "03:36", "Immagina quanto sia imbarazzante seguire un tizio che chiami 'Daddy' e a cui stai pure dando dei soldi."),
            ("04:09", "04:16", "Apprezzerei davvero una risposta alle mie domande: dopotutto, ora avete il mio indirizzo email."),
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
        "tags": ["Andrew Tate", "Coffeezilla", "crypto", category],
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
