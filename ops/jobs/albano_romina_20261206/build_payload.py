#!/usr/bin/env python3
"""Build the Al Bano / Romina Power long story payload.

Structure requested on 2026-12-06:
  * 5-9 clip intro with burned subtitles (fixed section, original clip audio);
  * 5 narration scenes of 200-500 words each;
  * 1 full closing epilogue scene;
  * stock visuals for every narrated scene taken from the whole Al Bano stock
    Drive folder (registered as a clip folder on 2026-12-04);
  * up to 15 overlays per scene.

The five body scenes reuse the narration already generated and certified for
this subject (job job_1796407248770154433_50d9bded, script_id 13), trimmed to
the 500-word ceiling at a sentence boundary. `source_text_verbatim` keeps the
text byte-identical to this file, so the word budget is deterministic instead
of depending on the local model's undershoot.

Usage: python3 ops/jobs/albano_romina_20261206/build_payload.py
"""

from __future__ import annotations

import json
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parents[3]
STORY_JOB = ROOT / "ops/jobs/albano_romina_power_20261204/story-job-full.json"
OUT = pathlib.Path(__file__).resolve().parent / "albano-romina-20261206-5scene-epilogo.generate.json"

STOCK_FOLDER_ID = "19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2"  # Stock/Saggezza/Albano E Romina
STOCK_FOLDER_LINK = "https://drive.google.com/drive/folders/" + STOCK_FOLDER_ID
INTRO_CLIP_IDS = [
    "1MgBtQhIcws5dz88DoCpAJztAiKxEzFUN",  # Belve: la risposta all'intervista di Romina
    "10wcnEocuMZLhH5H_h6ZQRbVe8E5ar6I0",  # La volta buona: "un pugno nell'anima"
    "1z9kvesOsVCAKDuqJ6HFyeTZSu7K9B0_m",  # La volta buona: non parlo più con Romina
    "1rFBJwdESremCYyks_jjlNvFuAJLqpBga",  # Verissimo/La volta buona: Cristel Carrisi
    "1T7aSDrWLG7BKYhobe7EZfBDIup0jH7Cl",  # Domenica In: il ricordo di Ylenia
]
# The fixed playback policy applies ONE source window to every intro clip, and
# the run fails closed when it exceeds a clip's own length. The shortest of the
# five hooks (Ylenia, clip 1T7aSDrWLG7BKYhobe7EZfBDIup0jH7Cl) is 6.486 s, so
# the window is 6 s: the first attempt asked for 9 s and died in
# COMPILING_AUDIO with "source window [0,9000]ms exceeds original audio duration
# 6486ms". The assets' durations are in the preflight report; this constant must
# stay below the shortest one.
INTRO_WINDOW_MS = 6000

TOPIC_BY_SCENE = {
    "scene-1-incontro": "L'incontro sul set di Nel sole, il matrimonio a Cellino San Marco e la nascita della Libra.",
    "scene-2-duo": "Il duo: Dialogo (Atto 1), l'Eurovision 1976, Tokyo 1980 e Sharazan.",
    "scene-3-sanremo": "Felicità a Sanremo 1982, la vittoria con Ci sarà nel 1984 e gli anni d'oro.",
    "scene-4-crepa": "La scomparsa di Ylenia, la chiusura del duo nel 1995 e la separazione.",
    "scene-5-ritorno": "Il divorzio del 2012, la reunion di Mosca 2013 e l'eredità musicale.",
}

EPILOGUE_ID = "epilogo-finale"
EPILOGUE_TOPIC = "Epilogo — che cosa resta di una storia cantata da tre generazioni."
EPILOGUE = (
    "Chi arriva oggi a questa storia trova prima di tutto dei numeri: secondo le stime "
    "la discografia di Al Bano e Romina Power supera i centocinquanta milioni di dischi "
    "venduti, distribuiti in oltre venti album, a cui si aggiungono sette film girati tra "
    "il 1967 e il 1984. Sono cifre che descrivono un fenomeno popolare, non soltanto una "
    "carriera musicale. Ma il punto non è il conteggio. Il punto è che quelle canzoni "
    "continuano a essere cantate: Felicità, Ci sarà, Sharazan, Nostalgia canaglia, Nel "
    "sole, Per tutta la vita. Brani nati in studi di registrazione e su palchi di festival "
    "italiani, e diventati in Unione Sovietica come in America Latina il modo in cui "
    "milioni di persone hanno imparato a riconoscere la musica italiana. "
    "La vicenda umana, però, non ha lo stesso finale luminoso. Tra il 31 dicembre 1993 e "
    "il 1 gennaio 1994 Ylenia Carrisi, ventitré anni, scompare a New Orleans e il caso "
    "resta irrisolto. La famiglia non ha mai smesso di cercarla, e i genitori hanno "
    "affrontato quel dolore in due modi diversi: Al Bano ne ha parlato pubblicamente, "
    "Romina ha scelto la dimensione privata. Non è una contraddizione da giudicare, è il "
    "modo in cui due persone provano a sopravvivere alla stessa assenza. "
    "Nel 1995 la collaborazione artistica si chiude. L'ultima esibizione insieme è al "
    "Maracanã di Rio de Janeiro, davanti a Papa Giovanni Paolo II: un palcoscenico enorme "
    "per un commiato che nessuno, in quel momento, sapeva di stare guardando. Tra il 1998 "
    "e il 1999 arriva la separazione legale, dopo ventinove anni di matrimonio; il divorzio "
    "viene pronunciato nel 2012. Da quel momento le due vite prendono strade autonome: "
    "Al Bano resta tra Sanremo, il teatro e la televisione, Romina conduce Per tutta la "
    "vita accanto a Fabrizio Frizzi e si dedica alla pittura. "
    "Poi, nel 2013, per i settant'anni di Al Bano, lui e Romina tornano a cantare insieme a "
    "Mosca, alla Crocus Hall. È la prima esibizione comune dopo circa quindici anni, e da "
    "lì ripartono tournée, programmi televisivi e ospitate. Non è una riconciliazione: sono "
    "due artisti che hanno condiviso una parte enorme della propria esistenza e che "
    "ritrovano un linguaggio comune soltanto sotto le luci del palco. "
    "Oggi Al Bano vive a Cellino San Marco, tra la tenuta e l'azienda agricola; Romina "
    "divide la vita tra gli Stati Uniti e la Puglia, tra la pittura, l'apicoltura e la "
    "memoria della figlia. Restano le canzoni, cantate da generazioni diverse, e resta una "
    "domanda che nessun documento chiude: che cosa significa, per due persone che si sono "
    "conosciute su un set nel 1967, ritrovarsi sul palco quasi cinquant'anni dopo aver "
    "smesso di essere marito e moglie. La risposta non è una dichiarazione. È il pubblico "
    "che continua a chiedere quelle canzoni, e loro che continuano a cantarle."
)


def sentences(text: str) -> list[str]:
    return [part for part in re.split(r"(?<=[.!?])\s+", text.strip()) if part]


def trim_to(text: str, limit: int) -> str:
    """Drop trailing sentences until the text fits the word ceiling."""
    parts = sentences(text)
    while parts and len(" ".join(parts).split()) > limit:
        parts.pop()
    return " ".join(parts)


def main() -> None:
    full = json.loads(STORY_JOB.read_text())
    segments = full["result"]["result"]["segments"]

    narration = []
    for segment in segments:
        scene_id = segment["segment_id"]
        text = trim_to(segment["text"], 500)
        narration.append(
            {
                "id": scene_id,
                "kind": "narration",
                "topic": TOPIC_BY_SCENE[scene_id],
                "source_text": text,
                "target_words": len(text.split()),
                "stock_folder_id": STOCK_FOLDER_ID,
                "stock_folder_link": STOCK_FOLDER_LINK,
            }
        )

    total_words = sum(item["target_words"] for item in narration)
    epilogue_words = len(EPILOGUE.split())
    narration.append(
        {
            "id": EPILOGUE_ID,
            "kind": "narration",
            "topic": EPILOGUE_TOPIC,
            "source_text": EPILOGUE,
            "target_words": epilogue_words,
            "stock_folder_id": STOCK_FOLDER_ID,
            "stock_folder_link": STOCK_FOLDER_LINK,
        }
    )
    total_words += epilogue_words

    payload = {
        "version": 3,
        "preset": "custom",
        "correlation_id": "albano-romina-20261206-5scene-epilogo",
        "force_refresh": True,
        "final_job": True,
        "items": [
            {
                "id": "albano-romina-20261206",
                "project": "produzioni-20261206",
                "title": "Al Bano e Romina Power — la storia che nessuno ha mai smesso di cantare",
                "language": "it",
                "media_mode": "stock_only",
                "model": "gemma4:e4b",
                "tone": "documentario musicale, caldo, umano e rigorosamente fattuale",
                "style": (
                    "Apri con cinque estratti d'archivio con audio originale. Prosegui con cinque "
                    "scene cronologiche in italiano, ognuna tra 200 e 500 parole, mai sopra le 500, "
                    "e chiudi con un epilogo autonomo completo. Usa soltanto i fatti del source_text "
                    "di ogni scena: nessun nome, data, luogo, cifra o citazione inventati. Non "
                    "descrivere le clip di repertorio. Tratta la scomparsa di Ylenia con sobrietà "
                    "assoluta: solo i fatti, nessuna ipotesi."
                ),
                "source": {
                    "type": "text",
                    "topic": (
                        "La storia artistica e umana di Al Bano e Romina Power: dall'incontro sul "
                        "set di Nel sole alla reunion di Mosca del 2013"
                    ),
                    "source_text": (
                        "Cinque scene cronologiche sulla storia di Al Bano e Romina Power e un "
                        "epilogo: gli inizi e l'incontro, il duo e il successo internazionale, "
                        "Felicità e Sanremo, la scomparsa di Ylenia e la fine della collaborazione, "
                        "il ritorno sul palco. Chiusura sull'eredità musicale."
                    ),
                },
                "intro": {
                    "title": "Apertura — cinque voci d'archivio",
                    "clip_ids": INTRO_CLIP_IDS,
                    "playback": {
                        "audio_mode": "original_clip",
                        "source_in_ms": 0,
                        "source_out_ms": INTRO_WINDOW_MS,
                    },
                },
                "script_params": {
                    "source_text_verbatim": True,
                    "target_words": total_words,
                    "min_words": int(total_words * 0.95),
                    "segments": narration,
                },
                "overlay_categories": {
                    "phrases": "enabled",
                    "numbers": "enabled",
                    "quotes": "enabled",
                    "titles": "enabled",
                    "bullets": "enabled",
                    "entities": "enabled",
                    "images": "disabled",
                    "maps": "disabled",
                    "charts": "disabled",
                    "recaps": "disabled",
                    "brand_text": "disabled",
                },
                "overlay_background": {"kind": "color", "color": [0, 0, 0, 1]},
                "max_overlays_per_scene": 15,
                "output": {
                    "languages": ["it"],
                    "tts_rate": "0.95x",
                    "save_to_db": True,
                    "generate_timeline": True,
                    "generate_metadata": True,
                    "extract_entities": "enabled",
                    "voiceover_enabled": "enabled",
                    "voiceover_group": "Velox Max",
                    "voiceover_folder_id": "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A",
                    "stock_enabled": "enabled",
                    "render": {
                        "enabled": True,
                        "drive_folder_id": "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS",
                        "drive_subfolder_name": "albano-romina-20261206",
                        "foreground_scale_percent": 75,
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
                        "grid": {
                            "scope": "foreground",
                            "style": "lines",
                            "color": "#7FA8C8",
                            "spacing_px": 96,
                            "line_width_px": 1,
                            "opacity": 0.08,
                        },
                    },
                },
                "audio": {
                    "mode": "COMBINED_TIMELINE",
                    "voiceover_languages": ["it"],
                    "timing": {
                        "mode": "required",
                        "boundary": "word",
                        "formats": ["json", "srt", "vtt"],
                    },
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
                    "materialization": {
                        "mode": "selected",
                        "upload_to_drive": True,
                        "wait_for_ready": True,
                    },
                    "extraction": {
                        "enabled": True,
                        "include": ["entities"],
                        "max_entities_per_segment": 6,
                        "entity_images": {
                            "enabled": True,
                            "required": False,
                            "entity_types": ["PERSON"],
                            "max_per_entity": 1,
                            "upload_to_drive": True,
                        },
                    },
                    "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
                    "include_trace": True,
                },
            }
        ],
    }

    OUT.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    print(f"wrote {OUT.relative_to(ROOT)}")
    print(f"total narration words: {total_words}")
    for item in narration:
        print(f"  {item['id']}: {item['target_words']} words")
    print(f"intro: {len(INTRO_CLIP_IDS)} clips x {INTRO_WINDOW_MS} ms")


if __name__ == "__main__":
    main()
