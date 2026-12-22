#!/usr/bin/env python3
"""Discovery + transcript preflight for clip batches (CP-09).

Turns raw YouTube candidates into an explicit, generator-ready sources.json.
Physical fetching remains owned by ops/tools/clips_fetch_transcripts.py; this
tool classifies the evidence and persists one status per candidate, with
incremental resume after timeouts.
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys
from typing import Any

STATUSES = {
    "USABLE_ORIGINAL", "USABLE_TRANSLATED", "TRANSCRIPT_EMPTY",
    "TRANSCRIPT_NO_TIMED_CUES", "BAD_RESPONSE", "TIMEOUT",
    "ALREADY_INDEXED", "DUPLICATE",
}
USABLE = {"USABLE_ORIGINAL", "USABLE_TRANSLATED"}


def load_candidates(path: pathlib.Path) -> list[dict]:
    payload = json.loads(path.read_text())
    if isinstance(payload, list):
        values = payload
    elif isinstance(payload, dict):
        values = payload.get("candidates") or payload.get("sources") or []
    else:
        values = []
    return [item for item in values if isinstance(item, dict)]


def load_known_ids(path: pathlib.Path | None) -> set[str]:
    if path is None or not path.exists():
        return set()
    payload = json.loads(path.read_text())
    if isinstance(payload, list):
        return {str(item.get("video_id") or item) for item in payload}
    return set(str(value) for value in (payload.get("video_ids") or []))


def classify(candidate: dict, *, known: set[str], seen: set[str], require_original: bool, transcript_dir: pathlib.Path | None) -> dict:
    video_id = str(candidate.get("video_id") or "")
    record = {
        "video_id": video_id,
        "url": candidate.get("url") or f"https://www.youtube.com/watch?v={video_id}",
        "checked_at": candidate.get("checked_at"),
        "attempts": int(candidate.get("fetch_attempts") or 0),
    }
    if not video_id:
        record.update(status="BAD_RESPONSE", reason="missing video_id")
        return record
    if video_id in known:
        record.update(status="ALREADY_INDEXED", reason="video already processed")
        return record
    if video_id in seen:
        record.update(status="DUPLICATE", reason="duplicate candidate")
        return record
    seen.add(video_id)

    fetch_status = str(candidate.get("fetch_status") or "").upper()
    if fetch_status in {"TRANSCRIPT_EMPTY", "BAD_RESPONSE", "YTDLP_BAD_RESPONSE", "TIMEOUT"}:
        status = "BAD_RESPONSE" if "BAD_RESPONSE" in fetch_status else fetch_status
        record.update(status=status, reason=str(candidate.get("reason") or fetch_status))
        return record
    if record["attempts"] > 3:
        record.update(status="BAD_RESPONSE", reason="retry budget exhausted")
        return record

    transcript = candidate.get("transcript")
    if transcript_dir is not None:
        path = transcript_dir / f"{video_id}.json"
        if path.exists():
            transcript = json.loads(path.read_text())
    if transcript is None:
        record.update(status="TRANSCRIPT_EMPTY", reason="no transcript evidence")
        return record
    cues = transcript.get("cues") if isinstance(transcript, dict) else None
    if not cues:
        record.update(status="TRANSCRIPT_NO_TIMED_CUES", reason="transcript has no timed cues")
        return record
    language = str(transcript.get("language") or candidate.get("language_detected") or "it")
    translated = bool(transcript.get("translated") or candidate.get("translated"))
    if translated and require_original:
        record.update(status="USABLE_TRANSLATED", reason="translated transcript not allowed by config",
                      language_detected=language)
        return record
    record.update(
        status="USABLE_TRANSLATED" if translated else "USABLE_ORIGINAL",
        reason="ok", language_detected=language, cue_count=len(cues),
    )
    return record


def preflight(candidates: list[dict], *, known: set[str], require_original: bool,
              transcript_dir: pathlib.Path | None, previous: dict[str, dict] | None = None) -> dict[str, dict]:
    records = dict(previous or {})
    seen = {value for value, record in records.items() if record.get("status") in USABLE}
    encountered: set[str] = set()
    for candidate in candidates:
        video_id = str(candidate.get("video_id") or "")
        if video_id and video_id in encountered:
            # A repeated candidate is always reported explicitly, even when a
            # first pass already persisted a non-usable classification.
            records[video_id] = classify(
                candidate, known=known, seen=seen | {video_id},
                require_original=require_original, transcript_dir=transcript_dir,
            )
            continue
        if video_id:
            encountered.add(video_id)
        if video_id and video_id in records and records[video_id].get("status") in STATUSES:
            continue  # incremental resume: never re-classify a persisted candidate
        record = classify(candidate, known=known, seen=seen,
                          require_original=require_original, transcript_dir=transcript_dir)
        if video_id:
            records[video_id] = record
    return records


def save_sources(path: pathlib.Path, records: dict[str, dict]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(records, indent=2, sort_keys=True) + "\n")


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Classify YouTube candidates before generation")
    parser.add_argument("--candidates", required=True)
    parser.add_argument("--config", required=True)
    parser.add_argument("--known", default="")
    parser.add_argument("--output", default="sources.json")
    parser.add_argument("--transcript-dir", default="")
    args = parser.parse_args(argv)

    cfg = json.loads(pathlib.Path(args.config).read_text())
    require_original = bool((cfg.get("discovery") or {}).get("require_original_transcript", False))
    output = pathlib.Path(args.output)
    previous = json.loads(output.read_text()) if output.exists() else None
    known = load_known_ids(pathlib.Path(args.known) if args.known else None)
    transcript_dir = pathlib.Path(args.transcript_dir) if args.transcript_dir else None

    candidates = load_candidates(pathlib.Path(args.candidates))
    records = preflight(candidates, known=known, require_original=require_original,
                        transcript_dir=transcript_dir, previous=previous)
    save_sources(output, records)
    usable = [r for r in records.values() if r.get("status") in USABLE]
    print(f"preflight: candidates={len(records)} usable={len(usable)} output={output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
