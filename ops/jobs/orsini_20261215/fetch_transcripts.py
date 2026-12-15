#!/usr/bin/env python3
"""Scarica le trascrizioni delle interviste e le salva per la selezione editoriale.

Uso (dentro scripts/with-velox-auth):
    python3 ops/jobs/saggezza_interviste_20261213/fetch_transcripts.py

Per ogni sorgente prova prima `language=it`, poi `language=en`, poi senza
parametro. Scarta i testi troppo corti o in lingua non utile (es. auto-caption
tradotte in `aa-IT`). Scrive `transcripts/<gruppo>/<video_id>.json` e
`transcripts-index.json`.
"""
import json
import os
import re
import sys
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
HERE = os.path.dirname(os.path.abspath(__file__))
BAD_LANGS = {"aa", "aa-IT", "ceb", "haw", "hmn"}


def video_id(url: str) -> str:
    m = re.search(r"v=([A-Za-z0-9_-]{6,})", url)
    return m.group(1) if m else url.rsplit("/", 1)[-1]


def fetch(url: str, language):
    params = {"url": url}
    if language:
        params["language"] = language
    q = urllib.parse.urlencode(params)
    req = urllib.request.Request(
        f"{BASE}/api/clips/transcript?{q}", headers={"X-Velox-Admin-Token": TOKEN}
    )
    try:
        with urllib.request.urlopen(req, timeout=600) as r:
            return json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        body = e.read().decode(errors="replace")[:200]
        return {"ok": False, "error": f"HTTP {e.code}: {body}"}
    except Exception as e:  # noqa: BLE001 - rete/timeout, si riporta e basta
        return {"ok": False, "error": f"{type(e).__name__}: {e}"}


def usable(d: dict) -> bool:
    if not d.get("ok"):
        return False
    if d.get("language") in BAD_LANGS:
        return False
    cues = d.get("cues") or []
    return len(cues) >= 8 and len(d.get("text") or "") >= 400


def one(group: str, url: str, title: str) -> dict:
    vid = video_id(url)
    path = os.path.join(HERE, "transcripts", group, f"{vid}.json")
    if os.path.exists(path):
        d = json.load(open(path))
        return {"group": group, "url": url, "title": title, "video_id": vid,
                "ok": True, "language": d.get("language"),
                "cues": len(d.get("cues") or []), "cached": True}
    last = {}
    for lang in ("it", "en", None):
        d = fetch(url, lang)
        last = d
        if usable(d):
            os.makedirs(os.path.dirname(path), exist_ok=True)
            json.dump(d, open(path, "w"))
            return {"group": group, "url": url, "title": title, "video_id": vid,
                    "ok": True, "language": d.get("language"),
                    "cues": len(d.get("cues") or [])}
    return {"group": group, "url": url, "title": title, "video_id": vid,
            "ok": False, "error": last.get("error") or f"lingua {last.get('language')}",
            "language": last.get("language"), "cues": len(last.get("cues") or [])}


def main() -> int:
    src = json.load(open(os.path.join(HERE, "sources.json")))
    jobs = []
    for group, v in src.items():
        if not isinstance(v, dict) or "urls" not in v: continue
        for url, title in zip(v["urls"], v["titles"]):
            jobs.append((group, url, title or ""))
    with ThreadPoolExecutor(max_workers=4) as ex:
        results = list(ex.map(lambda a: one(*a), jobs))
    json.dump(results, open(os.path.join(HERE, "transcripts-index.json"), "w"), indent=1)
    ok = [r for r in results if r["ok"]]
    print(f"ok {len(ok)}/{len(results)}")
    for g, v in src.items():
        if not isinstance(v, dict) or "urls" not in v: continue
        rs = [r for r in results if r["group"] == g]
        print(f"  {g:12s} ok {sum(r['ok'] for r in rs)}/{len(rs)}")
    for r in results:
        if not r["ok"]:
            print("  KO", r["group"], r["video_id"], str(r.get("error"))[:90])
    return 0


if __name__ == "__main__":
    sys.exit(main())
