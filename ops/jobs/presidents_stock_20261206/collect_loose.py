#!/usr/bin/env python3
"""Fallback di raccolta senza OpenCV per i soggetti rimasti vuoti.

Filtra solo per dimensione e presenza del cognome nel titolo Commons, scarica
fino a TARGET immagini e scrive sources.json + ATTRIBUTION.md nello stesso
formato di run_subject.py (cosi' render_only.py li puo' usare).
"""
import hashlib
import json
import os
import re
import sys
import time
import unicodedata
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
API = "https://commons.wikimedia.org/w/api.php"
UA = "VeloxStockBot/1.0 (ops@velox.local) presidents-stock-fallback"
TARGET = 12
MIN_W, MIN_H = 500, 400

VARIANTS = {
    "trump__marla_maples": ["Marla Maples", "Marla Trump", "Marla Ann Maples"],
    "bush_sr__dorothy_bush_koch": ["Dorothy Bush Koch", "Doro Bush Koch", "Dorothy Bush"],
}
SURNAME = {
    "trump__marla_maples": ["maples", "trump"],
    "bush_sr__dorothy_bush_koch": ["bush", "koch"],
}
EXCLUDES = ["statue", "grave", "tomb", "stamp", "coin", "signature", "cartoon",
            "logo", "seal", "memorial", "monument", "aircraft", "ship", "school",
            "building", "church", "cemetery", "sign"]


def norm(text):
    text = unicodedata.normalize("NFKD", text or "")
    text = "".join(c for c in text if not unicodedata.combining(c))
    return " ".join(re.sub(r"[^a-z0-9]+", " ", text.lower()).split())


def api(params):
    req = urllib.request.Request(API + "?" + urllib.parse.urlencode(params),
                                 headers={"User-Agent": UA})
    for attempt in range(4):
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return json.load(resp)
        except Exception:
            time.sleep(2 * (attempt + 1))
    return {}


def strip_html(value):
    return re.sub(r"<[^>]+>", "", value or "").strip()


def candidates(key):
    out, seen = [], set()
    for query in VARIANTS[key]:
        data = api({"action": "query", "generator": "search", "gsrsearch": query,
                    "gsrnamespace": "6", "gsrlimit": "40", "prop": "imageinfo",
                    "iiprop": "url|size|mime|sha1|extmetadata", "iiurlwidth": "2560",
                    "format": "json"})
        for page in data.get("query", {}).get("pages", {}).values():
            info = (page.get("imageinfo") or [{}])[0]
            if info.get("mime") not in ("image/jpeg", "image/png"):
                continue
            if (info.get("width") or 0) < MIN_W or (info.get("height") or 0) < MIN_H:
                continue
            title = norm(page["title"])
            if not any(s in title for s in SURNAME[key]):
                continue
            if any(re.search(r"\b" + re.escape(x) + r"\b", title) for x in EXCLUDES):
                continue
            sha = info.get("sha1") or page["title"]
            if sha in seen:
                continue
            seen.add(sha)
            meta = info.get("extmetadata", {})
            out.append({
                "title": page["title"], "page": info.get("descriptionurl", ""),
                "url": info.get("thumburl") or info.get("url"),
                "width": info.get("width"), "height": info.get("height"), "sha1": sha,
                "date": strip_html(meta.get("DateTimeOriginal", {}).get("value", "")),
                "license": strip_html(meta.get("LicenseShortName", {}).get("value", "")),
                "artist": strip_html(meta.get("Artist", {}).get("value", "")),
            })
        if len(out) >= TARGET:
            break
    return out[:TARGET]


def download(entry, path):
    req = urllib.request.Request(entry["url"], headers={"User-Agent": UA})
    for attempt in range(5):
        try:
            with urllib.request.urlopen(req, timeout=120) as resp, open(path, "wb") as fh:
                while True:
                    chunk = resp.read(1 << 20)
                    if not chunk:
                        break
                    fh.write(chunk)
            return True
        except Exception:
            time.sleep(3 * (attempt + 1))
    return False


def main():
    key = sys.argv[1]
    out_dir = os.path.join(HERE, key)
    os.makedirs(os.path.join(out_dir, "images"), exist_ok=True)
    rows = candidates(key)
    print(f"{key}: {len(rows)} candidati")
    kept, sources = 0, []
    for row in rows:
        dest = os.path.join(out_dir, "images", f"{kept + 1:02d}.jpg")
        if not download(row, dest):
            continue
        kept += 1
        with open(dest, "rb") as fh:
            row["sha256"] = hashlib.sha256(fh.read()).hexdigest()
        row["file"] = f"images/{kept:02d}.jpg"
        sources.append(row)
        time.sleep(1.0)
        if kept >= TARGET:
            break
    print(f"{key}: scaricate {kept}")
    if kept < 3:
        json.dump({"key": key, "status": "empty", "found": kept},
                  open(os.path.join(out_dir, "state.json"), "w"), indent=2)
        return
    json.dump(sources, open(os.path.join(out_dir, "sources.json"), "w"),
              indent=2, ensure_ascii=False)
    with open(os.path.join(out_dir, "ATTRIBUTION.md"), "w") as fh:
        fh.write(f"# Attribuzione — {key}\n\nImmagini da Wikimedia Commons.\n\n"
                 "| # | File | Titolo | Autore | Licenza | Pagina |\n|---|---|---|---|---|---|\n")
        for i, m in enumerate(sources, 1):
            fh.write(f"| {i:02d} | `images/{i:02d}.jpg` | {m['title'][5:]} | "
                     f"{(m['artist'] or 'sconosciuto').replace('|', '/')} | "
                     f"{m['license']} | {m['page']} |\n")


if __name__ == "__main__":
    main()
