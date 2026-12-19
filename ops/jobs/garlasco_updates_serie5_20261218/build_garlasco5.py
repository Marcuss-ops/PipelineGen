#!/usr/bin/env python3
"""Build 5 new Garlasco ITA longform payloads (35-50 min) with Dec 15-18 2026 case updates,
smooth rounded clip borders (source_frame), and 5 distinct light effects."""

import copy
import json
import random
import re
import subprocess
from pathlib import Path

REFACTORED = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored")
TEMPLATE_PATH = REFACTORED / "ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-06-garofano-modificato-pedali-stasi.generate.json"
OUT_DIR = REFACTORED / "ops/jobs/garlasco_updates_serie5_20261218/payloads"
GARLASCO_STOCK_FOLDER = "1-dCccX7QOvaAl8Pk-CJgxfLxMSMk6WEw"

TARGET_CLIP_AUDIO_MS = 1_500_000  # ~25 min of original clip audio + ~5 min raccordi + ~10 min epilogo = ~40 min
MIN_BODY_PAIRS = 22

EPISODES = [
    {
        "slug": "garlasco-upd-01-de-stefano-falsa-perizia",
        "title": "Garlasco, Svolta Clamorosa: Francesco De Stefano Indagato a Milano Per Falsa Perizia Sul DNA!",
        "topic": "L'iscrizione nel registro degli indagati del genetista Francesco De Stefano a Milano per falsa perizia sulla perizia DNA del 2014 in appello bis e il confronto con le nuove analisi.",
        "keywords": ["de stefano", "dna", "unghie", "albani", "perizia", "milano", "stasi", "genet"],
        "plate_color": "#1E293B",
        "plate_opacity": 0.68,
        "stroke_color": "#E2E8F0",
        "effects": [{"type": "vignette", "amount": 0.22, "radius": 0.8, "softness": 0.55}],
        "epilogue_extra": (
            "L’aggiornamento più pesante di metà dicembre riguarda il filone milanese sul DNA. "
            "Il 15 dicembre 2026 la Procura di Milano ha iscritto nel registro degli indagati il genetista "
            "Francesco De Stefano per l’ipotesi di falsa perizia, in seguito a un esposto della difesa di Alberto Stasi. "
            "La contestazione riguarda la perizia disposta nel 2014 in appello bis sui profili genetici estratti sotto le unghie di Chiara Poggi, "
            "oggi messa a confronto con le nuove elaborazioni tecniche citate nelle istanze di revisione, tra cui quelle affidate a Denise Albani. "
            "Come sempre, l’iscrizione nel registro degli indagati non equivale a una condanna e sarà la magistratura a valutare la fondatezza tecnica delle contestazioni."
        ),
    },
    {
        "slug": "garlasco-upd-02-garofano-interrogatorio-pavia",
        "title": "Garlasco, Garofano Davanti Ai PM Di Pavia: Scontro Sui Pedali Della Bici E Sul Lavoro Del RIS!",
        "topic": "L'interrogatorio del generale Luciano Garofano in Procura a Pavia il 16 dicembre 2026 sugli accertamenti del RIS di Parma e i pedali della bicicletta di Alberto Stasi.",
        "keywords": ["garofano", "ris", "pedali", "bici", "marino", "avato", "fabbri", "parma", "pavia"],
        "plate_color": "#7C2D12",
        "plate_opacity": 0.66,
        "stroke_color": "#FFFFFF",
        "effects": [{"type": "bloom", "radius": 18, "intensity": 0.42, "threshold": 0.78}],
        "epilogue_extra": (
            "Il 16 dicembre 2026 l’ex comandante del RIS di Parma Luciano Garofano si è presentato in Procura a Pavia "
            "per rispondere alle domande dei pubblici ministeri sul filone parallelo relativo alle analisi del 2007, "
            "tra cui gli accertamenti sui pedali della bicicletta di Alberto Stasi e la posizione del tenente colonnello Alberto Marino. "
            "Garofano ha respinto ogni accusa difendendo la correttezza del lavoro del reparto; nello stesso periodo sono stati sentiti come testimoni "
            "anche altri consulenti dell’epoca come Francesco Avato e Matteo Fabbri. "
            "Anche su questo capitolo vale la distinzione netta tra ipotesi investigative, dichiarazioni difensive e accertamenti giudiziari."
        ),
    },
    {
        "slug": "garlasco-upd-03-soldani-grassi-intercettazioni",
        "title": "Garlasco, Nuove Intercettazioni Sul 2017: Il Cellulare Distrutto Da Soldani E I Dialoghi Con Grassi!",
        "topic": "Le nuove intercettazioni del 17-18 dicembre 2026 sul filone archiviazione 2017: gli ex legali Federico Soldani e Simone Grassi, Silvio Sapone e Giuseppe Sempio.",
        "keywords": ["soldani", "grassi", "intercettaz", "cellulare", "2017", "sapone", "archiviazione", "pagat", "corruz"],
        "plate_color": "#111827",
        "plate_opacity": 0.72,
        "stroke_color": "#F59E0B",
        "effects": [{"type": "chromatic_aberration", "amount": 3}],
        "epilogue_extra": (
            "Tra il 17 e il 18 dicembre 2026 sono emerse nuove intercettazioni legate all’inchiesta della Procura di Pavia "
            "sull’archiviazione del 2017. Secondo quanto riferito dagli atti ripresi dalla stampa, l’ex legale di Andrea Sempio "
            "Federico Soldani avrebbe distrutto e gettato il proprio telefono cellulare prima di una perquisizione, "
            "mentre nelle conversazioni con l’altro ex legale Simone Grassi compaiono frasi di forte tensione sulle contestazioni in corso. "
            "L’inchiesta riguarda sei indagati a vario titolo tra cui Andrea Sempio, il padre Giuseppe, Silvio Sapone e gli ex difensori: "
            "ipotesi ancora tutte da verificare nel pieno rispetto della presunzione di innocenza."
        ),
    },
    {
        "slug": "garlasco-upd-04-impronta-33-udienza-2027",
        "title": "Garlasco, La Battaglia Sull’Impronta 33: Perché Sarà Decisiva All’Udienza Di Andrea Sempio!",
        "topic": "Lo scontro tecnico e giudiziario sull'impronta palmare 33 sul muro delle scale della cantina e il percorso verso l'udienza preliminare di Andrea Sempio del 25 febbraio 2027.",
        "keywords": ["impronta", "33", "cantina", "muro", "sempio", "riganti", "udienza", "febbraio", "minuzie"],
        "plate_color": "#1E3A8A",
        "plate_opacity": 0.66,
        "stroke_color": "#FFFFFF",
        "effects": [{"type": "scanlines", "amount": 0.14, "wavelength": 0.022}],
        "epilogue_extra": (
            "Sullo sfondo resta la sfida centrale dell’impronta palmare 33, la traccia repertata sul muro delle scale verso la cantina "
            "nel 2007. La Procura di Pavia la valorizza attribuendola ad Andrea Sempio sulla base di quindici minuzie dattiloscopiche, "
            "mentre la difesa ricorda che l’intonaco originale si era esaurito nelle vecchie analisi e annuncia battaglia tecnica "
            "su attribuzione, datazione e assenza di tracce ematiche. "
            "L’udienza preliminare davanti al GUP Luigi Riganti è fissata per il 25 febbraio 2027: solo allora si saprà "
            "se il procedimento approderà a processo."
        ),
    },
    {
        "slug": "garlasco-upd-05-revisione-stasi-brescia-2027",
        "title": "Garlasco, Corto Circuito Giudiziario: Revisione Di Stasi A Brescia E Processo A Sempio A Pavia!",
        "topic": "La doppia pista parallela tra la richiesta di revisione della condanna di Alberto Stasi a Brescia (PG Francesca Nanni) e il procedimento su Andrea Sempio a Pavia.",
        "keywords": ["revisione", "brescia", "nanni", "stasi", "pavia", "sempio", "sentenza", "cassazione", "corte"],
        "plate_color": "#0F172A",
        "plate_opacity": 0.70,
        "stroke_color": "#EF4444",
        "effects": [{"type": "noise", "amount": 0.04, "size": 2, "seed": 17, "animated": True}],
        "epilogue_extra": (
            "Il nodo più delicato resta l’incastro tra due binari giudiziari distinti. "
            "Da un lato c’è la Corte d’Appello di Brescia, chiamata a valutare l’ammissibilità delle richieste di revisione "
            "depositate il 30 novembre 2026 dalla procuratrice generale di Milano Francesca Nanni e dalla difesa di Alberto Stasi. "
            "Dall’altro c’è il Tribunale di Pavia, con l’udienza preliminare per Andrea Sempio fissata al 25 febbraio 2027. "
            "Le decisioni sull’ammissibilità a Brescia e sul rinvio a giudizio a Pavia rispondono a criteri giuridici diversi: "
            "nessuna anticipazione di stampa sostituisce il giudizio delle corti."
        ),
    },
]

CAP_TEMPLATES = [
    "Nel passaggio successivo restiamo sul caso Garlasco: {clue}. Ascoltiamo l'estratto ricordando di distinguere sempre le dichiarazioni di parte dagli atti accertati.",
    "Questa sequenza entra su un punto chiave: {clue}. Le parole pronunciate vanno lette insieme ai verbali e nel rispetto della presunzione di innocenza.",
    "Prima della prossima clip fissiamo il contesto: {clue}. Teniamo sempre separati i procedimenti di Brescia, Milano e Pavia senza anticipare le decisioni dei giudici.",
    "L'estratto che segue riguarda direttamente questo passaggio: {clue}. È una ricostruzione espressa nel dibattito pubblico che va verificata sui documenti ufficiali.",
    "Qui l'attenzione si sposta su un altro dettaglio della vicenda: {clue}. Valutiamo ciò che viene sostenuto dai protagonisti rispetto a quanto risulta nelle carte.",
]

SMOOTH_SOURCE_FRAME = {
    "border": {"width_px": 5, "color": "#EDEDED", "radius_px": 28},
    "stroke": {"width_px": 2, "color": "#FFFFFF"},
    "clip_radius_px": 22,
}


def fetch_garlasco_clips_from_pg() -> list[dict]:
    inv_path = Path("/home/pierone/.gemini/antigravity-cli/brain/a6b18a95-c47b-4cbd-9bcf-127d893eab33/scratch/clips_dedup.json")
    inv = json.loads(inv_path.read_text(encoding="utf-8"))
    pat = re.compile(r"^(yt_(.+?)_(\d+)_(\d+)_(v\d+))_")
    gar_ids: set[str] = set()
    def walk(n: dict) -> None:
        for f in n.get("files", []):
            p = f.get("path") or ""
            if any(p.startswith(x) for x in ("Saggezza/Garlasco/", "Saggezza/Garlasco Bugalalla/", "Crime/Chiara Poggi/")):
                m = pat.match(f.get("name", ""))
                if m:
                    gar_ids.add(m.group(1))
        for ch in n.get("children", []) or n.get("folders", []):
            walk(ch)
    walk(inv["tree"])

    sql = r"""
SELECT json_agg(row_to_json(t)) FROM (
  SELECT
    m.id AS asset_id,
    COALESCE(m.name, '') AS name,
    COALESCE(m.duration_ms, 0) AS duration_ms,
    COALESCE(m.source_video_id, '') AS video_id,
    COALESCE(m.metadata_json::jsonb->>'video_extradata_sha256', '') AS avcc,
    COALESCE(m.metadata_json::jsonb->>'video_gop_aligned', '') AS gop_aligned,
    COALESCE(m.metadata_json::jsonb->>'video_closed_gop', '') AS closed_gop,
    COALESCE(m.metadata_json::jsonb->>'video_first_frame_keyframe', '') AS kf,
    COALESCE(m.metadata_json::jsonb->>'video_has_b_frames', '') AS bframes,
    COALESCE(m.metadata_json::jsonb->>'video_level', '') AS vlevel,
    COALESCE(m.metadata_json::jsonb->>'video_width', '') AS vwidth,
    COALESCE(m.metadata_json::jsonb->>'video_height', '') AS vheight,
    m.created_at::text AS created_at
  FROM media_assets m
  WHERE m.source = 'youtube'
    AND m.media_type = 'video'
    AND m.lifecycle_state = 'ACTIVE'
    AND m.duration_ms >= 10000
    AND m.id LIKE 'yt_%'
    AND EXISTS (
      SELECT 1 FROM asset_text_tracks t
      WHERE t.asset_id = m.id AND t.text_kind = 'transcript' AND t.is_current = 1 AND t.status = 'READY'
    )
  ORDER BY m.created_at DESC
) t;
"""
    raw = subprocess.check_output(
        ["docker", "exec", "pipelinegen-postgres-test", "psql", "-U", "pipelinegen", "-d", "pipelinegen_media", "-At", "-c", sql],
        text=True,
    ).strip()
    rows = json.loads(raw) if raw else []
    ready = []
    for r in rows:
        if r.get("asset_id") not in gar_ids:
            continue
        if r.get("avcc") not in ("7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a",):
            continue
        if r.get("gop_aligned") != "true" or r.get("closed_gop") != "true" or r.get("kf") != "true":
            continue
        if r.get("bframes") != "0" or r.get("vlevel") != "4.0":
            continue
        if r.get("asset_id", "").startswith("yt_HHf3cejWd4A_"):
            continue
        ready.append(r)
    return ready


def clean_clue(title: str) -> str:
    t = re.sub(r"[\"'«»]+", "", (title or "").strip())
    t = re.sub(r"\s+", " ", t)
    if len(t) > 75:
        t = t[:72].rsplit(" ", 1)[0]
    return t or "un passaggio chiave del caso Garlasco"


def score_clip(clip: dict, keywords: list[str]) -> int:
    text = (clip.get("name") or "").lower()
    return sum(3 for kw in keywords if kw in text)


def pick_clip(catalog: list[dict], used_in_ep: set[str], global_count: dict[str, int], keywords: list[str], min_dur: int, prefer_long: bool) -> dict:
    cands = [c for c in catalog if c["asset_id"] not in used_in_ep and c["duration_ms"] >= min_dur]
    if not cands:
        raise RuntimeError(f"No clip with duration >= {min_dur}")
    cands.sort(
        key=lambda c: (
            -global_count.get(c["asset_id"], 0),
            score_clip(c, keywords),
            1 if "2026-12-18" in (c.get("created_at") or "") else 0,
            c["duration_ms"] if prefer_long else -c["duration_ms"],
        ),
        reverse=True,
    )
    chosen = cands[0]
    used_in_ep.add(chosen["asset_id"])
    global_count[chosen["asset_id"]] = global_count.get(chosen["asset_id"], 0) + 1
    return chosen


def main() -> None:
    tpl = json.loads(TEMPLATE_PATH.read_text(encoding="utf-8"))
    tpl_item = tpl["items"][0]
    epilogue_tpl = copy.deepcopy(tpl_item["script_params"]["segments"][-1])

    catalog = fetch_garlasco_clips_from_pg()
    print(f"Loaded {len(catalog)} assembly_ready canonical Garlasco clips from PostgreSQL")
    if len(catalog) < 80:
        raise RuntimeError(f"Too few assembly_ready Garlasco clips: {len(catalog)}")

    OUT_DIR.mkdir(parents=True, exist_ok=True)
    global_count: dict[str, int] = {}

    # Pick 25 unique short intro clips (5 per ep)
    short_cands = [c for c in catalog if 10000 <= c["duration_ms"] <= 20000]
    random.Random(20261218).shuffle(short_cands)
    if len(short_cands) < 25:
        raise RuntimeError(f"Need >=25 short intro clips, got {len(short_cands)}")
    intro_pool = short_cands[:25]
    for c in intro_pool:
        global_count[c["asset_id"]] = 1

    allocs = []
    for idx, ep in enumerate(EPISODES):
        intros = intro_pool[idx * 5 : (idx + 1) * 5]
        used = {c["asset_id"] for c in intros}
        clip_ms = sum(c["duration_ms"] for c in intros)
        allocs.append({"ep": ep, "intros": intros, "pairs": [], "used": used, "clip_ms": clip_ms})

    while any(a["clip_ms"] < TARGET_CLIP_AUDIO_MS or len(a["pairs"]) < MIN_BODY_PAIRS for a in allocs):
        for a in allocs:
            if a["clip_ms"] >= TARGET_CLIP_AUDIO_MS and len(a["pairs"]) >= MIN_BODY_PAIRS:
                continue
            cap_c = pick_clip(catalog, a["used"], global_count, a["ep"]["keywords"], 22000, prefer_long=False)
            clip_c = pick_clip(catalog, a["used"], global_count, a["ep"]["keywords"], 18000, prefer_long=True)
            a["pairs"].append((cap_c, clip_c))
            a["clip_ms"] += clip_c["duration_ms"]

    manifest = []
    for idx, a in enumerate(allocs, start=1):
        ep = a["ep"]
        slug = ep["slug"]
        proj = slug.replace("-", "_")
        segs = []
        all_ids = []

        for j, c in enumerate(a["intros"], start=1):
            aid = c["asset_id"]
            title = (c["name"] or aid).strip()
            all_ids.append(aid)
            segs.append({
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
        for j, (cap_c, clip_c) in enumerate(a["pairs"]):
            ctitle = (clip_c["name"] or clip_c["asset_id"]).strip()
            clue = clean_clue(ctitle)
            cap_text = CAP_TEMPLATES[(idx + j) % len(CAP_TEMPLATES)].format(clue=clue)
            wcount = len(cap_text.split())
            narration_words += wcount
            all_ids.append(cap_c["asset_id"])
            segs.append({
                "id": f"cap-{j+1:02d}",
                "kind": "narration",
                "topic": f"Raccordo: {clue}",
                "source_text": cap_text,
                "target_words": wcount,
                "clip_ids": [cap_c["asset_id"]],
                "duration_ms": cap_c["duration_ms"],
                "overlay_categories": {"phrases": "disabled"},
            })
            all_ids.append(clip_c["asset_id"])
            segs.append({
                "id": f"clip-{j+1:02d}",
                "kind": "clip",
                "topic": ctitle,
                "source_text": ctitle,
                "clip_ids": [clip_c["asset_id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": clip_c["duration_ms"],
                "overlay_categories": {"phrases": "disabled"},
            })

        ep_seg = copy.deepcopy(epilogue_tpl)
        ep_seg["topic"] = f"Epilogo completo finale Ep.{idx:02d}: aggiornamenti 15-18 dicembre 2026"
        ep_seg["source_text"] = ep["epilogue_extra"] + "\n\n" + ep_seg["source_text"]
        ep_seg["target_words"] = len(ep_seg["source_text"].split())
        ep_seg["stock_folder_id"] = GARLASCO_STOCK_FOLDER
        ep_seg["stock_folder_link"] = f"https://drive.google.com/drive/folders/{GARLASCO_STOCK_FOLDER}"
        segs.append(ep_seg)
        total_words = narration_words + ep_seg["target_words"]

        item = copy.deepcopy(tpl_item)
        item["id"] = proj
        item["project"] = proj
        item["title"] = ep["title"]
        item["source"]["topic"] = ep["topic"]
        item["source"]["source_text"] = (
            "Brief fattuale aggiornato al 18 dicembre 2026. "
            "15 dicembre: prof. Francesco De Stefano indagato dalla Procura di Milano per falsa perizia sulla perizia DNA del 2014 (appello bis) vs nuove analisi Denise Albani. "
            "16 dicembre: Luciano Garofano ascoltato in Procura a Pavia sui rilievi del RIS e i pedali della bici di Stasi (testi Avato e Fabbri). "
            "17-18 dicembre: nuove intercettazioni sul filone archiviazione 2017 con gli ex legali Federico Soldani (cellulare distrutto prima della perquisizione) e Simone Grassi. "
            "Udienza preliminare Andrea Sempio fissata al 25 febbraio 2027 (GUP Luigi Riganti); impronta palmare 33 al centro del confronto. "
            "Richiesta di revisione Stasi depositata il 30 novembre 2026 presso la Corte d'Appello di Brescia (PG Francesca Nanni + difesa). "
            "Tutti i procedimenti sono distinti e vige la presunzione di innocenza."
        )
        item["source"]["clip_ids"] = all_ids
        item["source"]["num_clips"] = len(all_ids)
        item["script_params"]["target_words"] = total_words
        item["script_params"]["min_total_words"] = max(500, total_words - 150)
        item["script_params"]["max_total_words"] = total_words + 200
        item["script_params"]["min_duration_ms"] = 1800000  # 30m floor
        item["script_params"]["max_duration_ms"] = 3300000  # 55m ceiling (target 35-50m)
        item["script_params"]["segments"] = segs

        r = item["output"]["render"]
        r["drive_subfolder_name"] = f"{slug}-20261218"
        r["source_frame"] = copy.deepcopy(SMOOTH_SOURCE_FRAME)
        r["effects"] = copy.deepcopy(ep["effects"])
        st = r["subtitles"]["style"]
        st["color"] = "#FFFFFF"
        st["stroke"] = {"color": ep["stroke_color"], "width": 2}
        st["background"]["color"] = ep["plate_color"]
        st["background"]["opacity"] = ep["plate_opacity"]

        item["output"]["stock_bindings"] = [
            {
                "scene_id": "epilogo-finale",
                "segment_id": "epilogo-finale",
                "source": "drive",
                "folder_id": GARLASCO_STOCK_FOLDER,
                "folder_link": f"https://drive.google.com/drive/folders/{GARLASCO_STOCK_FOLDER}",
                "start_ms": 0,
                "end_ms": 5000,
                "fallback": False,
            }
        ]

        payload = {
            "version": 3,
            "preset": "custom",
            "correlation_id": f"{slug}-20261218",
            "force_refresh": False,
            "final_job": True,
            "items": [item],
            "allow_script_overlap": True,
            "script_overlap_authorization": {
                "operator": "pierone",
                "reference": f"{slug}-20261218",
                "reason": f"Serie 5 Garlasco aggiornamenti 15-18 dic 2026 Ep.{idx:02d}: bordi smussati, effetto leggero {ep['effects'][0]['type']}, epilogo stock Garlasco, bgm6 chill.",
            },
        }
        out_path = OUT_DIR / f"{slug}.generate.json"
        out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False), encoding="utf-8")
        est_min = a["clip_ms"] / 60000.0 + total_words / 160.0
        manifest.append({
            "episode": idx,
            "slug": slug,
            "effect": ep["effects"],
            "segments": len(segs),
            "clips": len(all_ids),
            "clip_audio_min": round(a["clip_ms"] / 60000.0, 2),
            "words": total_words,
            "est_total_min": round(est_min, 1),
            "payload": str(out_path),
        })
        print(f"Ep.{idx:02d} -> {out_path.name} | effect={ep['effects'][0]['type']} | segs={len(segs)} clips={len(all_ids)} clip_audio={a['clip_ms']/60000:.1f}m words={total_words} est={est_min:.1f}m")

    (OUT_DIR.parent / "manifest.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False), encoding="utf-8")
    print(f"Unique clips used across 5 episodes: {len(global_count)} / {len(catalog)}")


if __name__ == "__main__":
    main()
