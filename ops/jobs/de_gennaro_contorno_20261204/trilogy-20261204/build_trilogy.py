#!/usr/bin/env python3
"""Build the three 2026-12-04 compilation payloads.

Editorial shape (the delivered compilation format, ticket 22):

* five original-audio intro excerpts (9 s each);
* sixteen archive beats with their original audio, each followed by a
  15-35 word spoken micro-description ("clip then description", as asked
  for the 2026-12-04 trilogy);
* an 18-part closing epilogue;
* burned subtitles and the native grid treatment.

The segment cap is 50 (ticket 26): 16*2 + 18 = 50, so the three videos
cannot carry more archive beats without dropping epilogue parts.  Clip
sets are disjoint between V1/V2 and V3; V1 and V2 share one clip
(yt_THUUsopcG8Q_3245_3304_v1), far below the 30% ceiling.

Run:  python3 build_trilogy.py
"""

from __future__ import annotations

import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
META = json.loads((HERE / "clip-meta.json").read_text())

PHONE = "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A"  # Velox Max voiceover folder
DRIVE_ROOT = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"

BRIDGE_SOURCE = (
    "Descrivi in 15-35 parole la clip appena vista, usando soltanto la "
    "trascrizione e le parole effettivamente pronunciate. Scrivi una frase "
    "concreta, varia e aderente all'audio; attribuisci ogni tesi o accusa a "
    "chi la formula e non aggiungere fatti esterni. Lascia parlare la clip."
)

COMMON_RENDER = {
    "enabled": True,
    "drive_folder_id": DRIVE_ROOT,
    "render_concurrency": 1,
    "background": {"mode": "blur_source", "blur_px": 28, "zoom": 1.1},
    "subtitles": {
        "enabled": True,
        "mode": "burn",
        "style_id": "subs-young",
        "style": {
            "font": "inter",
            "font_size_px": 56,
            "color": "#FFD400",
            "stroke": {"color": "#000000", "width": 4},
            "shadow": {
                "color": "#000000",
                "opacity": 0.8,
                "blur_px": 10,
                "offset_y": 4,
            },
        },
    },
    "effects": [
        {"type": "scanlines", "amount": 0.1, "wavelength": 0.025},
        {"type": "chromatic_aberration", "amount": 5},
    ],
    "foreground_scale_percent": 75,
    "grid": {
        "scope": "foreground",
        "style": "lines",
        "color": "#7FA8C8",
        "spacing_px": 96,
        "line_width_px": 1,
        "opacity": 0.08,
    },
}

OVERLAY_CATEGORIES = {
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

AUDIO = {
    "mode": "COMBINED_TIMELINE",
    "voiceover_languages": ["it"],
    "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
    "mix_policy": "voiceover_with_ducked_clip",
    "background_music": [
        {
            "asset_id": "bgm6",
            "end": "video_end",
            "loop": True,
            "gain_db": -30,
            "fade_in_ms": 800,
            "fade_out_ms": 1200,
            "duck_under_voiceover": True,
            "duck_gain_db": -34,
            "duck_attack_ms": 120,
            "duck_release_ms": 500,
        }
    ],
}

MEDIA_PLAN = {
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
}


VIDEOS = [
    {
        "key": "v1",
        "id": "de-gennaro-ultimi-momenti-20261204",
        "title": "Nuovi video rivelano gli Ultimi Momenti di De Gennaro in Ospedale",
        "project": "de-gennaro-ultimi-momenti-20261204",
        "drive_subfolder": "de-gennaro-ultimi-momenti-20261204",
        "target_words": 2500,
        "min_words": 1600,
        "epilogue_words": (150, 80, 200),
        "intro": [
            "Ex1UOVTg8jE_main_05_part01",
            "yt_THUUsopcG8Q_67_82_v1",
            "yt_3By8Vxp5VXM_35_50_v1",
            "yt_PyWMtUvz2ZI_189_202_v1",
            "yt_JnW4YHHGGEo_27_42_v1",
        ],
        "intro_title": "Apertura — le ultime ore e la lettera",
        "outro": "yt_THUUsopcG8Q_3074_3088_v1",
        "outro_title": "Coda visiva muta — le carte e le domande aperte",
        "style": (
            "Niente teaser o gancio narrato in apertura: il video parte direttamente dai "
            "cinque estratti intro con audio originale. Dopo l'intro alterna sempre una "
            "clip integrale con audio originale e, subito dopo, una micro-descrizione "
            "parlata in italiano di 15-35 parole. Ogni descrizione deve essere concreta, "
            "variata e aderente alla trascrizione della clip; attribuisci le tesi a chi le "
            "formula, senza aggiungere fatti. Lascia parlare le persone nelle clip. Le "
            "fonti collocano la morte di De Gennaro nella sua tenuta in Maremma, non in un "
            "ospedale: il titolo parla di ospedale, ma la narrazione non deve inventare un "
            "ricovero. Non affermare che Contorno abbia ucciso De Gennaro. Le accuse della "
            "Procura e le ipotesi giornalistiche non sono sentenze. Dopo le clip inserisci "
            "soltanto in chiusura l'epilogo lungo, in diciotto parti consecutive, orale e "
            "senza ripetere la cronologia."
        ),
        "brief": (
            "Compilation documentaria sulle ultime ore e sulla morte di Gianni De Gennaro, "
            "ex capo della Polizia e dei servizi. De Gennaro è morto il 21 novembre 2026 "
            "nella sua tenuta in Maremma, in circostanze descritte dalle autorità come "
            "suicidio; le fonti del progetto collocano il decesso nella tenuta, non in un "
            "ospedale. La Procura di Caltanissetta lo indagava per depistaggio aggravato in "
            "relazione alla strage di via D'Amelio; il GIP aveva respinto la richiesta di "
            "domiciliari. Il 1° dicembre 2026 la Procura ha chiesto l'improcedibilità per "
            "morte nel procedimento cautelare; l'udienza sulle posizioni degli altri quattro "
            "indagati è fissata al 17 dicembre. La lettera manoscritta, l'autopsia, la "
            "perizia calligrafica, i quattro hard disk e la perquisizione della tenuta sono "
            "al centro degli accertamenti. Le accuse della Procura non sono sentenze. Il "
            "titolo del video è editoriale: 'in Ospedale' non corrisponde a quanto attestano "
            "le fonti. Non attribuire a De Gennaro colpe non accertate e non inventare "
            "dettagli sulle ultime ore."
        ),
        "clips": [
            "yt_THUUsopcG8Q_10_67_v1",
            "yt_3By8Vxp5VXM_0_56_v1",
            "yt_PyWMtUvz2ZI_107_151_v1",
            "yt_PyWMtUvz2ZI_184_226_v1",
            "yt_THUUsopcG8Q_3064_3123_v1",
            "yt_THUUsopcG8Q_3335_3394_v1",
            "yt_THUUsopcG8Q_3462_3526_v1",
            "yt_THUUsopcG8Q_3245_3304_v1",
            "Ex1UOVTg8jE_main_01_part01",
            "Ex1UOVTg8jE_main_03_part01",
            "yt_JnW4YHHGGEo_0_97_v1",
            "yt_JnW4YHHGGEo_171_273_v1",
            "yt_JnW4YHHGGEo_436_535_v1",
            "yt_Jt2DzyqVTw0_83_143_v1",
            "yt_1qjQUuvJAYE_344_518_v1",
            "yt_3By8Vxp5VXM_1419_1582_v1",
        ],
        "epilogue": [
            ("Epilogo 1/18 — Le ultime ore nella tenuta", "Ricostruisci soltanto ciò che le fonti attestano sulle ultime ore di De Gennaro nella tenuta in Maremma. Non collocare la morte in un ospedale e non inventare orari o presenze. Scrivi circa 150 parole in un paragrafo di italiano parlato."),
            ("Epilogo 2/18 — La scoperta al mattino", "Spiega come la morte fu scoperta al mattino secondo le testimonianze raccolte. Distingui ciò che il vicino riferisce da ciò che risulta dagli atti. Scrivi circa 150 parole."),
            ("Epilogo 3/18 — La lettera manoscritta", "Descrivi la lettera lasciata da De Gennaro: a chi è indirizzata, quali temi tocca e cosa non dice. Non trasformare la lettera in una sentenza né in una confessione completa. Scrivi circa 150 parole."),
            ("Epilogo 4/18 — Autopsia e accertamenti", "Riassumi gli accertamenti tecnici annunciati: autopsia, perizia calligrafica e ricerca degli hard disk. Usa il condizionale per ciò che è programmato e non anticipare esiti. Scrivi circa 150 parole."),
            ("Epilogo 5/18 — Due inchieste distinte", "Chiarisci la differenza tra l'inchiesta sulla morte e il procedimento di Caltanissetta sul depistaggio. Spiega perché non vanno confuse. Scrivi circa 150 parole."),
            ("Epilogo 6/18 — La perquisizione della tenuta", "Ricostruisci la perquisizione dei Carabinieri nella tenuta e il blocco degli accessi. Attieniti alle testimonianze e non attribuire agli inquirenti intenzioni non documentate. Scrivi circa 150 parole."),
            ("Epilogo 7/18 — L'avviso di garanzia e lo stato d'animo", "Descrivi il cambiamento nello stato d'animo di De Gennaro dopo l'avviso di garanzia usando solo le testimonianze. Non formulare diagnosi mediche. Scrivi circa 150 parole."),
            ("Epilogo 8/18 — Il nome di Contorno", "Spiega perché il nome di Totuccio Contorno ricorre nelle carte e nelle intercettazioni. Non affermare che Contorno abbia ucciso De Gennaro. Scrivi circa 150 parole."),
            ("Epilogo 9/18 — Le ammissioni intercettate", "Riassumi ciò che De Gennaro ammette nelle conversazioni registrate e ciò che continua a negare. Attribuisci ogni frase alla fonte. Scrivi circa 150 parole."),
            ("Epilogo 10/18 — Il rigetto dei domiciliari", "Descrivi la decisione del GIP che ha respinto la richiesta di arresti domiciliari. Distingui la valutazione del giudice dalle accuse della Procura. Scrivi circa 150 parole."),
            ("Epilogo 11/18 — Improcedibilità per morte", "Riporta la richiesta di improcedibilità per morte presentata il 1° dicembre 2026 come richiesta, non come decisione. Scrivi circa 150 parole."),
            ("Epilogo 12/18 — L'udienza del 17 dicembre", "Spiega cosa è fissato per il 17 dicembre e chi sono gli altri indagati. La data è futura: non anticipare esiti. Scrivi circa 150 parole."),
            ("Epilogo 13/18 — La polemica sulla lettera", "Esponi la tesi di Marco Travaglio secondo cui la morte non conferisce veridicità automatica alla lettera. Attribuisci l'opinione e non presentarla come fatto. Scrivi circa 150 parole."),
            ("Epilogo 14/18 — Il linguaggio delle autorità", "Analizza l'espressione 'suicidio apparente' e il modo in cui le autorità hanno descritto la morte. Spiega perché il linguaggio tecnico resta cauto. Scrivi circa 150 parole."),
            ("Epilogo 15/18 — La 'tragedia di Stato'", "Esponi la lettura di Attilio Bolzoni sulla morte come tragedia di Stato e guerra tra apparati. È una tesi giornalistica, non un accertamento. Scrivi circa 150 parole."),
            ("Epilogo 16/18 — Il titolo e i fatti", "Chiarisci che il titolo del video parla di ospedale, mentre le fonti collocano la morte nella tenuta in Maremma. Spiega la scelta editoriale senza riscrivere i fatti. Scrivi circa 150 parole."),
            ("Epilogo 17/18 — Ciò che non è accertato", "Elenca gli elementi che restano non accertati: dinamica esatta, eventuali mandanti, retroscena. Non colmare le lacune con ipotesi. Scrivi circa 150 parole."),
            ("Epilogo 18/18 — Conclusione sobria", "Chiudi distinguendo fatti documentati, atti giudiziari e opinioni. Evita insinuazioni e non lanciare un nuovo gancio. Scrivi circa 150 parole."),
        ],
    },
    {
        "key": "v2",
        "id": "contorno-nuovi-video-20261204",
        "title": "Nuovi Video di Totuccio Contorno Mentre Uccide De Gennaro CAMBIANO TUTTO!",
        "project": "contorno-nuovi-video-20261204",
        "drive_subfolder": "contorno-nuovi-video-20261204",
        "target_words": 2500,
        "min_words": 1600,
        "epilogue_words": (150, 80, 200),
        "intro": [
            "7BVZlFKYz3k_hook_01_part01",
            "7BVZlFKYz3k_hook_02_part01",
            "7BVZlFKYz3k_hook_03_part01",
            "7BVZlFKYz3k_hook_04_part01",
            "7BVZlFKYz3k_hook_05_part01",
        ],
        "intro_title": "Apertura — le carte, le microspie e i nuovi video",
        "outro": "yt_pR91fQFxIy8_2108_2161_v1",
        "outro_title": "Coda visiva muta — il Maxiprocesso e le domande aperte",
        "style": (
            "Niente teaser o gancio narrato in apertura: il video parte direttamente dai "
            "cinque estratti intro con audio originale. Dopo l'intro alterna sempre una "
            "clip integrale con audio originale e, subito dopo, una micro-descrizione "
            "parlata in italiano di 15-35 parole. Ogni descrizione deve essere concreta, "
            "varia e aderente alla trascrizione della clip; attribuisci le tesi a chi le "
            "formula, senza aggiungere fatti. Lascia parlare le persone nelle clip. Non "
            "affermare che esista un video di Contorno che uccide De Gennaro: i nuovi "
            "materiali sono intercettazioni ambientali e documenti, e il titolo è una "
            "formula editoriale. Contorno fu arrestato nel 1989 a San Nicola l'Arena per un "
            "covo armato, non per l'omicidio di De Gennaro. Le accuse della Procura e le "
            "ipotesi giornalistiche non sono sentenze. Dopo le clip inserisci soltanto in "
            "chiusura l'epilogo lungo, in diciotto parti consecutive, orale e senza ripetere "
            "la cronologia."
        ),
        "brief": (
            "Compilation documentaria su Salvatore Totuccio Contorno, sulle carte sequestrate "
            "e sulle intercettazioni relative al caso De Gennaro. Non esiste alcun video che "
            "mostri Contorno uccidere Gianni De Gennaro: i 'nuovi video' richiamati dal "
            "titolo sono le registrazioni ambientali e le intercettazioni acquisite "
            "dall'inchiesta, insieme ai documenti ritrovati. De Gennaro è morto il 21 "
            "novembre 2026 nella sua tenuta in Maremma, in circostanze descritte come "
            "suicidio. La Procura di Caltanissetta contestava a De Gennaro di aver "
            "condizionato il pentito Contorno e di aver distrutto documenti; il GIP aveva "
            "respinto i domiciliari. Contorno fu arrestato nel 1989 a San Nicola l'Arena in "
            "un covo armato; non fu arrestato per l'omicidio di De Gennaro. Le accuse e le "
            "ipotesi giornalistiche non sono sentenze. Il titolo è editoriale e non va "
            "presentato come un fatto accertato."
        ),
        "clips": [
            "7BVZlFKYz3k_main_01_part01",
            "yt_pR91fQFxIy8_1301_1424_v1",
            "7BVZlFKYz3k_main_05_part01",
            "7BVZlFKYz3k_main_07_part01",
            "7BVZlFKYz3k_main_08_part01",
            "7BVZlFKYz3k_main_09_part01",
            "7BVZlFKYz3k_main_10_part01",
            "yt_THUUsopcG8Q_1451_1510_v1",
            "yt_THUUsopcG8Q_3245_3304_v1",
            "yt_3By8Vxp5VXM_1095_1392_v1",
            "yt_R4cvKf7y3e8_121_180_v1",
            "yt_R4cvKf7y3e8_316_379_v1",
            "yt_R4cvKf7y3e8_715_766_v1",
            "yt_R4cvKf7y3e8_826_902_v1",
            "yt_R4cvKf7y3e8_1137_1202_v1",
            "yt_R4cvKf7y3e8_1427_1485_v1",
        ],
        "epilogue": [
            ("Epilogo 1/18 — Cosa sono i 'nuovi video'", "Chiarisci che i nuovi materiali sono intercettazioni ambientali e documenti, non riprese di un omicidio. Spiega perché il titolo è editoriale. Scrivi circa 150 parole."),
            ("Epilogo 2/18 — Il furto della borsa", "Ricostruisci il furto della borsa con gli atti riservati e il ritrovamento dei faldoni. Attieniti alle fonti. Scrivi circa 150 parole."),
            ("Epilogo 3/18 — Donatella Peruzzi e i servizi", "Descrivi il ruolo di Donatella Peruzzi e il contesto dei servizi segreti senza aggiungere dettagli non documentati. Scrivi circa 150 parole."),
            ("Epilogo 4/18 — La microspia di via Caetani", "Spiega dove fu collocata la microspia e perché il luogo è simbolico. Distingui il dato tecnico dalla suggestione. Scrivi circa 150 parole."),
            ("Epilogo 5/18 — Le ammissioni sul rogo degli atti", "Riassumi ciò che De Gennaro ammette su Contorno e sulla distruzione dei documenti. Attribuisci le frasi. Scrivi circa 150 parole."),
            ("Epilogo 6/18 — La fuga di notizie a Prestipino", "Esponi l'ipotesi dei PM sul pranzo con Prestipino e il contatto Pacetto. Presentala come accusa. Scrivi circa 150 parole."),
            ("Epilogo 7/18 — La telefonata dei gamberoni", "Descrivi la telefonata tra Contorno e Pacetto prima dell'interrogatorio e il suo significato secondo gli inquirenti. Scrivi circa 150 parole."),
            ("Epilogo 8/18 — Il rigetto del GIP", "Spiega perché il GIP ha respinto i domiciliari e cosa ha scritto sulla 'cabina di regia'. Scrivi circa 150 parole."),
            ("Epilogo 9/18 — Il rientro di Contorno nel 1989", "Ricostruisci il rientro clandestino di Contorno e la catena di comando. Non attribuire a De Gennaro iniziative che le fonti non provano. Scrivi circa 150 parole."),
            ("Epilogo 10/18 — L'arresto di San Nicola", "Descrivi l'arresto di Contorno nel covo armato e il rapporto sparito. Non collegarlo all'omicidio di De Gennaro. Scrivi circa 150 parole."),
            ("Epilogo 11/18 — Le perizie e le armi sabbiate", "Riassumi le accuse sulla sabbiatura delle armi e sulle perizie balistiche. Attribuiscile a chi le formula. Scrivi circa 150 parole."),
            ("Epilogo 12/18 — Il Corvo e l'Addaura", "Spiega il nesso tra le lettere del Corvo e il fallito attentato dell'Addaura secondo le fonti. Scrivi circa 150 parole."),
            ("Epilogo 13/18 — Il Maxiprocesso", "Descrivi la testimonianza di Contorno al Maxiprocesso e il suo valore storico. Scrivi circa 150 parole."),
            ("Epilogo 14/18 — Esca o killer protetto", "Esponi il paradosso di Contorno: mai condannato per omicidio dallo Stato ma temuto da Cosa Nostra. Distingui analisi e accuse. Scrivi circa 150 parole."),
            ("Epilogo 15/18 — Via D'Amelio e l'agenda rossa", "Riassumi il nodo della borsa di Borsellino e dell'agenda rossa. Non affermare che De Gennaro sia stato condannato per quei fatti. Scrivi circa 150 parole."),
            ("Epilogo 16/18 — Il titolo 'Contorno mentre uccide'", "Chiarisci che non esiste un video del genere e che il titolo è una formula editoriale. Spiega perché i materiali non lo sostengono. Scrivi circa 150 parole."),
            ("Epilogo 17/18 — Accuse, atti e verifiche", "Riepiloga la differenza tra accuse della Procura, richieste e decisioni giudiziarie. Indica cosa resta da verificare. Scrivi circa 150 parole."),
            ("Epilogo 18/18 — Conclusione sobria", "Chiudi su carte, intercettazioni e dubbi aperti, senza insinuazioni. Scrivi circa 150 parole."),
        ],
    },
    {
        "key": "v3",
        "id": "figlio-riina-reazione-20261204",
        "bridge_words": 35,
        "title": "Figlio Di Riina Reagisce Alla Morte Di De Gennaro!",
        "project": "figlio-riina-reazione-20261204",
        "drive_subfolder": "figlio-riina-reazione-20261204",
        "target_words": 3900,
        "min_words": 2600,
        "epilogue_words": (220, 130, 270),
        "intro": [
            "yt_M-_6kuwXKZ4_14_27_v1",
            "yt_M-_6kuwXKZ4_2150_2165_v1",
            "yt_M-_6kuwXKZ4_2468_2478_v1",
            "yt_M-_6kuwXKZ4_4027_4042_v1",
            "yt_M-_6kuwXKZ4_2878_2893_v1",
        ],
        "intro_title": "Apertura — Salvo Riina, le sue parole",
        "outro": "yt_eBbnEeqUz9s_6564_6578_v1",
        "outro_title": "Coda visiva muta — il silenzio e le domande aperte",
        "style": (
            "Niente teaser o gancio narrato in apertura: il video parte direttamente dai "
            "cinque estratti intro con audio originale. Dopo l'intro alterna sempre una "
            "clip integrale con audio originale e, subito dopo, una micro-descrizione "
            "parlata in italiano di 15-35 parole. Ogni descrizione deve essere concreta, "
            "varia e aderente alla trascrizione della clip; attribuisci le tesi a chi le "
            "formula, senza aggiungere fatti. Lascia parlare le persone nelle clip. Salvo "
            "Riina ha rilasciato l'intervista usata nel video nel settembre 2025, prima "
            "della morte di De Gennaro: nel materiale disponibile non risulta una sua "
            "reazione pubblica alla morte. Il titolo è una formula editoriale; non inventare "
            "una reazione o un commento che non esista. Le sue tesi sono opinioni o "
            "ricostruzioni attribuite a lui, non fatti accertati. Dopo le clip inserisci "
            "soltanto in chiusura l'epilogo lungo, in diciotto parti consecutive, orale e "
            "senza ripetere la cronologia."
        ),
        "brief": (
            "Compilation documentaria sulle dichiarazioni pubbliche di Salvo Riina, figlio "
            "di Totò Riina, e sul rapporto tra la sua testimonianza e la morte di Gianni De "
            "Gennaro. Salvo Riina ha rilasciato l'intervista usata nel video nel settembre "
            "2025, prima della morte di De Gennaro (21 novembre 2026); nel materiale "
            "disponibile non risulta una sua reazione pubblica alla morte. Il titolo del "
            "video è editoriale: non inventare una reazione o un commento che non esista. Le "
            "clip riportano le sue tesi sulla famiglia, sul padre, su Falcone e Borsellino, "
            "sull'antimafia e sui poteri occulti; sono opinioni o ricostruzioni attribuite a "
            "lui, non fatti accertati. Le clip di Gaspare Mutolo ricostruiscono la cella di "
            "Riina all'Ucciardone, il Papello e il 41-bis. De Gennaro è morto in circostanze "
            "descritte dalle autorità come suicidio mentre era indagato a Caltanissetta per "
            "depistaggio; le accuse non sono sentenze. Distinguere sempre fatti, "
            "dichiarazioni e ipotesi."
        ),
        "clips": [
            "Ex1UOVTg8jE_main_10_part01",
            "yUlPGkr8NiE_main_04_part01",
            "yt_M-_6kuwXKZ4_2126_2175_v1",
            "yt_M-_6kuwXKZ4_335_389_v1",
            "yt_M-_6kuwXKZ4_601_651_v1",
            "yt_M-_6kuwXKZ4_908_967_v1",
            "yt_M-_6kuwXKZ4_1484_1542_v1",
            "yt_M-_6kuwXKZ4_2034_2079_v1",
            "yt_M-_6kuwXKZ4_2462_2517_v1",
            "yt_M-_6kuwXKZ4_2685_2736_v1",
            "yt_M-_6kuwXKZ4_2878_2938_v1",
            "yt_M-_6kuwXKZ4_3086_3133_v1",
            "yt_M-_6kuwXKZ4_3918_3976_v1",
            "yt_M-_6kuwXKZ4_4283_4339_v1",
            "yt_eBbnEeqUz9s_237_295_v1",
            "yt_eBbnEeqUz9s_2353_2412_v1",
        ],
        "epilogue": [
            ("Epilogo 1/18 — Chi è Salvo Riina", "Presenta Salvo Riina come figlio di Totò Riina e autore dell'intervista usata nel video. Non attribuirgli ruoli o reati non documentati. Scrivi circa 220 parole."),
            ("Epilogo 2/18 — La data dell'intervista", "Spiega che l'intervista è del settembre 2025 e precede la morte di De Gennaro del novembre 2026. Questo è il fatto che rende impossibile una reazione registrata. Scrivi circa 220 parole."),
            ("Epilogo 3/18 — Il titolo e la responsabilità editoriale", "Chiarisci che il titolo 'reagisce' è una formula editoriale e non descrive un contenuto disponibile. Spiega come il video usa le dichiarazioni precedenti. Scrivi circa 220 parole."),
            ("Epilogo 4/18 — L'arresto del padre", "Ricostruisci il racconto di Salvo Riina sul 15 gennaio 1993 e sulla sala giochi. Attribuisci il racconto a lui. Scrivi circa 220 parole."),
            ("Epilogo 5/18 — La madre Ninetta Bagarella", "Esponi il ritratto che Salvo Riina fa della madre. Distingui il racconto familiare dal giudizio storico. Scrivi circa 220 parole."),
            ("Epilogo 6/18 — La teoria sui boss scomodi", "Spiega la tesi di Salvo Riina secondo cui i capi visibili vengono arrestati quando diventano scomodi. È una sua opinione. Scrivi circa 220 parole."),
            ("Epilogo 7/18 — Corleone e Il Padrino", "Riassumi il legame che Salvo Riina propone tra la mafia rurale di Corleone e Il Padrino. Non presentarlo come ricostruzione storica accertata. Scrivi circa 220 parole."),
            ("Epilogo 8/18 — Il giudizio su Falcone e Borsellino", "Esponi la stima professionale che Salvo Riina dichiara per Falcone e Borsellino. Attribuisci la posizione. Scrivi circa 220 parole."),
            ("Epilogo 9/18 — I mandanti esterni", "Riassumi la tesi di Salvo Riina sui mandanti esterni e sull'inchiesta di Falcone sul riciclaggio. Distingui tesi e fatti. Scrivi circa 220 parole."),
            ("Epilogo 10/18 — I colletti bianchi", "Spiega la tesi sulla 'consegna' della mafia militare per proteggere affari occulti. È una lettura di parte. Scrivi circa 220 parole."),
            ("Epilogo 11/18 — La critica all'antimafia", "Esponi la critica di Salvo Riina all'antimafia contemporanea. Non trasformarla in una descrizione neutrale del movimento antimafia. Scrivi circa 220 parole."),
            ("Epilogo 12/18 — Il delitto Di Matteo", "Riassumi la posizione di Salvo Riina sull'omicidio Di Matteo e sul Rapido 904, ricordando che si tratta di una difesa del padre. Scrivi circa 220 parole."),
            ("Epilogo 13/18 — Mutolo e la cella di Riina", "Descrivi il racconto di Gaspare Mutolo sull'ingresso nella cella di Riina all'Ucciardone. Attribuisci il racconto. Scrivi circa 220 parole."),
            ("Epilogo 14/18 — Il rito di affiliazione", "Spiega il rito di affiliazione raccontato da Mutolo e la gerarchia che descrive. Non aggiungere dettagli non presenti. Scrivi circa 220 parole."),
            ("Epilogo 15/18 — Il Papello e il 41-bis", "Riassumi la spiegazione di Mutolo sul Papello, il 41-bis e le stragi del 1993. Distingui la sua testimonianza dalle sentenze. Scrivi circa 220 parole."),
            ("Epilogo 16/18 — Il passaggio a Forza Italia", "Esponi la tesi di Mutolo sul nuovo referente politico dei clan dopo la fine della DC. Attribuiscila a lui. Scrivi circa 220 parole."),
            ("Epilogo 17/18 — Ciò che resta non verificato", "Indica quali affermazioni restano opinioni o testimonianze non riscontrate. Non colmare le lacune. Scrivi circa 220 parole."),
            ("Epilogo 18/18 — Conclusione", "Chiudi spiegando perché il silenzio pubblico di Salvo Riina sulla morte di De Gennaro è un fatto da registrare, senza inventare una reazione. Scrivi circa 220 parole."),
        ],
    },
]


def meta(clip_id: str) -> dict:
    try:
        return META[clip_id]
    except KeyError as exc:  # fail closed: an unverified clip must not enter a payload
        raise SystemExit(f"clip {clip_id} missing from clip-meta.json") from exc


def clip_segment(clip_id: str, index: int) -> dict:
    topic = meta(clip_id)["summary"] or meta(clip_id)["title"]
    return {
        "id": f"clip-originale-{index:02d}",
        "kind": "clip",
        "topic": topic,
        "clip_ids": [clip_id],
        "target_words": 0,
        "no_voiceover": True,
    }


def bridge_segment(video: dict, clip_id: str, index: int) -> dict:
    topic = meta(clip_id)["summary"] or meta(clip_id)["title"]
    return {
        "id": f"contesto-{index:02d}",
        "kind": "narration",
        "topic": topic,
        "source_text": BRIDGE_SOURCE,
        "clip_ids": [clip_id],
        "target_words": video.get("bridge_words", 25),
        "min_words": 20,
        "max_words": 35,
    }


def epilogue_segments(video: dict) -> list[dict]:
    target, minimum, maximum = video["epilogue_words"]
    out = []
    for index, (topic, instruction) in enumerate(video["epilogue"], start=1):
        out.append(
            {
                "id": f"epilogo-finale-{index:02d}",
                "kind": "outro",
                "topic": topic,
                "source_text": instruction,
                "target_words": target,
                "min_words": minimum,
                "max_words": maximum,
            }
        )
    return out


def build_payload(video: dict) -> dict:
    segments: list[dict] = []
    for index, clip_id in enumerate(video["clips"], start=1):
        segments.append(clip_segment(clip_id, index))
        segments.append(bridge_segment(video, clip_id, index))
    segments.extend(epilogue_segments(video))

    if len(segments) != 50:
        raise SystemExit(f"{video['key']}: {len(segments)} segments, want 50")

    intro_out_ms = min(
        9000, min(int(meta(c)["duration_ms"]) for c in video["intro"]) - 500
    )
    outro_out_ms = min(
        12000, int(meta(video["outro"])["duration_ms"]) - 500
    )

    item = {
        "id": video["id"],
        "project": video["project"],
        "title": video["title"],
        "language": "it",
        "model": "gemma4:e4b",
        "tone": "documentaristico, diretto, vivido e verificabile",
        "style": video["style"],
        "intro": {
            "clip_ids": video["intro"],
            "title": video["intro_title"],
            "playback": {
                "audio_mode": "original_clip",
                "source_in_ms": 0,
                "source_out_ms": intro_out_ms,
            },
        },
        "overlay_background": {"kind": "color", "color": [0, 0, 0, 1]},
        "source": {
            "type": "clips",
            "topic": video["title"],
            "source_text": video["brief"],
            "clip_ids": video["clips"],
            "num_clips": len(video["clips"]),
            "ordering_strategy": "input_order",
            "grounding_policy": "clips_primary",
            "fallback_policy": "strict",
        },
        "script_params": {
            "target_words": video["target_words"],
            "min_words": video["min_words"],
            "segments": segments,
        },
        "audio": AUDIO,
        "output": {
            "languages": ["it"],
            "tts_rate": "0.95x",
            "save_to_db": True,
            "generate_timeline": True,
            "generate_metadata": True,
            "extract_entities": "disabled",
            "voiceover_enabled": "enabled",
            "voiceover_group": "Velox Max",
            "voiceover_folder_id": PHONE,
            "render": {
                **COMMON_RENDER,
                "drive_subfolder_name": video["drive_subfolder"],
            },
        },
        "media_plan": MEDIA_PLAN,
        "overlay_categories": OVERLAY_CATEGORIES,
        "outro": {
            "clip_ids": [video["outro"]],
            "title": video["outro_title"],
            "playback": {
                "audio_mode": "silence",
                "source_in_ms": 0,
                "source_out_ms": outro_out_ms,
            },
        },
    }
    return {
        "version": 3,
        "preset": "custom",
        "correlation_id": f"{video['id']}-trilogy",
        "force_refresh": False,
        "final_job": True,
        "items": [item],
    }


def estimate_seconds(video: dict) -> dict:
    clip_s = sum(int(meta(c)["duration_ms"]) / 1000 for c in video["clips"])
    bridge_s = len(video["clips"]) * 10  # 25 words at ~150 wpm
    target, _, _ = video["epilogue_words"]
    epilogue_s = len(video["epilogue"]) * target / 150 * 60
    intro_s = 5 * min(9000, min(int(meta(c)["duration_ms"]) for c in video["intro"]) - 500) / 1000
    total = clip_s + bridge_s + epilogue_s + intro_s + 12
    return {
        "clip_seconds": round(clip_s),
        "bridge_seconds": round(bridge_s),
        "epilogue_seconds": round(epilogue_s),
        "intro_seconds": round(intro_s),
        "total_minutes_estimate": round(total / 60, 1),
    }


def overlap(a: dict, b: dict) -> dict:
    sa, sb = set(a["clips"]), set(b["clips"])
    shared = sorted(sa & sb)
    return {
        "shared": shared,
        "count": len(shared),
        "pct_of_smaller": round(100 * len(shared) / min(len(sa), len(sb)), 1),
    }


def main() -> None:
    manifest = {"generated": "2026-12-04", "segment_cap": 50, "videos": []}
    payloads = {}
    for video in VIDEOS:
        payload = build_payload(video)
        path = HERE / f"{video['key']}-{video['id']}.generate.json"
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        payloads[video["key"]] = payload
        manifest["videos"].append(
            {
                "key": video["key"],
                "id": video["id"],
                "title": video["title"],
                "payload": path.name,
                "segments": len(payload["items"][0]["script_params"]["segments"]),
                "clips": len(video["clips"]),
                "intro_clips": len(video["intro"]),
                "epilogue_parts": len(video["epilogue"]),
                "epilogue_words_per_part": video["epilogue_words"][0],
                "estimate": estimate_seconds(video),
            }
        )
    manifest["overlap"] = {
        "v1_v2": overlap(VIDEOS[0], VIDEOS[1]),
        "v1_v3": overlap(VIDEOS[0], VIDEOS[2]),
        "v2_v3": overlap(VIDEOS[1], VIDEOS[2]),
    }
    (HERE / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n"
    )
    print(json.dumps(manifest, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
