#!/usr/bin/env python3
"""Build index-drive-clip manifests for the 2026-12-05 Saggezza batch.

Inputs (checked in next to this script):
  - drive-listing-20261205.json : `admin drive-ls --recursive --json` snapshot
  - new-clips-20261205.tsv      : drive_file_id, path, bytes, created_time

The per-group Drive sidecars `indice_clip.txt` carry the real editorial
metadata (TITOLO / ARGOMENTO / VECTOR DESCRIPTION / SINTESI + clip window).
They are downloaded once into `indice/` and parsed here, so no title or
summary is invented: a clip without a matching indice entry is reported and
gets no manifest.

Outputs:
  - manifests/<group>__<subject>__clip_NN.json
  - manifest-index.json : per-clip plan, counts and missing metadata
"""

from __future__ import annotations

import json
import re
import unicodedata
import urllib.error
import urllib.parse
import urllib.request
from collections import defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
LISTING = HERE / "drive-listing-20261205.json"
NEW_CLIPS = HERE / "new-clips-20261205.tsv"
INDICE_DIR = HERE / "indice"
MANIFEST_DIR = HERE / "manifests"
CATEGORY = "clips"

CLIP_RE = re.compile(r"^clip_(\d+)\.mp4$", re.IGNORECASE)
BLOCK_RE = re.compile(r"^CLIP\s+(\d+)\s*\|\s*([0-9:]+)\s*[–\-]\s*([0-9:]+)\s*$", re.IGNORECASE)
FIELD_RE = re.compile(r"^(TITOLO|ARGOMENTO|VECTOR DESCRIPTION|SINTESI)\s*:\s*(.*)$", re.IGNORECASE)

STOPWORDS = {
    "di", "a", "da", "in", "con", "su", "per", "tra", "fra", "e", "ed", "o",
    "il", "lo", "la", "i", "gli", "le", "un", "uno", "una", "che", "chi",
    "non", "si", "se", "ma", "come", "anche", "piu", "molto", "della", "delle",
    "dei", "degli", "del", "al", "alla", "alle", "ai", "agli", "nel", "nella",
    "sul", "sulla", "dai", "dalla", "questo", "questa", "quello", "quella",
    "suo", "sua", "essere", "ha", "hanno", "è", "sono", "del", "de", "the",
}


def slug(value: str) -> str:
    value = unicodedata.normalize("NFKD", value)
    value = "".join(c for c in value if not unicodedata.combining(c))
    value = value.lower().replace("&", " e ")
    value = re.sub(r"[^a-z0-9]+", "-", value).strip("-")
    return re.sub(r"-{2,}", "-", value)


def keywords(text: str, limit: int = 6) -> list[str]:
    words = re.findall(r"[A-Za-zÀ-ÿ0-9']+", text.lower())
    out: list[str] = []
    for word in words:
        word = word.strip("'")
        if len(word) < 4 or word in STOPWORDS or word in out:
            continue
        out.append(word)
        if len(out) >= limit:
            break
    return out


def refresh_access_token() -> str:
    token_path = HERE.parents[2] / "token.json"
    creds_path = HERE.parents[2] / "credentials.json"
    token = json.loads(token_path.read_text())
    if token.get("expiry", "").replace("Z", "+00:00"):
        return token["access_token"]
    creds = json.loads(creds_path.read_text())["installed"]
    data = urllib.parse.urlencode(
        {
            "client_id": creds["client_id"],
            "client_secret": creds["client_secret"],
            "refresh_token": token["refresh_token"],
            "grant_type": "refresh_token",
        }
    ).encode()
    refreshed = json.load(urllib.request.urlopen("https://oauth2.googleapis.com/token", data=data))
    token["access_token"] = refreshed["access_token"]
    token_path.write_text(json.dumps(token))
    return token["access_token"]


def download(file_id: str, dest: Path) -> None:
    if dest.exists() and dest.stat().st_size > 0:
        return
    dest.parent.mkdir(parents=True, exist_ok=True)
    token_path = HERE.parents[2] / "token.json"
    access = json.loads(token_path.read_text())["access_token"]
    url = urllib.parse.urlencode({"alt": "media", "supportsAllDrives": "true"})
    req = urllib.request.Request(
        f"https://www.googleapis.com/drive/v3/files/{file_id}?{url}",
        headers={"Authorization": f"Bearer {access}"},
    )
    try:
        payload = urllib.request.urlopen(req).read()
    except urllib.error.HTTPError as err:
        if err.code != 401:
            raise
        req = urllib.request.Request(
            f"https://www.googleapis.com/drive/v3/files/{file_id}?{url}",
            headers={"Authorization": f"Bearer {refresh_access_token()}"},
        )
        payload = urllib.request.urlopen(req).read()
    dest.write_bytes(payload)


def parse_indice(text: str) -> tuple[dict[str, str], dict[str, dict[str, str]]]:
    header: dict[str, str] = {}
    blocks: dict[str, dict[str, str]] = {}
    current: dict[str, str] | None = None
    for raw in text.replace("\r\n", "\n").replace("\r", "\n").split("\n"):
        line = raw.strip()
        if not line:
            continue
        head = re.match(r"^(INTERVISTA|VIDEO|CLIP CANDIDATE INDICIZZATE)\s*:\s*(.*)$", line, re.IGNORECASE)
        if head:
            header[head.group(1).lower()] = head.group(2).strip()
            continue
        block = BLOCK_RE.match(line)
        if block:
            current = {"index": f"{int(block.group(1)):02d}", "start": block.group(2), "end": block.group(3)}
            blocks[current["index"]] = current
            continue
        field = FIELD_RE.match(line)
        if field and current is not None:
            current[field.group(1).lower()] = field.group(2).strip()
            continue
        if current is not None and line:
            key = "sintesi" if "sintesi" in current else "vector description"
            current[key] = (current.get(key, "") + " " + line).strip()
    return header, blocks


def main() -> None:
    listing = json.loads(LISTING.read_text())
    files = {e["id"]: e for e in listing["entries"] if e["type"] == "file"}
    indice_by_dir: dict[str, dict] = {}
    for entry in listing["entries"]:
        if entry["type"] == "file" and entry["name"].lower() == "indice_clip.txt":
            indice_by_dir[str(Path(entry["path"]).parent)] = entry

    clips: list[dict[str, str]] = []
    for line in NEW_CLIPS.read_text().splitlines():
        if not line.strip():
            continue
        file_id, path, size, created = line.split("\t")
        clips.append({"id": file_id, "path": path, "size": size, "created": created})

    by_dir: dict[str, list[dict[str, str]]] = defaultdict(list)
    for clip in clips:
        by_dir[str(Path(clip["path"]).parent)].append(clip)

    manifest_dir = MANIFEST_DIR
    manifest_dir.mkdir(parents=True, exist_ok=True)
    INDICE_DIR.mkdir(parents=True, exist_ok=True)

    index_rows: list[dict[str, str]] = []
    missing: list[dict[str, str]] = []
    for folder in sorted(by_dir):
        sidecar = indice_by_dir.get(folder)
        if sidecar is None:
            for clip in by_dir[folder]:
                missing.append({"path": clip["path"], "reason": "indice_clip.txt not found"})
            continue
        local = INDICE_DIR / f"{slug(folder) or 'root'}.txt"
        download(sidecar["id"], local)
        header, blocks = parse_indice(local.read_text(encoding="utf-8", errors="replace"))
        subject = header.get("intervista", "") or Path(folder).name
        video = header.get("video", "")
        top = folder.split("/")[0]
        group = slug(top)
        subject_slug = slug(subject) or slug(Path(folder).name)
        local_subdir = f"clips/saggezza/{group}/{subject_slug}"

        for clip in by_dir[folder]:
            filename = Path(clip["path"]).name
            match = CLIP_RE.match(filename)
            if not match:
                missing.append({"path": clip["path"], "reason": "filename is not clip_NN.mp4"})
                continue
            clip_index = f"{int(match.group(1)):02d}"
            meta = blocks.get(clip_index)
            if meta is None:
                missing.append({"path": clip["path"], "reason": f"CLIP {clip_index} not in indice"})
                continue
            title = meta.get("titolo", "").strip()
            summary = meta.get("sintesi", "").strip()
            if not title or not summary:
                missing.append({"path": clip["path"], "reason": f"CLIP {clip_index} lacks title/summary"})
                continue
            topic = meta.get("argomento", "").strip()
            vector = meta.get("vector description", "").strip()
            start, end = meta["start"], meta["end"]

            tags = [subject_slug, group, "clip_editoriale", "saggezza", "intervista"]
            tags += keywords(topic)
            tags += [word for word in keywords(vector) if word not in tags]
            tags = list(dict.fromkeys(tag for tag in tags if tag))

            name = title
            description = (
                f"{summary} Clip editoriale «{title}» estratto dal video "
                f"«{video or filename}» ({subject}), finestra {start}–{end}."
            )
            if topic:
                description += f" Argomento: {topic}."

            manifest = {
                "drive_file_id": clip["id"],
                "name": name,
                "description": description,
                "tags": tags,
                "source": "youtube",
                "category": CATEGORY,
                "group": group,
                "local_subdir": local_subdir,
                "metadata": {
                    "content_type": "editorial_clip",
                    "clip_kind": "clip",
                    "subject": subject,
                    "source_video": video,
                    "clip_index": clip_index,
                    "clip_start": start,
                    "clip_end": end,
                    "topic": topic,
                    "vector_description": vector,
                    "drive_folder": f"Clips/Saggezza/{folder}",
                    "drive_bytes": clip["size"],
                    "drive_created": clip["created"],
                    "indice_file": sidecar["path"],
                },
            }
            out = manifest_dir / f"{group}__{subject_slug}__clip_{clip_index}.json"
            out.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")
            index_rows.append(
                {
                    "manifest": str(out.relative_to(HERE)),
                    "drive_file_id": clip["id"],
                    "path": clip["path"],
                    "subject": subject,
                    "group": group,
                    "clip_index": clip_index,
                }
            )

    (HERE / "manifest-index.json").write_text(
        json.dumps(
            {
                "generated_for": "2026-12-05",
                "category": CATEGORY,
                "clips": index_rows,
                "missing": missing,
                "counts": {"planned": len(index_rows), "missing": len(missing)},
            },
            ensure_ascii=False,
            indent=2,
        )
        + "\n"
    )
    print(f"manifests: {len(index_rows)}  missing: {len(missing)}")
    for row in missing[:20]:
        print(f"  MISSING {row['path']}: {row['reason']}")


if __name__ == "__main__":
    main()
