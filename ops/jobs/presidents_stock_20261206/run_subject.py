#!/usr/bin/env python3
"""One subject end to end: Commons photos -> 20 canonical 5 s clips -> Drive.

Usage: python3 run_subject.py <subject-key> [--collect-only]
Resumable: uploaded subjects are skipped; images/clips are reused when present.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
import time
import unicodedata
import urllib.parse
import urllib.request

import cv2

HERE = os.path.dirname(os.path.abspath(__file__))
REFACTORED = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
ADMIN = os.path.join(REFACTORED, "bin", "admin")
API = "https://commons.wikimedia.org/w/api.php"
UA = "VeloxStockBot/1.0 (ops@velox.local) presidents-stock-batch"
TARGET = 20
CANDIDATE_LIMIT = 80
MIN_IMAGES = 3
MIN_W, MIN_H = 600, 450
FRAMES = 120
ZOOM = 0.05
FPS = 24

ENCODER_ARGV = [
    "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-refs", "1",
    "-profile:v", "high", "-level:v", "4.0", "-pix_fmt", "yuv420p",
    "-g", "48", "-keyint_min", "48", "-sc_threshold", "0", "-bf", "0",
    "-flags", "+cgop",
    "-x264-params", "scenecut=0:open-gop=0:keyint=48:min-keyint=48",
    "-colorspace", "bt709", "-color_primaries", "bt709",
    "-color_trc", "bt709", "-color_range", "tv",
    "-video_track_timescale", "90000",
]

ALIASES = {
    "Jacqueline Kennedy Onassis": ["Jacqueline Kennedy", "Jackie Kennedy", "Jackie Onassis"],
    "Ivana Trump": ["Ivana Zelníčková"],
    "Marla Maples": ["Marla Trump"],
    "Harry S Truman": ["Harry Truman"],
    "Dwight D Eisenhower": ["Dwight Eisenhower", "Ike Eisenhower"],
    "Lyndon B Johnson": ["Lyndon Johnson"],
    "John F Kennedy": ["John Kennedy", "Jack Kennedy"],
    "Franklin D Roosevelt": ["Franklin Roosevelt", "FDR"],
    "George H W Bush": ["George Bush Sr", "George H. W. Bush"],
    "George W Bush": ["George Bush Jr", "George W. Bush"],
    "Jill Biden": ["Jill Tracy Biden"],
    "Melania Trump": ["Melania Knauss"],
    "Lady Bird Johnson": ["Claudia Alta Johnson", "Ladybird Johnson"],
}


def log(msg):
    print(f"[{time.strftime('%H:%M:%S')}] {msg}", flush=True)


def norm(text):
    text = unicodedata.normalize("NFKD", text or "")
    text = "".join(c for c in text if not unicodedata.combining(c))
    text = re.sub(r"[^a-z0-9]+", " ", text.lower())
    return " ".join(text.split())


def strip_html(value):
    return re.sub(r"<[^>]+>", "", value or "").strip()


def api(params):
    qs = urllib.parse.urlencode(params)
    req = urllib.request.Request(API + "?" + qs, headers={"User-Agent": UA})
    last = None
    for attempt in range(6):
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return json.load(resp)
        except Exception as exc:
            last = exc
            time.sleep(3 * (2 ** attempt) + 0.5 * attempt)
    raise last


def name_variants(subject):
    name = subject["query"]
    variants = [name] + ALIASES.get(subject["name"], [])
    tokens = name.split()
    if len(tokens) > 2:
        variants.append(f"{tokens[0]} {tokens[-1]}")
    return list(dict.fromkeys(v for v in variants if v.strip()))


def stem_of(title_norm):
    stem = re.sub(r"[^a-z0-9 ]+", "", re.sub(r"\(cropped\)", "", title_norm))
    return re.sub(r"\s+\d+$", "", stem).strip()


def _rank(row, name):
    title = norm(row["title"])
    score = 0
    if "portrait" in title:
        score += 6
    if "official" in title:
        score += 3
    if "president" in title or "first lady" in title:
        score += 2
    parts = norm(name).split()
    if parts[0] in title and parts[-1] in title:
        score += 4
    if re.search(r"\b(18|19|20)\d{2}\b", title):
        score += 1
    return score


def _select(rows, limit=TARGET, name=""):
    rows = sorted(rows, key=lambda r: (-_rank(r, name), r["date"] or "9999"))
    out, used_sha, used_year = [], set(), {}
    for row in rows:
        if row["sha1"] in used_sha:
            continue
        year = (row["date"] or "?")[:4]
        if year != "?" and used_year.get(year, 0) >= 20:
            continue
        used_sha.add(row["sha1"])
        used_year[year] = used_year.get(year, 0) + 1
        out.append(row)
        if len(out) >= limit:
            break
    return out


def _row_from_page(page, info):
    meta = info.get("extmetadata", {})
    return {
        "title": page["title"],
        "page": info.get("descriptionurl", ""),
        "url": info.get("thumburl") or info.get("url"),
        "width": info.get("width"), "height": info.get("height"),
        "sha1": info.get("sha1") or page["title"],
        "date": strip_html(meta.get("DateTimeOriginal", {}).get("value", "")),
        "license": strip_html(meta.get("LicenseShortName", {}).get("value", "")),
        "artist": strip_html(meta.get("Artist", {}).get("value", "")),
    }


def _excluded(title_norm, excludes):
    return any(x and re.search(r"\b" + re.escape(x) + r"\b", title_norm) for x in excludes)


def _collect(subject, phrase_mode=True, limit=CANDIDATE_LIMIT):
    excludes = [norm(e) for e in subject.get("excludes", [])]
    seen_sha, seen_stem = set(), set()
    per_query = []
    for query in _queries(subject):
        try:
            data = api({
                "action": "query", "generator": "search", "gsrsearch": query,
                "gsrnamespace": "6", "gsrlimit": "50", "prop": "imageinfo",
                "iiprop": "url|size|mime|sha1|extmetadata",
                "iiurlwidth": "2560", "format": "json",
            })
        except Exception as exc:
            log(f"query failed {query!r}: {exc}")
            per_query.append([])
            continue
        rows = []
        for page in data.get("query", {}).get("pages", {}).values():
            info = (page.get("imageinfo") or [{}])[0]
            if info.get("mime") not in ("image/jpeg", "image/png"):
                continue
            if (info.get("width") or 0) < MIN_W or (info.get("height") or 0) < MIN_H:
                continue
            title_norm = norm(page["title"])
            if phrase_mode:
                if norm(query) not in title_norm:
                    continue
            else:
                parts = norm(subject["name"]).split()
                if not all(tok in title_norm for tok in (parts[0], parts[-1])):
                    continue
            if _excluded(title_norm, excludes):
                continue
            sha = info.get("sha1") or page["title"]
            if sha in seen_sha:
                continue
            seen_sha.add(sha)
            rows.append(_row_from_page(page, info))
        per_query.append(rows)
    return _select([r for pool in per_query for r in pool], limit, subject["name"])


def _queries(subject):
    queries = []
    for i, variant in enumerate(name_variants(subject)):
        if i == 0:
            queries += [variant, f"{variant} portrait", f"{variant} official portrait",
                        f"{variant} photo", f"{variant} 2016", f"{variant} 2020"]
        else:
            queries += [variant, f"{variant} portrait"]
    return list(dict.fromkeys(queries))


def find_category(name):
    try:
        data = api({"action": "query", "list": "search", "srsearch": name,
                    "srnamespace": "14", "srlimit": "10", "format": "json"})
    except Exception as exc:
        log(f"category lookup failed for {name!r}: {exc}")
        return None
    target = norm(name)
    tokens = [target.split()[0], target.split()[-1]]
    scored = []
    for hit in data.get("query", {}).get("search", []):
        title = norm(hit["title"].replace("Category:", ""))
        if title == target:
            return hit["title"]
        if not all(tok in title for tok in tokens):
            continue
        if any(bad in title for bad in ("uss ", "cvn", "class ")):
            continue
        scored.append((len(title), hit["title"]))
    return min(scored)[1] if scored else None


def _category_rows(subject):
    category = find_category(subject["query"])
    if not category:
        return []
    try:
        data = api({
            "action": "query", "generator": "categorymembers",
            "gcmtitle": category, "gcmtype": "file", "gcmlimit": "100",
            "prop": "imageinfo", "iiprop": "url|size|mime|sha1|extmetadata",
            "iiurlwidth": "2560", "format": "json",
        })
    except Exception as exc:
        log(f"{subject['key']}: category {category} failed: {exc}")
        return []
    excludes = [norm(e) for e in subject.get("excludes", [])]
    surname = norm(subject["name"]).split()[-1]
    rows = []
    for page in data.get("query", {}).get("pages", {}).values():
        info = (page.get("imageinfo") or [{}])[0]
        if info.get("mime") not in ("image/jpeg", "image/png"):
            continue
        if (info.get("width") or 0) < MIN_W or (info.get("height") or 0) < MIN_H:
            continue
        title_norm = norm(page["title"])
        if _excluded(title_norm, excludes):
            continue
        if surname not in title_norm:
            continue
        rows.append(_row_from_page(page, info))
    rows.sort(key=lambda r: r["date"] or "9999")
    selected = _select(rows, CANDIDATE_LIMIT, subject["name"])
    log(f"{subject['key']}: category {category} -> {len(selected)} images")
    return selected


def collect(subject):
    rows = _category_rows(subject)
    if len(rows) >= MIN_IMAGES:
        if len(rows) < CANDIDATE_LIMIT:
            seen = {r["sha1"] for r in rows}
            for extra in _collect(subject, True):
                if extra["sha1"] not in seen:
                    rows.append(extra)
                    seen.add(extra["sha1"])
                if len(rows) >= CANDIDATE_LIMIT:
                    break
        return rows[:CANDIDATE_LIMIT]
    log(f"{subject['key']}: category short ({len(rows)}), falling back to search")
    rows = _collect(subject, phrase_mode=True)
    if len(rows) >= MIN_IMAGES:
        return rows
    return _collect(subject, phrase_mode=False)


FACE_NET = cv2.dnn.readNetFromCaffe(
    os.path.join(HERE, "deploy.prototxt"),
    os.path.join(HERE, "res10_300x300_ssd_iter_140000.caffemodel"))


def has_face(path, threshold=0.5):
    image = cv2.imread(path)
    if image is None:
        return False
    height, width = image.shape[:2]
    if max(height, width) > 2400:
        ratio = 2400 / max(height, width)
        image = cv2.resize(image, (int(width * ratio), int(height * ratio)))
    blob = cv2.dnn.blobFromImage(cv2.resize(image, (300, 300)), 1.0,
                                 (300, 300), (104.0, 177.0, 123.0))
    FACE_NET.setInput(blob)
    for detection in FACE_NET.forward()[0, 0]:
        if detection[2] >= threshold:
            return True
    return False


def download(entry, path):
    req = urllib.request.Request(entry["url"], headers={"User-Agent": UA})
    last = None
    for attempt in range(5):
        try:
            with urllib.request.urlopen(req, timeout=120) as resp, open(path, "wb") as out:
                while True:
                    chunk = resp.read(1 << 20)
                    if not chunk:
                        break
                    out.write(chunk)
            return True
        except Exception as exc:
            last = exc
            time.sleep(3 * (2 ** attempt) + 0.5 * attempt)
    log(f"{entry['title']}: download failed ({last})")
    return False


def ffprobe(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-print_format", "json",
        "-show_format", "-show_streams", path,
    ], text=True)
    return json.loads(out)


def keyframes(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0",
        "-show_entries", "packet=flags", "-of", "csv=p=0", path,
    ], text=True)
    return sum(1 for line in out.splitlines() if "K" in line)


def faststart(path):
    with open(path, "rb") as fh:
        head = fh.read(1 << 16)
    moov, mdat = head.find(b"moov"), head.find(b"mdat")
    return moov != -1 and (mdat == -1 or moov < mdat)


def decodes_clean(path):
    proc = subprocess.run(["ffmpeg", "-v", "error", "-i", path, "-f", "null", "-"],
                          text=True, capture_output=True)
    return proc.returncode == 0 and not proc.stderr.strip()


def verify(path):
    data = ffprobe(path)
    v = next(s for s in data["streams"] if s["codec_type"] == "video")
    a = next((s for s in data["streams"] if s["codec_type"] == "audio"), None)
    checks = [
        v.get("codec_name") == "h264",
        v.get("profile") == "High",
        v.get("level") == 40,
        (v.get("width"), v.get("height")) == (1920, 1080),
        v.get("pix_fmt") == "yuv420p",
        v.get("r_frame_rate") == "24/1" and v.get("avg_frame_rate") == "24/1",
        int(v.get("nb_frames", 0)) == FRAMES,
        abs(float(data["format"]["duration"]) - 5.0) < 0.05,
        v.get("has_b_frames") == 0,
        v.get("time_base") == "1/90000",
        (v.get("color_space"), v.get("color_primaries"), v.get("color_transfer"),
         v.get("color_range")) == ("bt709", "bt709", "bt709", "tv"),
        a is not None and a.get("codec_name") == "aac"
        and int(a.get("sample_rate")) == 48000 and a.get("channels") == 2,
        keyframes(path) == 3,
        faststart(path),
        decodes_clean(path),
    ]
    return all(checks)


def render_one(img, out):
    cmd = [
            "ffmpeg", "-y", "-loglevel", "error", "-i", img,
            "-f", "lavfi", "-t", "5", "-i",
            "anullsrc=channel_layout=stereo:sample_rate=48000",
            "-vf", (f"scale=7680:4320:force_original_aspect_ratio=increase:flags=lanczos,"
                    f"crop=7680:4320,"
                    f"zoompan=z='1+{ZOOM}*(0.5-0.5*cos(PI*on/({FRAMES}-1)))':"
                    f"x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':"
                    f"d={FRAMES}:s=1920x1080:fps={FPS},format=yuv420p,setsar=1"),
            "-frames:v", str(FRAMES), *ENCODER_ARGV,
            "-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-ac", "2",
        "-t", "5", "-movflags", "+faststart", out,
    ]
    subprocess.run(cmd, check=True)
    return out


def render(images, clips_dir, prefix):
    os.makedirs(clips_dir, exist_ok=True)
    rendered = []
    for i, img in enumerate(images, 1):
        out = os.path.join(clips_dir, f"{prefix}_{i:02d}.mp4")
        render_one(img, out)
        rendered.append(out)
    return rendered


def purge_folder(folder_id):
    """Cestina i file gia' presenti nella cartella: upload idempotente per nome."""
    proc = subprocess.run([ADMIN, "drive-ls", "-folder", folder_id, "-json", "-files-only"],
                          cwd=REFACTORED, text=True, capture_output=True)
    if proc.returncode != 0:
        raise RuntimeError(f"drive-ls failed: {(proc.stderr or '')[-200:]}")
    start = proc.stdout.find("{")
    if start < 0:
        raise RuntimeError("drive-ls returned no JSON")
    entries = json.loads(proc.stdout[start:]).get("entries", [])
    ids = [e["id"] for e in entries if e.get("type") == "file"]
    if not ids:
        return 0
    for i in range(0, len(ids), 50):
        subprocess.run([ADMIN, "trash-drive-files", *ids[i:i + 50]],
                       cwd=REFACTORED, text=True, capture_output=True, check=True)
    log(f"purged {len(ids)} existing files in {folder_id}")
    return len(ids)


def upload(paths, folder_id, out_dir):
    rows = []
    for path in paths:
        name = os.path.basename(path)
        last = ""
        for attempt in range(4):
            proc = subprocess.run(
                [ADMIN, "upload-drive-file", "--input", path,
                 "--folder-id", folder_id, "--filename", name],
                cwd=REFACTORED, text=True, capture_output=True)
            if proc.returncode == 0:
                m = re.search(r"id=(\S+) link=(\S+)", proc.stdout)
                if m:
                    rows.append((name, m.group(1), m.group(2)))
                    break
            last = (proc.stderr or proc.stdout).strip().splitlines()[-1:] or ["failed"]
            time.sleep(4 * (attempt + 1))
        else:
            raise RuntimeError(f"upload failed for {name}: {last}")
    with open(os.path.join(out_dir, "uploaded_files.tsv"), "w") as fh:
        fh.write("file\tdrive_file_id\tdrive_link\n")
        for row in rows:
            fh.write("\t".join(row) + "\n")
    return rows


def main():
    if len(sys.argv) not in (2, 3):
        sys.exit("usage: run_subject.py <subject-key> [--collect-only]")
    key = sys.argv[1]
    collect_only = "--collect-only" in sys.argv[2:]
    subject = next((s for s in json.load(open(os.path.join(HERE, "subjects.json")))
                    if s["key"] == key), None)
    if subject is None:
        sys.exit(f"unknown subject {key}")
    out_dir = os.path.join(HERE, key)
    state_path = os.path.join(out_dir, "state.json")
    os.makedirs(os.path.join(out_dir, "images"), exist_ok=True)
    os.makedirs(os.path.join(out_dir, "clips"), exist_ok=True)

    force = os.environ.get("FORCE_SUBJECT") == "1"
    if os.path.exists(state_path) and not force:
        state = json.load(open(state_path))
        if state.get("uploaded"):
            log(f"{key}: already uploaded, skip")
            return

    prefix = re.sub(r"^.*__", "", key)
    sources_path = os.path.join(out_dir, "sources.json")
    images, sources = [], []
    if os.path.exists(sources_path):
        sources = json.load(open(sources_path))
        images = [os.path.join(out_dir, s["file"]) for s in sources]
        if len(images) < MIN_IMAGES or not all(os.path.exists(p) for p in images):
            images, sources = [], []

    if images:
        log(f"{key}: reusing {len(images)} images")
    else:
        log(f"{key}: collecting photos for {subject['name']}")
        candidates = collect(subject)
        if len(candidates) < MIN_IMAGES:
            json.dump({"key": key, "name": subject["name"],
                       "folder_id": subject["folder_id"], "status": "empty",
                       "found": len(candidates)}, open(state_path, "w"), indent=2)
            log(f"{key}: only {len(candidates)} usable images, marked empty")
            return
        kept = 0
        for cand in candidates[:CANDIDATE_LIMIT]:
            dest = os.path.join(out_dir, "images", f"{kept + 1:02d}.jpg")
            if not download(cand, dest):
                continue
            if not has_face(dest):
                os.remove(dest)
                continue
            kept += 1
            with open(dest, "rb") as fh:
                cand["sha256"] = hashlib.sha256(fh.read()).hexdigest()
            cand["file"] = f"images/{kept:02d}.jpg"
            images.append(dest)
            sources.append(cand)
            if kept >= TARGET:
                break
            time.sleep(0.2)
        if kept < TARGET:
            log(f"{key}: {kept} faces, topping up without face filter")
            for cand in candidates:
                if kept >= TARGET:
                    break
                if cand["sha1"] in {c["sha1"] for c in sources}:
                    continue
                dest = os.path.join(out_dir, "images", f"{kept + 1:02d}.jpg")
                if not download(cand, dest):
                    continue
                kept += 1
                with open(dest, "rb") as fh:
                    cand["sha256"] = hashlib.sha256(fh.read()).hexdigest()
                cand["file"] = f"images/{kept:02d}.jpg"
                images.append(dest)
                sources.append(cand)
        if len(images) < MIN_IMAGES:
            json.dump({"key": key, "status": "download_failed", "found": len(images)},
                      open(state_path, "w"), indent=2)
            log(f"{key}: only {len(images)} downloaded, marked download_failed")
            return

        with open(sources_path, "w") as fh:
            json.dump(sources, fh, indent=2, ensure_ascii=False)
        with open(os.path.join(out_dir, "ATTRIBUTION.md"), "w") as fh:
            fh.write(f"# Attribuzione — {subject['name']}\n\n"
                     "Immagini da Wikimedia Commons, riuso con attribuzione.\n\n"
                     "| # | File | Titolo | Autore | Licenza | Pagina |\n|---|---|---|---|---|---|\n")
            for i, m in enumerate(sources, 1):
                fh.write(f"| {i:02d} | `images/{i:02d}.jpg` | {m['title'][5:]} | "
                         f"{(m['artist'] or 'sconosciuto').replace('|', '/')} | "
                         f"{m['license']} | {m['page']} |\n")

    if collect_only:
        json.dump({"key": key, "status": "collected", "images": len(images)},
                  open(state_path, "w"), indent=2)
        log(f"{key}: collected {len(images)} images")
        return

    clips_dir = os.path.join(out_dir, "clips")
    expected = [os.path.join(clips_dir, f"{prefix}_{i:02d}.mp4")
                for i in range(1, len(images) + 1)]
    clips = []
    for img, out in zip(images, expected):
        for attempt in range(3):
            if os.path.exists(out) and verify(out):
                break
            log(f"{key}: rendering {os.path.basename(out)} (attempt {attempt + 1})")
            render_one(img, out)
        clips.append(out)
    if len(clips) == len(expected):
        log(f"{key}: {len(clips)} clips ready")

    log(f"{key}: verifying")
    bad = [os.path.basename(c) for c in clips if not verify(c)]
    if bad:
        json.dump({"key": key, "status": "verify_failed", "bad": bad},
                  open(state_path, "w"), indent=2)
        sys.exit(f"{key}: non-conformant clips: {bad}")

    if os.environ.get("REPLACE_DRIVE") == "1":
        purge_folder(subject["folder_id"])
    log(f"{key}: uploading {len(clips)} clips")
    rows = upload(clips, subject["folder_id"], out_dir)
    state = {
        "key": key, "name": subject["name"], "folder_id": subject["folder_id"],
        "status": "uploaded", "uploaded": True,
        "images": len(images), "clips": len(clips), "drives": len(rows),
        "shortfall": max(0, TARGET - len(images)),
        "updated": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
    }
    json.dump(state, open(state_path, "w"), indent=2, ensure_ascii=False)
    log(f"{key}: done ({len(clips)} clips, shortfall {state['shortfall']})")


if __name__ == "__main__":
    main()
