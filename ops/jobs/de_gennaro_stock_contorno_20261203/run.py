#!/usr/bin/env python3
"""Stock 4s — Totuccio Contorno, De Gennaro folder (2026-12-03).

Cuts fresh stock from five Contorno sources into 4-second clips and publishes
them to the De Gennaro Drive folder 1QoYtmTOUHD0w7aLNDCx846StULFEHJDI.

Contract (operator request):
  * every clip is exactly 4s long;
  * four sources yield one minute (00:00-01:00) => 15 clips each;
  * Qjvt-waE_go (49s) and hgLYUlIUM8Y (57s) are shorter than a minute, so they
    are covered up to their last full 4s clip (12 and 14 clips);
  * h3DQGJ1AfR0 (68:55) yields five 1-minute windows at 0, 10, 20, 30 and 40
    minutes => 75 clips.

Payload shape: POST /api/clips/process (internal/capabilities/youtube/dto).
Clip ids are deterministic (yt_<videoID>_<start>_<end>_v1), so re-running the
same payload UPSERTs instead of duplicating.

Usage (token is injected by scripts/with-velox-auth):
  scripts/with-velox-auth python3 ops/jobs/de_gennaro_stock_contorno_20261203/run.py
  ... --build-only     # write payloads, no submission
  ... --no-wait        # submit only, exit after ACK
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
JOB_DIR = Path(__file__).resolve().parent
FOLDER_ID = "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI"
CLIP_SECONDS = 4

SOURCES = [
    {
        "id": "kInoApibnOw",
        "title": 'IL TRADITORE - Clip "Deposizione di Totuccio Contorno"',
        "channel": "01Distribution",
        "duration": 131,
        "slug": "Il Traditore deposizione",
        "context": "scena della deposizione di Totuccio Contorno dal film Il Traditore",
        "windows": [(0, 60)],
    },
    {
        "id": "pR91fQFxIy8",
        "title": "Maxiprocesso V - Le parole di Contorno",
        "channel": "Scintille di futuro",
        "duration": 2164,
        "slug": "Maxiprocesso V Contorno",
        "context": "interrogatorio di Salvatore Contorno al maxiprocesso",
        "windows": [(0, 60)],
    },
    {
        "id": "Qjvt-waE_go",
        "title": "L'interrogatorio di Totuccio Contorno",
        "channel": "Gli eroi della legalita'",
        "duration": 49,
        "slug": "Interrogatorio Contorno",
        "context": "interrogatorio di Totuccio Contorno",
        "windows": [(0, 48)],
    },
    {
        "id": "hgLYUlIUM8Y",
        "title": "Roma - L'ex pentito Totuccio Contorno trasferito in località segreta. Il legale nega",
        "channel": "TrmWeb Sicilia",
        "duration": 57,
        "slug": "Contorno trasferito",
        "context": "servizio sul trasferimento in località segreta dell'ex pentito Totuccio Contorno",
        "windows": [(0, 56)],
    },
    {
        "id": "h3DQGJ1AfR0",
        "title": "intervista di Salvatore Totuccio Contorno",
        "channel": "MaxiProcesso",
        "duration": 4135,
        "slug": "Contorno intervista",
        "context": "intervista integrale a Salvatore Totuccio Contorno",
        "windows": [(0, 60), (600, 660), (1200, 1260), (1800, 1860), (2400, 2460)],
    },
]

TOPICS = [
    "Totuccio Contorno",
    "Salvatore Contorno",
    "maxiprocesso",
    "De Gennaro",
    "mafia",
    "depistaggio",
]


def hms(seconds: int) -> str:
    h, rem = divmod(int(seconds), 3600)
    m, s = divmod(rem, 60)
    return f"{h:02d}:{m:02d}:{s:02d}"


def window_label(idx: int, start: int, end: int) -> str:
    return f"parte {idx + 1} ({hms(start)}-{hms(end)})"


def build_segments(src: dict) -> list[dict]:
    segments: list[dict] = []
    for w_idx, (w_start, w_end) in enumerate(src["windows"]):
        label = window_label(w_idx, w_start, w_end)
        for start in range(w_start, w_end, CLIP_SECONDS):
            end = start + CLIP_SECONDS
            if end > w_end:
                break
            segments.append(
                {
                    "start": hms(start),
                    "end": hms(end),
                    "name": f"{src['slug']} {hms(start)}-{hms(end)}",
                    "category": "stock",
                    "summary": (
                        f"Clip stock da 4 secondi per montaggio: {src['context']} "
                        f"({src['title']}, {src['channel']}). {label}, "
                        f"finestra {hms(start)}-{hms(end)}."
                    ),
                    "topics": TOPICS + [label, f"minuto {w_start // 60}"],
                    "source_title": src["title"],
                    "source_channel": src["channel"],
                }
            )
    return segments


def build_payload(src: dict) -> dict:
    return {
        "url": f"https://www.youtube.com/watch?v={src['id']}",
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "destination": {"folder_id": FOLDER_ID, "create_subfolder": False},
        "segments": build_segments(src),
    }


def http(method: str, path: str, body: dict | None = None, headers: dict | None = None,
         timeout: int = 120) -> dict:
    url = BASE + path
    data = None
    hdrs = {"X-Velox-Admin-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    hdrs.update(headers or {})
    req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode(errors="ignore")
        raise SystemExit(f"HTTP {exc.code} {method} {path}: {detail}") from None
    return json.loads(raw) if raw.strip() else {}


def load(path: Path) -> dict | None:
    try:
        return json.loads(path.read_text())
    except (OSError, json.JSONDecodeError):
        return None


def save(path: Path, body: object) -> None:
    path.write_text(json.dumps(body, indent=2, ensure_ascii=False) + "\n")


def poll(job_id: str, vid: str, timeout: int, interval: int) -> dict:
    deadline = time.time() + timeout
    last = None
    log_path = JOB_DIR / "poll.log"
    while time.time() < deadline:
        body = http("GET", f"/api/jobs/{job_id}/full")
        status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        progress = body.get("progress")
        line = f"{time.strftime('%H:%M:%S')} {vid} {status} {progress} {body.get('current_detail', '')}"
        if line != last:
            with log_path.open("a") as fh:
                fh.write(line + "\n")
            last = line
        save(JOB_DIR / f"job.{vid}.latest.json", body)
        if status in {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}:
            return body
        time.sleep(interval)
    return {"status": "TIMEOUT", "job_id": job_id}


def write_results(src: dict, body: dict) -> None:
    result = body.get("result") or {}
    items = result.get("items") or []
    rows = [
        {
            "asset_id": item.get("id"),
            "name": item.get("name"),
            "start": item.get("start"),
            "end": item.get("end"),
            "duration_seconds": item.get("duration_seconds"),
            "status": item.get("status"),
            "local_path": item.get("local_path"),
            "size_bytes": item.get("size_bytes"),
            "content_sha256": item.get("content_sha256"),
            "drive_file_id": item.get("drive_file_id"),
            "drive_link": item.get("drive_link"),
            "drive_folder_id": item.get("drive_folder_id"),
        }
        for item in items
    ]
    save(
        JOB_DIR / f"results.{src['id']}.json",
        {
            "video_id": src["id"],
            "video_url": f"https://www.youtube.com/watch?v={src['id']}",
            "title": src["title"],
            "job_id": body.get("id") or (body.get("job") or {}).get("id"),
            "job_status": body.get("status") or (body.get("job") or {}).get("status"),
            "destination_folder_id": FOLDER_ID,
            "requested": len(build_segments(src)),
            "processed": sum(1 for r in rows if r["status"] == "processed"),
            "failed": sum(1 for r in rows if r["status"] not in ("processed", "skipped")),
            "with_drive_file": sum(1 for r in rows if r["drive_file_id"]),
            "assets": rows,
        },
    )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--no-wait", action="store_true")
    parser.add_argument("--timeout", type=int, default=7200)
    parser.add_argument("--interval", type=int, default=15)
    args = parser.parse_args()

    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth", file=sys.stderr)
        return 2

    payloads = {}
    for src in SOURCES:
        payload = build_payload(src)
        payloads[src["id"]] = payload
        save(JOB_DIR / f"payload.{src['id']}.json", payload)
        print(f"built {src['id']}: {len(payload['segments'])} clips x {CLIP_SECONDS}s")

    if args.build_only:
        return 0

    for src in SOURCES:
        vid = src["id"]
        submission = load(JOB_DIR / f"submission.{vid}.json") or {}
        job_id = submission.get("job_id")
        if job_id:
            existing = load(JOB_DIR / f"job.{vid}.latest.json") or {}
            if (existing.get("status") or "") in {"SUCCEEDED", "INDEX_PENDING"}:
                print(f"skip {vid}: already {existing.get('status')} ({job_id})")
                continue
        if not job_id:
            ack = http(
                "POST",
                "/api/clips/process",
                payloads[vid],
                {"Idempotency-Key": f"de-gennaro-stock4s-20261203-{vid}-v1"},
            )
            job_id = ack.get("job_id")
            if isinstance(job_id, dict):
                job_id = job_id.get("id")
            if not job_id:
                raise SystemExit(f"no job_id in ACK for {vid}: {ack}")
            save(
                JOB_DIR / f"submission.{vid}.json",
                {
                    "video_id": vid,
                    "job_id": job_id,
                    "requested": len(payloads[vid]["segments"]),
                    "ack": ack,
                },
            )
            print(f"submitted {vid}: {job_id} ({len(payloads[vid]['segments'])} clips)")
        if args.no_wait:
            continue
        body = poll(job_id, vid, args.timeout, args.interval)
        status = body.get("status") or (body.get("job") or {}).get("status")
        print(f"{vid}: {status} ({job_id})")
        write_results(src, body)
        if status != "SUCCEEDED":
            print(f"{vid} ended {status}; stopping the sequence", file=sys.stderr)
            return 1

    # Aggregate manifest + per-source results.
    manifest = {"date": "2026-12-03", "project": "De Gennaro", "kind": "stock_4s",
                "destination_folder_id": FOLDER_ID, "clip_seconds": CLIP_SECONDS,
                "sources": []}
    for src in SOURCES:
        res = load(JOB_DIR / f"results.{src['id']}.json") or {}
        manifest["sources"].append(
            {
                "video_id": src["id"],
                "title": src["title"],
                "url": f"https://www.youtube.com/watch?v={src['id']}",
                "windows": [f"{hms(a)}-{hms(b)}" for a, b in src["windows"]],
                "requested": res.get("requested"),
                "processed": res.get("processed"),
                "failed": res.get("failed"),
                "with_drive_file": res.get("with_drive_file"),
                "job_id": res.get("job_id"),
                "job_status": res.get("job_status"),
            }
        )
    manifest["requested"] = sum(s["requested"] or 0 for s in manifest["sources"])
    manifest["processed"] = sum(s["processed"] or 0 for s in manifest["sources"])
    manifest["failed"] = sum(s["failed"] or 0 for s in manifest["sources"])
    manifest["with_drive_file"] = sum(s["with_drive_file"] or 0 for s in manifest["sources"])
    save(JOB_DIR / "manifest.json", manifest)
    print(json.dumps(manifest, indent=2))
    return 0 if manifest["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
