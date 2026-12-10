#!/usr/bin/env python3
"""Read-only probe: how many catalogue-eligible images does Wikimedia hold per person?

Counts, per person:
  - file-namespace search hits whose title states the full name (deterministic identity)
  - article lead image
  - Commons category members (depth 0 and depth 1 subcategories)
and how many of those meet the catalog minimum (long side >= 800, >= 400k px).

Nothing is downloaded or written to the catalog.
"""
import json
import sys
import time
import unicodedata
import urllib.error
import urllib.parse
import urllib.request

UA = {"User-Agent": "PipelineGen/1.0 (entity image catalog probe; contact admin)",
      "Api-User-Agent": "PipelineGen/1.0 (entity image catalog probe; contact admin)"}
MIN_SIDE = 800
MIN_PIXELS = 400_000
ALLOWED_MIME = {"image/jpeg", "image/png", "image/webp"}
_last = [0.0]


def get(url, tries=4):
    for attempt in range(tries):
        wait = 1.0 - (time.time() - _last[0])
        if wait > 0:
            time.sleep(wait)
        _last[0] = time.time()
        req = urllib.request.Request(url, headers=UA)
        try:
            with urllib.request.urlopen(req, timeout=40) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as err:
            if err.code in (429, 500, 502, 503) and attempt < tries - 1:
                delay = err.headers.get("Retry-After")
                time.sleep(min(float(delay) if delay and delay.isdigit() else 5 * (attempt + 1), 20))
                continue
            raise
    raise RuntimeError("unreachable")


def tokens(value):
    decomposed = unicodedata.normalize("NFD", value.lower())
    out, cur = [], []
    for ch in decomposed:
        if unicodedata.category(ch) == "Mn":
            continue
        if ch.isalnum():
            cur.append(ch)
        elif cur:
            out.append("".join(cur))
            cur = []
    if cur:
        out.append("".join(cur))
    return out


def name_stated(file_title, name):
    have = tokens(file_title.replace("File:", ""))
    want = tokens(name)
    if not want or len(have) < len(want):
        return False
    pool = list(have)
    for token in want:
        if token not in pool:
            return False
        pool.remove(token)
    return True


def article_images(lang, name):
    params = {"action": "query", "format": "json", "formatversion": "2",
              "redirects": "1", "titles": name, "prop": "pageimages|images",
              "piprop": "name|original", "imlimit": "200"}
    payload = get(f"https://{lang}.wikipedia.org/w/api.php?" + urllib.parse.urlencode(params))
    pages = payload.get("query", {}).get("pages", [])
    if not pages or pages[0].get("missing"):
        return None, [], []
    page = pages[0]
    title = page["title"]
    files = [i["title"] for i in page.get("images", []) if i["title"].lower().startswith("file:")]
    lead = page.get("original") or {}
    return title, files, [lead] if lead.get("source") else []


def imageinfo(titles):
    out = {}
    for start in range(0, len(titles), 50):
        batch = titles[start:start + 50]
        params = {"action": "query", "format": "json", "formatversion": "2",
                  "prop": "imageinfo", "iiprop": "url|size|mime",
                  "titles": "|".join(batch)}
        payload = get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        for page in payload.get("query", {}).get("pages", []):
            info = (page.get("imageinfo") or [{}])[0]
            if page.get("missing") or not info.get("url"):
                continue
            out[page["title"]] = {"url": info["url"], "width": info.get("width", 0),
                                  "height": info.get("height", 0), "mime": info.get("mime", "")}
    return out


def commons_search(name, limit=50):
    params = {"action": "query", "format": "json", "formatversion": "2",
              "list": "search", "srnamespace": "6", "srlimit": str(limit),
              "srsearch": f'intitle:"{name}"'}
    payload = get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
    return [hit["title"] for hit in payload.get("query", {}).get("search", [])]


def category_files(title, depth=1):
    files, seen = [], set()
    queue = [(title, 0)]
    while queue:
        cat, level = queue.pop(0)
        if cat in seen:
            continue
        seen.add(cat)
        params = {"action": "query", "format": "json", "formatversion": "2",
                  "list": "categorymembers", "cmtitle": cat, "cmlimit": "100"}
        payload = get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        members = payload.get("query", {}).get("categorymembers", [])
        for member in members:
            if member["ns"] == 6:
                files.append(member["title"])
            elif member["ns"] == 14 and level < depth:
                queue.append((member["title"], level + 1))
    return files


def eligible(info):
    if info["mime"] not in ALLOWED_MIME:
        return False
    w, h = info["width"], info["height"]
    return max(w, h) >= MIN_SIDE and w * h >= MIN_PIXELS


def probe(name, lang="it"):
    article, article_files, lead = article_images(lang, name)
    if article is None:
        return {"name": name, "error": "no article"}
    search_titles = commons_search(name)
    category_titles = category_files("Category:" + article) + category_files("Category:" + name)
    wanted = list(dict.fromkeys(
        search_titles + article_files + category_titles))
    # Keep only titles name-stated; the catalog's deterministic identity gate.
    gate = [t for t in wanted if name_stated(t, name)]
    info = imageinfo(gate)
    eligible_titles = [t for t in gate if t in info and eligible(info[t])]
    lead_ok = bool(lead and lead[0].get("width") and max(lead[0]["width"], lead[0]["height"]) >= MIN_SIDE
                   and lead[0]["width"] * lead[0]["height"] >= MIN_PIXELS)
    return {
        "name": name, "article": article,
        "search_hits": len(search_titles), "article_files": len(article_files),
        "category_files": len(category_titles), "name_stated": len(gate),
        "eligible_name_stated": len(eligible_titles), "lead_ok": lead_ok,
        "samples": eligible_titles[:5],
    }


if __name__ == "__main__":
    names = sys.argv[1:]
    if not names:
        names = ["Francesco Totti", "Belén Rodríguez", "Stefano De Martino",
                 "Ilary Blasi", "Alberto Stasi", "Chiara Poggi"]
    for name in names:
        try:
            print(json.dumps(probe(name), ensure_ascii=False))
        except Exception as err:  # noqa: BLE001 - probe reports, never fails the batch
            print(json.dumps({"name": name, "error": str(err)}, ensure_ascii=False))
