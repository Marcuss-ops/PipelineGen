#!/usr/bin/env python3
"""Build the Saviano / Contorno / De Gennaro compilation payload.

Shape: 5 intro excerpts (9 s), 16 archive beats + 16 spoken micro-descriptions
(25 words), 18 epilogue parts (150 words, min 80, max 200), 12 s silent outro.
The 18 epilogue parts are bound to 18 different indexed 4 s clips from the De
Gennaro stock folder. A folder-only stock pool was rejected after the remote
Master picked an unindexed Drive file (ticket 50).

Run: python3 build_saviano.py
"""

from __future__ import annotations

import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
META = json.loads((HERE / "clip-meta.json").read_text())
STOCK_META = json.loads((HERE / "stock-meta.json").read_text())

PHONE = "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A"
DRIVE_ROOT = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
STOCK_FOLDER_ID = "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI"
STOCK_FOLDER_LINK = f"https://drive.google.com/drive/folders/{STOCK_FOLDER_ID}"

TITLE = "Saviano Reagisce ai Nuovi Video di Contorno che Uccide De Gennaro"
PROJECT = "saviano-reagisce-contorno-de-gennaro-20261204"
DRIVE_SUBFOLDER = PROJECT

BRIDGE_SOURCE = (
    "Descrivi in 15-35 parole la clip appena vista, usando soltanto la "
    "trascrizione e le parole effettivamente pronunciate. Scrivi una frase "
    "concreta, varia e aderente all'audio; attribuisci ogni tesi o accusa a "
    "chi la formula e non aggiungere fatti esterni. Lascia parlare la clip."
)

SOURCE_BRIEF = (
    "Compilation documentaria sulle analisi di Roberto Saviano relative a Gianni "
    "De Gennaro, Totuccio Contorno e ai 'nuovi video' del caso. Il materiale "
    "disponibile di Saviano è un approfondimento sul caso De Gennaro: non è una "
    "reazione registrata ai nuovi video di Contorno, e nel catalogo non risulta "
    "una tale reazione. Non esiste alcun video che mostri Contorno uccidere De "
    "Gennaro: i 'nuovi video' richiamati dal titolo sono intercettazioni, verbali, "
    "documenti e servizi giornalistici. De Gennaro è morto il 21 novembre 2026 "
    "nella sua tenuta in Maremma, in circostanze descritte dalle autorità come "
    "suicidio; la Procura di Caltanissetta lo indagava per depistaggio aggravato "
    "in relazione alla strage di via D'Amelio e il GIP aveva respinto la richiesta "
    "di domiciliari. Contorno fu arrestato nel 1989 a San Nicola l'Arena per un "
    "covo armato, non per l'omicidio di De Gennaro. Saviano collega la vicenda a "
    "guerre tra apparati, ricatti, economia mafiosa, distruzione di carte, "
    "Prestipino, Eurolink e al conflitto tra Polizia e ROS; sono tesi "
    "giornalistiche e ricostruzioni attribuite, non sentenze. Il titolo del video "
    "è editoriale e non va presentato come un fatto accertato."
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
            "shadow": {"color": "#000000", "opacity": 0.8, "blur_px": 10, "offset_y": 4},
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

OVERLAY_CATEGORIES = {key: "disabled" for key in (
    "phrases", "images", "numbers", "quotes", "brand_text", "maps",
    "charts", "recaps", "titles", "bullets", "entities",
)}

AUDIO = {
    "mode": "COMBINED_TIMELINE",
    "voiceover_languages": ["it"],
    "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
    "mix_policy": "voiceover_with_ducked_clip",
    "background_music": [{
        "asset_id": "bgm6", "end": "video_end", "loop": True, "gain_db": -30,
        "fade_in_ms": 800, "fade_out_ms": 1200, "duck_under_voiceover": True,
        "duck_gain_db": -34, "duck_attack_ms": 120, "duck_release_ms": 500,
    }],
}

MEDIA_PLAN = {
    "mode": "hybrid",
    "provider_policy": {
        "youtube": "disabled", "internet_images": "disabled",
        "image_generation": "disabled", "artlist": "disabled",
    },
    "cache": {"read": True, "write": True},
    "materialization": {"mode": "selected", "upload_to_drive": True, "wait_for_ready": True},
    "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
    "include_trace": True,
}

INTRO = [
    "yt_xZBdMoRjtKs_23_38_v1", "yt_xZBdMoRjtKs_407_422_v1",
    "yt_xZBdMoRjtKs_690_705_v1", "yt_xZBdMoRjtKs_941_954_v1",
    "yt_xZBdMoRjtKs_1817_1832_v1",
]

CLIPS = [
    "yt_xZBdMoRjtKs_23_74_v1", "yt_xZBdMoRjtKs_104_164_v1",
    "yt_xZBdMoRjtKs_184_243_v1", "yt_xZBdMoRjtKs_407_464_v1",
    "yt_xZBdMoRjtKs_508_560_v1", "yt_xZBdMoRjtKs_560_620_v1",
    "yt_xZBdMoRjtKs_690_750_v1", "yt_xZBdMoRjtKs_941_998_v1",
    "yt_xZBdMoRjtKs_1130_1190_v1", "yt_xZBdMoRjtKs_1467_1523_v1",
    "yt_xZBdMoRjtKs_1645_1705_v1", "yt_xZBdMoRjtKs_1817_1874_v1",
    "7BVZlFKYz3k_main_04_part01", "7BVZlFKYz3k_main_05_part01",
    "yt_pR91fQFxIy8_1301_1424_v1", "yt_3By8Vxp5VXM_1095_1392_v1",
]

OUTRO = "yt_THUUsopcG8Q_3074_3088_v1"
EPILOGUE_WORDS = (150, 80, 200)

EPILOGUE = [
    ("Epilogo 1/18 — Cosa sono davvero i 'nuovi video'", "Chiarisci che non esiste alcun video di Totuccio Contorno che uccide Gianni De Gennaro: i materiali richiamati dal titolo sono atti, intercettazioni, documenti e analisi giornalistiche. Spiega perché il titolo è una formula editoriale. Scrivi circa 150 parole."),
    ("Epilogo 2/18 — Chi è Saviano e che cosa può affermare", "Presenta Roberto Saviano come giornalista e scrittore, non come inquirente o testimone diretto. Le sue ricostruzioni sul caso De Gennaro sono analisi e opinioni, non sentenze. Attribuisci ogni tesi a lui. Scrivi circa 150 parole."),
    ("Epilogo 3/18 — La morte di De Gennaro", "Ricostruisci soltanto ciò che le fonti attestano: De Gennaro è morto il 21 novembre 2026 nella sua tenuta in Maremma, in circostanze descritte dalle autorità come suicidio. Non collocare la morte in ospedale e non inventare dettagli. Scrivi circa 150 parole."),
    ("Epilogo 4/18 — L'inchiesta di Caltanissetta", "Spiega il procedimento di Caltanissetta per depistaggio aggravato in relazione a via D'Amelio. Distingui le accuse della Procura dalle decisioni del GIP e dalle sentenze. Le accuse non sono prove. Scrivi circa 150 parole."),
    ("Epilogo 5/18 — Il ruolo di Contorno", "Chiarisci chi era Salvatore Totuccio Contorno: un pentito ascoltato al maxiprocesso, arrestato nel 1989 a San Nicola l'Arena per un covo armato, non per l'omicidio di De Gennaro. Non attribuirgli un ruolo che le fonti non provano. Scrivi circa 150 parole."),
    ("Epilogo 6/18 — Intercettazioni e documenti, non riprese", "Spiega che i 'nuovi video' sono in realtà intercettazioni ambientali, verbali, documenti e servizi giornalistici. Non sono la registrazione di un omicidio. Questa distinzione è il centro editoriale del video. Scrivi circa 150 parole."),
    ("Epilogo 7/18 — La tesi sul deep state", "Esponi la lettura di Saviano sulle guerre tra apparati, sui ricatti e sul peso dell'economia mafiosa. È una tesi giornalistica, non un accertamento giudiziario. Attribuiscila a lui e non presentarla come fatto. Scrivi circa 150 parole."),
    ("Epilogo 8/18 — La distruzione delle carte", "Riassumi l'ipotesi dei PM secondo cui De Gennaro avrebbe distrutto documenti e condizionato Contorno. Distingui l'ipotesi investigativa da ciò che un giudice ha accertato. Scrivi circa 150 parole."),
    ("Epilogo 9/18 — Il pranzo con Prestipino", "Ricostruisci il pranzo dell'aprile 2025 in cui il magistrato Michele Prestipino avrebbe rivelato a De Gennaro e Gratteri le indagini riservate. Attribuisci la ricostruzione alle fonti e non aggiungere dettagli. Scrivi circa 150 parole."),
    ("Epilogo 10/18 — La faida tra Polizia e ROS", "Spiega il contesto storico del conflitto tra la Polizia di De Gennaro e i Carabinieri del ROS di Mario Mori. È un contesto, non la prova di un complotto. Scrivi circa 150 parole."),
    ("Epilogo 11/18 — Potere, Ponte e conflitti di interesse", "Esponi la tesi di Saviano sulla rete di potere attorno a De Gennaro, dal ruolo in Eurolink per il Ponte sullo Stretto ai rapporti con le istituzioni. Distingui analisi e accuse. Scrivi circa 150 parole."),
    ("Epilogo 12/18 — I giornalisti e la narrazione", "Riassumi la tesi secondo cui De Gennaro avrebbe gestito per decenni i rapporti con i giornalisti orientando le narrazioni. È una ricostruzione attribuita, non una confessione. Scrivi circa 150 parole."),
    ("Epilogo 13/18 — La parabola di De Gennaro", "Ricostruisci la carriera di De Gennaro dal Nucleo Anticrimine alla DIA, alla guida della Polizia e dei servizi, fino al G8 di Genova. Ricorda anche le assoluzioni e le ombre che restano. Scrivi circa 150 parole."),
    ("Epilogo 14/18 — Il vuoto probatorio", "Spiega perché giornalisti, avvocati e lo stesso GIP hanno parlato di un vuoto probatorio: l'inchiesta non dimostra il nesso tra il 1989 e il 1992. Non colmare quel vuoto con ipotesi. Scrivi circa 150 parole."),
    ("Epilogo 15/18 — Il titolo e la responsabilità editoriale", "Chiarisci che 'Saviano reagisce' è una formula editoriale: nel materiale disponibile non risulta una reazione registrata di Saviano ai nuovi video di Contorno. Spiega come il video usa invece la sua analisi del caso. Scrivi circa 150 parole."),
    ("Epilogo 16/18 — 'Contorno che uccide': ciò che il titolo non può dire", "Ripeti con chiarezza che non esiste un video di Contorno mentre uccide De Gennaro e che nessuna fonte lo sostiene. Spiega perché il titolo è provocatorio e perché la narrazione non deve trasformarlo in un fatto. Scrivi circa 150 parole."),
    ("Epilogo 17/18 — Ciò che resta non accertato", "Elenca gli elementi che restano non accertati: la dinamica esatta della morte, eventuali mandanti, i retroscena e il nesso con le stragi. Non riempire le lacune con congetture. Scrivi circa 150 parole."),
    ("Epilogo 18/18 — Conclusione sobria", "Chiudi distinguendo fatti documentati, atti giudiziari, intercettazioni e opinioni giornalistiche. Evita insinuazioni e non lanciare un nuovo gancio. Scrivi circa 150 parole."),
]


def meta(clip_id: str) -> dict:
    try:
        return META[clip_id]
    except KeyError as exc:
        raise SystemExit(f"clip {clip_id} missing from clip-meta.json") from exc


def clip_segment(clip_id: str, index: int) -> dict:
    topic = meta(clip_id)["summary"] or meta(clip_id)["title"]
    return {"id": f"clip-originale-{index:02d}", "kind": "clip", "topic": topic,
            "clip_ids": [clip_id], "target_words": 0, "no_voiceover": True}


def bridge_segment(clip_id: str, index: int) -> dict:
    topic = meta(clip_id)["summary"] or meta(clip_id)["title"]
    return {"id": f"contesto-{index:02d}", "kind": "narration", "topic": topic,
            "source_text": BRIDGE_SOURCE, "clip_ids": [clip_id],
            "target_words": 25, "min_words": 20, "max_words": 35}


def epilogue_segments() -> list[dict]:
    target, minimum, maximum = EPILOGUE_WORDS
    return [{"id": f"epilogo-finale-{index:02d}", "kind": "outro", "topic": topic,
             "source_text": instruction, "target_words": target,
             "min_words": minimum, "max_words": maximum}
            for index, (topic, instruction) in enumerate(EPILOGUE, start=1)]


def stock_bindings() -> list[dict]:
    """One concrete, indexed 4 s clip per epilogue part from the folder.

    A folder-only `stock_pool_slot` made the remote Master shuffle the whole
    Drive folder, where it picked an unindexed archive file and failed in
    PUBLISHING_DOCUMENTS. Concrete asset IDs keep the same folder as the visual
    source and guarantee every part resolves through the catalog.
    """
    if len(STOCK_META) != len(EPILOGUE):
        raise SystemExit(f"stock-meta.json has {len(STOCK_META)} clips, want {len(EPILOGUE)}")
    return [{"index": index, "scene_id": segment["id"],
             "asset_id": stock["asset_id"], "name": stock["name"],
             "source": "drive", "start_ms": 0, "end_ms": int(stock["duration_ms"])}
            for index, (segment, stock) in enumerate(zip(epilogue_segments(), STOCK_META), start=16)]


def build_payload() -> dict:
    segments: list[dict] = []
    for index, clip_id in enumerate(CLIPS, start=1):
        segments.append(clip_segment(clip_id, index))
        segments.append(bridge_segment(clip_id, index))
    segments.extend(epilogue_segments())
    if len(segments) != 50:
        raise SystemExit(f"{len(segments)} segments, want 50")

    intro_out_ms = min(9000, min(int(meta(c)["duration_ms"]) for c in INTRO) - 500)
    outro_out_ms = min(12000, int(meta(OUTRO)["duration_ms"]) - 500)

    item = {
        "id": PROJECT, "project": PROJECT, "title": TITLE, "language": "it",
        "model": "gemma4:e4b", "tone": "documentaristico, diretto, vivido e verificabile",
        "media_mode": "mixed",
        "style": (
            "Niente teaser o gancio narrato in apertura: il video parte direttamente dai "
            "cinque estratti intro con audio originale. Dopo l'intro alterna sempre una "
            "clip integrale con audio originale e, subito dopo, una micro-descrizione "
            "parlata in italiano di 15-35 parole. Ogni descrizione deve essere concreta, "
            "variata e aderente alla trascrizione della clip; attribuisci le tesi a chi le "
            "formula, senza aggiungere fatti. Lascia parlare le persone nelle clip. Non "
            "esiste un video di Contorno che uccide De Gennaro e non risulta una reazione "
            "registrata di Saviano ai 'nuovi video': il titolo è una formula editoriale. "
            "Saviano è un giornalista, non un inquirente; le sue ricostruzioni sono "
            "analisi e opinioni, non sentenze. De Gennaro è morto il 21 novembre 2026 "
            "nella tenuta in Maremma, in circostanze descritte come suicidio. Le accuse "
            "della Procura non sono prove. Dopo le clip inserisci soltanto in chiusura "
            "l'epilogo lungo, in diciotto parti consecutive, orale e senza ripetere la "
            "cronologia."
        ),
        "source": {
            "type": "clips", "topic": TITLE, "source_text": SOURCE_BRIEF,
            "clip_ids": CLIPS, "num_clips": len(CLIPS),
            "ordering_strategy": "input_order", "grounding_policy": "clips_primary",
            "fallback_policy": "strict",
        },
        "intro": {
            "clip_ids": INTRO, "title": "Apertura — Saviano e il caso De Gennaro",
            "playback": {"audio_mode": "original_clip", "source_in_ms": 0, "source_out_ms": intro_out_ms},
        },
        "overlay_background": {"kind": "color", "color": [0, 0, 0, 1]},
        "script_params": {
            "target_words": len(CLIPS) * 25 + len(EPILOGUE) * EPILOGUE_WORDS[0],
            "min_words": 2000, "segments": segments,
        },
        "audio": AUDIO,
        "output": {
            "languages": ["it"], "tts_rate": "0.95x", "save_to_db": True,
            "generate_timeline": True, "generate_metadata": True,
            "extract_entities": "disabled", "voiceover_enabled": "enabled",
            "voiceover_group": "Velox Max", "voiceover_folder_id": PHONE,
            "stock_enabled": "enabled", "stock_bindings": stock_bindings(),
            "render": {**COMMON_RENDER, "drive_subfolder_name": DRIVE_SUBFOLDER},
        },
        "media_plan": MEDIA_PLAN, "overlay_categories": OVERLAY_CATEGORIES,
        "outro": {
            "clip_ids": [OUTRO], "title": "Coda visiva muta — le domande aperte",
            "playback": {"audio_mode": "silence", "source_in_ms": 0, "source_out_ms": outro_out_ms},
        },
    }
    return {"version": 3, "preset": "custom", "correlation_id": f"{PROJECT}-saviano",
            "force_refresh": False, "final_job": True, "items": [item]}


def estimate_seconds() -> dict:
    clip_s = sum(int(meta(c)["duration_ms"]) / 1000 for c in CLIPS)
    bridge_s = len(CLIPS) * 10
    epilogue_s = len(EPILOGUE) * EPILOGUE_WORDS[0] / 150 * 60
    intro_s = 5 * min(9000, min(int(meta(c)["duration_ms"]) for c in INTRO) - 500) / 1000
    total = clip_s + bridge_s + epilogue_s + intro_s + 12
    return {"clip_seconds": round(clip_s), "bridge_seconds": round(bridge_s),
            "epilogue_seconds": round(epilogue_s), "intro_seconds": round(intro_s),
            "total_minutes_estimate": round(total / 60, 1)}


def main() -> None:
    payload = build_payload()
    path = HERE / f"{PROJECT}.generate.json"
    path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    manifest = {
        "generated": "2026-12-04", "segment_cap": 50, "project": PROJECT,
        "title": TITLE, "payload": path.name,
        "segments": len(payload["items"][0]["script_params"]["segments"]),
        "clips": len(CLIPS), "intro_clips": len(INTRO),
        "epilogue_parts": len(EPILOGUE),
        "epilogue_target_words": EPILOGUE_WORDS[0],
        "epilogue_min_words": EPILOGUE_WORDS[1],
        "epilogue_stock_folder_id": STOCK_FOLDER_ID,
        "epilogue_stock_mode": "concrete-indexed-clips",
        "epilogue_stock_bindings": len(payload["items"][0]["output"]["stock_bindings"]),
        "estimate": estimate_seconds(),
    }
    (HERE / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps(manifest, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
