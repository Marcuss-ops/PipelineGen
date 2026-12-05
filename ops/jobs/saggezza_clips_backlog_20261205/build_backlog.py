#!/usr/bin/env python3
"""Index the older (pre-2026-12-05) unregistered Saggezza clips.

Plan:
  1. Read the live Drive inventory `ops/drive_inventory/latest/clips.json`.
  2. Keep video files under `Clips/Saggezza` that are NOT in the media catalog
     (media_assets.id / media_assets.drive_file_id / asset_locations.external_id)
     and that are NOT part of the 630-clip 2026-12-05 batch.
  3. Build one `index-drive-clip` manifest per file:
       - metadata from the catalog when the filename embeds an asset id
         (`yt_<video>_<start>_<end>_v1` or `<video>_main_NN_partNN`);
       - otherwise the title comes from the real clipfinder slug in the
         filename, plus the YouTube video title (oEmbed). Nothing invented:
         every field traces back to the file name, the catalog or the source
         video's own title.

Outputs: backlog.tsv, manifests/*.json, manifest-index.json
"""

from __future__ import annotations

import csv
import json
import os
import re
import subprocess
import time
import unicodedata
import urllib.parse
import urllib.request
from collections import Counter, defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
ROOT = REPO.parent
INVENTORY = ROOT / "ops/drive_inventory/latest/clips.json"
BATCH_630 = REPO / "ops/jobs/saggezza_clips_20261205/new-clips-20261205.tsv"
OUT_TSV = HERE / "backlog.tsv"
MANIFEST_DIR = HERE / "manifests"
INDEX_JSON = HERE / "manifest-index.json"
OEMBED_CACHE = HERE / "oembed.json"
CONTAINER = "pipelinegen-postgres-test"
CATEGORY = "clips"

YT_ID_RE = re.compile(r"^(yt_[A-Za-z0-9_-]{11})_(\d+)_(\d+)_v1")
PART_ID_RE = re.compile(r"^([A-Za-z0-9_-]{11})_(hook|main)_(\d+)_part(\d+)_(\d+)m(\d+)-(\d+)m(\d+)$")
SLUG_RE = re.compile(r"^(.+?)_(\d+)m(\d+)-(\d+)m(\d+)$")
YT_SLUG_RE = re.compile(r"^yt_[A-Za-z0-9_-]+_\d+_\d+_v1_(.+)\.mp4$")
SLUG_TAIL_RE = re.compile(r"^yt_[A-Za-z0-9_-]+_\d+_\d+_v1\.it\.[0-9a-f]+\.mp4$")

STOPWORDS = {
    "di", "a", "da", "in", "con", "su", "per", "tra", "fra", "e", "ed", "o",
    "il", "lo", "la", "i", "gli", "le", "un", "uno", "una", "che", "chi",
    "non", "si", "se", "ma", "come", "anche", "piu", "molto", "della", "delle",
    "dei", "degli", "del", "al", "alla", "alle", "ai", "agli", "nel", "nella",
    "sul", "sulla", "dai", "dalla", "questo", "questa", "quello", "quella",
    "suo", "sua", "essere", "ha", "hanno", "the", "and", "for", "with",
}


def slug(value: str) -> str:
    value = unicodedata.normalize("NFKD", value)
    value = "".join(c for c in value if not unicodedata.combining(c))
    value = value.lower().replace("&", " e ")
    value = re.sub(r"[^a-z0-9]+", "-", value).strip("-")
    return re.sub(r"-{2,}", "-", value)


def keywords(text: str, limit: int = 6) -> list[str]:
    out: list[str] = []
    for word in re.findall(r"[A-Za-z0-9']+", text.lower()):
        word = word.strip("'")
        if len(word) < 4 or word in STOPWORDS or word in out:
            continue
        out.append(word)
        if len(out) >= limit:
            break
    return out


def humanize(slug_value: str) -> str:
    text = re.sub(r"-+", " ", slug_value).strip()
    text = re.sub(r"\s+", " ", text)
    if not text:
        return ""
    return text[0].upper() + text[1:]


def mmss(seconds: int) -> str:
    return f"{seconds // 60:02d}:{seconds % 60:02d}"


def psql(sql: str) -> str:
    env = dict(os.environ)
    if not env.get("PIPELINEGEN_MEDIA_POSTGRES_DSN"):
        for line in (REPO / ".env").read_text().splitlines():
            if line.startswith("PIPELINEGEN_MEDIA_POSTGRES_DSN="):
                env["PIPELINEGEN_MEDIA_POSTGRES_DSN"] = line.split("=", 1)[1].strip().strip('"')
                break
    dsn = urllib.parse.urlparse(env["PIPELINEGEN_MEDIA_POSTGRES_DSN"])
    cmd = [
        "docker", "exec", "-e", f"PGPASSWORD={urllib.parse.unquote(dsn.password or '')}",
        CONTAINER, "psql", "-U", dsn.username or "", "-d", (dsn.path or "/").lstrip("/"),
        "-Atc", sql,
    ]
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


def sql_list(values: list[str]) -> str:
    return ",".join("'" + v.replace("'", "''") + "'" for v in values)


def oembed_title(video_id: str) -> str:
    cache = json.loads(OEMBED_CACHE.read_text()) if OEMBED_CACHE.exists() else {}
    if video_id in cache:
        return cache[video_id]
    url = "https://www.youtube.com/oembed?" + urllib.parse.urlencode(
        {"url": f"https://www.youtube.com/watch?v={video_id}", "format": "json"}
    )
    title = ""
    try:
        with urllib.request.urlopen(url, timeout=10) as resp:
            title = json.loads(resp.read()).get("title", "")
    except Exception:  # noqa: BLE001 - title is optional context
        title = ""
    cache[video_id] = title
    OEMBED_CACHE.write_text(json.dumps(cache, ensure_ascii=False, indent=2) + "\n")
    return title


def walk(node):
    for entry in node.get("files") or []:
        yield entry
    for child in node.get("children") or []:
        yield from walk(child)


def collect_files() -> list[dict]:
    root = json.loads(INVENTORY.read_text())
    rows = []
    for entry in walk(root["tree"]):
        path = entry.get("path", "")
        prefix = "Saggezza/"
        if not path.startswith(prefix):
            continue
        rel = path[len(prefix):]
        if not rel.lower().endswith(".mp4"):
            continue
        rows.append({"id": entry["id"], "rel": rel, "bytes": int(entry.get("size") or 0)})
    return rows


def main() -> None:
    files = collect_files()
    ids = [f["id"] for f in files]
    known: set[str] = set()
    for chunk_start in range(0, len(ids), 500):
        chunk = ids[chunk_start : chunk_start + 500]
        lit = sql_list(chunk)
        known |= {x for x in psql(f"select id from media_assets where id in ({lit});").split() if x}
        known |= {x for x in psql(f"select id from media_assets where drive_file_id in ({lit});").split() if x}
        known |= {x for x in psql(f"select distinct external_id from asset_locations where external_id in ({lit});").split() if x}

    batch_630 = set()
    for line in BATCH_630.read_text().splitlines():
        if line.strip():
            batch_630.add(line.split("\t")[0])

    backlog = [f for f in files if f["id"] not in known and f["id"] not in batch_630]

    # Candidate catalog ids from the filename.
    for entry in backlog:
        name = entry["rel"].rsplit("/", 1)[-1][:-4]
        cand = None
        match = YT_ID_RE.match(name)
        if match:
            cand = f"{match.group(1)}_{match.group(2)}_{match.group(3)}_v1"
        else:
            match = SLUG_RE.match(name)
            if match:
                cand = match.group(1)
        entry["catalog_id"] = cand

    candidates = sorted({e["catalog_id"] for e in backlog if e["catalog_id"]})
    catalog: dict[str, dict] = {}
    for start in range(0, len(candidates), 500):
        lit = sql_list(candidates[start : start + 500])
        rows = psql(
            "select id, coalesce(name,''), coalesce(title,''), coalesce(category,''), "
            "coalesce(start_ms,0), coalesce(end_ms,0), coalesce(duration_ms,0) "
            f"from media_assets where id in ({lit});"
        )
        for line in rows.splitlines():
            if not line.strip():
                continue
            aid, name, title, category, start_ms, end_ms, duration_ms = line.split("|")
            catalog[aid] = {
                "name": name or title,
                "category": category,
                "start_ms": int(start_ms or 0),
                "end_ms": int(end_ms or 0),
                "duration_ms": int(duration_ms or 0),
            }

    MANIFEST_DIR.mkdir(parents=True, exist_ok=True)
    for old in MANIFEST_DIR.glob("*.json"):
        old.unlink()

    rows_out = []
    missing_meta = []
    stats = Counter()
    for entry in sorted(backlog, key=lambda e: e["rel"]):
        rel = entry["rel"]
        parts = rel.split("/")
        group_slug = slug(parts[0])
        subject_dir = "/".join(parts[1:-1])
        subject_slug = slug(subject_dir) if subject_dir else group_slug
        local_subdir = f"clips/saggezza/{group_slug}"
        if subject_slug and subject_slug != group_slug:
            local_subdir += f"/{subject_slug}"

        filename = parts[-1]
        stem = filename[:-4]
        video_id = ""
        start_s = end_s = 0
        kind = "clip"
        clip_index = ""

        part = PART_ID_RE.match(stem)
        if part:
            video_id = part.group(1)
            kind = part.group(2)
            clip_index = f"{int(part.group(3)):02d}"
            start_s = int(part.group(5)) * 60 + int(part.group(6))
            end_s = int(part.group(7)) * 60 + int(part.group(8))
        else:
            yt = YT_ID_RE.match(stem)
            if yt:
                video_id = yt.group(1)[3:]
                start_s, end_s = int(yt.group(2)), int(yt.group(3))
            else:
                slug_match = SLUG_RE.match(stem)
                if slug_match:
                    start_s = int(slug_match.group(2)) * 60 + int(slug_match.group(3))
                    end_s = int(slug_match.group(4)) * 60 + int(slug_match.group(5))

        slug_text = ""
        m = YT_SLUG_RE.match(filename)
        if m:
            slug_text = m.group(1)
        if "_hook_" in filename or slug_text.startswith("hook-") or "-hook-" in slug_text:
            kind = "hook"

        matched = catalog.get(entry["catalog_id"]) if entry["catalog_id"] else None
        video_title = oembed_title(video_id) if video_id else ""

        if matched and matched["name"]:
            title = re.sub(r"\s+", " ", matched["name"]).strip()
            if len(title) > 140:
                title = title[:137].rsplit(" ", 1)[0] + "…"
            summary = matched["name"]
            meta_source = "catalog"
        elif slug_text:
            title = humanize(re.sub(r"^hook[-_]", "", slug_text))
            if title:
                title = title[0].upper() + title[1:]
            summary = ""
            meta_source = "filename_slug"
        elif clip_index:
            short_video = video_title or f"video {video_id}"
            if len(short_video) > 90:
                short_video = short_video[:87].rsplit(" ", 1)[0] + "…"
            label = "Hook" if kind == "hook" else "Clip"
            title = f"{short_video} — {label} {clip_index} ({mmss(start_s)}–{mmss(end_s)})"
            summary = ""
            meta_source = "filename_window"
        else:
            missing_meta.append({"path": rel, "reason": "no catalog match, slug or window"})
            continue

        stats[meta_source] += 1
        window = f"{mmss(start_s)}–{mmss(end_s)}"
        source_label = f"«{video_title}» ({video_id})" if video_title else f"video YouTube {video_id}"
        if summary:
            description = f"{summary} Fonte: {source_label}, finestra {window}."
        elif clip_index:
            description = (
                f"Clip editoriale {kind} {clip_index} dal video {source_label}, "
                f"finestra {window}."
            )
        else:
            description = f"Clip editoriale «{title}» dal video {source_label}, finestra {window}."
        description = re.sub(r"\s+", " ", description).strip()

        tags = [group_slug, "saggezza", "clip_editoriale", kind]
        if subject_slug and subject_slug != group_slug:
            tags.append(subject_slug)
        if video_id:
            tags.append(video_id)
        if slug_text:
            tags += keywords(slug_text)
        tags = list(dict.fromkeys(t for t in tags if t))

        metadata = {
            "content_type": "editorial_clip",
            "clip_kind": kind,
            "source_video": video_id,
            "clip_start": mmss(start_s),
            "clip_end": mmss(end_s),
            "drive_folder": f"Clips/Saggezza/{parts[0]}" + (f"/{subject_dir}" if subject_dir else ""),
            "drive_bytes": str(entry["bytes"]),
            "metadata_source": meta_source,
        }
        if matched:
            metadata["catalog_asset"] = entry["catalog_id"]
        if slug_text:
            metadata["filename_slug"] = slug_text

        manifest = {
            "drive_file_id": entry["id"],
            "name": title,
            "description": description,
            "tags": tags,
            "source": "youtube",
            "category": CATEGORY,
            "group": group_slug,
            "local_subdir": local_subdir,
            "metadata": metadata,
        }
        out = MANIFEST_DIR / f"{group_slug}__{subject_slug}__{slug(stem)[:60]}.json"
        n = 2
        while out.exists():
            out = MANIFEST_DIR / f"{group_slug}__{subject_slug}__{slug(stem)[:60]}-{n}.json"
            n += 1
        out.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")
        rows_out.append(
            {
                "manifest": str(out.relative_to(HERE)),
                "drive_file_id": entry["id"],
                "path": rel,
                "group": group_slug,
                "kind": kind,
                "clip_start": mmss(start_s),
                "clip_end": mmss(end_s),
                "title": title,
                "metadata_source": meta_source,
                "bytes": entry["bytes"],
            }
        )

    with OUT_TSV.open("w", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=list(rows_out[0]), delimiter="\t")
        writer.writeheader()
        writer.writerows(rows_out)

    per_group = defaultdict(lambda: Counter())
    for row in rows_out:
        per_group[row["group"]][row["kind"]] += 1
        per_group[row["group"]]["total"] += 1

    INDEX_JSON.write_text(
        json.dumps(
            {
                "batch": "saggezza_clips_backlog_20261205",
                "catalog": {
                    "source": "media_assets (PostgreSQL)",
                    "checked": ["media_assets.id", "media_assets.drive_file_id", "asset_locations.external_id"],
                },
                "scanned_videos": len(files),
                "backlog": len(rows_out),
                "skipped_missing_metadata": missing_meta,
                "metadata_sources": dict(stats),
                "per_group": {g: dict(sorted(c.items())) for g, c in sorted(per_group.items())},
                "clips": rows_out,
            },
            ensure_ascii=False,
            indent=2,
        )
        + "\n"
    )
    print(f"scanned={len(files)} backlog={len(rows_out)} missing_meta={len(missing_meta)}")
    print("metadata_sources:", dict(stats))
    print("per_group:", {g: dict(sorted(c.items())) for g, c in sorted(per_group.items())})


if __name__ == "__main__":
    started = time.time()
    main()
    print(f"done in {time.time() - started:.1f}s")
