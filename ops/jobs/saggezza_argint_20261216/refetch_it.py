#!/usr/bin/env python3
"""Scarica le trascrizioni in italiano originale dal server (language=it).

Accetta solo tracce italiane originali (language/source_language it, non
tradotte). I video senza sottotitoli italiani restano ok:false e vengono
trascritti in seguito con Whisper (italiano).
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
GROUP = "argint"


def fetch(url):
    params = urllib.parse.urlencode({"url": url, "language": "it"})
    req = urllib.request.Request(
        f"{BASE}/api/clips/transcript?{params}",
        headers={"X-Velox-Admin-Token": TOKEN},
    )
    with urllib.request.urlopen(req, timeout=180) as r:
        return json.loads(r.read().decode())


def is_italian_original(body):
    lang = str(body.get("language") or "").lower()
    src = str(body.get("source_language") or "").lower()
    return (lang.startswith("it") and src.startswith("it")
            and body.get("is_original") is not False and not body.get("translated"))


def main():
    sources = json.loads((HERE / "sources.json").read_text())[GROUP]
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
            print("FAIL", vid, exc.code, detail[:120], flush=True)
            index.append({
                "group": GROUP, "url": url, "title": title, "video_id": vid,
                "ok": False, "language": None, "source_language": None,
                "error_class": "SUBTITLES_UNAVAILABLE" if exc.code == 404 else f"HTTP_{exc.code}",
                "http_status": exc.code,
                "retryable": exc.code in (408, 429, 500, 502, 503, 504),
                "detail": detail[:300],
            })
            continue
        if not body.get("ok") or not is_italian_original(body):
            print("FAIL", vid, body.get("language"), body.get("source_language"),
                  body.get("error"), flush=True)
            index.append({
                "group": GROUP, "url": url, "title": title, "video_id": vid,
                "ok": False, "language": body.get("language"),
                "source_language": body.get("source_language"),
                "error_class": body.get("error_class") or "SUBTITLES_UNAVAILABLE",
                "http_status": body.get("_http_status"),
                "retryable": bool(body.get("retryable")),
                "detail": str(body.get("error") or f"lingua {body.get('language')}")[:300],
            })
            continue
        doc = {
            "ok": True, "video_id": vid,
            "language": "it",
            "source_language": "it",
            "source_type": body.get("source_type") or "youtube_subtitle",
            "is_original": True,
            "translated": False,
            "provider": body.get("provider") or "yt-dlp",
            "text": body.get("text") or "",
            "cues": body.get("cues") or [],
            "cue_count": body.get("cue_count") or len(body.get("cues") or []),
            "window": body.get("window") or {"start_sec": 0, "end_sec": 0},
            "_http_status": 200,
            "_attempts": body.get("attempts") or 1,
        }
        out = HERE / "transcripts" / GROUP / f"{vid}.json"
        out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
        cues = doc["cues"]
        index.append({
            "group": GROUP, "url": url, "title": title, "video_id": vid,
            "ok": True, "language": "it", "source_language": "it",
            "source_type": doc["source_type"], "cues": len(cues),
            "chars": len(doc["text"]), "translated": False,
        })
        print(f"OK   {vid} lang=it cues={len(cues)}", flush=True)
    (HERE / "transcripts-index.json").write_text(
        json.dumps(index, indent=1, ensure_ascii=False) + "\n"
    )
    failed = [r["video_id"] for r in index if not r.get("ok")]
    print(f"index: {len(index)} ok={len(index)-len(failed)} failed={failed}")


if __name__ == "__main__":
    main()
