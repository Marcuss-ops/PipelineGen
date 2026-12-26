"""Tests for the single-command job inspection tool (TP-08)."""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from job_inspect import inspect_document, _render_text  # noqa: E402


def sample_doc():
    return {
        "id": "job-1",
        "type": "script.generate",
        "status": "RUNNING",
        "current_stage": "PUBLISHING_DOCUMENTS",
        "progress": 85,
        "created_at": "2026-12-23T08:00:00Z",
        "started_at": "2026-12-23T09:00:00Z",
        "updated_at": "2026-12-23T09:30:00Z",
        "job": {"id": "job-1", "type": "script.generate", "project": "whack100", "status": "RUNNING", "progress": 85},
        "timing": {"wall_ms": 1800000, "queue_wait_ms": 3600000, "bottleneck_stage": "PUBLISHING_DOCUMENTS"},
        "final_job": {
            "job_id": "job_a761",
            "status": "FAILED",
            "sha256": "0e4495b3",
            "delivery_status": "BLOCKED_AUTH",
            "drive_file_id": "",
        },
        "remote_final_job_id": "job_a761",
        "remote_final_job_status": "FAILED",
        "result": {"prefetch_issue": "prefetch.prefetch_preparation_waiting", "prepared_assets": 407, "required_assets": 422},
        "events": [
            {"timestamp": "2026-12-23T09:29:00Z", "stage": "FINALIZING", "detail": "finalize commit rejected"},
        ],
    }


def test_inspect_document_projects_state_and_blocking():
    info = inspect_document(sample_doc())
    assert info["job_id"] == "job-1"
    assert info["project"] == "whack100"
    assert info["status"] == "RUNNING"
    assert info["stage"] == "PUBLISHING_DOCUMENTS"
    assert info["queue_wait_minutes"] == 60.0
    assert info["run_minutes"] == 30.0
    assert info["prefetch"]["prepared_assets"] == 407
    assert info["prefetch"]["required_assets"] == 422
    assert info["final_job"]["job_id"] == "job_a761"
    assert info["final_job"]["delivery_status"] == "BLOCKED_AUTH"
    assert info["delivery"]["final_video_delivered"] is False
    assert len(info["events"]) == 1


def test_render_text_names_blocking_reason_and_prefetch():
    text = _render_text(inspect_document(sample_doc()))
    assert "PUBLISHING_DOCUMENTS" in text
    assert "prepared=407 required=422" in text
    assert "BLOCKED_AUTH" in text
    assert "finalize commit rejected" in text


def test_parse_probe_metrics_reads_tp15_counters():
    from job_inspect import parse_probe_metrics

    text = """
# HELP ffprobe_probe_total Total video certificate probes resolved
ffprobe_probe_total{cache="hit"} 12
ffprobe_probe_total{cache="miss"} 3
ffprobe_probe_seconds_sum 41.5
ffprobe_probe_seconds_count 3
ffprobe_inflight 2
video_certificate_cache_entries 9
"""
    metrics = parse_probe_metrics(text)
    assert metrics["hit"] == 12.0
    assert metrics["miss"] == 3.0
    assert metrics["probe_seconds_total"] == 41.5
    assert metrics["probe_count"] == 3.0
    assert metrics["inflight"] == 2.0
    assert metrics["cache_entries"] == 9.0


def test_render_text_shows_probe_counters_when_attached():
    info = inspect_document(sample_doc())
    info["probes"] = {
        "hit": 12.0,
        "miss": 3.0,
        "probe_seconds_total": 41.5,
        "probe_count": 3.0,
        "inflight": 0.0,
        "cache_entries": 9.0,
    }
    text = _render_text(info)
    assert "probes: hit=12.0 miss=3.0" in text
    assert "ffprobe_seconds=41.5" in text


def test_parse_probe_metrics_includes_media_budget():
    from job_inspect import parse_probe_metrics

    text = "\n".join([
        "ffprobe_probe_total{cache=\"hit\"} 1",
        "ffprobe_probe_total{cache=\"miss\"} 9",
        "media_budget_inflight 3",
        "media_budget_capacity 4",
        "media_budget_wait_seconds_total 12.5",
        "media_budget_clamped_total 2",
    ])
    metrics = parse_probe_metrics(text)
    assert metrics["media_budget_inflight"] == 3
    assert metrics["media_budget_capacity"] == 4
    assert metrics["media_budget_wait_seconds"] == 12.5
    assert metrics["media_budget_clamped"] == 2


def test_queue_age_summary_groups_by_lane():
    from datetime import datetime, timedelta, timezone

    from job_inspect import queue_age_summary

    now = datetime.now(timezone.utc)
    jobs = [
        {"type": "asset.text.materialize", "status": "QUEUED",
         "created_at": (now - timedelta(minutes=10)).isoformat()},
        {"type": "asset.text.materialize", "status": "QUEUED",
         "created_at": (now - timedelta(minutes=2)).isoformat()},
        {"type": "youtube_clip.extract", "status": "RUNNING",
         "created_at": (now - timedelta(minutes=30)).isoformat()},
    ]
    summary = queue_age_summary(jobs, now=now)
    assert summary["asset.text.materialize"]["queued"] == 2
    assert summary["asset.text.materialize"]["oldest_minutes"] == 10.0
    assert "youtube_clip.extract" not in summary


def test_inspect_document_distinguishes_elapsed_from_wall():
    from ops.tools.job_inspect import inspect_document
    doc = {
        "id": "j1", "status": "CANCELLED",
        "created_at": "2026-12-26T00:00:00Z", "started_at": "2026-12-26T00:01:00Z",
        "cancelled_at": "2026-12-26T00:03:30Z",
        "timing": {"wall_ms": 90000, "bottleneck_stage": "render"},
    }
    out = inspect_document(doc)
    assert out["timing"]["elapsed_ms"] == 150000
    assert out["timing"]["wall_ms"] == 90000
