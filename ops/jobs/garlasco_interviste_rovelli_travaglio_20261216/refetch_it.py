#!/usr/bin/env python3
"""Rifà le trascrizioni in italiano dal server (language=it) e aggiorna indice.

Serve perche' il server, con source_language=en configurato, restituisce la
traccia inglese se non esiste la cache italiana in data/media/subtitles.
"""
import json
import os
import pathlib
import urllib.error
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
    titles = sources.get("titles") or [""] * len(sources["urls"])
    index = []
    for url, title in zip(sources["urls"], titles):
        vid = url.split("v=")[-1].split("&")[0]
        try:
            body = fetch(url)
        except urllib.error.HTTPError as exc:
            detail = ""
            try:
                detail = json.loads(exc.read().decode(errors="replace")).get("error", "")
            except Exception:
                pass
            print("FAIL", vid, exc.code, detail[:120])
            index.append({
                "group": "garlasco", "url": url, "title": title,
                "video_id": vid, "ok": False,
                "language": None, "source_language": None,
                "error_class": "SUBTITLES_UNAVAILABLE" if exc.code == 404 else f"HTTP_{exc.code}",
                "http_status": exc.code, "retryable": exc.code in (408, 429, 500, 502, 503, 504),
                "detail": detail[:300],
            })
            continue
        if not body.get("ok"):
            print("FAIL", vid, body.get("error"))
            index.append({
                "group": "garlasco", "url": url, "title": title,
                "video_id": vid, "ok": False,
                "language": body.get("language"),
                "error_class": body.get("error_class"),
                "http_status": body.get("_http_status"),
                "retryable": body.get("retryable"),
                "detail": str(body.get("error") or "")[:300],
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
            "group": "garlasco", "url": url, "title": title,
            "video_id": vid, "ok": True,
            "language": doc["language"], "cues": len(cues),
            "chars": len(doc["text"]), "duration_s": duration_s,
        })
        print(f"OK {vid} lang={doc['language']} cues={len(cues)}")
    (HERE / "transcripts-index.json").write_text(
        json.dumps(index, indent=1, ensure_ascii=False) + "\n"
    )


if __name__ == "__main__":
    main()
