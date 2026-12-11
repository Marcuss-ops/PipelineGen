#!/usr/bin/env python3
"""Derive real words-per-minute profiles from produced voiceovers.

Ticket belen-stefano-postmortem/11: the pre-TTS duration estimate used a single
150 wpm constant, so a 1.1x Italian voice could miss the declared window by
several minutes and the run was discovered only after paying for TTS + render.

This script reads the Producer's job DB read-only and measures, for every
SUCCEEDED run that recorded scene_speech_timings:

    wpm = words / (local_duration_us / 60e6)

then normalizes it to rate 1.0 by dividing by the payload's tts_rate (accepted
spellings: "1.1x", "+10%", "110", "1.1"). Per language it reports the median,
p10 and p90, with the sample size and the source job ids, and writes
internal/capabilities/scripts/speech_profiles.json.

Usage:
    python3 scripts/calibrate-speech-rate.py [--db PATH] [--out PATH] [--min-samples N]

Exit codes: 0 written, 2 DB missing/unreadable, 3 no usable samples.
The DB is never written: the connection is opened with mode=ro.
"""

from __future__ import annotations

import argparse
import json
import os
import statistics
import sqlite3
import sys
from datetime import datetime, timezone

DEFAULT_DB = "data/jobs/jobs.db.sqlite"
DEFAULT_OUT = "internal/capabilities/scripts/speech_profiles.json"
DEFAULT_MIN_SAMPLES = 3


def parse_rate(raw) -> float:
    """Normalize a payload tts_rate into a speech multiplier."""
    if raw is None:
        return 1.0
    text = str(raw).strip().lower()
    if not text:
        return 1.0
    try:
        if text.endswith("x"):
            value = float(text[:-1])
        elif text.endswith("%"):
            value = 1.0 + float(text[:-1]) / 100.0
        else:
            value = float(text)
            if value > 10:  # "110" means 110%
                value /= 100.0
        return value if value > 0 else 1.0
    except ValueError:
        return 1.0


def percentile(values, fraction: float) -> float:
    ordered = sorted(values)
    if not ordered:
        return 0.0
    index = min(len(ordered) - 1, max(0, round((len(ordered) - 1) * fraction)))
    return ordered[index]


def load_samples(conn: sqlite3.Connection):
    query = """
        SELECT j.id, j.video_name, p.payload, r.result_payload
        FROM jobs j
        JOIN job_payloads p ON p.job_id = j.id
        JOIN job_results r ON r.job_id = j.id
        WHERE UPPER(j.status) = 'SUCCEEDED'
    """
    samples = []
    for job_id, video_name, payload_raw, result_raw in conn.execute(query):
        try:
            payload = json.loads(payload_raw)
            result = json.loads(result_raw)
        except (TypeError, ValueError):
            continue
        result = result.get("result", result)
        timings = result.get("scene_speech_timings") or []
        items = payload.get("items") or []
        if not timings or not items:
            continue
        item = items[0]
        language = str(item.get("language") or "").strip().lower()
        if not language:
            continue
        rate = parse_rate((item.get("output") or {}).get("tts_rate"))
        words = 0
        seconds = 0.0
        for timing in timings:
            count = len(timing.get("words") or [])
            duration_us = int(timing.get("local_duration_us") or 0)
            if count <= 0 or duration_us <= 0:
                continue
            words += count
            seconds += duration_us / 1_000_000.0
        if words < 20 or seconds <= 0:
            continue
        wpm = (words / seconds) * 60.0 / rate
        if not (40.0 <= wpm <= 400.0):
            continue
        samples.append({
            "language": language,
            "wpm": round(wpm, 2),
            "rate": rate,
            "words": words,
            "seconds": round(seconds, 3),
            "job_id": job_id,
            "video_name": video_name or "",
        })
    return samples


def build_profiles(samples, min_samples: int):
    by_language: dict[str, list[dict]] = {}
    for sample in samples:
        by_language.setdefault(sample["language"], []).append(sample)
    profiles = {}
    for language, rows in sorted(by_language.items()):
        if len(rows) < min_samples:
            continue
        values = [row["wpm"] for row in rows]
        profiles[language] = {
            "wpm_median": round(statistics.median(values), 2),
            "wpm_p10": round(percentile(values, 0.10), 2),
            "wpm_p90": round(percentile(values, 0.90), 2),
            "samples": len(values),
            "jobs": [row["job_id"] for row in rows[-20:]],
        }
    return profiles


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", default=DEFAULT_DB)
    parser.add_argument("--out", default=DEFAULT_OUT)
    parser.add_argument("--min-samples", type=int, default=DEFAULT_MIN_SAMPLES)
    args = parser.parse_args()

    if not os.path.exists(args.db):
        print(f"database not found: {args.db}", file=sys.stderr)
        return 2
    try:
        conn = sqlite3.connect(f"file:{args.db}?mode=ro", uri=True)
        samples = load_samples(conn)
    except sqlite3.Error as exc:
        print(f"cannot read {args.db}: {exc}", file=sys.stderr)
        return 2
    finally:
        try:
            conn.close()
        except Exception:
            pass

    profiles = build_profiles(samples, args.min_samples)
    if not profiles:
        print(f"no language reached {args.min_samples} samples; {len(samples)} usable samples", file=sys.stderr)
        return 3

    payload = {
        "schema": "speech-profiles.v1",
        "generated_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "source": os.path.basename(args.db),
        "method": "scene_speech_timings words / local_duration_us, normalized to rate 1.0",
        "profiles": profiles,
    }
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as handle:
        json.dump(payload, handle, indent=2, sort_keys=True)
        handle.write("\n")
    print(f"wrote {args.out}: {len(profiles)} languages from {len(samples)} samples")
    for language, profile in profiles.items():
        print(f"  {language}: {profile['wpm_median']} wpm (p10 {profile['wpm_p10']}, p90 {profile['wpm_p90']}, n={profile['samples']})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
