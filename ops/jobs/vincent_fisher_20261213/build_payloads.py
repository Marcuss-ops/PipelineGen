#!/usr/bin/env python3
"""Build clips/process payloads for the Vincent Fisher batch (2026-12-13).

Destination: Clip/PierTv/AndrewPhiser/Vincent Fisher
(1K3HmRnoF003r7vN4NawoElsyca_bDZ-w).
Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest/Segment).
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1K3HmRnoF003r7vN4NawoElsyca_bDZ-w"
CHANNEL = "Jon Bravo Films"
PEOPLE = ["Vincent Fisher", "Jon Bravo"]

VIDEOS = [
    {
        "file": "process_bk_znznraik.json",
        "id": "bK_ZnZnRAIk",
        "title": "\u201cFake\u201d Alpha Male CRASHES OUT Over LOSING EVERYTHING!",
        "clips": [
            ("02:08", "03:54", "Il crollo di Vincent Fisher sui social e il sostegno di Wes Watson",
             "Il crollo di Vincent Fisher sui social e il sostegno di Wes Watson",
             "Jon Bravo commenta la reazione di Vincent Fisher dopo gli ultimi video d'inchiesta suoi e di MoistCr1TiKaL, mostrando come Wes Watson sia intervenuto nei commenti per difenderlo."),
            ("06:00", "08:30", "Indagini federali, viaggio in Thailandia e precedenti penali in Arizona",
             "Indagini federali, viaggio in Thailandia e precedenti penali in Arizona",
             "Fisher nega di essere indagato dai federali e di avere precedenti penali, ma Jon Bravo mostra il verbale di un suo arresto in Arizona per eccesso di velocita smentendolo."),
            ("08:31", "11:34", "Il ritorno a Miami in Airbnb e PT Cruiser prima della nascita del figlio",
             "Il ritorno a Miami in Airbnb e PT Cruiser prima della nascita del figlio",
             "Jon Bravo sostiene che Fisher sia tornato dalla Thailandia a Miami solo per far nascere il figlio negli USA, evidenziando il suo ridimensionamento economico tra Airbnb e una PT Cruiser."),
            ("11:35", "12:52", "La nuova attivita di vendita porta a porta di polizze vita",
             "La nuova attivita di vendita porta a porta di polizze vita",
             "Dopo il fallimento dei suoi corsi online sul fitness e sul guadagno, Fisher annuncia di aver avviato un'agenzia di reclutamento per la vendita di assicurazioni sulla vita."),
        ],
        "hooks": [
            ("01:24", "01:38", "Mi ha mandato una diffida legale? Mi ci sono pulito. Un amico gli ha consigliato di creare un trust per proteggere i beni, ma non hai niente da proteggere.",
             "Hook: la diffida legale e i beni che non hai"),
            ("06:33", "06:47", "Sei stato tu a pubblicare un video dicendo che Matrix, le banche e l'IRS ti danno la caccia e che ti saresti trasferito in Thailandia.",
             "Hook: Matrix, banche e IRS ti danno la caccia"),
            ("10:42", "10:55", "Ora sei a Miami per la nascita di tuo figlio, ma vivi in un Airbnb e giri con una PT Cruiser.",
             "Hook: vivi in un Airbnb e giri con una PT Cruiser"),
            ("12:19", "12:33", "Vendevi programmi ai ragazzini prendendo i loro soldi per insegnargli come vendere altri programmi: una truffa piramidale che ti ha lasciato al verde.",
             "Hook: la truffa piramidale dei corsi"),
        ],
        "micros": [
            ("01:57", "02:06", "Non conosco nessuno che sia passato alla storia per aver fatto gossip, ne qualcuno che venga ammirato per aver odiato."),
            ("06:51", "07:03", "Guarda le mie statistiche: zero precedenti penali, 23 anni, famiglia a cui bado, eppure online sembro Osama bin Laden."),
            ("10:56", "11:04", "Qualcuno ha detto che guido una Toyota Corolla: e una PT Cruiser, almeno ditelo giusto!"),
            ("12:53", "13:07", "Nella vita le avversita sono inevitabili, ma il modo in cui reagisci e una scelta."),
        ],
    },
    {
        "file": "process_aivf2psj2ak.json",
        "id": "AIvF2pSJ2Ak",
        "title": "Leaked Bank Records Prove This \"Fake\" Alpha Male Is Completely Broke...",
        "clips": [
            ("02:47", "04:29", "Il sequestro della Rolls-Royce Phantom e la causa di American Express",
             "Il sequestro della Rolls-Royce Phantom e la causa di American Express",
             "Fisher spiega la perdita della sua Rolls-Royce Phantom da 400.000 dollari e minimizza la causa da 50.000 dollari intentata da American Express per una carta aziendale non pagata."),
            ("05:20", "08:22", "Estratti conto Wells Fargo: conto chiuso per prevenzione perdite",
             "Estratti conto Wells Fargo trapelati: conto chiuso per prevenzione perdite",
             "Jon Bravo mostra un estratto conto Wells Fargo del settembre 2026: il conto non e stato congelato dall'IRS, ma chiuso dalla banca per sospetta frode con un saldo residuo di 10.866 dollari."),
            ("08:25", "10:45", "La chiusura della LLC in Florida e il passaggio alle assicurazioni",
             "La chiusura della LLC in Florida e il passaggio alle assicurazioni sulla vita",
             "Viene ricostruito come la revoca della societa in Florida e i debiti abbiano spinto Fisher a trasferirsi in Thailandia e a prendere la licenza per vendere polizze assicurative."),
        ],
        "hooks": [
            ("00:00", "00:14", "Guardate l'ultima voce di questo estratto conto: chiusura per prevenzione perdite. Significa che Wells Fargo ha chiuso il conto per sospetta frode.",
             "Hook: chiusura per prevenzione perdite"),
            ("02:47", "03:00", "Sapete cos'e successo alla mia Phantom in cui avevo messo 400.000 dollari? L'hanno ripresa e hanno bloccato la vendita, senza farmela riscattare.",
             "Hook: la Phantom da 400.000 dollari"),
            ("07:20", "07:34", "Guardate l'importo a destra: 10.866 dollari. Era tutto cio che restava nel conto aziendale prima che Wells Fargo lo chiudesse.",
             "Hook: 10.866 dollari sul conto"),
            ("10:25", "10:37", "Dopo due giorni di studio ho superato l'esame e sto per avviare la piu grande agenzia di assicurazioni sulla vita del pianeta.",
             "Hook: la piu grande agenzia di assicurazioni"),
        ],
        "micros": [
            ("01:44", "01:55", "Ho appena compiuto 23 anni, ho altri 30 o 40 anni per fare cazzate; voi no."),
            ("03:58", "04:08", "Ho chiamato il mio avvocato chiedendo perche mi stessero facendo causa: oh Vince, hai dimenticato di pagare una vecchia carta aziendale."),
            ("11:46", "12:02", "Quando hai una Phantom, una SVJ e un attico su due piani per cosi tanto tempo, forse non stai fingendo: forse sei davvero ricco."),
        ],
    },
    {
        "file": "process_p7gh7szdafg.json",
        "id": "p7gH7sZDaFg",
        "title": "THIS \"Fake\" ALPHA Male FLED THE COUNTRY TO ESCAPE THE FEDS!",
        "clips": [
            ("01:58", "03:45", "La reazione alle critiche e il ban del profilo Instagram",
             "La reazione di Fisher alle critiche su YouTube e il ban del profilo Instagram",
             "Fisher liquida i video critici su YouTube come comportamenti infantili e racconta la perdita del suo profilo Instagram principale, che costituiva il suo canale primario di vendita."),
            ("03:50", "06:40", "I contratti di leasing: le due Lamborghini mai possedute",
             "I contratti di leasing trapelati: le due Lamborghini mai possedute",
             "Jon Bravo mostra i contratti di leasing originali: le Lamborghini sfoggiate da Fisher non erano di sua proprieta e gli sono state ritirate per mancato pagamento delle rate."),
            ("06:45", "09:45", "La causa American Express, la chiusura in Florida e i conti congelati",
             "La causa American Express, la chiusura in Florida e i conti congelati",
             "Vengono presentati gli atti della causa da 50.000 dollari di American Express e lo scioglimento della societa in Florida, seguiti dalla telefonata in cui Fisher scopre i fondi Wells Fargo bloccati."),
            ("10:15", "12:28", "Il trasferimento in Thailandia per abbattere i costi e sfuggire ai creditori",
             "Il trasferimento in Thailandia per abbattere i costi e sfuggire ai creditori",
             "Fisher elogia il basso costo della vita in Thailandia dove 300 dollari equivalgono a una fortuna, mentre Jon Bravo lo mette in guardia ricordando la fine di altri influencer nel Paese."),
        ],
        "hooks": [
            ("00:05", "00:18", "Apro l'app della banca un'ora dopo e vedo che tutti i miei soldi sono congelati e rimossi completamente dal conto.",
             "Hook: tutti i soldi congelati"),
            ("05:20", "05:34", "Guardate qui: contratto di leasing, non di vendita. Ha versato 400.000 dollari di anticipo per una Lamborghini presa in affitto.",
             "Hook: 400.000 dollari di anticipo per un leasing"),
            ("07:03", "07:17", "Gli imputati Vincent Fisher e Six Figure Fitness hanno violato l'accordo non pagando American Express per un danno di 50.000 dollari.",
             "Hook: la causa da 50.000 dollari"),
            ("11:15", "11:27", "I miei conti sono gia congelati, ma qui 300 dollari americani valgono come 10.000 e la gente non prova invidia.",
             "Hook: in Thailandia 300 dollari valgono 10.000"),
        ],
        "micros": [
            ("02:44", "02:53", "Se uno ha 40 anni e monetizza su YouTube per fare 2.000 dollari al mese, non mi interessa minimamente."),
            ("04:08", "04:19", "Immagina di scoprire dall'oggi al domani che tutto cio che pensavi di possedere e in cui versavi 70.000 dollari al mese stava andando nel nulla."),
            ("11:34", "11:45", "All'estero la gente si inchina e ti porta il cibo dicendo grazie signore: e su un altro livello."),
            ("12:30", "12:43", "A volte Dio ti toglie tutto per mostrarti chi sei davvero senza le cose materiali."),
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
        "tags": ["Vincent Fisher", "Jon Bravo", "fake alpha male", "Six Figure Fitness", category],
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
    for start, end, name, _topic, summary in video["clips"]:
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
