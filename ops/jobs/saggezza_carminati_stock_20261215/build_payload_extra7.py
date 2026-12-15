#!/usr/bin/env python3
"""Build the extra-7 Carminati stock payload, 2026-12-15.

Operator rules for this batch:
- clip max 5 s (clip_duration_seconds = 5).
- max 30 s extraction per video: 6 clips x 5 s = 30 s.
- destination: Stock/Saggezza/Carminati/20261215-stock-extra7
  (folder 1OhvJqaLHQTO943eRoe-OVoi_TijZNedG, empty and dated).
  A stock run reconciles its destination, so this batch must NOT
  reuse 20261215-stock (144 clips already there).

HA2kPTZblwk is excluded: yt-dlp reports it unavailable in this country.
YVqsuj5G0wU is 31 s long, so its 30 s extraction covers almost all of it.
Total: 6 sources x 6 clips x 5 s = 36 clips, 180 s extracted.
"""
import json, pathlib

HERE = pathlib.Path(__file__).resolve().parent
SOURCES = [
    ("M48QEwyD6gI", 71, "RaiNews", "Nuova misura cautelare per Massimo Carminati mentre è in carcere"),
    ("YVqsuj5G0wU", 31, "Fatti & Avvenimenti TV", "Massimo Carminati minaccia operatore call center"),
    ("ZweF98SAHxA", 108, "SEGRETO PUBBLICO ARCHIVIO", "Massimo Carminati litiga per strada a Roma"),
    ("P_P5b54RSxI", 90, "Rai", "Nuovo arresto per Carminati, estorsione aggravata dal metodo mafioso - 1mattina News 15/12/2026"),
    ("JkO0XpxcmpQ", 78, "Il Fatto Quotidiano", "Mafia Capitale, blitz dei Ros: la cattura di Massimo Carminati nella sua casa a Sacrofano"),
    ("cLwUngiHhN4", 95, "Murders by neroCrime", "L'incontro tra Massimo Carminati, Michele Senese e Giandomenico De Pau ottimo servizio de La7"),
]
DEST = "1OhvJqaLHQTO943eRoe-OVoi_TijZNedG"
urls = [f"https://www.youtube.com/watch?v={v}" for v, _, _, _ in SOURCES]
payload = {
    "direct_urls": urls,
    "source_titles": {u: t for u, (_, _, _, t) in zip(urls, SOURCES)},
    "source_durations": {u: float(d) for u, (_, d, _, _) in zip(urls, SOURCES)},
    "target_total_duration_seconds": 30 * len(SOURCES),
    "target_duration_per_source_seconds": 30,
    "clips_per_source": 6,
    "clip_duration_seconds": 5,
    "download_mode": "sections_only",
    "drive_folder_id": DEST,
    "folder_name": "20261215-stock-extra7",
    "subfolder": "20261215-stock-extra7",
    "total_minutes": 3,
    "skip_unavailable_sources": True,
    "async": True,
    "persist": True,
}
(HERE / "carminati-extra7.stock-run.json").write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
meta = {"sources": [{"video_id": v, "duration_s": d, "channel": c, "title": t, "url": u} for (v, d, c, t), u in zip(SOURCES, urls)],
        "excluded": [{"video_id": "HA2kPTZblwk", "reason": "uploader has not made this video available in your country (yt-dlp probe, 2026-12-15)"}],
        "stock_folder_id": DEST,
        "stock_url": "https://drive.google.com/drive/folders/" + DEST,
        "first_batch_folder_id": "15slpJ03MBar_8gg3tlKI_9K8g441iXvn"}
(HERE / "sources-extra7.json").write_text(json.dumps(meta, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
clips = payload["clips_per_source"] * len(urls)
print(f"payload ok: {len(urls)} sorgenti x {payload['clips_per_source']} clip x 5s = {clips} clip, {payload['target_duration_per_source_seconds']}s per sorgente, totale {payload['target_total_duration_seconds']}s")
assert payload["clip_duration_seconds"] <= 5
assert payload["clips_per_source"] * payload["clip_duration_seconds"] <= 30
print("limiti ok: clip <=5s, estrazione <=30s per video")
