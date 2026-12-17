#!/usr/bin/env python3
"""Canonical discovery of the latest N videos of a YouTube channel (ticket 02).

Two phases:
  1. `yt-dlp --flat-playlist` only to get the ordered video IDs;
  2. per-video full metadata (title/duration/channel/upload_date) so titles are
     never truncated and dates/durations are exact.

Validation is fail-closed: truncated titles, `NA` dates/durations, empty
channels or wrong ordering abort before writing `sources.json`.

Usage:
  python3 ops/tools/latest_channel_videos.py \
    --channel "https://www.youtube.com/@Bugalalla/videos" --limit 3 \
    --out ops/jobs/<job>/sources.json --group bugalalla \
    --folder-id <id> --celebrity Garlasco --path Clips/Saggezza/Garlasco
  python3 ops/tools/latest_channel_videos.py --check ops/jobs/<job>/sources.json
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import subprocess
import sys
import time
import unicodedata
import urllib.parse
import urllib.request

DATE_RE = re.compile(r"^\d{8}$")
TRUNCATED_SUFFIXES = ("...", "…")


class DiscoveryError(Exception):
    pass


def sanitize_folder_name(title: str, vid: str, upload_date: str = "",
                         max_len: int = 100) -> str:
    text = unicodedata.normalize("NFKC", title or "")
    text = re.sub(r'[\\/:*?"<>|\r\n\t]+', "_", text)
    text = re.sub(r"\s+", " ", text).strip(" ._")
    prefix = f"{upload_date}-clips-{vid}"
    budget = max(10, max_len - len(prefix) - 3)
    if len(text) > budget:
        text = text[:budget].rstrip(" ._-")
    return f"{prefix} - {text}" if text else prefix


def video_id_from_url(url: str) -> str:
    m = re.search(r"[?&]v=([A-Za-z0-9_-]{6,})", url)
    if m:
        return m.group(1)
    return url.rstrip("/").rsplit("/", 1)[-1]


def run_command(cmd: list[str], timeout: int = 60, retries: int = 2) -> str:
    last = None
    for attempt in range(retries + 1):
        try:
            proc = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout)
        except subprocess.TimeoutExpired as exc:
            last = f"timeout dopo {timeout}s"
            if attempt < retries:
                time.sleep(1 + attempt)
                continue
            raise DiscoveryError(f"{' '.join(cmd[:3])}: {last}") from exc
        if proc.returncode == 0:
            return proc.stdout
        last = (proc.stderr or proc.stdout or "").strip()[-400:]
        if attempt < retries:
            time.sleep(1 + attempt)
            continue
    raise DiscoveryError(f"{' '.join(cmd[:3])}: {last}")


def fetch_info_api(video_url: str, base: str | None = None,
                   token: str | None = None, opener=urllib.request.urlopen) -> dict:
    base = (base or os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")).rstrip("/")
    token = token or os.environ.get("VELOX_ADMIN_TOKEN", "")
    if not token:
        raise DiscoveryError("API fallback: VELOX_ADMIN_TOKEN mancante")
    q = urllib.parse.urlencode({"url": video_url})
    req = urllib.request.Request(
        f"{base}/api/clips/info?{q}",
        headers={"X-Velox-Admin-Token": token},
    )
    try:
        with opener(req, timeout=60) as r:
            data = json.loads(r.read().decode())
    except Exception as exc:  # noqa: BLE001 - network/HTTP
        raise DiscoveryError(f"API fallback failed: {type(exc).__name__}: {exc}") from exc
    duration = data.get("duration")
    if duration is None and data.get("duration_ms") is not None:
        duration = float(data["duration_ms"]) / 1000.0
    if isinstance(duration, float) and not duration.is_integer():
        duration = int(round(duration))
    upload_date = data.get("upload_date") or data.get("published_at") or data.get("uploaded_at") or ""
    upload_date = str(upload_date)
    m = re.match(r"(\d{4})-?(\d{2})-?(\d{2})", upload_date)
    if m:
        upload_date = "".join(m.groups())
    return {
        "id": data.get("video_id") or data.get("id") or video_id_from_url(video_url),
        "title": data.get("title") or "",
        "duration": int(duration) if duration not in (None, "") else None,
        "channel": data.get("channel") or data.get("channel_name") or data.get("uploader") or "",
        "upload_date": upload_date,
        "webpage_url": data.get("webpage_url") or video_url,
    }


def list_channel_ids(channel: str, limit: int, yt_dlp: str = "yt-dlp",
                     runner=run_command) -> list[str]:
    out = runner(
        [yt_dlp, "--flat-playlist", "--playlist-end", str(limit),
         "--print", "%(id)s", channel],
        timeout=120, retries=2,
    )
    ids = [line.strip() for line in out.splitlines() if line.strip()]
    # de-duplicate while preserving order
    seen, unique = set(), []
    for vid in ids:
        if vid in seen:
            continue
        seen.add(vid)
        unique.append(vid)
    if not unique:
        raise DiscoveryError(f"nessun video trovato per il canale {channel}")
    return unique[:limit]


def fetch_video_metadata(vid: str, yt_dlp: str = "yt-dlp",
                         runner=run_command, api_fallback=True,
                         lang: str = "") -> dict:
    url = f"https://www.youtube.com/watch?v={vid}"
    try:
        cmd = [yt_dlp, "--skip-download", "--no-warnings"]
        if lang:
            cmd += ["--extractor-args", f"youtube:lang={lang}"]
        cmd += ["--print",
                "%(id)s\t%(title)s\t%(duration)s\t%(channel)s\t%(upload_date)s\t%(webpage_url)s",
                url]
        out = runner(cmd, timeout=60, retries=2)
        line = next((l for l in out.splitlines() if l.strip()), "")
        parts = (line.split("\t") + [""] * 6)[:6]
        meta = {
            "id": parts[0].strip() or vid,
            "title": parts[1].strip(),
            "duration": parts[2].strip(),
            "channel": parts[3].strip(),
            "upload_date": parts[4].strip(),
            "webpage_url": parts[5].strip() or url,
        }
    except DiscoveryError as exc:
        if not api_fallback:
            raise
        try:
            meta = fetch_info_api(url)
        except DiscoveryError as api_exc:
            raise DiscoveryError(f"{vid}: yt-dlp e fallback API falliti ({exc}; {api_exc})") from api_exc
    try:
        meta["duration"] = int(float(meta["duration"]))
    except (TypeError, ValueError):
        meta["duration"] = None
    upload = str(meta.get("upload_date") or "").strip()
    if upload in ("", "NA", "None"):
        upload = ""
    else:
        m = re.match(r"(\d{4})-?(\d{2})-?(\d{2})", upload)
        if m:
            upload = "".join(m.groups())
    meta["upload_date"] = upload
    if not meta.get("id"):
        meta["id"] = vid
    return meta


def validate_record(meta: dict, vid: str) -> list[str]:
    errs = []
    title = str(meta.get("title") or "").strip()
    if not title:
        errs.append(f"{vid}: titolo vuoto")
    if title.endswith(TRUNCATED_SUFFIXES):
        errs.append(f"{vid}: titolo troncato ({title!r})")
    dur = meta.get("duration")
    if not isinstance(dur, int) or dur <= 0:
        errs.append(f"{vid}: durata non valida ({dur!r})")
    upload = str(meta.get("upload_date") or "").strip()
    if not DATE_RE.match(upload):
        errs.append(f"{vid}: upload_date non valida ({upload!r})")
    channel = str(meta.get("channel") or "").strip()
    if not channel:
        errs.append(f"{vid}: canale vuoto")
    return errs


def validate_sources(doc: dict, expected_limit: int | None = None,
                     require_folder: bool = False,
                     require_date_order: bool = True) -> list[str]:
    errs = []
    if not isinstance(doc, dict) or not doc:
        return ["sources.json vuoto o non oggetto"]
    for group, value in doc.items():
        if not isinstance(value, dict):
            errs.append(f"{group}: valore non oggetto")
            continue
        urls = value.get("urls") or []
        titles = value.get("titles") or []
        durations = value.get("durations") or []
        dates = value.get("upload_dates") or []
        n = len(urls)
        if expected_limit is not None and n != expected_limit:
            errs.append(f"{group}: {n} video != limite {expected_limit}")
        if not urls:
            errs.append(f"{group}: nessun video")
        if not (n == len(titles) == len(durations) == len(dates)):
            errs.append(f"{group}: lunghezze urls/titles/durations/upload_dates non coerenti "
                        f"({n}/{len(titles)}/{len(durations)}/{len(dates)})")
        channels = value.get("channels")
        if channels is not None:
            if not isinstance(channels, list) or len(channels) != n or any(
                    not str(c or "").strip() for c in channels):
                errs.append(f"{group}: channels non coerente con urls")
        elif not value.get("channel"):
            errs.append(f"{group}: channel vuoto")
        if require_folder and not value.get("folder_id"):
            errs.append(f"{group}: folder_id vuoto")
        prev_date = None
        for i in range(min(n, len(titles), len(durations), len(dates))):
            vid = video_id_from_url(str(urls[i]))
            ch = value["channel"] if channels is None else channels[i]
            meta = {
                "title": titles[i], "duration": durations[i],
                "channel": ch, "upload_date": str(dates[i]),
            }
            errs.extend(f"{group}: {e}" for e in validate_record(meta, vid))
            d = str(dates[i])
            if require_date_order and DATE_RE.match(d):
                if prev_date is not None and d > prev_date:
                    errs.append(f"{group}: ordine date non decrescente a {vid} ({d} > {prev_date})")
                prev_date = d
    return errs


def discover(channel: str, limit: int, *, group: str, folder_id: str = "",
             celebrity: str = "", path: str = "", yt_dlp: str = "yt-dlp",
             sleep: float = 0.0, runner=run_command, api_fallback=True) -> dict:
    ids = list_channel_ids(channel, limit, yt_dlp=yt_dlp, runner=runner)
    metas = []
    for i, vid in enumerate(ids):
        if i and sleep:
            time.sleep(sleep)
        meta = fetch_video_metadata(vid, yt_dlp=yt_dlp, runner=runner,
                                    api_fallback=api_fallback)
        errs = validate_record(meta, vid)
        if errs:
            raise DiscoveryError("; ".join(errs))
        metas.append(meta)
    # newest first
    for a, b in zip(metas, metas[1:]):
        if b["upload_date"] > a["upload_date"]:
            raise DiscoveryError(
                f"ordine date incoerente: {a['id']} ({a['upload_date']}) prima di "
                f"{b['id']} ({b['upload_date']})"
            )
    channel_name = next((m["channel"] for m in metas if m.get("channel")), "")
    record = {
        "celebrity": celebrity,
        "channel": channel_name,
        "folder_id": folder_id,
        "path": path,
        "urls": [f"https://www.youtube.com/watch?v={m['id']}" for m in metas],
        "titles": [m["title"] for m in metas],
        "durations": [m["duration"] for m in metas],
        "upload_dates": [m["upload_date"] for m in metas],
    }
    doc = {group or "channel": record}
    errs = validate_sources(doc, expected_limit=limit, require_folder=bool(folder_id))
    if errs:
        raise DiscoveryError("; ".join(errs))
    return doc


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Latest channel videos discovery")
    parser.add_argument("--channel", default="")
    parser.add_argument("--limit", type=int, default=3)
    parser.add_argument("--out", default="")
    parser.add_argument("--group", default="")
    parser.add_argument("--folder-id", default="")
    parser.add_argument("--celebrity", default="")
    parser.add_argument("--path", default="")
    parser.add_argument("--yt-dlp", default="yt-dlp")
    parser.add_argument("--sleep", type=float, default=0.0)
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--no-api-fallback", action="store_true")
    parser.add_argument("--check", nargs="?", const="", default=None,
                        help="validate an existing sources.json (path or --out)")
    args = parser.parse_args(argv)

    if args.check is not None:
        path = args.check or args.out
        if not path:
            print("--check richiede un percorso o --out", file=sys.stderr)
            return 2
        p = pathlib.Path(path)
        if not p.exists():
            print(f"file non trovato: {p}", file=sys.stderr)
            return 2
        errs = validate_sources(json.loads(p.read_text()), expected_limit=None,
                                require_folder=True)
        for e in errs:
            print("INVALID", e)
        print(f"check {p}: {'OK' if not errs else f'{len(errs)} errori'}")
        return 0 if not errs else 1

    if not args.channel:
        print("--channel è obbligatorio (oppure usa --check)", file=sys.stderr)
        return 2
    try:
        doc = discover(
            args.channel, args.limit, group=args.group, folder_id=args.folder_id,
            celebrity=args.celebrity, path=args.path, yt_dlp=args.yt_dlp,
            sleep=args.sleep, api_fallback=not args.no_api_fallback,
        )
    except DiscoveryError as exc:
        print(f"ERRORE: {exc}", file=sys.stderr)
        return 1
    if args.out:
        out = pathlib.Path(args.out)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
        print(f"scritto {out}")
    if args.json or not args.out:
        print(json.dumps(doc, indent=1, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    sys.exit(main())
