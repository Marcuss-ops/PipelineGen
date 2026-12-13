#!/usr/bin/env python3
"""Build clips/process payloads for the King Azoulay batch (2026-12-13).

Source of truth for the wire shape: internal/capabilities/youtube/dto/types.go
(ExtractRequest / Segment). The endpoint decodes with DisallowUnknownFields, so
every key here must exist on the struct.
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1RQRsDSOjyn1s1z5g8hTFBy1FOsgCOP38"  # Clip/PierTv/King Azoulay

VIDEOS = [
    {
        "file": "process_r1d4qr1ge2y.json",
        "id": "R1D4qr1ge2Y",
        "title": "King Azoulay CONFRONTED & HUMILIATED In PERSON!",
        "channel": "Jon Bravo Films",
        "people": ["King Azoulay", "Natan Marcon", "Jon Bravo"],
        "clips": [
            ("01:57", "03:55", "Natan Marcon provoca King Azoulay chiamandolo Benjamin",
             "Natan Marcon provoca King Azoulay chiamandolo col suo vero nome Benjamin",
             "Durante una diretta pre-incontro, Natan Marcon stuzzica King Azoulay chiamandolo ripetutamente con il suo vero nome 'Benjamin', ironizzando sulla sua eta e chiamandolo 'Benjamin Netanyahu'."),
            ("03:56", "05:15", "Marcon minaccia di svelare la verita sul passato di Azoulay",
             "Marcon minaccia di svelare la verita sul passato di Azoulay alla conferenza stampa",
             "Marcon afferma che i video di critica contro Azoulay sono falsi solo perche la vera storia sul suo passato e molto piu spaventosa, promettendo di rivelare tutto in diretta alla conferenza stampa."),
            ("06:45", "08:50", "Scontro sull'unghia del mignolo e accuse di violenza sulle donne",
             "Scontro sull'unghia lunga del mignolo e accuse di violenza contro le donne",
             "Marcon prende in giro Azoulay per l'unghia lunga del mignolo destro; quando Azoulay minaccia di colpirlo forte, Marcon ribatte alludendo alle accuse di violenza domestica."),
            ("09:25", "10:40", "Marcon imita la postura di combattimento di Azoulay",
             "Marcon imita la postura di combattimento di Azoulay piegandosi sulla sedia",
             "In risposta alle critiche sul suo stile di boxe, Marcon si alza e si piega sulla sedia imitando la posizione assunta da Azoulay nel suo precedente incontro perso contro Gypsy."),
            ("10:41", "12:25", "Retroscena sulla collaborazione tra Jon Bravo e Natan Marcon",
             "Retroscena sulla collaborazione tra Jon Bravo e Natan Marcon",
             "Jon Bravo rivela di essere in contatto con Natan Marcon, il quale ha visto i suoi video d'inchiesta e intende smascherare Azoulay in diretta durante la conferenza stampa."),
        ],
        "hooks": [
            ("02:32", "02:46", "Marcon chiede a King Azoulay il suo vero nome e inizia a chiamarlo 'Benjamin' per innervosirlo fin dal primo istante.",
             "Hook: Marcon lo chiama Benjamin dal primo istante"),
            ("04:26", "04:40", "Questo video su di te e falso, perche la verita e molto piu spaventosa di quanto tu e la gente possiate pensare.",
             "Hook: la verita e molto piu spaventosa"),
            ("08:03", "08:15", "Alla minaccia di un pugno, Marcon gela Azoulay in diretta: so bene quanto forte fai male alle donne con quella mano.",
             "Hook: quanto forte fai male alle donne"),
            ("09:35", "09:48", "Marcon si alza dalla sedia e si piega in avanti mimando il modo in cui Azoulay ha combattuto nel suo ultimo match.",
             "Hook: Marcon imita la sua postura"),
        ],
        "micros": [
            ("03:40", "03:46", "Grazie mille Benjamin Netanyahu, per me e fantastico poter combattere contro di te."),
            ("04:47", "04:55", "Aspetta la diretta prima della conferenza stampa: li non potrai tagliare nulla e diro tutta la verita su di te."),
            ("07:25", "07:35", "Non conosco queste regole, so solo che se ti infili quell'unghia li dietro potresti farti male, quindi fai attenzione."),
            ("11:51", "12:04", "Sei una vergogna per tuo padre e per tutto il tuo albero genealogico: tutti sanno chi ti ha dato quella Rolls Royce."),
        ],
    },
    {
        "file": "process_j7khomny-sc.json",
        "id": "j7kHomnY-sc",
        "title": "King Azoulay Goes PSYCHO as His Legal Situation Gets WORSE!",
        "channel": "Jon Bravo Films",
        "people": ["King Azoulay", "Jon Bravo"],
        "clips": [
            ("01:35", "02:55", "I vanti narcisistici di Azoulay e la reazione alla diffida legale",
             "I vanti narcisistici di Azoulay e la reazione alla diffida legale",
             "Jon Bravo mostra una clip in cui Azoulay si definisce multimilionario, l'uomo piu sexy e saggio del pianeta, per poi collegare il suo crollo emotivo sui social alla lettera legale ricevuta."),
            ("02:59", "03:49", "Sono un figlio di Dio e uno squalo sulla terraferma",
             "Il monologo di Azoulay: sono un figlio di Dio e uno squalo sulla terraferma",
             "Azoulay sostiene di essere intoccabile perche figlio di Dio e si paragona a uno squalo necessario per mantenere vivo l'ecosistema e spingere gli altri uomini a migliorarsi."),
            ("06:39", "07:45", "Lo sfogo contro i follower e la minaccia di ritirarsi dai social",
             "Lo sfogo contro i follower e la minaccia di ritirarsi dai social",
             "Visibilmente frustrato, Azoulay rimprovera i suoi follower di non difenderlo nei commenti e minaccia di abbandonare Internet per tornare a godersi la pensione in spiaggia."),
            ("07:53", "08:53", "Azoulay denuncia persecuzioni, segnalazioni all'FBI e pacchi intimidatori",
             "Azoulay denuncia persecuzioni, segnalazioni all'FBI e pacchi intimidatori",
             "Azoulay afferma che lui, la sua famiglia e la sua ex ricevono minacce di morte, recensioni negative sulle aziende, segnalazioni all'FBI e pacchi minatori davanti alle sue proprieta."),
            ("10:10", "11:18", "Un primo matrimonio segreto nel 2012 e le cifre patrimoniali",
             "La rivelazione di un primo matrimonio segreto nel 2012 e le cifre patrimoniali",
             "Jon Bravo svela che Azoulay ha avuto un primo matrimonio finito col divorzio nel 2012 con una donna costretta a lasciare il Paese, chiudendo con una clip in cui Azoulay sostiene di valere oltre 100 milioni di dollari."),
        ],
        "hooks": [
            ("01:41", "01:55", "Sono alto, ho il 6 per cento di grasso corporeo, sono multimilionario e sono stato con oltre 4.000 donne nella mia vita.",
             "Hook: multimilionario e 4.000 donne"),
            ("03:20", "03:33", "Sono come uno squalo: se togli tutti gli squali dall'oceano, l'oceano muore. Servono squali come me sulla terraferma.",
             "Hook: servono squali come me sulla terraferma"),
            ("08:28", "08:42", "Hanno chiamato l'FBI per farmi arrestare e hanno lasciato pacchi davanti alle mie proprieta dicendo che verranno a prendermi.",
             "Hook: hanno chiamato l'FBI per me"),
            ("10:19", "10:33", "Jon Bravo sgancia una bomba: ti sei sposato e hai divorziato una prima volta nel 2012 con una ragazza che e dovuta fuggire dal Paese.",
             "Hook: il primo matrimonio segreto del 2012"),
        ],
        "micros": [
            ("01:56", "02:03", "Ogni ragazza mi vuole, sono l'uomo piu famoso del pianeta, il piu sexy e il piu saggio: sto solo dicendo i fatti."),
            ("07:07", "07:17", "Sono arrivato al punto di capire che ognuno pensa per se, e sono a un passo dal mollare tutto."),
            ("10:59", "11:14", "Valgo oltre 100 milioni di dollari, ho 2 milioni in auto, 80 case e una villa da 12 milioni: pensi che i social possano ferirmi?"),
        ],
    },
    {
        "file": "process_g2cwtfbo15m.json",
        "id": "G2cwTFbO15M",
        "title": "King Azoulay In Serious Trouble With the Law...",
        "channel": "Jon Bravo Films",
        "people": ["King Azoulay", "Jon Bravo", "Dani"],
        "clips": [
            ("00:01", "01:44", "Le minacce criptiche di King Azoulay prima della chiusura dei canali",
             "Le minacce criptiche di King Azoulay prima della chiusura dei canali",
             "Il video si apre con un montaggio delle dichiarazioni minacciose di Azoulay, che promette di sistemare Jon Bravo dietro le quinte con qualcosa che bussera alla sua porta."),
            ("04:37", "07:40", "La chiusura dei canali YouTube di Dani e Jon Bravo e i festeggiamenti",
             "La chiusura dei canali YouTube di Dani e Jon Bravo e i festeggiamenti su Instagram",
             "Jon Bravo ricostruisce la chiusura improvvisa a distanza di quattro giorni dei canali suo e della creator Dani, mostrando le storie Instagram in cui Azoulay festeggiava subito dopo."),
            ("07:45", "10:45", "L'intermediario confessa e mostra le chat e i pagamenti da 15.000 dollari",
             "L'intermediario confessa e mostra le chat e i pagamenti da 15.000 dollari",
             "L'intermediario assoldato per far bannare i canali si tradisce inviando screen a Dani e conferma a Jon Bravo di aver ricevuto 15.000 dollari da Azoulay per far chiudere il suo canale."),
            ("11:00", "12:40", "La mobilitazione di 100.000 utenti e il ripristino del canale",
             "La mobilitazione di 100.000 utenti e il ripristino del canale YouTube",
             "Dopo 48 ore in cui oltre 100.000 utenti hanno taggato TeamYouTube per denunciare l'abuso, Jon Bravo ottiene un contatto diretto con la piattaforma e recupera il canale."),
            ("14:21", "17:25", "La lettera dell'avvocato: risarcimento ed elenco dei pagamenti",
             "La lettera di diffida dell'avvocato: richiesta di risarcimento ed elenco dei pagamenti",
             "Jon Bravo legge la lettera formale del suo avvocato inviata ad Azoulay: intima di cessare ogni attacco, di rivelare entro 7 giorni tutti i pagamenti per i ban e di risarcire i danni pena una causa civile."),
        ],
        "hooks": [
            ("01:26", "01:39", "E tutto dietro le quinte, ma quando bussera alla sua porta sara l'ultimo colpo che sentira. Posso ottenere tutto cio che voglio.",
             "Hook: quando bussera alla sua porta"),
            ("07:57", "08:11", "L'hacker confessa alla vittima su Instagram: non sono un tuo fan, sono quello che ti ha fatto bannare. Mi ha pagato King Azoulay.",
             "Hook: mi ha pagato King Azoulay"),
            ("10:12", "10:24", "L'intermediario ammette il prezzo del sabotaggio: mi ha pagato lui, e non 5.000 dollari: gli ho chiesto 15.000 dollari.",
             "Hook: 15.000 dollari per il ban"),
            ("16:28", "16:40", "Dalla lettera dell'avvocato: se il totale pagato e 15.000 dollari, capiro se preferisci non scriverlo. Scrivilo comunque.",
             "Hook: la lettera chiede l'elenco dei pagamenti"),
        ],
        "micros": [
            ("00:01", "00:05", "Non possiedo nulla, ma controllo ogni singola stanza in cui entro."),
            ("01:08", "01:17", "Quello che sto cucinando per lui e il piu grande regalo che un uomo possa fare a Internet."),
            ("06:42", "06:54", "Ragazzi, non sentite qualcosa di diverso nell'aria oggi? Sono estremamente felice e non so nemmeno perche."),
            ("08:28", "08:33", "Hai appena fatto la spia sul tuo stesso cliente, ma che diavolo dici?"),
            ("16:51", "17:03", "La cifra che chiediamo e inferiore a quanto hai pagato il tuo sicario informatico, il che la dice lunga sul valore dei tuoi due investimenti."),
        ],
    },
]


def segment(start, end, name, category, video, summary, texts):
    topics = [summary]
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": video["title"],
        "source_channel": video["channel"],
        "summary": summary,
        "topics": topics,
        "tags": ["King Azoulay", "Jon Bravo", "Natan Marcon", "Misfits", category],
        "speakers": video["people"],
        "mentioned_people": video["people"],
        "hook": summary,
        "texts": [
            {
                "language_code": "it",
                "title": texts[0],
                "summary": summary,
                "description": summary,
            }
        ],
    }


def build(video):
    segs = []
    for start, end, name, topic, summary in video["clips"]:
        segs.append(segment(start, end, name, "news_clip", video, summary, (topic,)))
    for start, end, quote, name in video["hooks"]:
        segs.append(segment(start, end, name, "news_hook", video, quote, (name,)))
    for start, end, quote in video["micros"]:
        name = "Micro: " + quote[:60].rstrip()
        segs.append(segment(start, end, name, "news_micro", video, quote, (name,)))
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
