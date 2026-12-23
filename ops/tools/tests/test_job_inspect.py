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
