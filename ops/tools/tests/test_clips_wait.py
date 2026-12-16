"""Tests for the canonical wait monitor (ticket 06)."""
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from clips_wait import default_timeout_for, wait_jobs  # noqa: E402


class FakeClock:
    def __init__(self):
        self.t = 0.0

    def now(self):
        return self.t

    def sleep(self, dt):
        self.t += dt


class TimelineClient:
    """Returns RUNNING until `finish_at[name]`, then SUCCEEDED."""

    def __init__(self, clock, finish_at, fail_at=None, transient_errors=None):
        self.clock = clock
        self.finish_at = finish_at
        self.fail_at = fail_at or {}
        self.transient_errors = transient_errors or {}
        self.calls = {}

    def job_full(self, job_id):
        self.calls[job_id] = self.calls.get(job_id, 0) + 1
        if self.transient_errors.get(job_id, 0) >= self.calls[job_id]:
            raise ConnectionError("temporary network error")
        name = job_id
        if name in self.fail_at and self.clock.now() >= self.fail_at[name]:
            return {"status": "FAILED", "error": "boom", "result": {"delivery": {}}}
        if self.clock.now() >= self.finish_at.get(name, 0):
            return {"status": "SUCCEEDED", "result": {"delivery": {
                "terminal": True,
                "drive": {"uploaded": 1, "failed": 0, "pending": 0},
                "index": {"indexed": 1, "failed": 0, "pending": 0},
            }}}
        return {"status": "RUNNING", "result": {"delivery": {
            "terminal": False, "drive": {"uploaded": 0, "pending": 1},
            "index": {"indexed": 0, "pending": 1}}}}


def test_timeout_returns_exit_2_and_resume_completes(tmp_path):
    clock = FakeClock()
    specs = [
        {"name": "SEe2", "job_id": "SEe2"},
        {"name": "GNx", "job_id": "GNx"},
        {"name": "KY2", "job_id": "KY2"},
    ]
    client = TimelineClient(clock, {"SEe2": 377, "GNx": 526, "KY2": 709})
    out = tmp_path / "wait-result.json"
    code, result = wait_jobs(specs, client, timeout_s=540, poll_s=15,
                             json_out=out, sleep_fn=clock.sleep, clock_fn=clock.now,
                             print_fn=lambda *a, **k: None)
    assert code == 2
    assert result["status"] == "TIMEOUT"
    assert [p["name"] for p in result["pending"]] == ["KY2"]
    assert sorted(d["name"] for d in result["done"]) == ["GNx", "SEe2"]
    saved = json.loads(out.read_text())
    assert saved["status"] == "TIMEOUT" and saved["exit_code"] == 2
    assert len(saved["pending"]) == 1

    # resume with a larger timeout, only pending jobs
    code2, result2 = wait_jobs(
        [{"name": p["name"], "job_id": p["job_id"]} for p in saved["pending"]],
        client, timeout_s=300, poll_s=15, json_out=tmp_path / "resume.json",
        done_initial=saved["done"], sleep_fn=clock.sleep, clock_fn=clock.now,
        print_fn=lambda *a, **k: None,
    )
    assert code2 == 0
    assert result2["status"] == "OK"
    assert result2["pending"] == []
    assert len(result2["done"]) == 3


def test_failed_job_returns_exit_1(tmp_path):
    clock = FakeClock()
    specs = [{"name": "A", "job_id": "A"}, {"name": "B", "job_id": "B"}]
    client = TimelineClient(clock, {"A": 10, "B": 10}, fail_at={"B": 0})
    code, result = wait_jobs(specs, client, timeout_s=100, poll_s=5,
                             sleep_fn=clock.sleep, clock_fn=clock.now,
                             print_fn=lambda *a, **k: None)
    assert code == 1
    assert result["status"] == "FAILED"


def test_transient_poll_error_does_not_mark_done(tmp_path):
    clock = FakeClock()
    specs = [{"name": "A", "job_id": "A"}]
    client = TimelineClient(clock, {"A": 20}, transient_errors={"A": 2})
    code, result = wait_jobs(specs, client, timeout_s=100, poll_s=10,
                             sleep_fn=clock.sleep, clock_fn=clock.now,
                             print_fn=lambda *a, **k: None)
    assert code == 0
    assert result["jobs"]["A"]["status"] == "SUCCEEDED"
    assert client.calls["A"] >= 3


def test_default_timeout_dynamic_for_65_segments(tmp_path):
    payload_dir = tmp_path / "payloads"
    payload_dir.mkdir()
    counts = {"A": 16, "B": 19, "C": 30}
    for name, n in counts.items():
        (payload_dir / f"{name}.json").write_text(json.dumps(
            {"segments": [{"start": "00:00", "end": "00:10"}] * n}))
    timeout = default_timeout_for(payload_dir, list(counts))
    assert timeout >= 1800
    # small single job still has the 600s floor
    assert default_timeout_for(payload_dir, ["missing"]) == 600
