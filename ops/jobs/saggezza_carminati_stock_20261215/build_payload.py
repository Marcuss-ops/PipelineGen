#!/usr/bin/env python3
"""Build the Carminati stock payload, 2026-12-15.

Rules from the operator request:
- 12 distinct interviews (10-15 requested).
- clip max 5 s (clip_duration_seconds = 5).
- max 60 s extraction per interview: 12 clips x 5 s = 60 s
  (target_duration_per_source_seconds = 60).
- destination: Stock/Saggezza/Carminati/20261215-stock
  (folder 15slpJ03MBar_8gg3tlKI_9K8g441iXvn), never the group folder.
Total: 12 sources x 12 clips x 5 s = 144 clips, 720 s extracted.
"""
import json, pathlib

HERE = pathlib.Path(__file__).resolve().parent
SOURCES = [
    ("u4-tSOM29og", 717, "Spazio70", "Massimo Carminati parla di Romanzo criminale e Suburra"),
    ("BqNbMx_UYnI", 810, "Spazio70", "Massimo Carminati: «A 20 anni ero molto più bello di Scamarcio»"),
    ("MGz63Mn5qQA", 970, "Italia Mistero", "Massimo Carminati 1 (il valico)"),
    ("KLYaxwcr6RY", 810, "Bosco Arancio", "Paolo Mondani (Report) e l'incontro con Carminati - #MafiaCapitale - Piazza Pulita 8 dic 2014"),
    ("XomBMNGuBF8", 1072, "Spazio70", "Massimo Carminati al processo Banda della Magliana: «Conoscevo solo Giuseppucci»"),
    ("-afRW6oAhoo", 5967, "Jeantoneria Podcast", "LA VERA STORIA di MASSIMO CARMINATI con Lirio Abbate - EP.83 Jeantoneria Podcast."),
    ("IP1qA-UZA3A", 6371, "identikitblog", "Massimo Carminati: risponde alle domande del pubblico ministero"),
    ("jPL4NpxJ1BQ", 6434, "Archivio Criminale - Storie vere dal crimine", "MASSIMO CARMINATI: «LA GUERRA CON IL MONDO NON È FINITA» | MAFIA CAPITALE - PARTE 1"),
    ("thd4hMPNxks", 5281, "Storie Nere d'Italia", "Massimo Carminati al processo Mafia Capitale: i politici e il «mondo di mezzo»"),
    ("723aZJhoudw", 7417, "Archivio Criminale - Storie vere dal crimine", "MASSIMO CARMINATI E MAFIA CAPITALE"),
    ("9jwKuvoQCxg", 6221, "Archivio Criminale - Storie vere dal crimine", "MI ACCUSAVANO DI TUTTO ANCHE MENTRE ERO IN CARCERE: PARLA CARMINATI AL PROCESSO MAFIA CAPITALE"),
    ("oJltFLoX1U0", 7206, "Lirio Abbate", "L' UOMO NERO - storia di Massimo Carminati di Lirio Abbate e Guy Chiappaventi"),
]
DEST = "15slpJ03MBar_8gg3tlKI_9K8g441iXvn"
urls = [f"https://www.youtube.com/watch?v={v}" for v, _, _, _ in SOURCES]
payload = {
    "direct_urls": urls,
    "source_titles": {u: t for u, (_, _, _, t) in zip(urls, SOURCES)},
    "source_durations": {u: float(d) for u, (_, d, _, _) in zip(urls, SOURCES)},
    "target_total_duration_seconds": 60 * len(SOURCES),
    "target_duration_per_source_seconds": 60,
    "clips_per_source": 12,
    "clip_duration_seconds": 5,
    "download_mode": "sections_only",
    "drive_folder_id": DEST,
    "folder_name": "20261215-stock",
    "subfolder": "20261215-stock",
    "total_minutes": 12,
    "skip_unavailable_sources": True,
    "async": True,
    "persist": True,
}
(HERE / "carminati.stock-run.json").write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
meta = {"sources": [{"video_id": v, "duration_s": d, "channel": c, "title": t, "url": u} for (v, d, c, t), u in zip(SOURCES, urls)],
        "stock_folder_id": DEST, "stock_url": "https://drive.google.com/drive/folders/" + DEST,
        "clips_folder_id": "15np7pWsPZgpMQ6qXwrR0-NNiBSKZdZx1",
        "clips_subfolder_id": "1gMOOwyoj18RZbZG5rmzXsA8jfcyMlEp3",
        "group_stock_folder_id": "1KFZ99aHy5gxuFbLPxq2VY8ubMPy-IzJ5",
        "group_clips_folder_id": "15np7pWsPZgpMQ6qXwrR0-NNiBSKZdZx1"}
(HERE / "sources.json").write_text(json.dumps(meta, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
clips = payload["clips_per_source"] * len(urls)
print(f"payload ok: {len(urls)} sorgenti x {payload['clips_per_source']} clip x 5s = {clips} clip, {payload['target_duration_per_source_seconds']}s per sorgente, totale {payload['target_total_duration_seconds']}s")
assert payload["clip_duration_seconds"] <= 5
assert payload["clips_per_source"] * payload["clip_duration_seconds"] <= 60
print("limiti ok: clip <=5s, estrazione <=60s per intervista")
