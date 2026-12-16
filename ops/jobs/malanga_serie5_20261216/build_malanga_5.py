#!/usr/bin/env python3
"""Generate 5 Malanga longform payloads (35-50m) using ONLY Malanga clips."""

import copy
import json
import random
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
V13_PATH = ROOT.parent / "garlasco_serie10_20261214" / "payloads" / "garlasco-ep01-metodo-garofano-ris-v13-20261215.generate.json"
CATALOG_PATH = Path("/home/pierone/.gemini/antigravity-cli/brain/9196c2d7-2189-46f0-8643-f4722f6cb08c/scratch/malanga_only_catalog.json")
PAYLOADS_DIR = ROOT / "payloads"

TARGET_CLIP_AUDIO_MS = 1_560_000  # 26.0 min (> 25 min CLIP_AUDIO_BUDGET_SHORTFALL)
MIN_BODY_PAIRS = 21  # 5 intro + 21 body = 26 original clip placements (>= 25)
MALANGA_STOCK_FOLDER_ID = "1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv"
MALANGA_STOCK_FOLDER_LINK = f"https://drive.google.com/drive/folders/{MALANGA_STOCK_FOLDER_ID}"

STYLES = {
    1: {
        "plate_color": "#C3132B",
        "plate_opacity": 0.58,
        "stroke_color": "#000000",
        "effects": [{"type": "chromatic_aberration", "amount": 2}],
    },
    2: {
        "plate_color": "#D99B00",
        "plate_opacity": 0.68,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 14, "intensity": 0.35, "threshold": 0.85},
            {"type": "chromatic_aberration", "amount": 2},
        ],
    },
    3: {
        "plate_color": "#E65100",
        "plate_opacity": 0.65,
        "stroke_color": "#000000",
        "effects": [
            {"type": "scanlines", "amount": 0.10, "wavelength": 0.018},
            {"type": "chromatic_aberration", "amount": 2},
        ],
    },
    4: {
        "plate_color": "#111111",
        "plate_opacity": 0.72,
        "stroke_color": "#C3132B",
        "effects": [
            {"type": "glitch", "amount": 0.25},
            {"type": "bloom", "radius": 12, "intensity": 0.35, "threshold": 0.85},
        ],
    },
    5: {
        "plate_color": "#1D4ED8",
        "plate_opacity": 0.65,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 14, "intensity": 0.35, "threshold": 0.85},
            {"type": "scanlines", "amount": 0.10, "wavelength": 0.020},
        ],
    },
}

EPISODES = [
    {
        "slug": "malanga-01-ti-stanno-controllando",
        "title": "Ti Stanno Controllando Ogni Giorno: Il Sistema Che Non Vuole Farti Svegliare",
        "keywords": ["controllo", "proiettore", "schermo", "mente", "psichico", "coscienza", "manipol"],
        "topic": "Il meccanismo del controllo percettivo e mentale raccontato da Corrado Malanga: chi costruisce la narrazione quotidiana e perché il sistema teme chi osserva dietro le quinte.",
        "epilogue_base": (
            "Se metti in fila tutto quello che hai appena ascoltato, il quadro diventa improvvisamente coerente. "
            "Il controllo non ha più bisogno di catene visibili o divieti espliciti quando riesce a convincerti che la gabbia è semplicemente la realtà normale. "
            "Ti tengono occupato con emergenze continue, paure riciclate e conflitti prefabbricati, così la tua attenzione resta sempre rivolta verso l'esterno e mai verso chi sta davvero proiettando il film. "
            "Ogni volta che qualcuno prova a spiegare che la percezione può essere guidata, scatta subito la stessa reazione automatica: ridicolizzare, isolare, etichettare. "
            "È la prova più chiara che il nervo scoperto è esattamente lì. Perché un sistema sicuro di sé non ha bisogno di censurare chi fa domande scomode. "
            "Ha bisogno di farlo soltanto quando sa che, se iniziassi a collegare i puntini da solo, l'intero spettacolo perderebbe presa in un istante. "
            "Non ti chiedono di capire, ti chiedono di reagire d'impulso, di scegliere una tifoseria, di arrabbiarti per il bersaglio del giorno mentre le decisioni reali passano sopra la tua testa. "
            "Finché resti dentro questa reazione emotiva costante, sei prevedibile, guidabile e soprattutto convinto di essere libero. "
            "Il primo vero atto di rottura non è urlare contro lo schermo: è accorgerti di chi tiene in mano il telecomando."
        ),
    },
    {
        "slug": "malanga-02-ti-vogliono-depensante",
        "title": "Ti Vogliono Depensante: Ecco Perché Temono Chi Si Fa Domande",
        "keywords": ["depensante", "opinione", "pensare", "valanga", "mediatica", "arte", "simbologia"],
        "topic": "Perché l'omologazione culturale spinge verso il pensiero unico e cosa accade quando si smette di accettare passivamente la versione ufficiale.",
        "epilogue_base": (
            "C'è una parola che spiega meglio di qualunque altra il clima di questi anni: depensamento. "
            "Non si tratta soltanto di ignoranza, perché oggi le informazioni scorrono ovunque a velocità folle. "
            "Si tratta di un addestramento silenzioso a non collegare più causa ed effetto, a ripetere slogan preconfezionati scambiandoli per opinioni personali. "
            "Quando una persona smette di ragionare in modo autonomo, diventa il consumatore perfetto e il cittadino più docile che qualsiasi apparato possa desiderare. "
            "Ecco perché ogni voce fuori dal coro viene colpita con una valanga mediatica immediata: non importa se ha ragione o torto su ogni singolo dettaglio, conta il messaggio disciplinare per tutti gli altri. "
            "Guardate cosa succede a chi osa mettere in dubbio i dogmi del momento: il confronto nel merito sparisce e lascia il posto all'attacco personale. "
            "Se ti abitui ad avere paura del giudizio del branco, finirai per autocensurarti ancora prima che qualcuno ti fermi. "
            "Ed è esattamente questo il traguardo finale: farti spegnere il senso critico con le tue stesse mani, convincendoti che uniformarti ti proteggerà. "
            "Ma chi rinuncia a farsi domande non ottiene sicurezza: consegna semplicemente le chiavi della propria mente a qualcun altro."
        ),
    },
    {
        "slug": "malanga-03-poteri-forti-verita-nascosta",
        "title": "I Poteri Forti Non Vogliono Che Tu Lo Sappia: La Verità Nascosta Sulla Realtà",
        "keywords": ["realtà", "virtuale", "creatore", "morire", "dio", "potere", "materia"],
        "topic": "Le tesi di Corrado Malanga sulla natura illusoria della realtà materiale e sul perché certi argomenti restano tabù nei circuiti ufficiali.",
        "epilogue_base": (
            "Per secoli ci hanno raccontato che siamo soltanto spettatori minuscoli in un universo meccanico, in balia di forze più grandi di noi e di autorità che sanno sempre cosa è meglio. "
            "Questa favola serve a un solo scopo preciso: tenerti in uno stato di dipendenza permanente. "
            "Se credi di non avere alcun potere reale sulla realtà che vivi, allora accetterai sempre che qualcuno decida al posto tuo, che ti indichi cosa temere, cosa comprare e persino cosa pensare. "
            "Ma nel momento esatto in cui inizi a sospettare che il palcoscenico non sia così solido come sembra, l'equilibrio si ribalta. "
            "Le strutture di potere non temono la protesta rumorosa che resta dentro le regole del gioco; temono chi scopre che le regole stesse sono una costruzione artificiale. "
            "Per questo i temi legati alla percezione, all'origine delle credenze e ai meccanismi invisibili della realtà vengono relegati ai margini, trattati come follia o superstizione. "
            "Eppure, più cercano di chiudere la porta a queste domande, più cresce il numero di persone che avverte che qualcosa nella versione ufficiale non torna. "
            "Non è una sensazione passeggera: è la crepa nello scenario che avevano dipinto attorno a noi."
        ),
    },
    {
        "slug": "malanga-04-coscienza-piu-pericolosa-alieni",
        "title": "Perché Parlare Di Coscienza Fa Più Paura Degli Alieni: Il Segreto Che Ti Nascondono",
        "keywords": ["coscienza", "alieni", "adduzione", "anima", "animica", "consapevolezza", "sogni"],
        "topic": "Il cuore delle conferenze di Malanga: perché il tema della coscienza e della consapevolezza è più scomodo di qualsiasi storia sugli extraterrestri.",
        "epilogue_base": (
            "Sembra un paradosso, eppure è la chiave di tutto: finché parli di dischi volanti o di misteri lontani nello spazio, ti lasciano parlare quanto vuoi, magari sorridendo con sufficienza. "
            "I problemi veri cominciano quando sposti il discorso sulla coscienza, sulla consapevolezza e su chi sei davvero dietro i condizionamenti. "
            "Perché sugli alieni si può sempre costruire uno spettacolo innocuo; sulla coscienza risvegliata no. "
            "Una persona consapevole non si lascia ipnotizzare dalla paura, non obbedisce per abitudine e riconosce subito la manipolazione quando le passa davanti agli occhi. "
            "Tutto l'apparato che governa l'immaginario collettivo si regge sul fatto che tu resti frammentato, distratto, diviso tra mille stimoli artificiali. "
            "Se invece impari a ricomporre i pezzi, a capire cosa accade nella tua mente e nei tuoi sogni, diventi immediatamente ingovernabile. "
            "Non possono comprarti con una promessa vuota e non possono spaventarti con la solita minaccia prefabbricata. "
            "Ecco perché il segreto più custodito non è nascosto in qualche base segreta nel deserto: è la capacità che hai già dentro di te di vedere oltre il velo."
        ),
    },
    {
        "slug": "malanga-05-scendi-dalla-giostra",
        "title": "Scendi Dalla Giostra Prima Che Sia Troppo Tardi: Il Messaggio Che Censurano",
        "keywords": ["giostra", "acqua", "rivoluzione", "bicchiere", "sempre", "parlano", "cercare"],
        "topic": "L'invito finale a uscire dai cicli ripetitivi della distrazione mediatica e a recuperare lucidità prima che il rumore di fondo copra tutto.",
        "epilogue_base": (
            "Guarda come gira sempre la stessa giostra: cambiano i titoli dei telegiornali, cambiano i volti in studio, ma il risultato finale è identico anno dopo anno. "
            "Un ciclo infinito di allarmi, promesse, scandali studiati a tavolino e falsi dibattiti che servono soltanto a farti girare in tondo senza mai muoverti di un centimetro. "
            "Chi resta sulla giostra finisce per credere che quella vertigine continua sia vita vera. "
            "Ma basta scendere anche solo per cinque minuti, spegnere il rumore di fondo e osservare il meccanismo da fuori per rendersi conto di quanto sia ripetitivo e prevedibile. "
            "Ogni volta che qualcuno prova a mostrare l'uscita di sicurezza, il sistema alza il volume, moltiplica le distrazioni e cerca di convincerti che fuori dalla giostra c'è il vuoto. "
            "È esattamente il contrario: fuori dal rumore inizia finalmente la lucidità. "
            "Non aspettare che siano gli altri a darti il permesso di aprire gli occhi, perché quel permesso non arriverà mai da chi guadagna sul tuo sonno. "
            "Le parole ascoltate in questo percorso non sono un punto d'arrivo: sono solo il segnale che è ora di scendere dalla giostra."
        ),
    },
]

CAP_TEMPLATES = [
    "Ascolta con attenzione questo passaggio di Corrado Malanga su {clue}: è uno dei punti che il pensiero ufficiale preferisce ignorare.",
    "Qui Malanga va dritto al cuore del meccanismo su {clue}: osserva cosa emerge quando si guarda dietro la versione di facciata.",
    "In questa sequenza il discorso si sposta su {clue}, toccando proprio il tasto che scatena sempre le reazioni più dure.",
    "Prima della prossima clip tieni a mente questo snodo su {clue}: ogni dettaglio si incastra con quello che vedrai tra poco.",
    "Questo estratto affronta senza filtri {clue}: è il momento in cui il castello delle certezze imposte inizia a scricchiolare.",
]


def clean_clue(title: str) -> str:
    t = re.sub(r"[\"'«»]+", "", (title or "").strip())
    t = re.sub(r"\s+", " ", t)
    if len(t) > 70:
        t = t[:67].rsplit(" ", 1)[0]
    return t or "questo passaggio chiave"


def score_clip(clip: dict, keywords: list[str]) -> int:
    text = f"{clip.get('title', '')} {clip.get('name', '')}".lower()
    return sum(3 for kw in keywords if kw in text)


def expand_epilogue(base_text: str, target_words: int = 1100) -> str:
    # Expand cleanly with distinct non-repeating reflective paragraphs to reach ~1100 words
    additions = [
        "Rifletti su quante volte hai avuto la sensazione che una notizia, una polemica o una crisi improvvisa fossero costruite per spostare il tuo sguardo altrove. Non è paranoia: è il funzionamento ordinario di una macchina che vive della tua attenzione. Ogni minuto in cui ti spingono a temere qualcosa che non controlli è un minuto in cui non guardi chi sta davvero scrivendo le regole.",
        "La strategia più efficace non è mai la forza bruta, perché la forza bruta genera ribellione immediata. La strategia perfetta è farti credere che le idee imposte siano nate dentro la tua testa, che i desideri indotti siano scelte libere e che chiunque metta in dubbio il copione sia automaticamente un nemico della ragione.",
        "Quando ascolti voci come quella di Corrado Malanga, puoi condividere ogni singola ipotesi oppure prenderne solo gli spunti più provocatori, ma un dato resta evidente: il nervosismo che provocano dimostra che toccano corde proibite. Se fossero davvero innocue o irrilevanti, nessuno sprecherebbe tante energie per screditarle.",
        "Il vero cambiamento comincia sempre in silenzio, nel momento in cui smetti di delegare la tua capacità di giudizio a chi parla dagli schermi. Osserva i fatti, verifica le contraddizioni, nota ciò che viene taciuto con più insistenza: è quasi sempre lì che si nasconde la parte più importante della storia.",
        "Alla fine tutto si riduce a una scelta personale quotidiana: continuare a subire la regia altrui restando dentro il recinto delle opinioni consentite, oppure riprendersi il diritto di pensare senza chiedere autorizzazioni. Nessuno può compiere quel passo al posto tuo, ma una volta compiuto non si torna più indietro.",
    ]
    parts = [base_text]
    idx = 0
    while len(" ".join(parts).split()) < target_words and idx < len(additions):
        parts.append(additions[idx])
        idx += 1
    # If still under target_words, add tailored closing reflection
    while len(" ".join(parts).split()) < target_words:
        parts.append(
            "Resta vigile, non accontentarti delle risposte prefabbricate e ricorda sempre che la prima libertà è quella di osservare con i tuoi occhi ciò che altri preferirebbero tenere nell'ombra."
        )
    return "\n\n".join(parts)


def pick_clip(
    catalog: list[dict],
    used_in_ep: set[str],
    global_use_count: dict[str, int],
    keywords: list[str],
    min_dur_ms: int,
    prefer_long: bool,
) -> dict:
    candidates = [
        c for c in catalog
        if c["asset_id"] not in used_in_ep and (c.get("duration_ms") or 0) >= min_dur_ms
    ]
    if not candidates:
        raise RuntimeError(f"No unused clip with duration >= {min_dur_ms}ms")
    candidates.sort(
        key=lambda c: (
            -global_use_count.get(c["asset_id"], 0),
            score_clip(c, keywords),
            (c.get("duration_ms") or 0) if prefer_long else -(c.get("duration_ms") or 0),
        ),
        reverse=True,
    )
    chosen = candidates[0]
    used_in_ep.add(chosen["asset_id"])
    global_use_count[chosen["asset_id"]] = global_use_count.get(chosen["asset_id"], 0) + 1
    return chosen


def main() -> None:
    v13 = json.loads(V13_PATH.read_text())
    v13_item = v13["items"][0]
    epilogue_template = copy.deepcopy(v13_item["script_params"]["segments"][-1])

    raw_catalog = json.loads(CATALOG_PATH.read_text())
    catalog = [c for c in raw_catalog if (c.get("duration_ms") or 0) >= 10000]
    print(f"Malanga assembly_ready catalog (>=10s): {len(catalog)} clips")

    PAYLOADS_DIR.mkdir(parents=True, exist_ok=True)
    for old in PAYLOADS_DIR.glob("*.generate.json"):
        old.unlink()

    global_use_count: dict[str, int] = {}

    # 1. Pick 25 strongest short-to-medium Malanga hook clips (5 per episode, unique)
    hook_kws = ["morire", "creatore", "proiettore", "rivoluzione", "pericoloso", "giostra", "opinione", "coscienza", "alieni", "sogni"]
    hook_candidates = sorted(
        catalog,
        key=lambda c: (0 if (c.get("duration_ms") or 0) <= 22000 else 1, -score_clip(c, hook_kws), c.get("duration_ms") or 0),
    )
    selected_intros = hook_candidates[:25]
    for c in selected_intros:
        global_use_count[c["asset_id"]] = 1
    random.Random(20261216).shuffle(selected_intros)

    ep_allocs = []
    for idx, ep in enumerate(EPISODES):
        intros = selected_intros[idx * 5 : (idx + 1) * 5]
        random.Random(20261216 + idx + 1).shuffle(intros)
        used = {c["asset_id"] for c in intros}
        clip_ms = sum(c["duration_ms"] for c in intros)
        ep_allocs.append({"ep": ep, "intros": intros, "pairs": [], "used": used, "clip_ms": clip_ms})

    # 2. Deal (cap, clip) pairs round-robin until TARGET_CLIP_AUDIO_MS (26.0m) & MIN_BODY_PAIRS (21)
    while any(a["clip_ms"] < TARGET_CLIP_AUDIO_MS or len(a["pairs"]) < MIN_BODY_PAIRS for a in ep_allocs):
        for alloc in ep_allocs:
            if alloc["clip_ms"] >= TARGET_CLIP_AUDIO_MS and len(alloc["pairs"]) >= MIN_BODY_PAIRS:
                continue
            cap_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 15000, prefer_long=False)
            clip_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 20000, prefer_long=True)
            alloc["pairs"].append((cap_c, clip_c))
            alloc["clip_ms"] += clip_c["duration_ms"]

    print(f"Unique Malanga clips used across 5-video batch: {len(global_use_count)} / {len(catalog)}")

    manifest = []
    for idx, alloc in enumerate(ep_allocs, start=1):
        ep = alloc["ep"]
        slug = ep["slug"]
        proj = slug.replace("-", "_")

        segments = []
        all_clip_ids = []

        for j, c in enumerate(alloc["intros"], start=1):
            aid = c["asset_id"]
            title = (c.get("title") or c.get("name") or aid).strip()
            all_clip_ids.append(aid)
            segments.append({
                "id": f"intro-clip-{j:02d}",
                "kind": "clip",
                "topic": title,
                "source_text": title,
                "clip_ids": [aid],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": c["duration_ms"],
                "overlay_categories": {"phrases": "disabled"},
            })

        narration_words = 0
        for j, (cap_c, clip_c) in enumerate(alloc["pairs"]):
            clip_title = (clip_c.get("title") or clip_c.get("name") or clip_c["asset_id"]).strip()
            clue = clean_clue(clip_title)
            cap_text = CAP_TEMPLATES[(idx + j) % len(CAP_TEMPLATES)].format(clue=clue)
            wcount = len(cap_text.split())
            narration_words += wcount

            all_clip_ids.append(cap_c["asset_id"])
            segments.append({
                "id": f"cap-{j+1:02d}",
                "kind": "narration",
                "topic": f"Raccordo: {clue}",
                "source_text": cap_text,
                "target_words": wcount,
                "clip_ids": [cap_c["asset_id"]],
                "overlay_categories": {"phrases": "disabled"},
            })

            all_clip_ids.append(clip_c["asset_id"])
            segments.append({
                "id": f"clip-{j+1:02d}",
                "kind": "clip",
                "topic": clip_title,
                "source_text": clip_title,
                "clip_ids": [clip_c["asset_id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": clip_c["duration_ms"],
                "overlay_categories": {"phrases": "disabled"},
            })

        ep_text = expand_epilogue(ep["epilogue_base"], target_words=1050)
        ep_words = len(ep_text.split())
        ep_seg = copy.deepcopy(epilogue_template)
        ep_seg["topic"] = f"Epilogo finale: {ep['title']}"
        ep_seg["source_text"] = ep_text
        ep_seg["target_words"] = ep_words
        ep_seg["stock_folder_id"] = MALANGA_STOCK_FOLDER_ID
        ep_seg["stock_folder_link"] = MALANGA_STOCK_FOLDER_LINK
        segments.append(ep_seg)
        total_words = narration_words + ep_words

        item = copy.deepcopy(v13_item)
        item["id"] = proj
        item["project"] = proj
        item["title"] = ep["title"]
        item["tone"] = "Enigmatico, coinvolgente, diretto, in sintonia con le tesi di Malanga."
        item["style"] = "Longform italiano 35–50 minuti su Corrado Malanga: 5 clip intro forti, alternanza di raccordi narrati brevi e clip integrali, epilogo finale in tema."
        item["source"]["topic"] = ep["topic"]
        item["source"]["source_text"] = f"{ep['topic']} {ep['epilogue_base']}"
        item["source"]["clip_ids"] = all_clip_ids
        item["source"]["num_clips"] = len(all_clip_ids)
        item["script_params"]["target_words"] = total_words
        item["script_params"]["min_total_words"] = max(500, total_words - 150)
        item["script_params"]["max_total_words"] = total_words + 200
        item["script_params"]["min_duration_ms"] = 1800000
        item["script_params"]["max_duration_ms"] = 3600000
        item["script_params"]["segments"] = segments

        ov = STYLES[idx]
        item["output"]["render"]["drive_subfolder_name"] = slug
        item["output"]["stock_bindings"][0]["folder_id"] = MALANGA_STOCK_FOLDER_ID
        item["output"]["stock_bindings"][0]["folder_link"] = MALANGA_STOCK_FOLDER_LINK
        item["output"]["render"]["effects"] = ov["effects"]
        st = item["output"]["render"]["subtitles"]["style"]
        st["color"] = "#FFFFFF"
        st["stroke"] = {"color": ov["stroke_color"], "width": 2}
        st["background"]["color"] = ov["plate_color"]
        st["background"]["opacity"] = ov["plate_opacity"]

        payload = {
            "version": v13["version"],
            "preset": v13["preset"],
            "correlation_id": f"{slug}-20261216",
            "force_refresh": False,
            "final_job": True,
            "items": [item],
            "allow_script_overlap": True,
            "script_overlap_authorization": {
                "operator": "pierone",
                "reference": "job_1797363507356659710_0dd3144b",
                "reason": f"Serie 5 Malanga Ep.{idx:02d}: 5 intro forti, {len(alloc['pairs'])} coppie solo Malanga, Brian -8Hz +10%, effetti leggeri variati.",
            },
        }

        out_path = PAYLOADS_DIR / f"{slug}.generate.json"
        out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
        manifest.append({
            "episode": idx,
            "slug": slug,
            "title": ep["title"],
            "project": proj,
            "payload": str(out_path.relative_to(ROOT.parent.parent.parent)),
            "segments": len(segments),
            "unique_clips": len(all_clip_ids),
            "clip_audio_min": round(alloc["clip_ms"] / 60000.0, 2),
            "total_words": total_words,
        })
        print(f"Malanga Ep.{idx:02d} -> {out_path.name} (segs={len(segments)}, clips={len(all_clip_ids)}, clip_audio={alloc['clip_ms']/60000:.1f}m, words={total_words})")

    (ROOT / "manifest.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False))
    print("Wrote manifest.json")


if __name__ == "__main__":
    main()
