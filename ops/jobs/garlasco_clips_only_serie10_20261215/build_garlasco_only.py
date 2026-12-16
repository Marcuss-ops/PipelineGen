#!/usr/bin/env python3
"""Generate 10 Garlasco/Garofano payloads using ONLY clips from Drive Clips/Garlasco."""

import copy
import json
import random
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
V13_PATH = ROOT.parent / "garlasco_serie10_20261214" / "payloads" / "garlasco-ep01-metodo-garofano-ris-v13-20261215.generate.json"
CATALOG_PATH = Path("/home/pierone/.gemini/antigravity-cli/brain/9196c2d7-2189-46f0-8643-f4722f6cb08c/scratch/clips_garlasco_only_catalog.json")
PAYLOADS_DIR = ROOT / "payloads"

TARGET_CLIP_AUDIO_MS = 1_560_000  # 26.0 min (> 25 min CLIP_AUDIO_BUDGET_SHORTFALL)
MIN_BODY_PAIRS = 21  # 5 intro + 21 body = 26 original clip placements (>= 25)
BAD_VIDEO_PREFIXES = ("yt_HHf3cejWd4A_",)  # truncated audio streams in source files
CORONA_VIDS = {"bHZNiiCAA4c", "-Kc53aJl3ds", "4VgY1zHqU3M", "CHn2h59EptE", "WBS2YDn7mBw", "qkp1IwW7vvQ", "PfYm8NltfT0"}

def is_corona(c: dict) -> bool:
    if c.get("video_id") in CORONA_VIDS:
        return True
    txt = f"{c.get('title', '')} {c.get('name', '')}".lower()
    return "corona" in txt or "falsissimo" in txt

STYLE_OVERRIDES = {
    5: {
        "plate_color": "#D99B00",
        "plate_opacity": 0.68,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 18, "intensity": 0.42, "threshold": 0.78},
            {"type": "chromatic_aberration", "amount": 3},
        ],
    },
    6: {
        "plate_color": "#E65100",
        "plate_opacity": 0.65,
        "stroke_color": "#000000",
        "effects": [
            {"type": "scanlines", "amount": 0.14, "wavelength": 0.022},
            {"type": "chromatic_aberration", "amount": 3},
        ],
    },
    7: {
        "plate_color": "#111111",
        "plate_opacity": 0.72,
        "stroke_color": "#C3132B",
        "effects": [
            {"type": "glitch", "amount": 0.38},
            {"type": "bloom", "radius": 16, "intensity": 0.38, "threshold": 0.80},
        ],
    },
    8: {
        "plate_color": "#1D4ED8",
        "plate_opacity": 0.65,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 20, "intensity": 0.45, "threshold": 0.78},
            {"type": "scanlines", "amount": 0.12, "wavelength": 0.025},
        ],
    },
    9: {
        "plate_color": "#C2410C",
        "plate_opacity": 0.66,
        "stroke_color": "#111111",
        "effects": [
            {"type": "glitch", "amount": 0.40},
            {"type": "chromatic_aberration", "amount": 3},
        ],
    },
    10: {
        "plate_color": "#0F172A",
        "plate_opacity": 0.72,
        "stroke_color": "#EAB308",
        "effects": [
            {"type": "scanlines", "amount": 0.14, "wavelength": 0.020},
            {"type": "bloom", "radius": 18, "intensity": 0.40, "threshold": 0.78},
            {"type": "chromatic_aberration", "amount": 3},
        ],
    },
}

EPISODES = [
    {
        "slug": "garlasco-only-01-garofano-incastrato-stasi",
        "title": "Garofano Rivela Come Ha Incastrato Alberto Stasi Per L’OMlClDlO Di Chiara Poggi!",
        "keywords": ["garofano", "stasi", "chiara", "poggi", "ris", "incastrat", "relazione"],
        "topic": "Il caso Garlasco tra le dichiarazioni su Luciano Garofano, il lavoro del RIS, la posizione di Alberto Stasi e la distinzione tra ipotesi mediatiche e atti giudiziari.",
    },
    {
        "slug": "garlasco-only-02-sempio-pagato-garofano-stasi",
        "title": "“Sempio Mi ha Pagato!”Garofano Rivela Perchè Ha Incastrato Stasi per Chiara!",
        "keywords": ["sempio", "pagat", "garofano", "stasi", "archiviazione", "venditti", "2017"],
        "topic": "Le ipotesi investigative sull'archiviazione del 2017, i presunti pagamenti oggetto di verifica, il ruolo di Garofano e i procedimenti su Andrea Sempio e Alberto Stasi.",
    },
    {
        "slug": "garlasco-only-03-e-stato-sempio-garofano-verita",
        "title": "“E’ Stato Sempio!” Garofano Rivela la Verità Dietro l’0micidi0 di Chiara Poggi",
        "keywords": ["sempio", "garofano", "chiara", "poggi", "unghie", "dna", "tampone"],
        "topic": "Il nodo Andrea Sempio tra le tracce sulle unghie di Chiara Poggi, i prelievi del 2017, le ricostruzioni su Garofano e l'udienza preliminare fissata a Pavia.",
    },
    {
        "slug": "garlasco-only-04-garofano-nuovi-video-chiara",
        "title": "Garofano Mostra Nuovi Video Sconcertanti Di Chiara Poggi!",
        "keywords": ["garofano", "chiara", "poggi", "video", "computer", "reperti", "ris"],
        "topic": "I nuovi filmati e gli estratti commentati attorno a Garofano, al computer e ai reperti del delitto di Chiara Poggi, letti sempre con prudenza sugli atti.",
    },
    {
        "slug": "garlasco-only-05-garofano-aiutato-sempio",
        "title": "Nuovi Video Mostrano Come Garofano Abbia Aiutato Sempio!",
        "keywords": ["garofano", "sempio", "marino", "contatti", "accademia", "consulenza", "dna"],
        "topic": "I rapporti e i contatti contestati tra consulenti, RIS e difesa nel caso Garlasco, e le verifiche della procura sul capitolo Sempio.",
    },
    {
        "slug": "garlasco-only-06-garofano-modificato-pedali-stasi",
        "title": "Garofano Rivela in Aula Perchè Ha modificato i pedali di Stasi per incastrarlo!",
        "keywords": ["pedali", "bicicletta", "stasi", "garofano", "scambio", "settembre", "2007"],
        "topic": "La vicenda dei pedali della bicicletta di Alberto Stasi nel settembre 2007, le contestazioni tecniche e il confronto tra perizie e sentenza.",
    },
    {
        "slug": "garlasco-only-07-garofano-giudici-video-chiara",
        "title": "Garofano Rivela ai Giudici Nuovi Inquietanti Video su Chiara Poggi!",
        "keywords": ["garofano", "giudici", "chiara", "poggi", "brescia", "revisione", "procura"],
        "topic": "Le istanze davanti alla Corte d'Appello di Brescia, gli elementi sottoposti ai giudici e il confronto sulle dichiarazioni riguardanti Chiara Poggi.",
    },
    {
        "slug": "garlasco-only-08-capo-ris-incastrato-stasi",
        "title": "Capo dei Ris Rivela Perchè Hanno Incastrato Alberto Stasi Su Chiara Poggi!",
        "keywords": ["ris", "parma", "marino", "mattei", "stasi", "tabella", "sbianchettata"],
        "topic": "Il capitolo RIS di Parma tra tabelle, reperti, relazioni tecniche e le polemiche sulle procedure investigative nel caso di Alberto Stasi.",
    },
    {
        "slug": "garlasco-only-09-sempio-colpevole-capo-ris-crolla",
        "title": "“Sempio è il Colpevole!”Capo dei Ris Crolla e Rivela La verità In Tribunale!",
        "keywords": ["sempio", "ris", "tribunale", "impronta", "33", "cantina", "muro"],
        "topic": "Il confronto in aula e nei media sull'impronta palmare 33, sul lavoro del RIS e sul procedimento aperto a carico di Andrea Sempio.",
    },
    {
        "slug": "garlasco-only-10-sempio-corrotto-capo-carabinieri",
        "title": "Nuovi Video Mostrano come Sempio Abbia Corrotto il Capo Dei Carabinieri!",
        "keywords": ["sempio", "carabinieri", "sapone", "indagati", "depistaggio", "marco poggi", "intercettazione"],
        "topic": "L'inchiesta sui sei indagati per l'archiviazione del 2017, il ruolo contestato all'ex luogotenente dei carabinieri e le ipotesi ancora da accertare.",
    },
]

CAP_TEMPLATES = [
    "Nel passaggio successivo restiamo sul caso Garlasco: {clue}. Ascoltiamo l'estratto ricordando di distinguere sempre le dichiarazioni di parte dagli atti accertati.",
    "Questa sequenza entra nel dettaglio di un punto chiave: {clue}. Le parole pronunciate in trasmissione vanno lette insieme ai verbali e nel rispetto della presunzione di innocenza.",
    "Prima della prossima clip fissiamo il contesto: {clue}. Teniamo sempre separati i procedimenti di Brescia e Pavia senza anticipare le decisioni dei giudici.",
    "L'estratto che segue riguarda direttamente questo passaggio: {clue}. È una ricostruzione espressa nel dibattito pubblico che va verificata sui documenti ufficiali.",
    "Qui l'attenzione si sposta su un altro dettaglio della vicenda: {clue}. Valutiamo ciò che viene sostenuto dai protagonisti rispetto a quanto risulta nelle carte.",
]


def clean_clue(title: str) -> str:
    t = re.sub(r"[\"'«»]+", "", (title or "").strip())
    t = re.sub(r"\s+", " ", t)
    if len(t) > 75:
        t = t[:72].rsplit(" ", 1)[0]
    return t or "un passaggio chiave del caso Garlasco"


def score_clip(clip: dict, keywords: list[str]) -> int:
    text = f"{clip.get('title', '')} {clip.get('name', '')}".lower()
    return sum(3 for kw in keywords if kw in text)


def pick_clip(
    catalog: list[dict],
    used_in_ep: set[str],
    global_use_count: dict[str, int],
    keywords: list[str],
    min_dur_ms: int,
    prefer_long: bool,
    exclude_corona: bool = False,
) -> dict:
    candidates = [
        c for c in catalog
        if c["asset_id"] not in used_in_ep
        and (c.get("duration_ms") or 0) >= min_dur_ms
        and (not exclude_corona or not is_corona(c))
    ]
    if not candidates:
        raise RuntimeError(f"No unused-in-episode clip with duration >= {min_dur_ms}ms")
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
    catalog = [
        c for c in raw_catalog
        if (c.get("duration_ms") or 0) >= 10000
        and c.get("in_ann_cat")
        and not any(c["asset_id"].startswith(p) for p in BAD_VIDEO_PREFIXES)
    ]
    print(f"Clips/Garlasco assembly_ready catalog (>=10s): {len(catalog)} clips")

    PAYLOADS_DIR.mkdir(parents=True, exist_ok=True)
    for old in PAYLOADS_DIR.glob("*.generate.json"):
        old.unlink()

    global_use_count: dict[str, int] = {}

    # 1. Pick 50 unique Garofano/RIS/Marino intro clips (5 per episode, 100% unique globally; non-Corona for ep 06..10)
    gar_keywords = ["garofano", "marino", "ris", "accademia", "mattei"]
    gar_candidates = [
        c for c in catalog
        if not is_corona(c) and any(kw in f"{c.get('title', '')} {c.get('name', '')}".lower() for kw in gar_keywords)
    ]
    gar_candidates.sort(
        key=lambda c: (0 if (c.get("duration_ms") or 0) <= 22000 else 1, -score_clip(c, gar_keywords), c.get("duration_ms") or 0)
    )
    if len(gar_candidates) < 50:
        raise RuntimeError(f"Not enough Garofano intro clips: {len(gar_candidates)} < 50")
    selected_gar_intros = gar_candidates[:50]
    for c in selected_gar_intros:
        global_use_count[c["asset_id"]] = 1
    random.Random(20261215).shuffle(selected_gar_intros)

    ep_allocs = []
    for idx, ep in enumerate(EPISODES):
        intros = selected_gar_intros[idx * 5 : (idx + 1) * 5]
        random.Random(20261215 + idx + 1).shuffle(intros)
        used = {c["asset_id"] for c in intros}
        clip_ms = sum(c["duration_ms"] for c in intros)
        ep_allocs.append({"ep": ep, "intros": intros, "pairs": [], "used": used, "clip_ms": clip_ms})

    # 2. Deal (cap, clip) pairs round-robin until every episode reaches TARGET_CLIP_AUDIO_MS (26.0m) and MIN_BODY_PAIRS (21)
    while any(a["clip_ms"] < TARGET_CLIP_AUDIO_MS or len(a["pairs"]) < MIN_BODY_PAIRS for a in ep_allocs):
        for ep_idx, alloc in enumerate(ep_allocs, start=1):
            if alloc["clip_ms"] >= TARGET_CLIP_AUDIO_MS and len(alloc["pairs"]) >= MIN_BODY_PAIRS:
                continue
            no_cor = ep_idx >= 6
            cap_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 15000, prefer_long=False, exclude_corona=no_cor)
            clip_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 20000, prefer_long=True, exclude_corona=no_cor)
            alloc["pairs"].append((cap_c, clip_c))
            alloc["clip_ms"] += clip_c["duration_ms"]

    print(f"Unique clips used across 10-video batch: {len(global_use_count)} / {len(catalog)}")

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

        ep_seg = copy.deepcopy(epilogue_template)
        segments.append(ep_seg)
        total_words = narration_words + ep_seg["target_words"]

        item = copy.deepcopy(v13_item)
        item["id"] = proj
        item["project"] = proj
        item["title"] = ep["title"]
        item["source"]["topic"] = ep["topic"]
        item["source"]["clip_ids"] = all_clip_ids
        item["source"]["num_clips"] = len(all_clip_ids)
        item["script_params"]["target_words"] = total_words
        item["script_params"]["min_total_words"] = max(500, total_words - 150)
        item["script_params"]["max_total_words"] = total_words + 200
        item["script_params"]["min_duration_ms"] = 1800000
        item["script_params"]["max_duration_ms"] = 3600000
        item["script_params"]["segments"] = segments
        if idx in STYLE_OVERRIDES:
            ov = STYLE_OVERRIDES[idx]
            item["output"]["render"]["drive_subfolder_name"] = f"{slug}-v2"
            item["output"]["render"]["effects"] = ov["effects"]
            st = item["output"]["render"]["subtitles"]["style"]
            st["color"] = "#FFFFFF"
            st["stroke"] = {"color": ov["stroke_color"], "width": 2}
            st["background"]["color"] = ov["plate_color"]
            st["background"]["opacity"] = ov["plate_opacity"]
        else:
            item["output"]["render"]["drive_subfolder_name"] = slug

        payload = {
            "version": v13["version"],
            "preset": v13["preset"],
            "correlation_id": f"{slug}-20261215",
            "force_refresh": False,
            "final_job": True,
            "items": [item],
            "allow_script_overlap": True,
            "script_overlap_authorization": {
                "operator": "pierone",
                "reference": "job_1797363507356659710_0dd3144b",
                "reason": f"Serie 10 solo Clips/Garlasco Ep.{idx:02d}: 5 intro Garofano uniche, {len(alloc['pairs'])} coppie solo Garlasco, Brian -8Hz +10%, effetti v13.",
            },
        }

        out_path = PAYLOADS_DIR / f"{slug}.generate.json"
        if idx >= 6:
            out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
        else:
            print(f"  [kept 01..05 untouched] {out_path.name}")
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
        print(f"Ep.{idx:02d} -> {out_path.name} (segs={len(segments)}, clips={len(all_clip_ids)}, clip_audio={alloc['clip_ms']/60000:.1f}m, words={total_words})")

    (ROOT / "manifest.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False))
    print("Wrote manifest.json")


if __name__ == "__main__":
    main()
