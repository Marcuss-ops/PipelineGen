#!/usr/bin/env python3
"""Build and submit one /api/clips/process job per editorial JSON in videos/.

Each videos/<videoID>.json is the editorial source (main clips, hooks <=15s,
micro clips). The endpoint payload only carries url + segments + destination,
per internal/capabilities/assets/youtube/AGENTS.md:

    start/end -> start/end
    topic     -> name
    summary   -> summary (and -> hook for category=hook)
    vector_description -> topics + tags
    clip_id is editorial only, never sent

All 6 videos publish flat into the existing Clips/Rap/Djvlad_meekMill folder
(create_subfolder=false). QrJYPTnRvrU is excluded: it was processed in the
previous job job_1796663199699276827_d711ebd5.

Usage (needs VELOX_ADMIN_TOKEN, i.e. run under scripts/with-velox-auth):
    python3 run_batch.py --build-only
    python3 run_batch.py
"""

import argparse
import json
import os
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent
VIDEOS = ROOT / "videos"
DESTINATION = {
    "folder_id": "1loE_sDBtmxss1c4XozteZnCtOkFKvmaO",
    "create_subfolder": False,
}
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "")
ALREADY_DONE = {"QrJYPTnRvrU"}


def parse_ts(value: str) -> int:
    parts = [int(p) for p in value.strip().split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    if len(parts) == 3:
        return parts[0] * 3600 + parts[1] * 60 + parts[2]
    raise ValueError(f"unsupported timestamp: {value!r}")


def keywords(vector_description: str) -> list[str]:
    seen, out = set(), []
    for raw in re.split(r"[\s,;]+", vector_description.strip()):
        token = raw.strip(".,:;()[]{}\"'")
        if not token or token.lower() in seen:
            continue
        seen.add(token.lower())
        out.append(token)
    return out


def make_segment(item: dict, category: str, title: str) -> dict:
    start, end = item["start"], item["end"]
    duration = parse_ts(end) - parse_ts(start)
    if not (4 <= duration <= 60):
        raise ValueError(
            f"clip {item['clip_id']} ({category}): {start}-{end} = {duration}s "
            "outside canonical 4..60s gate"
        )
    words = keywords(item["vector_description"])
    seg = {
        "start": start,
        "end": end,
        "name": item["topic"],
        "category": category,
        "source_title": title,
        "summary": item["summary"],
        "topics": words,
        "tags": words,
    }
    if category == "hook":
        seg["hook"] = item["summary"]
    return seg


def build(video: dict) -> dict:
    title = video["title"]
    segments = []
    for item in video["clips"]:
        segments.append(make_segment(item, "main", title))
    for item in video["hook_clips_max_15s"]:
        segments.append(make_segment(item, "hook", title))
    for item in video["micro_clips"]:
        segments.append(make_segment(item, "micro", title))
    return {
        "url": video["video_url"],
        "segments": segments,
        "destination": DESTINATION,
    }


def http(method: str, path: str, body: dict | None = None,
         headers: dict | None = None, timeout: int = 180) -> dict:
    data = None
    hdrs = {"X-Velox-Admin-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    hdrs.update(headers or {})
    req = urllib.request.Request(BASE + path, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode(errors="ignore")
        raise SystemExit(f"HTTP {exc.code} {method} {path}: {detail}") from None
    return json.loads(raw) if raw.strip() else {}


def save(path: Path, body: object) -> None:
    path.write_text(json.dumps(body, indent=2, ensure_ascii=False) + "\n")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--build-only", action="store_true")
    ap.add_argument("--resubmit", action="store_true")
    args = ap.parse_args()

    payloads = {}
    for path in sorted(VIDEOS.glob("*.json")):
        vid = path.stem
        if vid in ALREADY_DONE:
            continue
        video = json.loads(path.read_text())
        payload = build(video)
        payloads[vid] = payload
        save(ROOT / f"payload.{vid}.json", payload)
        counts = {c: sum(1 for s in payload["segments"] if s["category"] == c)
                  for c in ("main", "hook", "micro")}
        print(f"built {vid}: {len(payload['segments'])} segments "
              f"{counts} -> {video['title'][:70]}")

    if args.build_only:
        return 0
    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth",
              file=sys.stderr)
        return 2

    results = []
    for vid, payload in payloads.items():
        sub_path = ROOT / f"submission.{vid}.json"
        existing = json.loads(sub_path.read_text()) if sub_path.exists() else {}
        job_id = None if args.resubmit else existing.get("job_id")
        if job_id:
            print(f"skip {vid}: already submitted as {job_id}")
        else:
            ack = http(
                "POST",
                "/api/clips/process",
                payload,
                {"Idempotency-Key": f"djvlad-meekmill-20261207-{vid}-v1"},
            )
            raw = ack.get("job_id")
            job_id = raw.get("id") if isinstance(raw, dict) else raw
            if not job_id:
                raise SystemExit(f"no job_id in ACK for {vid}: {ack}")
            save(sub_path, {
                "video_id": vid,
                "job_id": job_id,
                "requested": len(payload["segments"]),
                "destination_folder_id": DESTINATION["folder_id"],
                "ack": ack,
            })
            print(f"submitted {vid}: {job_id} ({len(payload['segments'])} clips)")
        results.append((vid, job_id, len(payload["segments"])))

    print("\njob_id / requested")
    statuses = []
    for vid, job_id, requested in results:
        body = http("GET", f"/api/jobs/{job_id}/full")
        status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        statuses.append((vid, job_id, status))
        print(f"  {vid}  {job_id}  {status}  ({requested} clips)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
