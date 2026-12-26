#!/usr/bin/env python3
"""One-command job inspection (TP-08).

Replaces the ad-hoc grep/python loop used to answer "where is this job and
what is blocking it?".

Usage (inside scripts/with-velox-auth so VELOX_ADMIN_TOKEN is set):
  python3 ops/tools/job_inspect.py --job <job_id> [--events 10] [--json]
  python3 ops/tools/job_inspect.py --project whack100 --since 2026-12-23 [--json]

The tool only reads the admin API:
  GET /api/jobs/{id}/full
  GET /api/jobs?limit=...
"""
from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone


def _parse_ts(value):
    if not value:
        return None
    try:
        parsed = datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    except ValueError:
        return None
    # --since arrives without a timezone while row timestamps carry one; a naive
    # timestamp would raise TypeError on comparison and abort the whole listing.
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=timezone.utc)
    return parsed


def _minutes(a, b):
    if not a or not b:
        return None
    return round((b - a).total_seconds() / 60.0, 1)


def _find_key(value, key, depth=0, hits=None):
    """Collect every value of `key` in a nested document (bounded depth)."""
    if hits is None:
        hits = []
    if depth > 6:
        return hits
    if isinstance(value, dict):
        if key in value and value[key] not in (None, "", [], {}):
            hits.append(value[key])
        for child in value.values():
            _find_key(child, key, depth + 1, hits)
    elif isinstance(value, list):
        for child in value[:200]:
            _find_key(child, key, depth + 1, hits)
    return hits


def inspect_document(doc: dict, events: int = 10) -> dict:
    """Pure projection of /api/jobs/{id}/full into the inspection contract."""
    if not isinstance(doc, dict):
        raise ValueError("job document must be an object")
    job = doc.get("job") if isinstance(doc.get("job"), dict) else doc
    result = doc.get("result") if isinstance(doc.get("result"), dict) else {}
    nested = result.get("result") if isinstance(result.get("result"), dict) else {}
    final_job = doc.get("final_job") if isinstance(doc.get("final_job"), dict) else None
    if final_job is None:
        final_job = nested.get("remote_final_job") or result.get("remote_final_job") or {}
    if not isinstance(final_job, dict):
        final_job = {}
    timing = doc.get("timing") or {}
    created = _parse_ts(doc.get("created_at") or job.get("created_at"))
    started = _parse_ts(doc.get("started_at") or job.get("started_at"))
    updated = _parse_ts(doc.get("updated_at") or job.get("updated_at"))
    completed = _parse_ts(doc.get("completed_at") or job.get("completed_at"))
    cancelled = _parse_ts(doc.get("cancelled_at") or job.get("cancelled_at"))

    status = doc.get("status") or job.get("status") or "UNKNOWN"
    stage = doc.get("current_stage") or doc.get("current_kind") or ""
    detail = doc.get("current_detail") or ""
    error = doc.get("error") or job.get("error") or ""

    prefetch_issue = _find_key(doc, "prefetch_issue")
    prepared = _find_key(doc, "prepared_assets")
    required = _find_key(doc, "required_assets")
    missing_assets = _find_key(doc, "missing_assets")
    blocking = _find_key(doc, "blocking_reason")

    raw_events = doc.get("events") or doc.get("timeline") or []
    tail = []
    if isinstance(raw_events, list):
        for ev in raw_events[-events:]:
            if isinstance(ev, dict):
                tail.append({
                    "timestamp": ev.get("timestamp") or ev.get("created_at") or ev.get("at"),
                    "stage": ev.get("stage") or ev.get("current_stage") or ev.get("kind") or ev.get("type"),
                    "detail": ev.get("detail") or ev.get("message") or ev.get("description") or ev.get("error"),
                })

    delivered = bool(doc.get("final_video_delivered"))
    return {
        "job_id": doc.get("id") or job.get("id"),
        "type": doc.get("type") or job.get("type"),
        "project": job.get("project") or doc.get("project") or "",
        "status": status,
        "stage": stage,
        "progress": doc.get("progress", job.get("progress")),
        "error": error,
        "queue_wait_minutes": _minutes(created, started),
        "run_minutes": _minutes(started, completed or cancelled or updated),
        "timing": {
            "elapsed_ms": (int((terminal - started).total_seconds() * 1000)
                           if started and (terminal := (completed or cancelled or updated)) and terminal >= started else None),
            "wall_ms": timing.get("wall_ms"),
            "queue_wait_ms": timing.get("queue_wait_ms"),
            "bottleneck_stage": timing.get("bottleneck_stage"),
        },
        "blocking_reason": (blocking[0] if blocking else "") or detail or error or stage,
        "prefetch": {
            "issue": prefetch_issue[0] if prefetch_issue else "",
            "prepared_assets": prepared[0] if prepared else None,
            "required_assets": required[0] if required else None,
            "missing_assets": missing_assets[0] if missing_assets else [],
        },
        "final_job": {
            "job_id": doc.get("remote_final_job_id") or final_job.get("job_id") or nested.get("remote_final_job_id") or "",
            "status": doc.get("remote_final_job_status") or final_job.get("status") or "",
            "sha256": final_job.get("sha256") or "",
            "delivery_status": final_job.get("delivery_status") or "",
        },
        "delivery": {
            "drive_publication": doc.get("drive_publication") or nested.get("drive_publication") or "",
            "drive_file_id": doc.get("drive_file_id") or final_job.get("drive_file_id") or nested.get("drive_file_id") or "",
            "final_video_delivered": delivered,
        },
        "events": tail,
    }


def parse_probe_metrics(text: str) -> dict:
    """Extract the TP-15 video-certification probe metrics from /metrics text."""
    metrics = {
        "hit": None,
        "miss": None,
        "probe_seconds_total": None,
        "probe_count": None,
        "inflight": None,
        "cache_entries": None,
        # PA 2026-12-26: shared media admission (same /metrics endpoint)
        "media_budget_inflight": None,
        "media_budget_capacity": None,
        "media_budget_wait_seconds": None,
        "media_budget_clamped": None,
    }
    for raw_line in (text or "").splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        try:
            sample, raw_value = line.rsplit(" ", 1)
            value = float(raw_value)
        except ValueError:
            continue
        if sample.startswith("ffprobe_probe_total{") and 'cache="hit"' in sample:
            metrics["hit"] = value
        elif sample.startswith("ffprobe_probe_total{") and 'cache="miss"' in sample:
            metrics["miss"] = value
        elif sample == "ffprobe_probe_seconds_sum":
            metrics["probe_seconds_total"] = value
        elif sample == "ffprobe_probe_seconds_count":
            metrics["probe_count"] = value
        elif sample == "ffprobe_inflight":
            metrics["inflight"] = value
        elif sample == "video_certificate_cache_entries":
            metrics["cache_entries"] = value
        elif sample == "media_budget_inflight":
            metrics["media_budget_inflight"] = value
        elif sample == "media_budget_capacity":
            metrics["media_budget_capacity"] = value
        elif sample == "media_budget_wait_seconds_total":
            metrics["media_budget_wait_seconds"] = value
        elif sample == "media_budget_clamped_total":
            metrics["media_budget_clamped"] = value
    return metrics


def fetch_probe_metrics(base_url: str, token: str = "", metrics_token: str = "", timeout: int = 10):
    """Best-effort read of /metrics; returns None when the endpoint is unavailable."""
    headers = {"Accept": "text/plain"}
    if token:
        headers["X-Velox-Admin-Token"] = token
    bearer = metrics_token or token
    if bearer:
        headers["Authorization"] = "Bearer " + bearer
    req = urllib.request.Request(base_url.rstrip("/") + "/metrics", headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return parse_probe_metrics(resp.read().decode("utf-8", errors="replace"))
    except (urllib.error.HTTPError, urllib.error.URLError, OSError):
        return None


def _http_get(base_url: str, token: str, path: str, timeout: int = 30):
    req = urllib.request.Request(
        base_url.rstrip("/") + path,
        headers={"X-Velox-Admin-Token": token, "Accept": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def _render_text(info: dict) -> str:
    lines = [
        f"job {info['job_id']} [{info['type']}] project={info['project'] or '-'}",
        f"  status={info['status']} stage={info['stage']} progress={info['progress']}%",
        f"  queue_wait={info['queue_wait_minutes']} min run={info['run_minutes']} min",
        f"  blocking={info['blocking_reason'] or '-'}",
    ]
    if info.get("error"):
        lines.append(f"  error={info['error']}")
    pref = info.get("prefetch") or {}
    if pref.get("issue") or pref.get("prepared_assets") is not None:
        lines.append(
            f"  prefetch: prepared={pref.get('prepared_assets')} required={pref.get('required_assets')} "
            f"issue={pref.get('issue') or '-'} missing={pref.get('missing_assets') or []}"
        )
    fj = info.get("final_job") or {}
    if fj.get("job_id"):
        lines.append(
            f"  final_job: {fj.get('job_id')} status={fj.get('status') or '-'} "
            f"delivery={fj.get('delivery_status') or '-'} sha={fj.get('sha256') or '-'}"
        )
    dl = info.get("delivery") or {}
    if dl.get("drive_file_id") or dl.get("drive_publication"):
        lines.append(
            f"  delivery: published={dl.get('drive_publication') or '-'} "
            f"drive={dl.get('drive_file_id') or '-'} delivered={dl.get('final_video_delivered')}"
        )
    probes = info.get("probes") or {}
    if probes:
        lines.append(
            f"  probes: hit={probes.get('hit')} miss={probes.get('miss')} "
            f"ffprobe_seconds={probes.get('probe_seconds_total')} "
            f"inflight={probes.get('inflight')} cache_entries={probes.get('cache_entries')}"
        )
    for ev in info.get("events") or []:
        lines.append(f"  - {ev.get('timestamp') or ''} {ev.get('stage') or ''}: {ev.get('detail') or ''}")
    return "\n".join(lines)


def queue_age_summary(jobs, now=None):
    """PA §4: per-lane QUEUED age. Noise-free even without /api/jobs/{id}/full."""
    now = now or datetime.now(timezone.utc)
    buckets = {}
    for row in jobs or []:
        if not isinstance(row, dict) or row.get("status") != "QUEUED":
            continue
        created = _parse_ts(row.get("created_at"))
        if not created:
            continue
        lane = str(row.get("type") or "unknown")
        buckets.setdefault(lane, []).append(max(0.0, (now - created).total_seconds() / 60))
    out = {}
    for lane, ages in sorted(buckets.items()):
        ages.sort()
        out[lane] = {
            "queued": len(ages),
            "oldest_minutes": round(ages[-1], 1),
            "median_minutes": round(ages[len(ages) // 2], 1),
        }
    return out


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Inspect a pipeline job in one command.")
    parser.add_argument("--job", help="job id to inspect")
    parser.add_argument("--project", help="list recent jobs for this project")
    parser.add_argument("--since", help="ISO date/time lower bound for --project")
    parser.add_argument("--limit", type=int, default=20, help="max jobs for --project")
    parser.add_argument("--events", type=int, default=10, help="event tail size")
    parser.add_argument("--json", action="store_true", help="emit JSON")
    parser.add_argument("--probe-metrics", action="store_true", help="also read ffprobe probe counters and media budget from /metrics")
    parser.add_argument("--queue-ages", action="store_true", help="print QUEUED count and age by job type (PA §4)")
    parser.add_argument("--base-url", default=os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000"))
    parser.add_argument("--token", default=os.environ.get("VELOX_ADMIN_TOKEN", ""))
    parser.add_argument("--metrics-token", default=os.environ.get("METRICS_AUTH_TOKEN", ""))
    args = parser.parse_args(argv)
    if not args.job and not args.project and not args.queue_ages:
        parser.error("one of --job, --project or --queue-ages is required")
    if not args.token:
        print("job_inspect: VELOX_ADMIN_TOKEN is not set (run inside scripts/with-velox-auth)", file=sys.stderr)
        return 2

    try:
        probe_metrics = None
        if args.probe_metrics:
            probe_metrics = fetch_probe_metrics(args.base_url, args.token, args.metrics_token)
            if probe_metrics is None:
                print("job_inspect: /metrics unavailable; probe counters omitted", file=sys.stderr)
        if args.job:
            doc = _http_get(args.base_url, args.token, f"/api/jobs/{urllib.parse.quote(args.job)}/full")
            info = inspect_document(doc, events=args.events)
            if probe_metrics is not None:
                info["probes"] = probe_metrics
            if args.json:
                print(json.dumps(info, indent=2, ensure_ascii=False))
            else:
                print(_render_text(info))
            return 0

        listing = _http_get(args.base_url, args.token, f"/api/jobs?limit={args.limit}")
        jobs = listing.get("jobs") if isinstance(listing, dict) else listing
        if args.queue_ages:
            summary = queue_age_summary(jobs)
            if args.json:
                print(json.dumps(summary, indent=2, ensure_ascii=False))
            else:
                for lane, values in summary.items():
                    print(f"{lane}: queued={values['queued']} median={values['median_minutes']}m oldest={values['oldest_minutes']}m")
            return 0
        since = _parse_ts(args.since) if args.since else None
        rows = []
        for row in jobs or []:
            if not isinstance(row, dict):
                continue
            created = _parse_ts(row.get("created_at"))
            if since and created and created < since:
                continue
            full = _http_get(args.base_url, args.token, f"/api/jobs/{urllib.parse.quote(str(row.get('id')))}/full")
            info = inspect_document(full, events=0)
            if args.project and info.get("project") != args.project:
                continue
            if probe_metrics is not None:
                info["probes"] = probe_metrics
            rows.append(info)
        if args.json:
            print(json.dumps(rows, indent=2, ensure_ascii=False))
        else:
            for info in rows:
                print(_render_text(info))
                print()
        return 0
    except urllib.error.HTTPError as exc:
        print(f"job_inspect: HTTP {exc.code} for {exc.url}", file=sys.stderr)
        return 1
    except urllib.error.URLError as exc:
        print(f"job_inspect: server unreachable: {exc.reason}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
