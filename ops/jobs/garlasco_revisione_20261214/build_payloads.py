#!/usr/bin/env python3
"""Build the two Garlasco longform payloads of 2026-12-14.

Shape: 50 segments per episode (hard limit of the plan validator):
5 intro clips + 5 comments + 15 chapter narrations + 20 clips + 5 closing notes.
The clip list is ordered so that each chapter narration is followed by its clip.
Model `gemma4:e4b`, Italian, final job, Drive delivery.

Editorial source: `BRIEF.md`. Clip pool: `clip-pool.tsv` (143 indexed clips).
"""

from __future__ import annotations

import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = HERE / "payloads"

DISABLED = {
    "phrases": "disabled",
    "images": "disabled",
    "numbers": "disabled",
    "quotes": "disabled",
    "brand_text": "disabled",
    "maps": "disabled",
    "charts": "disabled",
    "recaps": "disabled",
    "titles": "disabled",
    "bullets": "disabled",
    "entities": "disabled",
}

RULES = (
    "Regole: scrivi solo in italiano; usa soltanto i fatti elencati nella traccia e "
    "quanto si vede o si sente nella clip; attribuisci ogni affermazione "
    "(\"secondo la procura\", \"secondo la difesa\", \"stando a quanto riferito\"); "
    "nessun verdetto e nessuna accusa nuova; non chiamare nessuno \"assassino\"; "
    "rispetta la presunzione di innocenza. Nomi corretti: Chiara Poggi, Alberto "
    "Stasi, Andrea Sempio, Marco Poggi, Francesca Nanni, Silvio Sapone, Federico "
    "Soldani, Simone Grassi, Massimo Lovati, Giuseppe Sempio, Ermanno Cappa."
)


def load_pool() -> dict[str, int]:
    pool: dict[str, int] = {}
    for line in (HERE / "clip-pool.tsv").read_text().splitlines():
        parts = line.split("\t")
        if len(parts) >= 3:
            pool[parts[0]] = int(parts[1])
    return pool


def clip_seg(seg_id: str, topic: str, clip_id: str, duration_s: int) -> dict:
    return {
        "id": seg_id,
        "kind": "clip",
        "topic": topic,
        "clip_ids": [clip_id],
        "target_words": 0,
        "no_voiceover": True,
        # The cutaway keeps its own speakers, ducked under the narration by
        # the audio mix policy (the deployed decoder owns the cutaway level).
        "duration_ms": duration_s * 1000,
        "overlay_categories": dict(DISABLED),
    }


def narration(seg_id: str, topic: str, prompt: str, words: int, _min_words: int | None = None) -> dict:
    # No per-segment min_words: one word under the minimum fails the whole stage
    # (docs/tickets/sauce-walka-series-20261213, workaround already used there).
    return {
        "id": seg_id,
        "kind": "narration",
        "topic": topic,
        "source_text": prompt,
        "target_words": words,
        "max_words": words + 45,
        "overlay_categories": dict(DISABLED),
    }


def comment_prompt(topic: str, fact: str, words: int) -> str:
    return (
        f"Scrivi un commento di {words} parole in italiano sulla microclip appena mostrata "
        f"(tema: {topic}). Fatti utilizzabili: {fact} Descrivi solo ciò che si vede e si "
        f"sente, senza aggiungere accuse. {RULES}"
    )


def chapter_prompt(topic: str, fact: str, words: int) -> str:
    return (
        f"Scrivi un capitolo di circa {words} parole in italiano sul tema «{topic}». "
        f"Fatti utilizzabili: {fact} Tre paragrafi brevi, tono documentario e prudente; "
        f"chiudi con un elemento concreto da verificare. {RULES}"
    )


def epilogue_prompt(topic: str, fact: str, words: int) -> str:
    return (
        f"Scrivi una nota di chiusura di circa {words} parole in italiano sul tema "
        f"«{topic}». Dati utilizzabili: {fact} Sviluppa due punti concreti: cosa è "
        f"documentato e cosa resta da verificare. Nessun verdetto, nessun pathos. {RULES}"
    )


I1 = [
    ("yt_YJ6NTtHPEt8_441_454_v1", "Due richieste, un solo tribunale"),
    ("yt_Bu3wqhZPR48_9_24_v1", "Che Stasi sia innocente l'hanno capito anche i sassi"),
    ("yt_Bu3wqhZPR48_2430_2444_v1", "La parola più dolorosa del caso"),
    ("yt_Koa43BvVe2w_0_16_v1", "Reperti distrutti, domande aperte"),
    ("yt_sf5ZrrVqY3Q_1773_1787_v1", "Un paese che non parla"),
]

INTRO_COMMENTS_1 = [
    ("Le due istanze di revisione", "F2: il 30 novembre 2026 la difesa di Stasi e la procuratrice generale di Milano hanno depositato due richieste di revisione alla Corte d'Appello di Brescia."),
    ("Che Stasi sia innocente l'hanno capito anche i sassi", "F9: la condanna definitiva è del 12 dicembre 2015; la revisione è una richiesta, non una sentenza nuova."),
    ("La parola corruzione", "F7 e F9: il procedimento sui presunti pagamenti per l'archiviazione del 2017 è un filone separato dall'omicidio."),
    ("I reperti del 2007", "F3: la procura generale cita la documentazione acquisita dal RIS di Parma sulle indagini biologiche del 2007."),
    ("Il silenzio di Garlasco", "F9: nessuna nuova sentenza; restano quattro procedimenti distinti e la presunzione di innocenza."),
]

CHAPTERS_1 = [
    ("La richiesta della procuratrice generale", "F1: il 30 novembre 2026 Francesca Nanni, procuratrice generale di Milano, ha chiesto la revisione della condanna di Alberto Stasi e ha parlato di possibili nuovi elementi e di un'ipotesi di errore giudiziario.", "yt_zldJjKZqbZE_876_946_v1", "La riapertura del 2025 e l'impronta palmare 33"),
    ("Due istanze, un solo giudice", "F2: la seconda istanza è della difesa di Stasi; entrambe sono alla Corte d'Appello di Brescia, che deve prima decidere sull'ammissibilità e non ha ancora fissato l'udienza.", "yt_Bu3wqhZPR48_1708_1764_v1", "Il pronostico sulle due decisioni"),
    ("Gli elementi elencati dalla procura generale", "F3: RIS di Parma, perizia sull'impronta 33, nuovi rilievi sui tessuti delle ferite e nello stomaco, nuovi esami sui tappetini dell'auto di Stasi.", "yt_Koa43BvVe2w_1128_1217_v1", "Il ruolo tecnico del RIS e il rapporto con il pubblico ministero"),
    ("L'impronta 33 sul muro delle scale", "F3 e F4: è il palmo di una mano destra trovato sul muro delle scale che portano alla cantina della casa dei Poggi.", "yt_xxpJfbMG7Oo_455_541_v1", "La difesa e l'impronta sulle scale della cantina"),
    ("La frase della difesa di Stasi", "F4: l'11 dicembre 2026 la difesa ha scritto che le prove nuove ricollegano l'impronta 33 all'assassino e che l'impronta non appartiene a Stasi.", "yt_HqshVryJ6lg_416_461_v1", "La valutazione degli indizi e il nodo dell'impronta 33"),
    ("La versione di Andrea Sempio", "F5: Sempio dice che poteva aver appoggiato la mano su quella parete scendendo in cantina con Marco Poggi; nel 2007 i RIS non giudicarono insanguinata l'impronta.", "yt_nnF8Z2o27u8_237_303_v1", "La testimone e la bicicletta da donna"),
    ("Il DNA sui pedali della bicicletta", "F3: tra gli elementi citati ci sono gli accertamenti biologici del RIS di Parma e il DNA maschile sui pedali della bicicletta.", "yt_Koa43BvVe2w_40_95_v1", "Il foglio di lavoro del RIS sul DNA dei pedali"),
    ("Il DNA sulle unghie e la svolta del 2016", "F3 e F6: la procura generale cita nuovi rilievi sui tessuti delle ferite e nello stomaco; la posizione di Sempio nasce dalle indagini riaperte nel 2016.", "yt_zldJjKZqbZE_760_816_v1", "Il DNA sulle unghie e l'ingresso di Sempio"),
    ("Le scarpe e il test in 3D", "F3: tra i materiali citati ci sono i nuovi esami sui tappetini dell'auto di Stasi; la perizia sulle scarpe è un passaggio del dibattimento, non una prova nuova.", "yt_zldJjKZqbZE_530_599_v1", "La perizia sulle scarpe pulite"),
    ("L'alibi informatico e i dati contestati", "F3 e F9: la difesa contesta da anni il lavoro sui dati informatici; la procura generale non ha incluso questo punto tra i nuovi elementi.", "yt_nnF8Z2o27u8_40_97_v1", "L'alibi informatico e l'errore sui dati"),
    ("I reperti e la loro conservazione", "F3: i nuovi accertamenti partono dai reperti del 2007; la loro conservazione è un punto tecnico discusso da anni.", "yt_Koa43BvVe2w_918_973_v1", "La distruzione dei reperti prima della riapertura"),
    ("La condanna definitiva del 2015", "F10: Alberto Stasi è stato condannato in via definitiva dalla Cassazione il 12 dicembre 2015 per l'omicidio avvenuto il 13 agosto 2007.", "yt_xxpJfbMG7Oo_174_232_v1", "Colpevolezza di Stasi e sentenze definitive"),
    ("Cosa deve decidere Brescia", "F2: la Corte d'Appello valuta prima l'ammissibilità delle due istanze; se le ammette, si apre un nuovo giudizio.", "yt_HqshVryJ6lg_337_392_v1", "Il riepilogo degli indizi della procura"),
    ("Revisione non significa assoluzione", "F9: la revisione è una richiesta; fino a una nuova decisione la condanna resta. Per Sempio vale la presunzione di innocenza.", "yt_nnF8Z2o27u8_1126_1169_v1", "Meglio un colpevole fuori che un innocente in carcere"),
    ("Il processo a Sempio resta un altro procedimento", "F6: l'udienza preliminare per Sempio è fissata al 25 febbraio 2027; è un procedimento distinto dalla revisione di Stasi.", "yt_sf5ZrrVqY3Q_623_686_v1", "La linea Maginot e i traffici illeciti"),
]

EPILOGUE_CLIPS_1 = [
    ("yt_xxpJfbMG7Oo_957_1031_v1", "La creazione mediatica del mostro"),
    ("yt_Koa43BvVe2w_319_408_v1", "Il ritaglio di giornale nel faldone del RIS"),
    ("yt_Bu3wqhZPR48_536_581_v1", "La critica al rito abbreviato"),
    ("yt_zldJjKZqbZE_169_238_v1", "Allarme disattivato e confidenza con l'aggressore"),
    ("yt_Koa43BvVe2w_1684_1757_v1", "Dolo, errori e credibilità delle istituzioni"),
]

EPILOGUE_1 = [
    ("La presunzione di innocenza", "F9: vale per Stasi e per Sempio, in ogni procedimento."),
    ("Il peso delle perizie", "F3: le perizie vanno lette per intero, non per titoli."),
    ("Le tre domande di Brescia", "F2: le istanze sono ammissibili? i fatti sono nuovi? cambiano il quadro?"),
    ("Diciannove anni", "F10: quasi venti anni tra il delitto e le richieste di revisione."),
    ("Le due date da segnare", "F2 e F6: l'ammissibilità a Brescia e l'udienza preliminare del 25 febbraio 2027."),
]

I2 = [
    ("yt_xxpJfbMG7Oo_1017_1031_v1", "Quando mancano le prove"),
    ("yt_sf5ZrrVqY3Q_623_638_v1", "La linea che non deve crollare"),
    ("yt_xxpJfbMG7Oo_247_262_v1", "Mai conosciuto Alberto Stasi"),
    ("yt_Bu3wqhZPR48_1742_1753_v1", "La richiesta di proscioglimento"),
    ("yt_nnF8Z2o27u8_1137_1155_v1", "Meglio un colpevole fuori che un innocente dentro"),
]

INTRO_COMMENTS_2 = [
    ("Chi è Andrea Sempio", "F6: 38 anni, amico del fratello della vittima, accusato dalla Procura di Pavia dell'omicidio di Chiara Poggi."),
    ("Perché se ne parla ancora", "F6: l'accusa di omicidio e l'udienza preliminare del 25 febbraio 2027."),
    ("Il padre e la famiglia", "F7 e F9: Giuseppe Sempio è indagato in un procedimento separato; vale la presunzione di innocenza."),
    ("Le richieste dei difensori", "F6: la difesa chiede il proscioglimento; la decisione spetta al giudice."),
    ("Meglio un colpevole fuori che un innocente dentro", "F9: il procedimento sui pagamenti riguarda il 2017 ed è un altro filone; vale la presunzione di innocenza."),
]

CHAPTERS_2 = [
    ("L'accusa della Procura di Pavia", "F6: la Procura di Pavia accusa Andrea Sempio di essere il responsabile dell'omicidio del 13 agosto 2007.", "yt_jdr5-Qx479g_0_45_v1", "Il video personale diventato pubblico"),
    ("L'udienza preliminare del 25 febbraio 2027", "F6: l'udienza preliminare è fissata al 25 febbraio 2027 davanti al giudice per l'udienza preliminare.", "yt_Bu3wqhZPR48_1764_1844_v1", "La critica al criterio del rinvio a giudizio"),
    ("La nuova indagine sull'archiviazione del 2017", "F7: il 30 novembre 2026 la Procura di Pavia ha aperto un'indagine su come furono archiviate nel 2017 le prime indagini su Sempio.", "yt_Bu3wqhZPR48_1960_2054_v1", "La causa per la parola macchinazione"),
    ("Sei indagati in un altro procedimento", "F7: sono indagati Andrea Sempio, Giuseppe Sempio, Silvio Sapone, Federico Soldani, Simone Grassi e Massimo Lovati; presunzione di innocenza.", "yt_xxpJfbMG7Oo_1370_1433_v1", "La smentita dell'ipotesi di corruzione"),
    ("L'ipotesi dei pagamenti", "F8: secondo la procura Sapone avrebbe indotto Sempio e il padre a pagarlo per favorire l'archiviazione, con Soldani come intermediario.", "yt_Bu3wqhZPR48_2430_2482_v1", "I sospetti di corruzione raccontati in trasmissione"),
    ("Le perquisizioni del 30 novembre", "F7: i carabinieri e la Guardia di finanza hanno perquisito le case e gli uffici di Soldani e Grassi.", "yt_zldJjKZqbZE_946_988_v1", "L'inchiesta parallela per corruzione"),
    ("Le false dichiarazioni sui compensi", "F8: secondo la procura Grassi e Lovati avrebbero dato ai pm informazioni false sui compensi ricevuti.", "yt_Bu3wqhZPR48_1398_1464_v1", "Lo scontro sull'interrogatorio del 6 maggio"),
    ("Il padre: vogliono incastrare mio figlio", "F9: le dichiarazioni dei familiari sono opinioni di parte, non atti processuali.", "yt_HqshVryJ6lg_638_685_v1", "Lo sfogo del padre di Sempio"),
    ("I social e le indagini parallele", "F9: le ricostruzioni online non sono atti del processo.", "yt_HqshVryJ6lg_589_632_v1", "I pedinamenti raccontati nei social"),
    ("Il silenzio in aula", "F6: il processo è ancora nella fase preliminare; finora si sono visti atti e memorie, non la prova dibattimentale.", "yt_nnF8Z2o27u8_382_429_v1", "Il silenzio in aula e una verità diversa"),
    ("Il RIS: un altro filone", "F11: il 9 dicembre 2026 ANSA riferisce la rimozione di Alberto Marino dall'incarico al RIS e l'annullamento dell'audizione di Antonio Scoppetta.", "yt_Koa43BvVe2w_319_408_v1", "Il ritaglio di giornale nel faldone del RIS"),
    ("Il DNA dei pedali in due indagini", "F3: la procura generale cita gli accertamenti del RIS di Parma; lo stesso tema compare nel processo a Sempio.", "yt_zldJjKZqbZE_661_714_v1", "La bicicletta e il DNA sui pedali"),
    ("Le dichiarazioni attribuite a Sempio", "F9: le frasi riportate dalle trasmissioni sono dichiarazioni riportate, non prove.", "yt_Bu3wqhZPR48_916_985_v1", "I processi mediatici contro le aule di tribunale"),
    ("Il tempo del processo", "F6: tra il delitto del 2007 e l'udienza del 2027 passano quasi venti anni.", "yt_sf5ZrrVqY3Q_1183_1230_v1", "Lo scontro nella magistratura e il nuovo procuratore"),
    ("La presunzione di innocenza", "F9: nessuno dei procedimenti ha una sentenza nuova; valgono le garanzie di legge.", "yt_Bu3wqhZPR48_1200_1240_v1", "La presunzione di innocenza nel racconto pubblico"),
]

EPILOGUE_CLIPS_2 = [
    ("yt_jdr5-Qx479g_56_116_v1", "Il video sull'ossessione per un coltello"),
    ("yt_jdr5-Qx479g_592_654_v1", "La perizia psichiatrica chiesta dalla procura"),
    ("yt_nnF8Z2o27u8_149_221_v1", "La perizia informatica e i nuovi accertamenti"),
    ("yt_sf5ZrrVqY3Q_1230_1312_v1", "L'ipotesi alternativa sul movente"),
    ("yt_Koa43BvVe2w_918_973_v1", "La distruzione dei reperti prima della riapertura"),
]

EPILOGUE_2 = [
    ("Un accusato, non un condannato", "F6 e F9: Sempio è imputato; la presunzione di innocenza vale fino alla sentenza."),
    ("Il peso dei soldi nell'inchiesta", "F8: la procura parla di 45-50 mila euro; è un'ipotesi da provare."),
    ("Chi decide l'archiviazione", "F7: l'indagine riguarda il modo in cui fu chiusa l'inchiesta del 2017."),
    ("Il rumore dei social", "F9: le indagini online non hanno valore processuale."),
    ("Le due date da segnare", "F2 e F6: l'ammissibilità a Brescia e l'udienza del 25 febbraio 2027."),
]

EPISODES = [
    {
        "slug": "garlasco-revisione-stasi-20261214",
        "title": "Garlasco: perché è stata chiesta la revisione per Stasi",
        "project": "garlasco_revisione_stasi_20261214",
        "topic": "La richiesta di revisione della condanna di Alberto Stasi per l'omicidio di Chiara Poggi: le due istanze a Brescia, gli elementi citati dalla procura generale, l'impronta 33 e cosa resta da verificare.",
        "style": (
            "Documentario longform in italiano, 40-48 minuti. Apri con cinque microclip, "
            "ognuna seguita da un commento breve. Poi quindici capitoli narrati, ciascuno "
            "seguito dalla clip integrale senza audio originale: parla solo la voce "
            "narrante. Chiudi con cinque note riflessive. Tono prudente, documentario, "
            "nessun verdetto: distingui sempre richiesta, ipotesi e accertamento."
        ),
        "intro": I1,
        "intro_comments": INTRO_COMMENTS_1,
        "chapters": CHAPTERS_1,
        "epilogue_clips": EPILOGUE_CLIPS_1,
        "epilogue": EPILOGUE_1,
        "subfolder": "garlasco-revisione-stasi-20261214",
    },
    {
        "slug": "garlasco-sempio-2027-20261214",
        "title": "Garlasco: Sempio, il processo di febbraio e l'archiviazione del 2017",
        "project": "garlasco_sempio_2027_20261214",
        "topic": "Il processo ad Andrea Sempio per l'omicidio di Chiara Poggi, l'udienza preliminare del 25 febbraio 2027, la nuova indagine sull'archiviazione del 2017 e i procedimenti separati.",
        "style": (
            "Documentario longform in italiano, 40-48 minuti. Apri con cinque microclip, "
            "ognuna seguita da un commento breve. Poi quindici capitoli narrati, ciascuno "
            "seguito dalla clip integrale senza audio originale: parla solo la voce "
            "narrante. Chiudi con cinque note riflessive. Tono prudente: Sempio è imputato "
            "e gli indagati del filone sui pagamenti sono presunti innocenti."
        ),
        "intro": I2,
        "intro_comments": INTRO_COMMENTS_2,
        "chapters": CHAPTERS_2,
        "epilogue_clips": EPILOGUE_CLIPS_2,
        "epilogue": EPILOGUE_2,
        "subfolder": "garlasco-sempio-2027-20261214",
    },
]


def build_segments(ep: dict, pool: dict[str, int]) -> tuple[list[dict], list[str]]:
    segs: list[dict] = []
    clip_ids: list[str] = []

    for i, (clip_id, topic) in enumerate(ep["intro"], start=1):
        segs.append(clip_seg(f"intro-clip-{i:02d}", topic, clip_id, pool[clip_id]))
        clip_ids.append(clip_id)

    for i, (topic, fact) in enumerate(ep["intro_comments"], start=1):
        seg = narration(f"intro-comment-{i:02d}", topic, comment_prompt(topic, fact, 40), 40, 24)
        seg["clip_ids"] = [ep["intro"][i - 1][0]]
        segs.append(seg)

    for i, (topic, fact, clip_id, clip_topic) in enumerate(ep["chapters"], start=1):
        seg = narration(f"capitolo-{i:02d}", topic, chapter_prompt(topic, fact, 180), 180, 120)
        seg["clip_ids"] = [clip_id]
        segs.append(seg)
        segs.append(clip_seg(f"clip-capitolo-{i:02d}", clip_topic, clip_id, pool[clip_id]))
        clip_ids.append(clip_id)

    for i, (topic, fact) in enumerate(ep["epilogue"], start=1):
        clip_id, _clip_topic = ep["epilogue_clips"][i - 1]
        seg = narration(f"epilogo-{i:02d}", topic, epilogue_prompt(topic, fact, 140), 140, 95)
        seg["clip_ids"] = [clip_id]
        segs.append(seg)
        clip_ids.append(clip_id)

    return segs, clip_ids


def check_overlaps(clip_ids: list[str]) -> list[str]:
    seen: dict[tuple[str, int, int], str] = {}
    problems: list[str] = []
    for cid in clip_ids:
        body = cid.removeprefix("yt_").rsplit("_v1", 1)[0]
        parts = body.rsplit("_", 2)
        if len(parts) != 3:
            continue
        src, start, end = parts[0], int(parts[1]), int(parts[2])
        for (s, a, b), other in seen.items():
            if s == src and not (end <= a or start >= b):
                problems.append(f"overlap: {cid} vs {other}")
        seen[(src, start, end)] = cid
    return problems


def build(ep: dict, pool: dict[str, int]) -> tuple[dict, int, float, int, int]:
    missing = [
        c
        for c in [x[0] for x in ep["intro"]]
        + [x[2] for x in ep["chapters"]]
        + [x[0] for x in ep["epilogue_clips"]]
        if c not in pool
    ]
    if missing:
        raise SystemExit(f"clip not in pool: {missing}")

    segs, clip_ids = build_segments(ep, pool)
    total_words = sum(s.get("target_words", 0) for s in segs)
    clip_seconds = sum(s.get("duration_ms", 0) for s in segs if s["kind"] == "clip") / 1000

    item = {
        "id": ep["slug"],
        "project": ep["project"],
        "title": ep["title"],
        "language": "it",
        "model": "gemma4:e4b",
        "tone": "Documentaristico, chiaro, prudente, attribuito alle fonti.",
        "style": ep["style"],
        "source": {
            "type": "clips",
            "topic": ep["topic"],
            "source_text": (
                "Brief fattuale aggiornato al 14 dicembre 2026. Fatti: richiesta di "
                "revisione della condanna di Stasi depositata il 30 novembre 2026 dalla "
                "procuratrice generale di Milano Francesca Nanni e dalla difesa, davanti "
                "alla Corte d'Appello di Brescia; elementi citati: RIS di Parma, impronta "
                "33, tessuti delle ferite e stomaco, tappetini dell'auto; l'11 dicembre la "
                "difesa di Stasi ha collegato l'impronta 33 all'autore del delitto; Sempio "
                "dice di poter aver appoggiato la mano sulla parete scendendo in cantina "
                "con Marco Poggi; processo a Sempio con udienza preliminare il 25 febbraio "
                "2027; nuova indagine sull'archiviazione del 2017 con sei indagati; ipotesi "
                "di pagamenti tra 45 e 50 mila euro. Le clip riportano dichiarazioni dei "
                "parlanti, non prove. I procedimenti sono distinti e vale la presunzione di "
                "innocenza."
            ),
            "clip_ids": clip_ids,
            "num_clips": len(clip_ids),
            "ordering_strategy": "input_order",
            "grounding_policy": "clips_primary",
            "fallback_policy": "strict",
        },
        "script_params": {
            "target_words": total_words,
            "min_words": int(total_words * 0.86),
            "segment_words": 110,
            "concurrency": 3,
            "segments": segs,
        },
        "overlay_background": {"kind": "color", "color": [0, 0, 0, 1]},
        "output": {
            "languages": ["it"],
            "tts_rate": "0%",
            "save_to_db": True,
            "generate_timeline": True,
            "generate_metadata": True,
            "extract_entities": "disabled",
            "voiceover_enabled": "enabled",
            "voiceover_group": "Velox Max",
            "voiceover_folder_id": "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A",
            "render": {
                "enabled": True,
                "drive_folder_id": "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS",
                "drive_subfolder_name": ep["subfolder"],
                "render_concurrency": 2,
                "background": {"mode": "blur_source", "blur_px": 24, "zoom": 1.08},
                "subtitles": {
                    "enabled": True,
                    "mode": "burn",
                    "style": {
                        "font": "inter_bold",
                        "color": "#FFFFFF",
                        "position": "bottom_center",
                        "stroke": {"color": "#C3132B", "width": 3},
                        "shadow": {
                            "color": "#000000",
                            "opacity": 0.85,
                            "blur_px": 5,
                            "offset_x": 0,
                            "offset_y": 3,
                        },
                    },
                },
                "foreground_scale_percent": 75,
                "grid": {
                    "scope": "foreground",
                    "style": "lines",
                    "color": "#7FA8C8",
                    "spacing_px": 96,
                    "line_width_px": 1,
                    "opacity": 0.08,
                },
                # User requested a much subtler glitch effect.
                "effects": [{"type": "glitch", "amount": 0.15, "seed": 11}],
            },
            "publish_final_video_to_drive": True,
            "delivery": {"drive": "required"},
        },
        "audio": {
            "mode": "COMBINED_TIMELINE",
            "voiceover_languages": ["it"],
            "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
            # Keep the source clips' original audio under the narration. The
            # editorial no_voiceover cutaways retain their own audio track.
            "mix_policy": "voiceover_with_ducked_clip",
            "random_sfx_on_clip_start": True,
            "background_music": [
                {
                    "asset_id": "bgm6",
                    "end": "video_end",
                    "loop": True,
                    "gain_db": -28,
                    "fade_in_ms": 800,
                    "fade_out_ms": 1200,
                    "duck_under_voiceover": True,
                    "duck_gain_db": -30,
                    "duck_attack_ms": 120,
                    "duck_release_ms": 500,
                }
            ],
        },
        "media_plan": {
            "mode": "hybrid",
            "provider_policy": {
                "youtube": "disabled",
                "internet_images": "disabled",
                "image_generation": "disabled",
                "artlist": "disabled",
            },
            "cache": {"read": True, "write": True},
            "materialization": {"mode": "selected", "upload_to_drive": True, "wait_for_ready": True},
            "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
            "include_trace": True,
        },
        "overlay_categories": dict(DISABLED),
    }

    payload = {
        "version": 3,
        "preset": "custom",
        "correlation_id": ep["slug"],
        "force_refresh": False,
        "final_job": True,
        "items": [item],
    }
    return payload, total_words, clip_seconds, len(segs), len(clip_ids)


def main() -> None:
    pool = load_pool()
    OUT.mkdir(parents=True, exist_ok=True)
    for ep in EPISODES:
        payload, words, clip_seconds, nsegs, nclips = build(ep, pool)
        path = OUT / f"{ep['slug']}.generate.json"
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        est = clip_seconds / 60 + words / 2.9 / 60
        print(
            f"{path.name}: segments={nsegs} clips={nclips} target_words={words} "
            f"clip_minutes={clip_seconds/60:.1f} est_minutes={est:.1f}"
        )
        for problem in check_overlaps(payload["items"][0]["source"]["clip_ids"]):
            print("  WARN", problem)


if __name__ == "__main__":
    main()
