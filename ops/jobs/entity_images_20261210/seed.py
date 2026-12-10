#!/usr/bin/env python3
"""Seed the durable PERSON image catalog from trusted Wikimedia sources.

For every person in the Drive tree "Saggezza" (the folders this job lists in
people.json) the seeder collects images whose identity the source itself proves:

  * the lead image of the person's Wikipedia article (or the Wikidata P18 image),
  * a file whose Commons name states the person's full name,
  * a file in the person's own Commons category tree,
  * a Commons file with an explicit `depicts` (P180) statement for the person.

It downloads the eligible bytes into the reviewed archive, writes the
`entity_image_review.v1` document with the trusted candidates approved, and
prints a per-person report. Nothing is written to the SQLite catalog here: the
operator applies the document with

    ./bin/admin entity-images-import --apply --trusted-source \
        --review ops/jobs/entity_images_20261210/review.json

Usage:
    python3 seed.py [--dry-run] [--only "Name,..."] [--max-per-person 20]
"""
import argparse
import concurrent.futures
import hashlib
import io
import json
import os
import re
import sys
import threading
import time
import unicodedata
import urllib.error
import urllib.parse
import urllib.request

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
PEOPLE_PATH = os.path.join(HERE, "people.json")
REVIEW_PATH = os.path.join(HERE, "review.json")
REPORT_PATH = os.path.join(HERE, "seed-report.json")
ARCHIVE_ROOT = os.path.abspath(os.path.join(HERE, "..", "..", "..", "ops", "assets-store", "entities"))

MIN_SIDE = 800
MIN_PIXELS = 400_000
ALLOWED_FORMATS = {"JPEG", "PNG", "WEBP"}
USER_AGENT = "PipelineGen/1.0 (entity image catalog seed; contact admin)"

_lock = threading.Lock()
_last_request = [0.0]


def wiki_get(url, tries=5):
    """Throttled GET that honours Retry-After; Wikimedia throttles bursts."""
    for attempt in range(tries):
        with _lock:
            wait = 0.35 - (time.time() - _last_request[0])
            if wait > 0:
                time.sleep(wait)
            _last_request[0] = time.time()
        req = urllib.request.Request(url, headers={
            "User-Agent": USER_AGENT, "Api-User-Agent": USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=45) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as err:
            if err.code in (429, 500, 502, 503) and attempt < tries - 1:
                retry = err.headers.get("Retry-After", "")
                delay = float(retry) if retry.isdigit() else 3 * (attempt + 1)
                time.sleep(min(delay, 20))
                continue
            raise
        except urllib.error.URLError:
            if attempt < tries - 1:
                time.sleep(2 * (attempt + 1))
                continue
            raise
    raise RuntimeError("request retries exhausted: " + url)


def fetch_bytes(url, tries=5):
    """Download one image, serialized and paced. Wikimedia answers a burst of
    original-size downloads with 429, so the seeder uses the pre-rendered
    thumbnail URL and waits for Retry-After when it is throttled."""
    for attempt in range(tries):
        with _lock:
            wait = 0.8 - (time.time() - _last_request[0])
            if wait > 0:
                time.sleep(wait)
            _last_request[0] = time.time()
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return resp.read()
        except urllib.error.HTTPError as err:
            if err.code in (429, 500, 502, 503) and attempt < tries - 1:
                retry = err.headers.get("Retry-After", "")
                delay = float(retry) if retry.isdigit() else 10 * (attempt + 1)
                time.sleep(min(max(delay, 5), 30))
                continue
            raise
        except urllib.error.URLError:
            if attempt < tries - 1:
                time.sleep(2 * (attempt + 1))
                continue
            raise
    raise RuntimeError("download retries exhausted: " + url)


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
    have = tokens(re.sub(r"^File:", "", file_title, flags=re.I))
    want = tokens(name)
    if not want or len(have) < len(want):
        return False
    pool = list(have)
    for token in want:
        if token not in pool:
            return False
        pool.remove(token)
    return True


def safe_entity_id(name):
    """Mirror capabilities/entities.SafeEntityID: ASCII alnum kept, rest -> '-'."""
    out = []
    for ch in name.lower().strip():
        if "a" <= ch <= "z" or "0" <= ch <= "9":
            out.append(ch)
        elif out:
            out.append("-")
    return "".join(out).strip("-")


def article(title, lang):
    params = {"action": "query", "format": "json", "formatversion": "2",
              "redirects": "1", "titles": title, "prop": "pageimages|images|pageprops",
              "piprop": "name|original", "imlimit": "200", "ppprop": "wikibase_item"}
    payload = wiki_get(f"https://{lang}.wikipedia.org/w/api.php?" + urllib.parse.urlencode(params))
    pages = payload.get("query", {}).get("pages", [])
    if not pages or pages[0].get("missing"):
        return None
    page = pages[0]
    files = [i["title"] for i in page.get("images", [])
             if i["title"].lower().startswith("file:")]
    lead = page.get("original") or {}
    return {
        "title": page["title"],
        "files": files,
        "lead": {"url": lead.get("source"), "width": lead.get("width", 0),
                 "height": lead.get("height", 0)} if lead.get("source") else None,
        "qid": page.get("pageprops", {}).get("wikibase_item"),
    }


def commons_imageinfo(titles):
    out = {}
    for start in range(0, len(titles), 50):
        batch = titles[start:start + 50]
        params = {"action": "query", "format": "json", "formatversion": "2",
                  "prop": "imageinfo", "iiprop": "url|size|mime", "iiurlwidth": "1600",
                  "titles": "|".join(batch)}
        payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        for page in payload.get("query", {}).get("pages", []):
            info = (page.get("imageinfo") or [{}])[0]
            if page.get("missing") or not info.get("url"):
                continue
            out[page["title"]] = {
                "url": info.get("thumburl") or info["url"],
                "width": info.get("thumbwidth") or info.get("width", 0),
                "height": info.get("thumbheight") or info.get("height", 0),
                "mime": info.get("mime", ""),
            }
    return out


def commons_search(name, limit=50):
    params = {"action": "query", "format": "json", "formatversion": "2",
              "list": "search", "srnamespace": "6", "srlimit": str(limit),
              "srsearch": f'intitle:"{name}"'}
    payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
    return [hit["title"] for hit in payload.get("query", {}).get("search", [])]


def commons_depicts(qid, limit=50):
    params = {"action": "query", "format": "json", "formatversion": "2",
              "list": "search", "srnamespace": "6", "srlimit": str(limit),
              "srsearch": f"haswbstatement:P180={qid}"}
    payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
    return [hit["title"] for hit in payload.get("query", {}).get("search", [])]


def category_files(title, depth=1):
    files, seen, queue = [], set(), [(title, 0)]
    while queue:
        cat, level = queue.pop(0)
        if cat in seen:
            continue
        seen.add(cat)
        params = {"action": "query", "format": "json", "formatversion": "2",
                  "list": "categorymembers", "cmtitle": cat, "cmlimit": "100"}
        try:
            payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        except urllib.error.HTTPError:
            break
        for member in payload.get("query", {}).get("categorymembers", []):
            if member["ns"] == 6:
                files.append(member["title"])
            elif member["ns"] == 14 and level < depth:
                queue.append((member["title"], level + 1))
    return files


def eligible(info):
    if info["mime"] not in ("image/jpeg", "image/png", "image/webp"):
        return False
    width, height = info["width"], info["height"]
    return max(width, height) >= MIN_SIDE and width * height >= MIN_PIXELS


def category_owned_by(category, qid):
    """A bare Commons category can belong to a homonym. Accept it only when
    the category page states the same Wikidata item as the article."""
    params = {"action": "query", "format": "json", "formatversion": "2",
              "titles": category, "prop": "pageprops", "ppprop": "wikibase_item"}
    try:
        payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
    except urllib.error.HTTPError:
        return False
    pages = payload.get("query", {}).get("pages", [])
    if not pages or pages[0].get("missing"):
        return False
    return pages[0].get("pageprops", {}).get("wikibase_item") == qid


def commons_category_of(qid):
    """Returns the Commons category Wikidata assigns to the identity (P373)."""
    params = {"action": "wbgetclaims", "format": "json", "entity": qid, "property": "P373"}
    try:
        payload = wiki_get("https://www.wikidata.org/w/api.php?" + urllib.parse.urlencode(params))
    except urllib.error.HTTPError:
        return ""
    claims = payload.get("claims", {}).get("P373", [])
    if not claims:
        return ""
    value = claims[0].get("mainsnak", {}).get("datavalue", {}).get("value")
    return "Category:" + value if value else ""


def collect(person):
    """Returns (article_title, candidates) where each candidate carries its
    trusted-source provenance. Candidates are ordered by that provenance."""
    name = person["name"]
    requested = person.get("article", name)
    resolved = None
    for lang in ("it", "en"):
        try:
            resolved = article(requested if lang == "it" else name, lang)
        except urllib.error.HTTPError:
            resolved = None
        if resolved and lang == "en" and not article_names_person(resolved["title"], name):
            resolved = None
        if resolved:
            break
    if not resolved or not article_names_person(resolved["title"], name):
        return None, [], "no wikipedia article naming the person"
    if person.get("article_filter") and person["article_filter"].lower() not in resolved["title"].lower():
        return None, [], f"article {resolved['title']!r} is not the intended person"

    found = {}  # file title -> provenance/rank

    def add(title, provenance, rank):
        if not title.lower().startswith("file:"):
            return
        if title not in found or rank < found[title][1]:
            found[title] = (provenance, rank)

    if resolved.get("lead"):
        found["__lead__"] = ("article_lead", 0)
    qid = resolved.get("qid")
    if qid:
        p18 = wikidata_p18(qid)
        if p18:
            add(p18, "wikidata_p18", 0)
        for title in commons_depicts(qid):
            add(title, "commons_depicts", 1)
    categories = set()
    if qid:
        owned = commons_category_of(qid)
        if owned:
            categories.add(owned)
    hint = person.get("commons")
    if hint:
        candidate_category = hint if hint.startswith("Category:") else "Category:" + hint
        if qid and category_owned_by(candidate_category, qid):
            categories.add(candidate_category)
    for cat in sorted(categories):
        for title in category_files(cat):
            add(title, f"commons_category:{cat}", 2)
    # A file-namespace search is fuzzy (it matches descriptions too), so a hit
    # enters only when its file name actually states the person.
    for title in commons_search(name):
        if name_stated(title, name):
            add(title, "commons_filename", 3)
    for title in resolved["files"]:
        add(title, "article_file", 4)

    titles = [t for t in found if t != "__lead__"]
    info = commons_imageinfo(titles)
    candidates = []
    seen_urls = set()
    if resolved.get("lead") and resolved["lead"].get("width"):
        lead = resolved["lead"]
        if max(lead["width"], lead["height"]) >= MIN_SIDE and lead["width"] * lead["height"] >= MIN_PIXELS:
            candidates.append({"file_title": os.path.basename(urllib.parse.urlparse(lead["url"]).path),
                               "source_url": lead["url"], "width": lead["width"],
                               "height": lead["height"], "trusted": True,
                               "provenance": "article_lead", "rank": 0})
            seen_urls.add(lead["url"])
    ordered = sorted(found.items(), key=lambda kv: (kv[1][1], kv[0]))
    for title, (provenance, rank) in ordered:
        if title == "__lead__":
            continue
        data = info.get(title)
        if not data or not eligible(data):
            continue
        if data["url"] in seen_urls:
            continue
        # A trusted "article_file" still needs the file name to state the
        # person: an article also illustrates jerseys, awards and other people.
        trusted = provenance != "article_file" or name_stated(title, name)
        if provenance == "article_file" and not trusted:
            continue
        seen_urls.add(data["url"])
        candidates.append({"file_title": title, "source_url": data["url"],
                           "page_url": "https://commons.wikimedia.org/wiki/" + urllib.parse.quote(title.replace(" ", "_")),
                           "width": data["width"], "height": data["height"],
                           "trusted": trusted, "provenance": provenance, "rank": rank})
    return resolved["title"], candidates, ""


def article_names_person(title, name):
    have = tokens(title)
    want = tokens(name)
    if len(have) < len(want):
        return False
    pool = list(have)
    for token in want:
        if token not in pool:
            return False
        pool.remove(token)
    return True


def wikidata_p18(qid):
    params = {"action": "wbgetclaims", "format": "json", "entity": qid, "property": "P18"}
    try:
        payload = wiki_get("https://www.wikidata.org/w/api.php?" + urllib.parse.urlencode(params))
    except urllib.error.HTTPError:
        return ""
    claims = payload.get("claims", {}).get("P18", [])
    if not claims:
        return ""
    value = claims[0].get("mainsnak", {}).get("datavalue", {}).get("value")
    return "File:" + value if value else ""


def fetch_candidate(candidate):
    """Downloads one candidate and returns validated bytes, or (None, reason)."""
    try:
        body = fetch_bytes(candidate["source_url"])
    except Exception as err:  # noqa: BLE001 - one bad URL must not stop the entity
        return None, f"download: {err}"
    try:
        with Image.open(io.BytesIO(body)) as img:
            fmt = img.format
            width, height = img.size
    except Exception as err:  # noqa: BLE001
        return None, f"decode: {err}"
    if fmt not in ALLOWED_FORMATS:
        return None, f"format {fmt}"
    if max(width, height) < MIN_SIDE or width * height < MIN_PIXELS:
        return None, f"below catalog minimum {width}x{height}"
    candidate.update({"width": width, "height": height})
    return body, ""


def archive_path(entity_id, rank, file_title):
    directory = os.path.join(ARCHIVE_ROOT, safe_entity_id(entity_id))
    os.makedirs(directory, exist_ok=True)
    base = re.sub(r"[^A-Za-z0-9._-]+", "-", re.sub(r"^File:", "", file_title, flags=re.I)).strip("-")
    if not base:
        base = "image.jpg"
    return os.path.join(directory, f"{rank:02d}-{base}")


def seed_entity(person, max_per_person, dry_run):
    name = person["name"]
    article_title, candidates, error = collect(person)
    report = {"name": name, "article": article_title or "", "eligible": len(candidates),
              "downloaded": 0, "error": error, "provenance": {}}
    if error:
        return report, None
    candidates = candidates[:max_per_person]
    approved = []
    seen_sha = set()
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        futures = {pool.submit(fetch_candidate, c): c for c in candidates}
        for future in concurrent.futures.as_completed(futures):
            candidate = futures[future]
            body, reason = future.result()
            if not body:
                report.setdefault("skipped", []).append(f"{candidate['file_title']}: {reason}")
                continue
            sha = hashlib.sha256(body).hexdigest()
            if sha in seen_sha:
                continue
            seen_sha.add(sha)
            path = archive_path(name, len(approved) + 1, candidate["file_title"])
            if not dry_run:
                with open(path, "wb") as handle:
                    handle.write(body)
            approved.append({
                "file_title": candidate["file_title"],
                "source_url": candidate["source_url"],
                "source_page_url": candidate.get("page_url", ""),
                "width": candidate["width"], "height": candidate["height"],
                "lead": candidate["provenance"] in ("article_lead", "wikidata_p18"),
                "name_match": name_stated(candidate["file_title"], name),
                "sha256": sha,
                "trusted_source": True,
                "provenance": candidate["provenance"],
                "archive": {"local_path": path},
                "approved": True,
            })
            key = candidate["provenance"].split(":")[0]
            report["provenance"][key] = report["provenance"].get(key, 0) + 1
    report["downloaded"] = len(approved)
    entry = {"canonical_entity_id": "person:" + safe_entity_id(name),
             "article": article_title, "requested": 15, "candidates": approved}
    return report, entry


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--only", default="")
    parser.add_argument("--max-per-person", type=int, default=20)
    parser.add_argument("--people", default=PEOPLE_PATH)
    args = parser.parse_args()

    with open(args.people, encoding="utf-8") as handle:
        people = json.load(handle)
    if args.only:
        wanted = {v.strip().lower() for v in args.only.split(",") if v.strip()}
        people = [p for p in people if p["name"].lower() in wanted]

    review = {"schema": "entity_image_review.v1", "entities": {}}
    reports = []
    for person in people:
        try:
            report, entry = seed_entity(person, args.max_per_person, args.dry_run)
        except Exception as err:  # noqa: BLE001 - report, keep the batch alive
            report, entry = {"name": person["name"], "error": str(err)}, None
        reports.append(report)
        if entry and entry["candidates"]:
            review["entities"][person["name"]] = entry
            for alias in person.get("aliases", []) or []:
                if alias and alias not in review["entities"]:
                    alias_entry = dict(entry)
                    alias_entry["canonical_entity_id"] = "person:" + safe_entity_id(alias)
                    review["entities"][alias] = alias_entry
        print(json.dumps(report, ensure_ascii=False), flush=True)

    if not args.dry_run:
        with open(REVIEW_PATH, "w", encoding="utf-8") as handle:
            json.dump(review, handle, ensure_ascii=False, indent=2)
            handle.write("\n")
        with open(REPORT_PATH, "w", encoding="utf-8") as handle:
            json.dump(reports, handle, ensure_ascii=False, indent=2)
    total = sum(r.get("downloaded", 0) for r in reports)
    print(f"\nentities={len(review['entities'])} images={total} review={REVIEW_PATH}", flush=True)
    short = [r for r in reports if r.get("downloaded", 0) < 15]
    print(f"below 15: {len(short)} -> {', '.join(r['name'] for r in short)}", flush=True)


if __name__ == "__main__":
    main()
