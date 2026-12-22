#!/usr/bin/env python3
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "tools"))
import latest_channel_videos as lcv

IDS = [
    "-TuZQVQ1DR8", "ZfcVfnYPMBo", "xkOdZvrjXjY", "0tibYn3xXHM",
    "BtwRqdCMGj4", "pN-Lj5G8Y2Y", "o1lKY-KZegY", "KHAlGKZEaHU",
    "LIz2GaZOkgs", "nSGgTISx3w0", "Mhk0zdEoJ2s", "pstZklJDFUo",
    "RKTem1p_gog", "dp-pPcmiWjw",
]

rows = []
for vid in IDS:
    meta = lcv.fetch_video_metadata(vid, lang="it")
    errs = lcv.validate_record(meta, vid)
    if errs:
        print("SKIP", vid, "; ".join(errs), file=sys.stderr)
        continue
    rows.append(meta)
    print("OK", vid, meta["upload_date"], meta["channel"], meta["title"][:80], file=sys.stderr)

rows.sort(key=lambda m: m["upload_date"], reverse=True)
doc = {
    "malanga": {
        "query": "Corrado Malanga intervista (canali autorevoli, non gossip)",
        "sort": "date",
        "lang": "it",
        "celebrity": "Corrado Malanga",
        "channel": "YouTube / canali tematici e istituzionali",
        "channels": [m["channel"] for m in rows],
        "folder_id": "1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv",
        "path": "Clips/Saggezza/Corrado Malanga",
        "urls": [m["webpage_url"] for m in rows],
        "titles": [m["title"] for m in rows],
        "durations": [m["duration"] for m in rows],
        "upload_dates": [m["upload_date"] for m in rows],
        "requested_for": ["Corrado Malanga / " + m["title"] for m in rows],
        "wave": "1",
        "wave_note": "Solo interviste mai processate, da canali tematici/autorevoli; esclusi gossip, clickbait e conferenze.",
        "selection_note": "ID verificati nuovi su catalogo e manifest locali il 2026-12-22; duplicati di stesse interviste eliminati.",
    }
}
errs = lcv.validate_sources(doc, require_folder=True, require_date_order=True)
if errs:
    print("ERRORI sources:", "; ".join(errs), file=sys.stderr)
    raise SystemExit(1)
out = pathlib.Path("ops/jobs/malanga_interviste_20261222/sources.json")
out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
print(f"scritto {out} con {len(rows)} video")
