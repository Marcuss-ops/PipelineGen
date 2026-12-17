#!/usr/bin/env python3
"""Canonical textual YouTube search discovery (ticket 08).

Builds a sources.json group from a YouTube search query:
  - `--sort date` uses the observed search URL sort parameter (`sp=CAI=`,
    one level of URL encoding); `relevance` keeps the provider order.
  - `--lang` localizes metadata (titles) via extractor args; it does NOT
    certify the audio language.
  - `--exclude-known` skips video ids found in local job manifests and
    confirms residual candidates against the catalog with an exact
    source_id search plus the operator inventory (covers non-indexed assets).
  - Detailed per-video metadata is validated (full title, real YYYYMMDD date,
    positive duration, non-empty channel, matching id). Invalid/private
    candidates are rejected and counted, not silently emitted.
  - Output is written atomically and validated before publishing.

Exit codes: 0 written/ok, 1 provider/validation error, 2 usage, 3 provider ok
but zero results (distinct from a provider failure).
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import latest_channel_videos as lcv  # noqa: E402

VALID_ID_RE = re.compile(r"^[A-Za-z0-9_-]{6,}$")
LANG_RE = re.compile(r"^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})?$")
VIDEO_IE_KEYS = {"youtube", "youtubevideo", "youtube_tab"}


class NoResultsError(lcv.DiscoveryError):
    pass


class CatalogError(lcv.DiscoveryError):
    pass


def validate_args(query: str, sort: str, lang: str, limit: int,
                  candidate_limit: int) -> None:
    if not str(query or "").strip():
        raise ValueError("--query è obbligatoria")
    if sort not in ("relevance", "date"):
        raise ValueError("--sort deve essere relevance o date")
    if lang and not LANG_RE.match(lang):
        raise ValueError(f"--lang non valida: {lang!r}")
    if not isinstance(limit, int) or limit < 1:
        raise ValueError("--limit deve essere un intero >= 1")
    if not isinstance(candidate_limit, int) or candidate_limit < 1:
        raise ValueError("--candidate-limit deve essere un intero >= 1")


def build_search_url(query: str, sort: str) -> str:
    params = [("search_query", query)]
    if sort == "date":
        # observed yt-dlp sort parameter for "upload date"; urlencode performs
        # the single canonical encoding level (sp=CAI%3D).
        params.append(("sp", "CAI="))
    return "https://www.youtube.com/results?" + urllib.parse.urlencode(params)


def list_search_ids(query: str, sort: str, yt_dlp: str = "yt-dlp",
                    runner=lcv.run_command) -> tuple[list[str], dict]:
    url = build_search_url(query, sort)
    out = runner(
        [yt_dlp, "--flat-playlist", "--print", "%(id)s\t%(ie_key)s\t%(url)s", url],
        timeout=120, retries=2,
    )
    seen: set[str] = set()
    ids: list[str] = []
    ignored = 0
    duplicates = 0
    for line in out.splitlines():
        line = line.strip()
        if not line:
            continue
        parts = line.split("\t")
        vid = parts[0].strip()
        if not VALID_ID_RE.match(vid):
            ignored += 1
            continue
        if len(parts) >= 2 and parts[1].strip():
            ie_key = parts[1].strip().lower()
            if ie_key and ie_key not in VIDEO_IE_KEYS:
                ignored += 1
                continue
        if len(parts) >= 3 and parts[2].strip():
            raw_url = parts[2].strip()
            if "watch?v=" not in raw_url and "/shorts/" not in raw_url:
                ignored += 1
                continue
        if vid in seen:
            duplicates += 1
            continue
        seen.add(vid)
        ids.append(vid)
    return ids, {"ignored_entities": ignored, "duplicates": duplicates, "search_url": url}


def _extract_watch_ids(node, out: set[str]) -> None:
    if isinstance(node, str):
        if "watch?v=" in node or "/shorts/" in node:
            vid = lcv.video_id_from_url(node)
            if VALID_ID_RE.match(vid):
                out.add(vid)
    elif isinstance(node, dict):
        for v in node.values():
            _extract_watch_ids(v, out)
    elif isinstance(node, list):
        for v in node:
            _extract_watch_ids(v, out)


def collect_manifest_known(manifest_root: pathlib.Path | None) -> set[str]:
    """Known video ids from local job manifests (fast prefilter)."""
    known: set[str] = set()
    if manifest_root is None or not pathlib.Path(manifest_root).is_dir():
        return known
    root = pathlib.Path(manifest_root)
    for pattern in ("*/sources.json", "*/manifest.json"):
        for p in sorted(root.glob(pattern)):
            try:
                _extract_watch_ids(json.loads(p.read_text()), known)
            except Exception:
                continue
    return known


class CatalogClient:
    """Exact catalog membership check (search + operator inventory)."""

    def __init__(self, base: str | None = None, token: str | None = None,
                 opener=urllib.request.urlopen, timeout: int = 60):
        self.base = (base or os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")).rstrip("/")
        self.token = token or os.environ.get("VELOX_ADMIN_TOKEN", "")
        self.opener = opener
        self.timeout = timeout

    def _json(self, method: str, path: str, body: dict | None = None) -> dict:
        if not self.token:
            raise CatalogError("VELOX_ADMIN_TOKEN mancante per il controllo catalogo")
        data = None
        headers = {"X-Velox-Admin-Token": self.token}
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(self.base + path, data=data, method=method, headers=headers)
        try:
            with self.opener(req, timeout=self.timeout) as r:
                payload = json.loads(r.read().decode())
        except urllib.error.HTTPError as exc:
            detail = exc.read().decode(errors="replace")[:200]
            raise CatalogError(f"catalogo HTTP {exc.code} {path}: {detail}") from exc
        except Exception as exc:  # noqa: BLE001
            raise CatalogError(f"catalogo {type(exc).__name__} {path}: {exc}") from exc
        if not isinstance(payload, dict):
            raise CatalogError(f"catalogo {path}: risposta non oggetto")
        return payload

    @staticmethod
    def _matches(items: list, vid: str) -> bool:
        prefix = f"yt_{vid}_"
        for item in items:
            if not isinstance(item, dict):
                continue
            for field in ("asset_id", "id", "source_ref"):
                if str(item.get(field) or "").startswith(prefix):
                    return True
            if str(item.get("source_id") or "") == vid:
                return True
        return False

    def search_exact(self, vid: str) -> bool:
        cursor = None
        seen_cursors = set()
        while True:
            body = {"query": "", "filters": {"source": "youtube", "source_id": vid},
                    "limit": 200}
            if cursor:
                body["cursor"] = cursor
            res = self._json("POST", "/api/media/search", body)
            if self._matches(res.get("items") or [], vid):
                return True
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen_cursors:
                return False
            seen_cursors.add(cursor)

    def operator_has(self, vid: str) -> bool:
        cursor = None
        seen_cursors = set()
        while True:
            q = {"source": "youtube", "search": vid, "limit": 200}
            if cursor:
                q["cursor"] = cursor
            res = self._json("GET", "/api/assets/operator/assets?" + urllib.parse.urlencode(q))
            if self._matches(res.get("items") or [], vid):
                return True
            cursor = res.get("next_cursor") or None
            if not cursor or cursor in seen_cursors:
                return False
            seen_cursors.add(cursor)

    def is_known(self, vid: str) -> bool:
        if self.search_exact(vid):
            return True
        # covers assets still not indexed (media/search is index-backed)
        return self.operator_has(vid)


def discover(query: str, limit: int, *, sort: str = "relevance", lang: str = "it",
             candidate_limit: int = 160, group: str = "", folder_id: str = "",
             exclude_known: bool = False, yt_dlp: str = "yt-dlp", sleep: float = 0.0,
             runner=lcv.run_command, api_fallback: bool = True, catalog=None,
             manifest_root: pathlib.Path | None = None) -> tuple[dict, dict]:
    validate_args(query, sort, lang, limit, candidate_limit)
    stats = {
        "query": query, "sort": sort, "lang": lang, "limit": limit,
        "candidate_limit": candidate_limit, "known_manifest": 0,
        "known_catalog": 0, "catalog_errors": 0, "rejected": [],
        "duplicates": 0, "ignored_entities": 0, "candidates_analyzed": 0,
        "candidates_available": 0, "partial": False,
    }
    ids, list_stats = list_search_ids(query, sort, yt_dlp=yt_dlp, runner=runner)
    stats.update(list_stats)
    stats["candidates_available"] = len(ids)
    if not ids:
        raise NoResultsError(f"ricerca '{query}': provider ok ma nessun risultato video")
    candidates = ids[:candidate_limit]
    stats["candidates_analyzed"] = len(candidates)

    if exclude_known:
        known_ids = collect_manifest_known(manifest_root)
        if catalog is None:
            catalog = CatalogClient()
    else:
        known_ids = set()

    metas = []
    for rank, vid in enumerate(candidates):
        if exclude_known and vid in known_ids:
            stats["known_manifest"] += 1
            continue
        if exclude_known:
            try:
                if catalog.is_known(vid):
                    stats["known_catalog"] += 1
                    continue
            except CatalogError as exc:
                # fail-closed for this candidate: never classify as new
                stats["catalog_errors"] += 1
                stats["rejected"].append({"id": vid, "reason": f"catalog_error: {exc}"})
                continue
        if rank and sleep:
            time.sleep(sleep)
        try:
            meta = lcv.fetch_video_metadata(vid, yt_dlp=yt_dlp, runner=runner,
                                            api_fallback=api_fallback, lang=lang)
        except lcv.DiscoveryError as exc:
            stats["rejected"].append({"id": vid, "reason": f"metadata: {exc}"})
            continue
        if meta.get("id") != vid:
            stats["rejected"].append({
                "id": vid, "reason": f"id mismatch: metadata id={meta.get('id')!r}"})
            continue
        errs = lcv.validate_record(meta, vid)
        if errs:
            stats["rejected"].append({"id": vid, "reason": "; ".join(errs)})
            continue
        metas.append({**meta, "rank": rank})

    if not metas:
        raise NoResultsError(
            f"ricerca '{query}': nessun video valido dopo i filtri "
            f"(candidati={len(candidates)}, scartati={len(stats['rejected'])}, "
            f"errori_catalogo={stats['catalog_errors']})")

    if sort == "date":
        metas.sort(key=lambda m: (-int(m["upload_date"]), m["rank"]))
    else:
        metas.sort(key=lambda m: m["rank"])
    metas = metas[:limit]
    partial = len(metas) < limit and len(ids) <= candidate_limit
    stats["partial"] = partial
    stats["returned"] = len(metas)

    record = {
        "query": query,
        "sort": sort,
        "lang": lang,
        "celebrity": query,
        "channel": metas[0]["channel"] if metas else "",
        "channels": [m["channel"] for m in metas],
        "folder_id": folder_id,
        "path": "",
        "urls": [f"https://www.youtube.com/watch?v={m['id']}" for m in metas],
        "titles": [m["title"] for m in metas],
        "durations": [m["duration"] for m in metas],
        "upload_dates": [m["upload_date"] for m in metas],
    }
    if partial:
        record["partial"] = True
    doc = {group or "search": record}
    errs = lcv.validate_sources(doc, expected_limit=None,
                                require_folder=bool(folder_id),
                                require_date_order=(sort == "date"))
    if len(record["urls"]) > limit:
        errs.append(f"limite superato: {len(record['urls'])} > {limit}")
    if errs:
        raise lcv.DiscoveryError("; ".join(errs))
    return doc, stats


def _write_atomic(path: pathlib.Path, doc: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_name(path.name + ".tmp")
    tmp.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
    os.replace(tmp, path)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical textual YouTube search discovery")
    parser.add_argument("--query", required=True)
    parser.add_argument("--sort", default="relevance", choices=["relevance", "date"])
    parser.add_argument("--lang", default="it")
    parser.add_argument("--limit", type=int, default=10)
    parser.add_argument("--candidate-limit", type=int, default=160)
    parser.add_argument("--exclude-known", action="store_true")
    parser.add_argument("--group", default="")
    parser.add_argument("--folder-id", default="")
    parser.add_argument("--out", required=True)
    parser.add_argument("--yt-dlp", default="yt-dlp")
    parser.add_argument("--sleep", type=float, default=0.0)
    parser.add_argument("--manifest-root", default=str(pathlib.Path(__file__).resolve().parents[1] / "jobs"))
    parser.add_argument("--no-api-fallback", action="store_true")
    args = parser.parse_args(argv)

    try:
        validate_args(args.query, args.sort, args.lang, args.limit, args.candidate_limit)
    except ValueError as exc:
        print(f"ERRORE argomenti: {exc}", file=sys.stderr)
        return 2
    try:
        doc, stats = discover(
            args.query, args.limit, sort=args.sort, lang=args.lang,
            candidate_limit=args.candidate_limit, group=args.group,
            folder_id=args.folder_id, exclude_known=args.exclude_known,
            yt_dlp=args.yt_dlp, sleep=args.sleep,
            api_fallback=not args.no_api_fallback,
            manifest_root=pathlib.Path(args.manifest_root),
        )
    except NoResultsError as exc:
        print(f"NESSUN RISULTATO: {exc}", file=sys.stderr)
        return 3
    except lcv.DiscoveryError as exc:
        print(f"ERRORE: {exc}", file=sys.stderr)
        return 1
    _write_atomic(pathlib.Path(args.out), doc)
    print(f"stats: {json.dumps(stats, ensure_ascii=False)}", file=sys.stderr)
    print(f"scritto {args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
