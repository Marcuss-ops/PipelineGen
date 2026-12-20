#!/usr/bin/env python3
"""Build a sharp, high-tension, zero-offtopic Garlasco episode focused on Avv. Giada Bocellari."""
import json
import re
from pathlib import Path

POOL_PATH = Path("/home/pierone/.gemini/antigravity-cli/brain/a6b18a95-c47b-4cbd-9bcf-127d893eab33/scratch/garlasco_strict_clean.json")
OUT_DIR = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/garlasco_bocellari_20261219")
OUT_PATH = OUT_DIR / "garlasco-bocellari-revisione-stasi.generate.json"

DRIVE_OUT_FOLDER = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
EPILOGO_STOCK_FOLDER = "1-dCccX7QOvaAl8Pk-CJgxfLxMSMk6WEw"
EPILOGO_STOCK_LINK = f"https://drive.google.com/drive/folders/{EPILOGO_STOCK_FOLDER}"

BAD_RE = re.compile(
    r"\b(corona|fabrizio|falsissimo|ben|thiag|sara|signorini|fedez|salvini|meloni|"
    r"erba|yara|gambirasio|parma|elezioni|vannacci|bossetti|cucchi|regeni|"
    r"meredith|knox|olindo|rosa|parolisi|ragusa|toti|berlusconi|renzi|calenda|elodie|"
    r"lucarelli|gossip|tiktok|instagram)\b",
    re.I,
)

# Punchy, varied lead-ins — zero robotic boilerplate, zero passive tone.
LEAD_TEMPLATES = [
    "Ascolta bene questo passaggio: {topic}. Qui non si parla di opinioni da salotto, ma di atti che pesano su una condanna definitiva.",
    "Fermati un secondo su questa frase: {topic}. È esattamente qui che il racconto ufficiale comincia a scricchiolare.",
    "Mettiamo i fatti sul tavolo. {topic}. Quando riascolti queste parole oggi, alla luce dei nuovi fascicoli, cambia tutto.",
    "Entriamo dritto nel nodo: {topic}. Chi continua a liquidare il caso come chiuso deve rispondere prima a questo.",
    "Occhio al dettaglio che sta per uscire: {topic}. Ogni parola qui sposta il baricentro della partita tra Pavia e Brescia.",
    "Senti come si alza la tensione su questo punto: {topic}. Non è una polemica sterile, è il cuore tecnico della revisione.",
    "Qui il confronto si fa frontale: {topic}. Due versioni incompatibili sullo stesso fascicolo, ma una sola può reggere in aula.",
    "Non distogliere l'attenzione: {topic}. È un frammento che collega le scelte di ieri agli avvisi di garanzia di oggi.",
    "Riapri la memoria su ciò che è stato detto qui: {topic}. È su snodi come questo che la difesa di Stasi costruisce l'assalto finale.",
    "Senti il peso di questa dichiarazione: {topic}. Basta metterla accanto ai verbali per capire perché il caso è di nuovo esploso.",
    "Passiamo subito alla prova del nove: {topic}. Chi ha seguito Garlasco davvero sa quanto questa frase conti.",
    "Ascolta senza filtri: {topic}. Perché quando il processo torna in discussione, sono proprio questi minuti a fare rumore.",
]

def clean_topic(name: str) -> str:
    t = (name or "").replace("\n", " ").strip()
    t = re.sub(r"\s+", " ", t)
    t = t.rstrip(".,;:-")
    if len(t) > 110:
        t = t[:107].rsplit(" ", 1)[0] + "..."
    return t

def main():
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    pool = json.load(open(POOL_PATH))

    # Strict filter + deduplicate by exact clip id and keep 20s..65s for tight pacing
    seen_ids = set()
    by_id = {}
    candidates = []
    for x in pool:
        cid = x["id"]
        if cid in seen_ids:
            continue
        seen_ids.add(cid)
        dur = int(x["duration_ms"])
        txt = (x.get("name") or "") + " " + (x.get("search_text") or "")
        if BAD_RE.search(txt):
            continue
        by_id[cid] = x
        if 20000 <= dur <= 65000:
            candidates.append(x)

    # Priority ordering: Bocellari -> De Rensis -> Revisione -> Impronta 33 -> De Stefano -> Garofano -> Soldani/Grassi -> Sempio/Stasi
    def rank(x):
        t = ((x.get("name") or "") + " " + (x.get("search_text") or "")).lower()
        score = 0
        if "bocellari" in t: score += 100
        if "de rensis" in t: score += 60
        if "revisione" in t: score += 45
        if "de stefano" in t: score += 40
        if "impronta 33" in t: score += 35
        if "soldani" in t or "grassi" in t: score += 30
        if "garofano" in t: score += 25
        if "provette" in t or "dna" in t: score += 20
        if "pavia" in t or "brescia" in t: score += 15
        if "sempio" in t: score += 10
        if "stasi" in t: score += 10
        return (-score, int(x["duration_ms"]))

    candidates.sort(key=rank)

    # Pick up to ~40 clips -> with tight narration (~25s each) + epilogue (~6-7 min) => ~36-42 min!
    # Also cap per YouTube video so the episode has rich variety (max 8 clips from same video, except Bocellari video dW8uI3LhrMg)
    chosen = []
    vid_counts = {}
    total_clip_ms = 0
    TARGET_CLIP_MS = 23 * 60 * 1000  # ~23 min of pure clips

    for x in candidates:
        vid = x["id"].split("_")[1] if x["id"].startswith("yt_") else x["id"]
        is_bocellari = "bocellari" in (x.get("name") or "").lower()
        cap = 10 if (is_bocellari or vid == "dW8uI3LhrMg") else 4
        if vid_counts.get(vid, 0) >= cap:
            continue
        chosen.append(x)
        vid_counts[vid] = vid_counts.get(vid, 0) + 1
        total_clip_ms += int(x["duration_ms"])
        if total_clip_ms >= TARGET_CLIP_MS and len(chosen) >= 34:
            break

    # Intro hook clips (verified clean, Bocellari & revisione first)
    intro_hooks = [
        {"id": "yt_dW8uI3LhrMg_91_108_v1", "topic": "Bocellari: Garlasco è un caso unico nella storia giudiziaria", "duration_ms": 17000},
        {"id": "yt_dW8uI3LhrMg_589_604_v1", "topic": "Bocellari: con le tecniche di oggi la storia sarebbe diversa", "duration_ms": 15000},
        {"id": "yt_4LYk8VbFG9g_5_19_v1", "topic": "Il confronto diretto tra Garofano e De Rensis", "duration_ms": 14000},
        {"id": "yt_ZS29-m69XXk_189_201_v1", "topic": "L'impronta 33 che spacca le parti", "duration_ms": 12000},
    ]

    segments = []
    # Intro clips (no voiceover)
    for i, h in enumerate(intro_hooks, 1):
        segments.append({
            "id": f"intro-clip-{i:02d}",
            "kind": "clip",
            "topic": h["topic"],
            "source_text": h["topic"],
            "clip_ids": [h["id"]],
            "target_words": 0,
            "no_voiceover": True,
            "duration_ms": h["duration_ms"],
            "overlay_categories": {"phrases": "disabled"},
        })

    # Strong, high-energy opening narration focused squarely on Giada Bocellari (Dec 2026)
    segments.append({
        "id": "apertura-bocellari",
        "kind": "narration",
        "topic": "Giada Bocellari: l'attacco alla vecchia indagine e l'appello su Sempio",
        "source_text": (
            "Diciotto anni dopo l'omicidio di Chiara Poggi, una sola voce tiene insieme la difesa tecnica, "
            "l'attacco alle vecchie perizie e l'ultima, vera partita della revisione: quella dell'avvocata Giada Bocellari. "
            "In queste settimane di fine 2026 Bocellari non si è nascosta. Ha messo sul tavolo una frase che ha gelato gli studi televisivi: "
            "«Se confermato il quadro sembra solido, ma siccome sono garantista dico: non fate a Sempio quello che avete fatto a Stasi». "
            "Una stoccata secca, frontale, che dice molto più di dieci comunicati stampa. "
            "Mentre la Procura di Milano iscrive Francesco De Stefano per falsa perizia dopo gli esposti di Bocellari e De Rensis, "
            "e la Corte d'Appello di Brescia si prepara a pesare l'istanza di revisione, la stessa Bocellari ammette in diretta di essere stanca, "
            "di essere andata in crisi sotto il peso mediatico di anni di battaglia. "
            "Ma prima di parlare del futuro, ascoltiamo i fatti. Solo clip verificate, solo parole che contano, zero rumore di fondo. Si parte."
        ),
        "target_words": 165,
    })

    used_in_intro = {h["id"] for h in intro_hooks}
    clip_num = 0
    for i, c in enumerate(chosen):
        cid = c["id"]
        if cid in used_in_intro:
            continue
        clip_num += 1
        topic = clean_topic(c["name"])
        dur_ms = int(c["duration_ms"])
        lead = LEAD_TEMPLATES[(clip_num - 1) % len(LEAD_TEMPLATES)].format(topic=topic)
        # Tight narration cue before each clip
        segments.append({
            "id": f"nar-{clip_num:02d}",
            "kind": "narration",
            "topic": f"Lancio: {topic[:60]}",
            "source_text": lead,
            "target_words": len(lead.split()),
        })
        segments.append({
            "id": f"cap-{clip_num:02d}",
            "kind": "clip",
            "topic": topic,
            "source_text": topic,
            "clip_ids": [cid],
            "target_words": 0,
            "no_voiceover": True,
            "duration_ms": dur_ms,
            "overlay_categories": {"phrases": "disabled"},
        })

    # Punchy, sharp closing epilogue (stock Garlasco folder)
    epilogo_text = (
        "Eccoci alla chiusura, ma la partita vera comincia adesso. "
        "Tira una linea netta tra ciò che è solo chiacchiera televisiva e ciò che sta entrando nero su bianco nei fascicoli. "
        "Primo fronte: Giada Bocellari e Antonio De Rensis hanno spinto la revisione fino al punto di rottura. "
        "Con gli esposti depositati dalla difesa di Alberto Stasi, a dicembre 2026 la Procura di Milano ha iscritto Francesco De Stefano "
        "per l'ipotesi di falsa perizia sui profili genetici sotto le unghie di Chiara Poggi. "
        "Non è una condanna, ma è un terremoto tecnico che costringe a rileggere daccapo la perizia del 2014 in appello bis.\n\n"
        "Secondo fronte: il metodo del RIS del 2007. Quando Bocellari parla di errori metodologici anche senza bisogno di gridare al complotto, "
        "colpisce il nervo scoperto di tutta la storia. Un'indagine non si regge sull'intuito: si regge sulla catena di custodia, "
        "sui dati grezzi, sulle copie digitali che devono coincidere fino all'ultima cifra. "
        "Quando compaiono discrepanze tra i fogli di lavoro e le relazioni finali, nessuno può voltarsi dall'altra parte. "
        "E non a caso anche l'ex comandante Luciano Garofano risulta indagato a Pavia per false dichiarazioni legate a quei passaggi, "
        "pur respingendo ogni accusa e dichiarandosi pronto a chiarire davanti ai magistrati.\n\n"
        "Terzo fronte: Andrea Sempio e la prova del fuoco della coerenza. "
        "L'udienza preliminare a Pavia è fissata per il 25 febbraio 2027. "
        "L'accusa mette sul tavolo l'impronta palmare numero 33, il DNA contestato, le incongruenze temporali. "
        "La difesa di Sempio risponde che quelle minuzie non bastano e che la mano sul muro poteva essere di anni prima. "
        "Ed è proprio qui che la frase di Giada Bocellari pesa come un macigno: non fate a Sempio quello che avete fatto a Stasi. "
        "Se il sistema giudiziario vuole davvero voltare pagina dopo Garlasco, deve garantire prove pulite, contraddittorio vero e zero scorciatoie — "
        "che si tratti di Stasi, di Sempio o di qualunque altro cittadino.\n\n"
        "Quarto fronte: la tenuta umana di chi combatte da anni dentro questo tritacarne. "
        "Quando un'avvocata che conosce ogni pagina di questo processo ammette di essere andata in crisi, di sentire la stanchezza, "
        "significa che Garlasco ha smesso da tempo di essere solo un caso giudiziario. È diventato lo specchio di come funzionano — e di come sbagliano — "
        "le nostre procure, le nostre consulenze e i nostri processi mediatici.\n\n"
        "Ora la palla passa alle aule che contano: la Corte d'Appello di Brescia per l'ammissibilità della revisione di Stasi, "
        "il giudice dell'udienza preliminare di Pavia il 25 febbraio 2027 per Sempio, "
        "e i fascicoli ancora aperti su false dichiarazioni e vecchie archiviazioni. "
        "Fino a quando non parleranno le sentenze, ogni ipotesi resta un'ipotesi. "
        "Ma una cosa è certa: il silenzio comodo su Garlasco è finito."
    )
    segments.append({
        "id": "epilogo-finale",
        "kind": "narration",
        "topic": "Epilogo Bocellari: i quattro fronti aperti su Garlasco",
        "source_text": epilogo_text,
        "target_words": len(epilogo_text.split()),
        "stock_folder_id": EPILOGO_STOCK_FOLDER,
        "stock_folder_link": EPILOGO_STOCK_LINK,
    })

    # Verify ZERO bad terms anywhere in the generated script/topics!
    for seg in segments:
        blob = (seg.get("topic") or "") + " " + (seg.get("source_text") or "")
        m = BAD_RE.search(blob)
        if m:
            raise RuntimeError(f"BAD TERM {m.group(0)!r} leaked into segment {seg['id']}: {blob[:120]}")

    total_words = sum(s.get("target_words", 0) for s in segments)
    slug = "garlasco-bocellari-revisione-stasi"
    payload = {
        "version": 1,
        "preset": "velox_longform_mixed",
        "correlation_id": f"{slug}-20261219",
        "force_refresh": False,
        "final_job": True,
        "allow_script_overlap": False,
        "items": [
            {
                "id": slug,
                "project": "garlasco-bocellari",
                "title": "Garlasco, la mossa di Giada Bocellari: revisione Stasi, De Stefano e l'avvertimento su Sempio",
                "language": "it",
                "model": "gpt-4o",
                "tone": "investigative_sharp",
                "style": "documentary_fast",
                "source": {
                    "type": "verbatim_segments",
                    "text": "Special investigation on Avv. Giada Bocellari and the Dec 2026 Garlasco revisione developments.",
                },
                "script_params": {
                    "target_words": total_words,
                    "segment_words": 60,
                    "concurrency": 2,
                    "min_total_words": max(600, total_words - 300),
                    "max_total_words": total_words + 600,
                    "min_duration_ms": 1800000,
                    "max_duration_ms": 3300000,
                    "source_text_verbatim": True,
                    "segments": segments,
                },
                "overlay_background": {"mode": "blur_source", "blur_px": 24, "zoom": 1.08},
                "output": {
                    "languages": ["it"],
                    "tts_rate": "+10%",
                    "save_to_db": True,
                    "generate_timeline": True,
                    "generate_metadata": True,
                    "extract_entities": "disabled",
                    "voiceover_enabled": "enabled",
                    "voiceover_group": "Velox Max",
                    "voiceover_folder_id": "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A",
                    "render": {
                        "enabled": True,
                        "drive_folder_id": DRIVE_OUT_FOLDER,
                        "drive_subfolder_name": f"{slug}-20261219",
                        "render_concurrency": 2,
                        "background": {"mode": "blur_source", "blur_px": 24, "zoom": 1.08},
                        "subtitles": {
                            "enabled": True,
                            "mode": "burn",
                            "style": {
                                "font": "inter_bold",
                                "color": "#FFFFFF",
                                "position": "bottom_center",
                                "stroke": {"color": "#E2E8F0", "width": 2},
                                "shadow": {"color": "#000000", "opacity": 0.85, "blur_px": 5, "offset_x": 0, "offset_y": 3},
                                "background": {"color": "#1E293B", "opacity": 0.68, "radius": 12, "padding": [14, 8]},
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
                        "effects": [{"type": "vignette", "amount": 0.22, "radius": 0.8, "softness": 0.55}],
                        "source_frame": {
                            "border": {"width_px": 5, "color": "#EDEDED", "radius_px": 28},
                            "stroke": {"width_px": 2, "color": "#FFFFFF"},
                            "clip_radius_px": 22,
                        },
                    },
                    "publish_final_video_to_drive": True,
                    "delivery": {"drive": "required"},
                    "stock_enabled": "enabled",
                    "stock_bindings": [
                        {
                            "scene_id": "epilogo-finale",
                            "segment_id": "epilogo-finale",
                            "source": "drive",
                            "folder_id": EPILOGO_STOCK_FOLDER,
                            "folder_link": EPILOGO_STOCK_LINK,
                            "start_ms": 0,
                            "end_ms": 5000,
                            "fallback": False,
                        }
                    ],
                },
                "audio": {
                    "mode": "COMBINED_TIMELINE",
                    "voiceover_languages": ["it"],
                    "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
                    "mix_policy": "voiceover_only",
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
                    "mode": "mixed",
                    "provider_policy": "catalog_only",
                    "cache": True,
                    "materialization": "auto",
                    "planner": "default",
                    "include_trace": True,
                },
                "overlay_categories": {"phrases": "disabled"},
                "media_mode": "mixed",
            }
        ],
    }

    OUT_PATH.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
    est_min = (total_clip_ms / 60000.0) + (total_words / 155.0) + 1.0
    print(f"Wrote {OUT_PATH}")
    print(f"  segments={len(segments)} clips={clip_num + len(intro_hooks)} words={total_words} clip_min={total_clip_ms/60000:.1f} est_total_min={est_min:.1f}")
    print(f"  BAD terms check: 0 leaks")

if __name__ == "__main__":
    main()
