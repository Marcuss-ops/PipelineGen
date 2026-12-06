#!/usr/bin/env python3
"""Collect 20 Wikimedia Commons photos of Donald Trump Jr.

Read-only against the Commons API; writes images/ and sources.json in the job
folder. Selection round-robins across search queries and years so the set does
not come from a single event.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
import time
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
IMG_DIR = os.path.join(HERE, "images")
API = "https://commons.wikimedia.org/w/api.php"
UA = "VeloxStockBot/1.0 (ops@velox.local) stock-clip-builder"
QUERIES = [
    "Donald Trump Jr.",
    "Donald Trump Jr. 2024",
    "Donald Trump Jr. 2020",
    "Donald Trump Jr. 2018",
    "Donald Trump Jr. CPAC",
    "Donald Trump Jr. CPAC 2017",
    "Donald Trump Jr. 2016",
    "Donald Trump Jr. rally",
]
TARGET = 20
MIN_W, MIN_H = 1200, 800


def api(params):
    qs = urllib.parse.urlencode(params)
    req = urllib.request.Request(API + "?" + qs, headers={"User-Agent": UA})
    with urllib.request.urlopen(req, timeout=60) as resp:
        return json.load(resp)


def strip_html(value):
    return re.sub(r"<[^>]+>", "", value or "").strip()


def stem(title):
    s = title.lower().replace("file:", "")
    s = re.sub(r"\(cropped\)", "", s)
    s = re.sub(r"\.(jpg|jpeg|png)$", "", s)
    s = re.sub(r"[\s_-]*\d+$", "", s)
    return s.strip()


def collect():
    seen = {}
    seen_stems = set()
    per_query = {}
    for query in QUERIES:
        data = api({
            "action": "query",
            "generator": "search",
            "gsrsearch": query,
            "gsrnamespace": "6",
            "gsrlimit": "50",
            "prop": "imageinfo",
            "iiprop": "url|size|mime|sha1|extmetadata",
            "iiurlwidth": "2560",
            "format": "json",
        })
        rows = []
        for page in data.get("query", {}).get("pages", {}).values():
            info = (page.get("imageinfo") or [{}])[0]
            mime = info.get("mime", "")
            if mime not in ("image/jpeg", "image/png"):
                continue
            if "trump" not in page["title"].lower() or "jr" not in page["title"].lower():
                continue
            if (info.get("width") or 0) < MIN_W or (info.get("height") or 0) < MIN_H:
                continue
            sha1 = info.get("sha1") or page["title"]
            if sha1 in seen:
                continue
            title_stem = stem(page["title"])
            if title_stem in seen_stems:
                continue
            seen_stems.add(title_stem)
            meta = info.get("extmetadata", {})
            rows.append({
                "title": page["title"],
                "page": info.get("descriptionurl", ""),
                "url": info.get("thumburl") or info.get("url"),
                "width": info.get("width"),
                "height": info.get("height"),
                "sha1": sha1,
                "date": strip_html(meta.get("DateTimeOriginal", {}).get("value", "")),
                "license": strip_html(meta.get("LicenseShortName", {}).get("value", "")),
                "artist": strip_html(meta.get("Artist", {}).get("value", "")),
            })
            seen[sha1] = rows[-1]
        per_query[query] = rows

    # Round-robin across queries, preferring not-yet-used years.
    selected, used_years = [], {}
    pools = [list(v) for v in per_query.values()]
    while len(selected) < TARGET and any(pools):
        for pool in pools:
            if len(selected) >= TARGET:
                break
            if not pool:
                continue
            pick_idx = None
            for i, cand in enumerate(pool):
                year = (cand["date"] or "?")[:4]
                if used_years.get(year, 0) < 4:
                    pick_idx = i
                    break
            if pick_idx is None:
                pick_idx = 0
            cand = pool.pop(pick_idx)
            if cand["sha1"] in {s["sha1"] for s in selected} or cand["title"] in {s["title"] for s in selected}:
                continue
            year = (cand["date"] or "?")[:4]
            used_years[year] = used_years.get(year, 0) + 1
            selected.append(cand)
    return selected


def download(entry, path):
    req = urllib.request.Request(entry["url"], headers={"User-Agent": UA})
    for attempt in range(3):
        try:
            with urllib.request.urlopen(req, timeout=120) as resp, open(path, "wb") as out:
                while True:
                    chunk = resp.read(1 << 20)
                    if not chunk:
                        break
                    out.write(chunk)
            break
        except Exception:
            if attempt == 2:
                raise
            time.sleep(2)


def probe(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0",
        "-show_entries", "stream=width,height", "-of", "csv=p=0", path,
    ], text=True).strip()
    w, h = out.split(",")[:2]
    return int(w), int(h)


def main():
    os.makedirs(IMG_DIR, exist_ok=True)
    selected = collect()
    if len(selected) < TARGET:
        sys.exit(f"only {len(selected)} candidates found")
    manifest = []
    for i, entry in enumerate(selected, 1):
        dest = os.path.join(IMG_DIR, f"{i:02d}.jpg")
        download(entry, dest)
        w, h = probe(dest)
        with open(dest, "rb") as fh:
            digest = hashlib.sha256(fh.read()).hexdigest()
        entry.update({"file": f"images/{i:02d}.jpg", "bytes": os.path.getsize(dest),
                      "downloaded_width": w, "downloaded_height": h, "sha256": digest})
        manifest.append(entry)
        print(f"{i:02d} {w}x{h} {entry['license']:<12} {entry['title']}")
    with open(os.path.join(HERE, "sources.json"), "w") as fh:
        json.dump(manifest, fh, indent=2, ensure_ascii=False)
    print(f"wrote {len(manifest)} images + sources.json")


if __name__ == "__main__":
    main()
