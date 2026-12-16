#!/usr/bin/env python3
"""Generate 10 distinct Garlasco/Garofano/Corona/Saviano payloads matching v13."""

import copy
import json
import random
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
V13_PATH = ROOT.parent / "garlasco_serie10_20261214" / "payloads" / "garlasco-ep01-metodo-garofano-ris-v13-20261215.generate.json"
CATALOG_PATH = Path("/home/pierone/.gemini/antigravity-cli/brain/9196c2d7-2189-46f0-8643-f4722f6cb08c/scratch/garlasco_clips_catalog.json")
PAYLOADS_DIR = ROOT / "payloads"

BAD_VIDEO_PREFIXES = ("yt_gM_7UnW1YZw_", "yt_q4Ay_5XzM7g_", "yt_biUbxGn8FEA_", "yt_xXXSY3P9DEE_", "yt_rvXDnJoCgn4_")
TARGET_CLIP_AUDIO_MS = 1_560_000  # 26.0 min (> 25 min CLIP_AUDIO_BUDGET_SHORTFALL)
MIN_BODY_PAIRS = 21  # 5 intro + 21 body = 26 original clip placements (>= 25)

ON_TOPIC_KWS = (
    "garlasco", "garofano", "corona", "saviano", "sempio", "stasi", "poggi", "chiara",
    "ris", "marino", "mattei", "lovati", "venditti", "sapone", "soldani", "grassi",
    "brescia", "pavia", "impronta", "pedali", "bicicletta", "cantina", "tulissi",
    "accademia forense", "alibi", "dna", "unghie", "tampone", "reperti", "procura",
    "intercettazion", "gomorra", "camorra", "buscetta", "falsissimo", "vitelli",
    "archiviazione", "depistaggio", "cassazione", "corte d'appello", "delitto", "omicidio",
)
OFF_TOPIC_KWS = (
    "sauce", "walka", "biglino", "elohim", "galimberti", "malanga", "red ronnie",
    "tyson", "tate", "coffeezilla", "berlusconi", "albano", "romina", "totti",
    "belen", "fedez", "ferragni", "trump", "durso", "d'urso",
)

EPISODES = [
    {
        "slug": "garlasco-garofano-01-corona-registrazioni-garlasco",
        "title": "Garlasco e Fabrizio Corona: le registrazioni, le chiamate e le accuse sul caso",
        "keywords": ["corona", "fabrizio", "registrato", "chiamata", "falsissimo", "bugiardo"],
        "topic": "Il ruolo mediatico di Fabrizio Corona attorno al caso Garlasco: le registrazioni rivendicate, le accuse ai protagonisti e il confine tra spettacolo e atti giudiziari.",
    },
    {
        "slug": "garlasco-garofano-02-saviano-sistema-camorra-media",
        "title": "Roberto Saviano tra sistema mediatico, gergo criminale e narrazione pubblica",
        "keywords": ["saviano", "gomorra", "camorra", "buscetta", "tiktok", "censura", "guappi", "brand"],
        "topic": "Roberto Saviano e il racconto della criminalità tra social network, linguaggio, censura e spettacolarizzazione pubblica.",
    },
    {
        "slug": "garlasco-garofano-03-garofano-ris-contatti-2026",
        "title": "Luciano Garofano, il RIS di Parma e i contatti al centro dell'inchiesta",
        "keywords": ["garofano", "marino", "mattei", "ris", "parma", "relazione", "contatti"],
        "topic": "Il lavoro del RIS di Parma su Garlasco, la figura di Luciano Garofano, i rapporti professionali contestati e le verifiche della procura.",
    },
    {
        "slug": "garlasco-garofano-04-accademia-forense-consulenze",
        "title": "L'Accademia forense, le consulenze e il caso Tulissi tra Udine e Pavia",
        "keywords": ["accademia", "forense", "tulissi", "udine", "consulente", "corte", "22 minuti"],
        "topic": "Le consulenze forensi, l'Accademia forense e le polemiche sui rapporti professionali portati all'attenzione delle corti.",
    },
    {
        "slug": "garlasco-garofano-05-sempio-impronta-33-dna",
        "title": "Andrea Sempio, l'impronta palmare 33 e il nodo del DNA sulle unghie",
        "keywords": ["sempio", "impronta", "33", "dna", "unghie", "tampone", "cantina", "muro"],
        "topic": "Gli accertamenti su Andrea Sempio: l'impronta palmare 33 sulle scale della cantina, il tampone del 2017 e la discussione sul DNA.",
    },
    {
        "slug": "garlasco-garofano-06-stasi-revisione-brescia",
        "title": "Alberto Stasi verso Brescia: le due istanze di revisione e la sentenza",
        "keywords": ["stasi", "alberto", "brescia", "revisione", "innocente", "sentenza", "colpevole"],
        "topic": "Le istanze di revisione della condanna di Alberto Stasi davanti alla Corte d'Appello di Brescia tra elementi nuovi e giudicato.",
    },
    {
        "slug": "garlasco-garofano-07-marco-poggi-intercettazioni",
        "title": "Marco Poggi, le intercettazioni del 2025 e i passaggi in procura",
        "keywords": ["poggi", "marco", "chiara", "intercettazione", "fermare", "famiglia", "computer"],
        "topic": "Le intercettazioni richiamate sui media attorno a Marco Poggi e alla famiglia, tra dichiarazioni pubbliche e atti dell'inchiesta.",
    },
    {
        "slug": "garlasco-garofano-08-archiviazione-2017-sei-indagati",
        "title": "L'archiviazione del 2017, i sei indagati e l'ipotesi di depistaggio",
        "keywords": ["archiviazione", "2017", "venditti", "sapone", "indagati", "depistaggio", "soldani", "grassi"],
        "topic": "Il fascicolo sull'archiviazione del 2017, i sei indagati iscritti dalla Procura di Pavia e le ipotesi investigative ancora al vaglio.",
    },
    {
        "slug": "garlasco-garofano-09-lovati-difese-tribunale",
        "title": "Massimo Lovati, le strategie difensive e lo scontro tra legali e media",
        "keywords": ["lovati", "avvocato", "avvocati", "difesa", "tribunale", "udienza", "procura"],
        "topic": "Le dichiarazioni dei difensori, il ruolo di Massimo Lovati e la distanza tra strategie mediatiche e accertamenti d'aula.",
    },
    {
        "slug": "garlasco-garofano-10-verita-processuale-2007-2027",
        "title": "Garlasco 2007-2027: vent'anni tra perizie, media e processo aperto",
        "keywords": ["garlasco", "omicidio", "pavia", "reperti", "perizie", "carabinieri", "giudice"],
        "topic": "Bilancio prudente di vent'anni del caso Garlasco: dalle prime perizie del 2007 ai procedimenti attesi tra Brescia e Pavia.",
    },
]

CAP_TEMPLATES = [
    "Nel passaggio successivo entriamo nel vivo di questo snodo: {clue}. Distinguiamo con chiarezza ciò che è dichiarazione di parte da ciò che risulta negli atti.",
    "Questo estratto richiama un punto molto discusso: {clue}. Ascoltiamo le parole pronunciate in trasmissione ricordando che solo il giudice valuta la rilevanza probatoria.",
    "Prima della prossima sequenza, fissiamo il contesto: {clue}. Ogni ricostruzione pubblica va sempre verificata sui verbali ufficiali e non trasformata in certezza anticipata.",
    "La clip seguente affronta direttamente questo aspetto: {clue}. Teniamo separati i procedimenti aperti a Brescia e a Pavia, nel pieno rispetto della presunzione di innocenza.",
    "Qui il confronto si sposta su un dettaglio preciso: {clue}. È una posizione espressa nel dibattito pubblico che va letta insieme al quadro documentale completo.",
]


def clean_clue(title: str) -> str:
    t = re.sub(r"[\"'«»]+", "", (title or "").strip())
    t = re.sub(r"\s+", " ", t)
    if len(t) > 75:
        t = t[:72].rsplit(" ", 1)[0]
    return t or "un passaggio chiave della vicenda"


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
) -> dict:
    candidates = [
        c for c in catalog
        if c["asset_id"] not in used_in_ep and (c.get("duration_ms") or 0) >= min_dur_ms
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
    catalog = []
    for c in raw_catalog:
        if not c.get("assembly_ready") or (c.get("duration_ms") or 0) < 10000:
            continue
        if any(c["asset_id"].startswith(p) for p in BAD_VIDEO_PREFIXES):
            continue
        txt = f"{c.get('title', '')} {c.get('name', '')}".lower()
        if any(ok in txt for ok in OFF_TOPIC_KWS):
            continue
        if not any(kw in txt for kw in ON_TOPIC_KWS):
            continue
        catalog.append(c)
    print(f"Clean on-topic catalog (>=10s, ready): {len(catalog)} clips")

    PAYLOADS_DIR.mkdir(parents=True, exist_ok=True)
    keep_slugs = {
        "garlasco-garofano-02-saviano-sistema-camorra-media",
        "garlasco-garofano-03-garofano-ris-contatti-2026",
        "garlasco-garofano-06-stasi-revisione-brescia",
        "garlasco-garofano-07-marco-poggi-intercettazioni",
    }

    global_use_count: dict[str, int] = {}

    # 1. Pick 50 unique Garofano/RIS/Marino intro clips (5 per episode, 100% unique globally)
    gar_keywords = ["garofano", "marino", "ris ", "accademia forense", "mattei"]
    gar_candidates = [
        c for c in catalog
        if any(kw in f"{c.get('title', '')} {c.get('name', '')}".lower() for kw in gar_keywords)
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

    # 2. Deal (cap, clip) pairs round-robin until every episode reaches TARGET_CLIP_AUDIO_MS (26.0 min) and MIN_BODY_PAIRS (21)
    while any(a["clip_ms"] < TARGET_CLIP_AUDIO_MS or len(a["pairs"]) < MIN_BODY_PAIRS for a in ep_allocs):
        for alloc in ep_allocs:
            if alloc["clip_ms"] >= TARGET_CLIP_AUDIO_MS and len(alloc["pairs"]) >= MIN_BODY_PAIRS:
                continue
            cap_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 15000, prefer_long=False)
            clip_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 20000, prefer_long=True)
            alloc["pairs"].append((cap_c, clip_c))
            alloc["clip_ms"] += clip_c["duration_ms"]

    unique_used = len(global_use_count)
    print(f"Unique clips used across batch: {unique_used} / {len(catalog)}")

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
                "reason": f"Serie 10 Garlasco/Garofano/Corona/Saviano Ep.{idx:02d}: 5 intro Garofano uniche, {len(alloc['pairs'])} coppie, Brian -8Hz +10%, effetti v13.",
            },
        }

        out_path = PAYLOADS_DIR / f"{slug}.generate.json"
        if slug not in keep_slugs:
            out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
        else:
            print(f"  [kept running] {out_path.name}")
        manifest.append({
            "episode": idx,
            "slug": slug,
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
