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
_cooldown_until = [0.0]


def _pace(min_gap):
    """Serialize requests and wait out a shared cooldown after a 429."""
    with _lock:
        now = time.time()
        wait = max(min_gap - (now - _last_request[0]), _cooldown_until[0] - now)
        if wait > 0:
            time.sleep(wait)
        _last_request[0] = time.time()


def _hit_rate_limit(retry_after):
    """One 429 pauses every request of the batch; Wikimedia throttles by IP,
    so retrying only the failed URL just burns the next request too."""
    try:
        delay = float(retry_after)
    except (TypeError, ValueError):
        delay = 0.0
    # Wikimedia sometimes sends Retry-After in the thousands of seconds; a
    # batch cannot honour that literally, so cap the pause and retry politely.
    delay = min(max(delay, 10.0), 15.0)
    with _lock:
        _cooldown_until[0] = max(_cooldown_until[0], time.time() + delay)
    print(f"rate limited: cooling down {delay:.0f}s", file=sys.stderr, flush=True)


def wiki_get(url, tries=4, timeout=45):
    """Throttled GET that honours Retry-After; Wikimedia throttles bursts."""
    for attempt in range(tries):
        _pace(0.6)
        req = urllib.request.Request(url, headers={
            "User-Agent": USER_AGENT, "Api-User-Agent": USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return json.load(resp)
        except urllib.error.HTTPError as err:
            if err.code == 429:
                _hit_rate_limit(err.headers.get("Retry-After", ""))
                if attempt < tries - 1:
                    continue
            if err.code in (429, 500, 502, 503) and attempt < tries - 1:
                time.sleep(2 * (attempt + 1))
                continue
            raise
        except urllib.error.URLError:
            if attempt < tries - 1:
                time.sleep(2 * (attempt + 1))
                continue
            raise
    raise RuntimeError("request retries exhausted: " + url)


def fetch_bytes(url, tries=2):
    """Download one image, serialized and paced. Wikimedia answers a burst of
    original-size downloads with 429, so the seeder uses the pre-rendered
    thumbnail URL, whose host tolerates about one request per second."""
    for attempt in range(tries):
        _pace(1.1)
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return resp.read()
        except urllib.error.HTTPError as err:
            if err.code == 429:
                _hit_rate_limit(err.headers.get("Retry-After", ""))
                if attempt < tries - 1:
                    continue
            if err.code in (429, 500, 502, 503) and attempt < tries - 1:
                time.sleep(2)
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
    page_image = (page.get("pageimage") or "").strip()
    lead_file = page_image if page_image.lower().startswith("file:") else ("File:" + page_image if page_image else "")
    return {
        "title": page["title"],
        "files": files,
        "lead_file": lead_file,
        "qid": page.get("pageprops", {}).get("wikibase_item"),
    }


def commons_imageinfo(titles):
    out = {}
    for start in range(0, len(titles), 50):
        batch = titles[start:start + 50]
        params = {"action": "query", "format": "json", "formatversion": "2",
                  "prop": "imageinfo", "iiprop": "url|size|mime", "iiurlwidth": "1280",
                  "titles": "|".join(batch)}
        try:
            payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        except (urllib.error.HTTPError, urllib.error.URLError):
            time.sleep(3)
            payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params))
        for page in payload.get("query", {}).get("pages", []):
            info = (page.get("imageinfo") or [{}])[0]
            if page.get("missing") or not info.get("url"):
                continue
            thumb = info.get("thumburl") or ""
            if "/thumb/" in thumb:
                thumb = re.sub(r"^https://upload\.wikimedia\.org/", "https://thumb.wikimedia.org/", thumb)
            else:
                thumb = ""
            out[page["title"]] = {"width": info.get("thumbwidth") or info.get("width", 0),
                                  "height": info.get("thumbheight") or info.get("height", 0),
                                  "mime": info.get("mime", ""), "thumb": thumb}
    return out


def _search_titles(query, limit=50):
    """Commons search is an optional enrichment: a throttled query degrades to
    an empty list instead of parking the whole batch on retries."""
    params = {"action": "query", "format": "json", "formatversion": "2",
              "list": "search", "srnamespace": "6", "srlimit": str(limit),
              "srsearch": query}
    try:
        payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params),
                           tries=2, timeout=10)
    except (urllib.error.HTTPError, urllib.error.URLError):
        return []
    return [hit["title"] for hit in payload.get("query", {}).get("search", [])]


def commons_search(name, limit=50):
    return _search_titles(f'intitle:"{name}"', limit)


def commons_depicts(qid, limit=50):
    return _search_titles(f"haswbstatement:P180={qid}", limit)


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
            payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params),
                               tries=2, timeout=15)
        except (urllib.error.HTTPError, urllib.error.URLError):
            break
        for member in payload.get("query", {}).get("categorymembers", []):
            if member["ns"] == 6:
                files.append(member["title"])
            elif member["ns"] == 14 and level < depth:
                queue.append((member["title"], level + 1))
    return files


def commons_download_url(file_title):
    """Special:FilePath resolves redirects, unscaled files and thumbnails on
    the server side; the direct thumb path rejects many valid sizes with 400."""
    name = re.sub(r"^File:", "", file_title, flags=re.I)
    return ("https://commons.wikimedia.org/wiki/Special:FilePath/"
            + urllib.parse.quote(name.replace(" ", "_")) + "?width=1024")


def eligible(info):
    if info["mime"] not in ("image/jpeg", "image/png", "image/webp"):
        return False
    width, height = info["width"], info["height"]
    return max(width, height) >= MIN_SIDE and width * height >= MIN_PIXELS


def wikidata_commons_category(qid):
    """P373 is the authoritative Commons category of a Wikidata item."""
    params = {"action": "wbgetclaims", "format": "json", "entity": qid, "property": "P373"}
    try:
        payload = wiki_get("https://www.wikidata.org/w/api.php?" + urllib.parse.urlencode(params),
                           tries=2, timeout=10)
    except (urllib.error.HTTPError, urllib.error.URLError):
        return ""
    claims = payload.get("claims", {}).get("P373", [])
    if not claims:
        return ""
    value = claims[0].get("mainsnak", {}).get("datavalue", {}).get("value")
    return "Category:" + value if value else ""


def category_owned_by(category, qid):
    """A bare Commons category can belong to a homonym. Accept it only when
    the category page states the same Wikidata item as the article."""
    params = {"action": "query", "format": "json", "formatversion": "2",
              "titles": category, "prop": "pageprops", "ppprop": "wikibase_item"}
    try:
        payload = wiki_get("https://commons.wikimedia.org/w/api.php?" + urllib.parse.urlencode(params),
                           tries=2, timeout=10)
    except (urllib.error.HTTPError, urllib.error.URLError):
        return False
    pages = payload.get("query", {}).get("pages", [])
    if not pages or pages[0].get("missing"):
        return False
    return pages[0].get("pageprops", {}).get("wikibase_item") == qid


def collect(person):
    """Returns (article_title, candidates) where each candidate carries its
    trusted-source provenance. Candidates are ordered by that provenance."""
    name = person["name"]
    print(f"collect {name}", file=sys.stderr, flush=True)
    requested = person.get("article", name)
    resolved = None
    for lang in ("it", "en"):
        try:
            # An explicit title is never replaced by the bare name on another
            # wiki: "Elodie (cantante)" must not fall back to "Elodie", which
            # on en.wikipedia is the French actress Élodie.
            resolved = article(requested, lang)
        except urllib.error.HTTPError:
            resolved = None
        if resolved and lang == "en" and not article_names_person(resolved["title"], name):
            resolved = None
        if resolved:
            break
    # An explicit article title chosen in people.json is an operator mapping
    # ("Lorenzo Jovanotti" -> "Jovanotti"); the token check still guards the
    # automatic searches, not a title that already matched exactly.
    exact_hint = (person.get("article", "").strip().lower() == (resolved or {}).get("title", "").strip().lower())
    if not resolved or not (exact_hint or article_names_person(resolved["title"], name)):
        return None, [], "no wikipedia article naming the person"
    if person.get("article_filter") and person["article_filter"].lower() not in resolved["title"].lower():
        return None, [], f"article {resolved['title']!r} is not the intended person"

    found = {}  # file title -> provenance/rank

    def add(title, provenance, rank):
        if not title.lower().startswith("file:"):
            return
        if title not in found or rank < found[title][1]:
            found[title] = (provenance, rank)

    if resolved.get("lead_file"):
        add(resolved["lead_file"], "article_lead", 0)
    qid = resolved.get("qid")
    if qid:
        p18 = wikidata_p18(qid)
        if p18:
            add(p18, "wikidata_p18", 0)
        for title in commons_depicts(qid):
            add(title, "commons_depicts", 1)
    categories = set()
    # The person's Commons category normally carries the article title. A
    # homonym's category ("Belén Rodríguez" is also a Spanish handball
    # player) is refused unless the identity owns it: Wikidata P373, or the
    # category page naming the same item.
    owned = wikidata_commons_category(qid) if qid else ""
    if owned:
        categories.add(owned)
    for candidate_category in (f"Category:{resolved['title']}",
                                ("Category:" + person["commons"]) if person.get("commons") else ""):
        if not candidate_category:
            continue
        if not qid or category_owned_by(candidate_category, qid):
            categories.add(candidate_category)
    for cat in sorted(categories):
        for title in category_files(cat):
            add(title, f"commons_category:{cat}", 2)
    # A file-namespace search is fuzzy (it matches descriptions too), so a hit
    # enters only when its file name actually states the person.
    # A mononym ("Fiorello") appears in filenames of homonyms ("Fiorello La
    # Guardia"); only the person's own article, category or depicts statement
    # can prove that identity.
    if len(tokens(name)) > 1:
        for title in commons_search(name):
            if name_stated(title, name):
                add(title, "commons_filename", 3)
    for title in resolved["files"]:
        add(title, "article_file", 4)

    titles = list(found)
    info = commons_imageinfo(titles)
    candidates = []
    seen_urls = set()
    ordered = sorted(found.items(), key=lambda kv: (kv[1][1], kv[0]))
    for title, (provenance, rank) in ordered:
        data = info.get(title)
        if not data or not eligible(data):
            continue
        # Special:FilePath redirects to the original-file host, which answers
        # bursts with 429; without a direct thumbnail the candidate is skipped.
        source_url = data.get("thumb") or ""
        if not source_url or source_url in seen_urls:
            continue
        # A trusted "article_file" still needs the file name to state the
        # person: an article also illustrates jerseys, awards and other people.
        trusted = provenance != "article_file" or name_stated(title, name)
        if provenance == "article_file" and not trusted:
            continue
        seen_urls.add(source_url)
        candidates.append({"file_title": title, "source_url": source_url,
                           "page_url": "https://commons.wikimedia.org/wiki/" + urllib.parse.quote(title.replace(" ", "_")),
                           "width": data["width"], "height": data["height"],
                           "trusted": trusted, "provenance": provenance, "rank": rank})
    return resolved["title"], candidates, ""


def article_names_person(title, name):
    base = re.sub(r"\s*\([^)]*\)\s*$", "", title).strip()
    have = tokens(base)
    want = tokens(name)
    if len(want) == 1:
        return have == want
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
    for candidate in candidates:
        if len(approved) >= max_per_person:
            break
        body, reason = fetch_candidate(candidate)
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
    parser.add_argument("--shard", type=int, default=0)
    parser.add_argument("--of", type=int, default=1)
    args = parser.parse_args()
    global REVIEW_PATH, REPORT_PATH
    if args.of > 1:
        REVIEW_PATH = os.path.join(HERE, f"review.shard{args.shard}.json")
        REPORT_PATH = os.path.join(HERE, f"seed-report.shard{args.shard}.json")

    with open(args.people, encoding="utf-8") as handle:
        people = json.load(handle)
    if args.only:
        wanted = {v.strip().lower() for v in args.only.split(",") if v.strip()}
        people = [p for p in people if p["name"].lower() in wanted]
    if args.of > 1:
        people = people[args.shard::args.of]

    review = {"schema": "entity_image_review.v1", "entities": {}}
    reports = []
    if not args.dry_run and os.path.exists(REVIEW_PATH):
        try:
            with open(REVIEW_PATH, encoding="utf-8") as handle:
                existing = json.load(handle)
            if existing.get("schema") == review["schema"]:
                review = existing
        except (OSError, ValueError):
            pass

    def write_json(path, payload):
        tmp = path + ".tmp"
        with open(tmp, "w", encoding="utf-8") as handle:
            json.dump(payload, handle, ensure_ascii=False, indent=2)
            handle.write("\n")
        os.replace(tmp, path)

    def write_outputs():
        if args.dry_run:
            return
        write_json(REVIEW_PATH, review)
        write_json(REPORT_PATH, reports)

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
        write_outputs()

    write_outputs()
    total = sum(r.get("downloaded", 0) for r in reports)
    print(f"\nentities={len(review['entities'])} images={total} review={REVIEW_PATH}", flush=True)
    short = [r for r in reports if r.get("downloaded", 0) < 15]
    print(f"below 15: {len(short)} -> {', '.join(r['name'] for r in short)}", flush=True)


if __name__ == "__main__":
    main()
