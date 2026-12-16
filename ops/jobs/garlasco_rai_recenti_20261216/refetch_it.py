#!/usr/bin/env python3
"""Rifà le trascrizioni in italiano dal server (language=it) e aggiorna indice.

Serve perche' il server, con source_language=en configurato, restituisce la
traccia inglese se non esiste la cache italiana in data/media/subtitles.
"""
import json
import os
import pathlib
import urllib.parse
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]


def fetch(url):
    params = urllib.parse.urlencode({"url": url, "language": "it"})
    req = urllib.request.Request(
        f"{BASE}/api/clips/transcript?{params}",
        headers={"X-Velox-Admin-Token": TOKEN},
    )
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.loads(r.read().decode())


def main():
    sources = json.loads((HERE / "sources.json").read_text())["garlasco"]
    index = []
    for url in sources["urls"]:
        vid = url.split("v=")[-1].split("&")[0]
        body = fetch(url)
        if not body.get("ok"):
            print("FAIL", vid, body.get("error"))
            index.append({
                "group": "garlasco", "video_id": vid, "ok": False,
                "language": body.get("language"),
                "error_class": body.get("error_class"),
            })
            continue
        doc = {
            "ok": True,
            "video_id": vid,
            "language": body.get("language"),
            "source_language": body.get("source_language") or body.get("language"),
            "source_type": body.get("source_type"),
            "is_original": body.get("is_original", True),
            "provider": body.get("provider") or "yt-dlp",
            "text": body.get("text") or "",
            "cues": body.get("cues") or [],
            "cue_count": body.get("cue_count") or len(body.get("cues") or []),
            "window": body.get("window") or {"start_sec": 0, "end_sec": 0},
            "_http_status": 200,
            "_attempts": body.get("attempts") or 1,
            "translated": bool(body.get("translated")),
        }
        out = HERE / "transcripts" / "garlasco" / f"{vid}.json"
        out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
        cues = doc["cues"]
        duration_s = 0
        if cues:
            duration_s = max((c.get("end_ms") or 0) for c in cues) // 1000
        index.append({
            "group": "garlasco", "video_id": vid, "ok": True,
            "language": doc["language"], "cues": len(cues),
            "chars": len(doc["text"]), "duration_s": duration_s,
        })
        print(f"OK {vid} lang={doc['language']} cues={len(cues)}")
    (HERE / "transcripts-index.json").write_text(
        json.dumps(index, indent=1, ensure_ascii=False) + "\n"
    )


if __name__ == "__main__":
    main()
