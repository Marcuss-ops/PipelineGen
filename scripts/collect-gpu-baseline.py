#!/usr/bin/env python3
"""VS-12 GPU baseline collector.

Polls the RenderingGen worker's Prometheus surface for 24 h (configurable) and
writes the baseline consumed by VS-07's lane decision:

  * effective/configured/healthy lane counts;
  * per-lane peak VRAM, p95 SM / encoder / decoder, median power;
  * per-lane render-seconds p50/p95 from the histogram, not from gauges;
  * aggregate lane-wait p50/p95, the number that decides whether more lanes
    help (if p50 wait dominates p50 render, lanes are already oversubscribed).

The collector NEVER invents samples: if the per-lane series are absent it
records status=NO_SAMPLES and a full-length run exits 1. That is the fail-closed
state until ObserveGPUSample is wired in the worker and a real render happens.

Usage:
  python3 scripts/collect-gpu-baseline.py --once --out .cache/gpu-smoke.json
  python3 scripts/collect-gpu-baseline.py --out ops/benchmarks/gpu-lanes-20261222/gpu-baseline.json
"""
from __future__ import annotations

import argparse
import json
import re
import sys
import time
import urllib.request
from collections import defaultdict
from datetime import datetime, timezone
from pathlib import Path

SAMPLE_RE = re.compile(r'^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{([^}]*)\})?\s+(\S+)\s*$')
LABEL_RE = re.compile(r'([a-zA-Z_][a-zA-Z0-9_]*)="((?:[^"\\]|\\.)*)"')
LANE_GAUGES = {
    "vram_bytes": "renderinggen_worker_gpu_lane_memory_bytes",
    "sm_ratio": "renderinggen_worker_gpu_lane_sm_ratio",
    "encoder_ratio": "renderinggen_worker_gpu_lane_encoder_ratio",
    "decoder_ratio": "renderinggen_worker_gpu_lane_decoder_ratio",
    "power_watts": "renderinggen_worker_gpu_lane_power_watts",
}


def parse_exposition(text: str) -> tuple[dict[str, float], dict[str, dict[tuple, float]]]:
    scalars: dict[str, float] = {}
    series: dict[str, dict[tuple, float]] = defaultdict(dict)
    for line in text.splitlines():
        if not line or line.startswith("#"):
            continue
        m = SAMPLE_RE.match(line)
        if not m:
            continue
        name, raw_labels, raw_value = m.groups()
        try:
            value = float(raw_value)
        except ValueError:
            continue
        labels = tuple(sorted((k, v) for k, v in LABEL_RE.findall(raw_labels or "")))
        if labels:
            series[name][labels] = value
        else:
            scalars[name] = value
    return scalars, series


def lane_index(labels: tuple) -> int | None:
    for key, value in labels:
        if key == "lane_index":
            try:
                return int(value)
            except ValueError:
                return None
    return None


def percentile(values: list[float], q: float) -> float | None:
    if not values:
        return None
    ordered = sorted(values)
    pos = (len(ordered) - 1) * q
    lo = int(pos)
    hi = min(lo + 1, len(ordered) - 1)
    return ordered[lo] + (ordered[hi] - ordered[lo]) * (pos - lo)


def histogram_quantile(buckets: list[tuple[float, float]], q: float) -> float | None:
    """buckets: sorted (upper_bound, cumulative_count); +Inf excluded by caller."""
    if not buckets:
        return None
    total = buckets[-1][1]
    if total <= 0:
        return None
    target = q * total
    for i, (upper, count) in enumerate(buckets):
        if count < target:
            continue
        lower = buckets[i - 1][0] if i else 0.0
        span = upper - lower
        if span <= 0:
            return upper
        prev = buckets[i - 1][1] if i else 0.0
        return lower + span * (target - prev) / (count - prev)
    return buckets[-1][0]


def render_histogram(series: dict, lane: int | None) -> list[tuple[float, float]]:
    name = "renderinggen_worker_gpu_lane_render_seconds_bucket"
    out: dict[float, float] = {}
    for labels, value in series.get(name, {}).items():
        li = lane_index(labels)
        if li != lane:
            continue
        for key, raw in labels:
            if key != "le":
                continue
            try:
                upper = float(raw)
            except ValueError:
                continue
            if upper != float("inf"):
                out[upper] = value
    result = sorted(out.items())
    return result


def lane_wait_histogram(series: dict) -> list[tuple[float, float]]:
    out: dict[float, float] = {}
    for labels, value in series.get("renderinggen_worker_lane_wait_seconds_bucket", {}).items():
        for key, raw in labels:
            if key != "le":
                continue
            try:
                upper = float(raw)
            except ValueError:
                continue
            if upper != float("inf"):
                out[upper] = value
    return sorted(out.items())


def scrape(url: str) -> tuple[dict, dict]:
    with urllib.request.urlopen(url, timeout=10) as resp:  # noqa: S310 - operator-supplied localhost admin URL
        return parse_exposition(resp.read().decode("utf-8", errors="replace"))


def summarise(scalars: dict, series: dict) -> dict:
    lanes: dict[int, dict] = {}
    for field, metric in LANE_GAUGES.items():
        for labels, value in series.get(metric, {}).items():
            li = lane_index(labels)
            if li is None:
                continue
            lanes.setdefault(li, defaultdict(list))[field].append(value)
    result = {}
    for lane, fields in sorted(lanes.items()):
        result[str(lane)] = {
            "samples": max(len(values) for values in fields.values()),
            "vram_peak_bytes": max(fields.get("vram_bytes", [0])),
            "sm_p95": percentile(fields.get("sm_ratio", []), 0.95),
            "encoder_p95": percentile(fields.get("encoder_ratio", []), 0.95),
            "decoder_p95": percentile(fields.get("decoder_ratio", []), 0.95),
            "power_median_watts": percentile(fields.get("power_watts", []), 0.5),
            "render_p50_seconds": histogram_quantile(render_histogram(series, lane), 0.5),
            "render_p95_seconds": histogram_quantile(render_histogram(series, lane), 0.95),
        }
    return {
        "lanes": result,
        "gpu_lanes_effective": scalars.get("renderinggen_worker_gpu_lanes_effective"),
        "daemon_lanes_configured": scalars.get("renderinggen_worker_daemon_lanes_configured"),
        "daemon_lanes_healthy": scalars.get("renderinggen_worker_daemon_lanes_healthy"),
        "lane_wait_p50_seconds": histogram_quantile(lane_wait_histogram(series), 0.5),
        "lane_wait_p95_seconds": histogram_quantile(lane_wait_histogram(series), 0.95),
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--url", default="http://127.0.0.1:8085/metrics")
    ap.add_argument("--out", default="ops/benchmarks/gpu-lanes-20261222/gpu-baseline.json")
    ap.add_argument("--duration", type=int, default=24 * 3600)
    ap.add_argument("--interval", type=int, default=60)
    ap.add_argument("--once", action="store_true", help="single scrape, smoke-test only")
    args = ap.parse_args()
    if args.interval < 1 or args.duration < 1:
        print("interval and duration must be positive", file=sys.stderr)
        return 2

    stats = []
    deadline = time.monotonic() + args.duration
    while True:
        try:
            stats.append(scrape(args.url))
        except Exception as exc:  # network/parse failures are visible, not silently skipped
            stats.append(({}, {}))
            print(f"WARN scrape failed: {exc}", file=sys.stderr)
        if args.once or time.monotonic() >= deadline:
            break
        time.sleep(args.interval)

    merged_scalars: dict[str, float] = {}
    merged_series: dict[str, dict[tuple, float]] = defaultdict(dict)
    for scalars, series in stats:
        merged_scalars.update(scalars)
        for name, points in series.items():
            merged_series[name].update(points)
    report = summarise(merged_scalars, merged_series)
    report.update({
        "status": "OK" if report["lanes"] else "NO_SAMPLES",
        "url": args.url,
        "scrapes": len(stats),
        "duration_s": args.duration if not args.once else 0,
        "interval_s": args.interval,
        "collected_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
    })
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"{report['status']} {out}: {report['scrapes']} scrape(s), {len(report['lanes'])} lane(s)")
    if not args.once and report["status"] != "OK":
        print("no per-lane GPU samples: ObserveGPUSample is not wired or no render ran", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
