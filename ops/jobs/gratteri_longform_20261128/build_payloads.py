#!/usr/bin/env python3
"""Build three fact-grounded longform Gratteri/De Gennaro script jobs."""
from __future__ import annotations

import json
from pathlib import Path

OUT = Path(__file__).parent
DRIVE_FOLDER = "1oW6xyqgA9Q-vb2K0eucM4bwCiZrwDqFS"
VOICEOVER_FOLDER = "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A"

# Each entry is (clip id, spoken context, editorial grounding notes).
VIDEOS = [
    {
        "id": "esperti-reagiscono",
        "project": "de_gennaro_esperti_reagiscono_20261128",
        "title": "Esperti di mafia reagiscono alle nuove clip sul caso Gianni De Gennaro",
        "summary": "Confronto tra le letture di Attilio Bolzoni, Nicola Gratteri e Roberto Scarpinato sulle clip recenti riguardanti apparati, servizi e indagini di mafia. Le clip non provano da sole responsabilità individuali: distinguere sempre fatti processuali, accuse e interpretazioni degli intervistati.",
        "intro": [
            "yt_Jt2DzyqVTw0_92_107_v1", "yt_Jt2DzyqVTw0_637_651_v1",
            "yt_Jt2DzyqVTw0_1605_1620_v1", "yt_Jt2DzyqVTw0_1925_1940_v1",
            "yt_3uoTS-45gSg_85_100_v1", "yt_6nsjy5zkLds_980_993_v1",
        ],
        "clips": [
            ("yt_Jt2DzyqVTw0_83_143_v1", "Il racconto di Bolzoni sui segreti e sulla lunga carriera di De Gennaro", "Intervista di Attilio Bolzoni: presenta una lettura giornalistica del percorso pubblico di De Gennaro e dei segreti che, secondo Bolzoni, attraversano la storia italiana. Attribuire le valutazioni a Bolzoni; non trasformare la metafora di una tragedia di Stato in prova di omicidio."),
            ("yt_Jt2DzyqVTw0_637_693_v1", "La pista mafia-appalti e la guerra tra apparati", "Bolzoni collega il tema della pista mafia-appalti a conflitti tra apparati. Spiegare che si tratta della ricostruzione dell'intervistato e tenere separati i procedimenti, le ipotesi investigative e i fatti accertati."),
            ("yt_Jt2DzyqVTw0_1528_1584_v1", "Il ROS, Mori e De Donno nel racconto di Bolzoni", "Clip su Mario Mori, Giuseppe De Donno e attività attribuite ai servizi di sicurezza. Ricostruire ruoli e contesto senza aggiungere dialoghi o conclusioni giudiziarie non presenti nelle fonti."),
            ("yt_Jt2DzyqVTw0_1584_1630_v1", "Il confine tra polizia giudiziaria e servizi", "L'intervistato discute i rapporti tra polizia giudiziaria e servizi segreti. Spiegare perché competenze, controlli e tracciabilità contano in un'indagine; non attribuire condotte specifiche a persone senza prove."),
            ("yt_Jt2DzyqVTw0_1653_1704_v1", "I verbali di Cancemi e i sospetti di pressioni dall'alto", "Clip che parla di verbali del collaboratore Salvatore Cancemi e di sospette pressioni. Presentare le pressioni come tema o ipotesi riferita dall'intervistato, non come fatto definitivamente accertato."),
            ("yt_Jt2DzyqVTw0_1920_1977_v1", "Il clan Madonia e i rapporti con apparati dello Stato", "Bolzoni descrive legami tra il clan Madonia, servizi e apparati statali. Attribuire la ricostruzione alla fonte, distinguere i fatti documentati dalle valutazioni e non estenderla a soggetti non citati."),
            ("yt_Jt2DzyqVTw0_2397_2442_v1", "La microspia al Centro Studi Americani", "Clip sulla microspia al Centro Studi Americani vicino alla lapide di Aldo Moro. Attenersi a quanto riferito da Bolzoni; spiegare il rilievo storico-investigativo senza inventare chi la installò o perché."),
            ("yt_6nsjy5zkLds_1034_1085_v1", "Scarpinato e l'indagine di Firenze sulla pista mafia-appalti", "Roberto Scarpinato parla dell'indagine fiorentina su Mario Mori in relazione alla pista mafia-appalti. Presentare il contenuto come posizione e ricostruzione di Scarpinato; non convertire un'indagine o un'accusa in condanna."),
            ("yt_3uoTS-45gSg_1862_1915_v1", "Gratteri sulle comunicazioni criptate e il ritardo dello Stato", "Nicola Gratteri parla di piattaforme criptate usate dalle mafie e del ritardo tecnologico dello Stato. Usare la clip per il quadro generale, senza sostenere che descriva prove specifiche contro De Gennaro."),
            ("yt_WdbdwtO2v0E_143_156_v1", "Gratteri e il rapporto tra mafie e classe dirigente", "Gratteri sostiene che le mafie siano alimentate dalla classe dirigente. Attribuire chiaramente la tesi e trattarla come analisi dell'intervistato, non come verdetto su persone nominate nel caso."),
        ],
        "epilogue": [
            "Epilogo 1: come valutare le fonti, distinguere la cronaca dalle tesi degli intervistati e leggere le clip nel loro contesto.",
            "Epilogo 2: cosa sappiamo degli atti investigativi sul caso Via D'Amelio e quali aspetti restano aperti; non anticipare esiti giudiziari.",
            "Epilogo 3: conclusione sobria sul valore della trasparenza istituzionale, sulla presunzione d'innocenza e sui limiti di ciò che queste clip possono dimostrare.",
        ],
    },
    {
        "id": "gratteri-nuove-clip",
        "project": "gratteri_nuove_clip_de_gennaro_20261128",
        "title": "Gratteri e le nuove clip sul caso De Gennaro: cosa mostrano davvero",
        "summary": "Video di contesto che mette a confronto clip di Gratteri su mafia, politica e apparati con i nuovi estratti giornalistici sul caso De Gennaro. Non affermare che Gratteri mostri filmati inediti di De Gennaro: i job verificati contengono interviste e clip tematiche, non prove video presentate da lui.",
        "intro": [
            "yt_3uoTS-45gSg_3112_3127_v1", "yt_3uoTS-45gSg_3201_3216_v1",
            "yt_3uoTS-45gSg_3219_3232_v1", "yt_3uoTS-45gSg_2243_2258_v1",
            "yt_3uoTS-45gSg_2836_2849_v1", "yt_n1TEpMfGDPw_1401_1415_v1",
        ],
        "clips": [
            ("yt_3uoTS-45gSg_76_105_v1", "Il mutuo soccorso tra mafiosi, istituzioni e politica", "Clip di Gratteri sulla rete di relazioni tra criminalità, istituzioni e politica. Riportare la sua tesi come interpretazione generale e precisare che non identifica da sola responsabilità nel caso De Gennaro."),
            ("yt_3uoTS-45gSg_1862_1915_v1", "Piattaforme criptate e ritardo tecnologico", "Gratteri descrive sistemi criptati usati dalle mafie e un ritardo tecnologico delle forze pubbliche. Non presentare dettagli tecnici o episodi specifici che la clip non documenta."),
            ("yt_3uoTS-45gSg_2816_2873_v1", "Separazione delle carriere e indipendenza del pubblico ministero", "Gratteri espone la sua preoccupazione sugli effetti della separazione delle carriere e sul possibile controllo politico del PM. Trattarla come posizione dell'intervistato e distinguere l'argomento politico dagli effetti normativi accertati."),
            ("yt_3uoTS-45gSg_3109_3162_v1", "Logge deviate e rapporti con le mafie", "Gratteri distingue la massoneria legale dalle logge deviate e parla di possibili alleanze con le mafie. Non generalizzare alla massoneria nel suo complesso."),
            ("yt_3uoTS-45gSg_2236_2290_v1", "Hacker e sicurezza del Ministero della Giustizia", "La clip tratta intrusioni informatiche e falle di sicurezza. Riportare solo ciò che afferma Gratteri, evitando di legare l'episodio a De Gennaro senza un riscontro diretto."),
            ("yt_3uoTS-45gSg_3172_3232_v1", "Doppia affiliazione e potere", "Gratteri parla del santista della 'ndrangheta e della doppia affiliazione. Contestualizzare il tema con cautela, senza attribuire appartenenze a persone non nominate."),
            ("yt_n1TEpMfGDPw_1393_1430_v1", "La zona grigia e il manovratore", "Gratteri formula una critica alle riforme e alla protezione della cosiddetta zona grigia. Evidenziare che è la sua lettura politica e non una prova giudiziaria relativa al caso specifico."),
            ("yt_n1TEpMfGDPw_2882_2920_v1", "Pubblica amministrazione e centri di potere", "Gratteri parla di centri di potere e di parti della pubblica amministrazione in vendita. Mantenere il passaggio attribuito e non nominare funzionari non citati nella clip."),
            ("yt_Jt2DzyqVTw0_637_693_v1", "La pista mafia-appalti nel racconto di Attilio Bolzoni", "Questo estratto è di Bolzoni, non di Gratteri. Usarlo per spiegare perché il caso è tornato al centro del dibattito, distinguendo la ricostruzione giornalistica dalle conclusioni giudiziarie."),
            ("yt_Jt2DzyqVTw0_1528_1584_v1", "Mori, De Donno e i servizi: cosa dice la clip", "Questo estratto appartiene all'intervista di Bolzoni. Descrivere i soggetti e i ruoli come li presenta la fonte, senza farlo passare per un video inedito mostrato da Gratteri."),
        ],
        "epilogue": [
            "Epilogo 1: ricapitolare cosa mostrano realmente le clip: opinioni di Gratteri su fenomeni generali e ricostruzioni di Bolzoni sul caso.",
            "Epilogo 2: spiegare la differenza tra una clip d'intervista, un documento investigativo e una prova sottoposta al contraddittorio.",
            "Epilogo 3: chiudere con le domande ancora aperte nel dibattito pubblico, senza anticipare colpe o attribuire a Gratteri filmati che non ha mostrato.",
        ],
    },
    {
        "id": "morte-fatti",
        "project": "gianni_de_gennaro_morte_fatti_20261128",
        "title": "Gianni De Gennaro: autopsia e indagini, cosa sappiamo davvero",
        "summary": "Ricostruzione documentaristica della morte di Gianni De Gennaro e delle indagini collegate a Via D'Amelio. Il titolo virale proposto dall'utente attribuiva a Gratteri e Saviano la rivelazione di un assassino: non ci sono clip di Saviano nei job verificati e le fonti del 28 novembre riferiscono che l'autopsia ha confermato il suicidio, mentre resta un'indagine per istigazione al suicidio. Non affermare un omicidio né indicare un colpevole.",
        "intro": [
            "yt_Jt2DzyqVTw0_92_107_v1", "yt_Jt2DzyqVTw0_2421_2436_v1",
            "yt_6nsjy5zkLds_980_993_v1", "yt_3uoTS-45gSg_85_100_v1",
            "yt_Jt2DzyqVTw0_316_331_v1", "yt_WdbdwtO2v0E_143_156_v1",
        ],
        "clips": [
            ("yt_Jt2DzyqVTw0_83_143_v1", "Bolzoni: De Gennaro e i segreti d'Italia", "Attilio Bolzoni definisce la vicenda una tragedia di Stato e parla dei segreti accumulati nella carriera di De Gennaro. Attribuire questa formula a Bolzoni: non significa che sia stato ucciso."),
            ("yt_Jt2DzyqVTw0_300_353_v1", "Il furto del borsone e i documenti ritrovati", "L'estratto di Bolzoni riferisce di un furto e di documenti ritrovati dopo perquisizioni. Non aggiungere responsabili, contenuti o collegamenti che la clip non dimostra."),
            ("yt_Jt2DzyqVTw0_637_693_v1", "La pista mafia-appalti", "Clip di Bolzoni sulla pista mafia-appalti e sul conflitto tra apparati. Separare questo filone dalla causa medico-legale della morte di De Gennaro."),
            ("yt_Jt2DzyqVTw0_1528_1584_v1", "Mori, De Donno e i servizi", "Bolzoni discute ruoli e rapporti istituzionali. È materiale di contesto per l'inchiesta di Via D'Amelio, non una prova di omicidio di De Gennaro."),
            ("yt_Jt2DzyqVTw0_1584_1630_v1", "Il rapporto tra polizia giudiziaria e servizi segreti", "Descrivere il tema dei confini di competenza e dei controlli come argomento dell'intervista, evitando speculazioni sulla morte."),
            ("yt_Jt2DzyqVTw0_1653_1704_v1", "I verbali di Cancemi e le presunte pressioni", "La clip richiama i verbali di Salvatore Cancemi e sospetti di pressioni. Usare formule di attribuzione e non presentare ipotesi come accertamenti definitivi."),
            ("yt_Jt2DzyqVTw0_1920_1977_v1", "Il clan Madonia e gli apparati", "Bolzoni parla di rapporti tra il clan Madonia e apparati dello Stato. Tenere il tema nel contesto storico-investigativo, senza inferire un nesso con la morte di De Gennaro."),
            ("yt_Jt2DzyqVTw0_2397_2442_v1", "La microspia vicino alla lapide di Aldo Moro", "Clip di Bolzoni sulla microspia al Centro Studi Americani. La vicinanza geografica alla lapide è parte del racconto dell'intervistato, non prova di un piano omicidiario."),
            ("yt_6nsjy5zkLds_1034_1085_v1", "Scarpinato e l'indagine fiorentina", "Scarpinato parla dell'indagine su Mario Mori e della pista mafia-appalti. Attribuire le accuse alla procura e la lettura a Scarpinato; ricordare che un'indagine non è una condanna."),
            ("yt_6nsjy5zkLds_723_782_v1", "Il caso Paragon e lo spionaggio dei giornalisti", "Scarpinato discute il presunto spionaggio abusivo con il trojan Paragon. È un altro tema investigativo: non collegarlo alla morte di De Gennaro senza prove."),
        ],
        "epilogue": [
            "Epilogo 1: aggiornamento al 28 novembre 2026. Le cronache riferiscono che l'autopsia a Careggi ha confermato il suicidio e non ha rilevato lesioni attribuibili a terzi. Non descrivere De Gennaro come vittima di omicidio.",
            "Epilogo 2: la Procura di Grosseto indaga per istigazione al suicidio e deve ancora esaminare lettere, pistola, hard disk e testimonianze. Un'indagine aperta non identifica automaticamente una persona responsabile.",
            "Epilogo 3: l'inchiesta di Caltanissetta riguarda presunti depistaggi sulla strage di Via D'Amelio; la richiesta di arresto per De Gennaro era stata respinta dal gip. Tenere separate le contestazioni, la morte e le responsabilità ancora da accertare. Conclusione rispettosa per la famiglia, senza speculare sulle motivazioni personali.",
        ],
    },
]


def make_payload(video: dict) -> dict:
    intro_ids = video["intro"]
    body = video["clips"]
    all_clip_ids = list(dict.fromkeys([clip[0] for clip in body]))
    segments = []
    for idx, (clip_id, topic, notes) in enumerate(body, 1):
        segments.append({
            "id": f"contesto-{idx:02d}", "kind": "narration", "topic": topic,
            "source_text": (
                f"{notes} Scrivi un commento documentaristico originale in italiano di circa 290 parole. "
                "Deve introdurre e contestualizzare la clip che segue, con attribuzioni esplicite e passaggi chiari. "
                "Non inventare fatti, dialoghi, intenzioni o prove; separa accuse, opinioni e fatti verificati. "
                "Concludi annunciando in modo naturale l'estratto, poi lascia spazio alla clip originale."
            ),
            "clip_ids": [clip_id],
            "target_words": 290, "min_words": 250, "max_words": 370,
        })
        segments.append({
            "id": f"clip-originale-{idx:02d}", "kind": "clip", "topic": topic,
            "clip_ids": [clip_id], "target_words": 0, "no_voiceover": True,
        })
    for idx, notes in enumerate(video["epilogue"], 1):
        segments.append({
            "id": f"epilogo-finale-{idx}", "kind": "outro",
            "topic": f"Epilogo conclusivo, parte {idx} di 3",
            "source_text": (
                f"{notes} Scrivi in italiano circa 433 parole di epilogo, con tono rispettoso, "
                "preciso e non sensazionalistico. Mantieni la distinzione tra fatto, accusa e ipotesi. "
                "Non ripetere le scene precedenti e non formulare accuse non documentate."
            ),
            "target_words": 433, "min_words": 350, "max_words": 500,
        })

    return {
        "version": 3,
        "preset": "custom",
        "correlation_id": f"{video['project']}-r1",
        "force_refresh": True,
        "items": [{
            "id": video["id"],
            "project": video["project"],
            "title": video["title"],
            "language": "it",
            "model": "gemma4:e4b",
            "tone": "documentaristico, narrativo, sobrio e coinvolgente",
            "style": (
                "Italiano naturale per un video longform. Struttura ogni segmento di contesto come un discorso "
                "originale sulla clip successiva; subito dopo il discorso mostra la clip integrale con audio originale. "
                "L'apertura contiene esattamente sei clip brevi senza parlato; la chiusura è un epilogo di circa dieci minuti. "
                "Non inventare testimonianze, moventi, prove o collegamenti. Attribuisci ogni opinione alla persona che la esprime. "
                "Quando parli di indagini usa 'secondo gli inquirenti' o 'secondo l'intervistato'; non trasformare le accuse in condanne. "
                "Le fonti editoriali di riferimento sono gli estratti indicizzati e, per i fatti sulla morte aggiornati al 28-11-2026, "
                "le cronache di ANSA e TG La7. Evita titoli o frasi che affermino un omicidio non confermato."
            ),
            "intro": {
                "clip_ids": intro_ids,
                "title": "Apertura — sei clip sul caso De Gennaro",
                "display_text": "Le nuove clip, le domande e i fatti verificati",
                "playback": {"audio_mode": "original_clip"},
            },
            "overlay_background": {
                "kind": "color",
                "color": [0, 0, 0, 1],
            },
            "source": {
                "type": "clips",
                "topic": video["title"],
                "source_text": video["summary"],
                "clip_ids": all_clip_ids,
                "num_clips": len(all_clip_ids),
                "ordering_strategy": "input_order",
                "grounding_policy": "clips_primary",
                "fallback_policy": "strict",
            },
            "script_params": {
                "target_words": 4199,
                "min_words": 3550,
                "segment_words": 290,
                "concurrency": 1,
                "segments": segments,
            },
            "audio": {
                "mode": "COMBINED_TIMELINE",
                "voiceover_languages": ["it"],
                "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
                "mix_policy": "voiceover_with_ducked_clip",
                "background_music": [{
                    "asset_id": "bgm6", "end": "video_end", "loop": True,
                    "gain_db": -30, "fade_in_ms": 800, "fade_out_ms": 1200,
                    "duck_under_voiceover": True, "duck_gain_db": -34,
                    "duck_attack_ms": 120, "duck_release_ms": 500,
                }],
            },
            "output": {
                "languages": ["it"],
                "save_to_db": True,
                "generate_timeline": True,
                "generate_metadata": True,
                "extract_entities": "disabled",
                "voiceover_enabled": "enabled",
                "voiceover_group": "Velox Max",
                "voiceover_folder_id": VOICEOVER_FOLDER,
                "render": {
                    "enabled": True,
                    "drive_folder_id": DRIVE_FOLDER,
                    "drive_subfolder_name": video["project"],
                    "render_concurrency": 1,
                    "background": {"mode": "none"},
                    "subtitles": {"enabled": True, "mode": "burn", "style_id": "subs-young"},
                    "effects": [{"type": "scanlines", "amount": 0.12, "wavelength": 0.025}],
                },
            },
            "media_plan": {
                "mode": "hybrid",
                "provider_policy": {
                    "youtube": "disabled", "internet_images": "disabled",
                    "image_generation": "disabled", "artlist": "disabled",
                },
                "cache": {"read": True, "write": True},
                "materialization": {"mode": "selected", "upload_to_drive": True, "wait_for_ready": True},
                "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
                "include_trace": True,
            },
        }],
    }


for video in VIDEOS:
    path = OUT / f"{video['id']}.generate.json"
    path.write_text(json.dumps(make_payload(video), ensure_ascii=False, indent=2) + "\n")
    print(path.name)
