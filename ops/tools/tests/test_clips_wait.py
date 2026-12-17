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


# --- ticket 09: --resume exit semantics -----------------------------------
import threading
import time
import urllib.error
import http.server
import subprocess
import os

import clips_wait as cw  # noqa: E402


def _write_report(path, done, pending, status=None, exit_code=None):
    doc = {"done": done, "pending": pending}
    if status is not None:
        doc["status"] = status
    if exit_code is not None:
        doc["exit_code"] = exit_code
    path.write_text(json.dumps(doc))
    return path


def test_resume_complete_succeeded_returns_0_without_network(tmp_path):
    rep = _write_report(
        tmp_path / "wait-result.json",
        [{"name": "a", "job_id": "job-a", "status": "SUCCEEDED"}],
        [], status="OK", exit_code=0,
    )
    code = cw.main(["--resume", str(rep), "--token", "dummy",
                    "--base", "http://127.0.0.1:1", "--jobs-json", str(tmp_path / "missing.json")])
    assert code == 0


def test_resume_complete_failed_and_cancelled_return_1(tmp_path):
    for status in ("FAILED", "CANCELLED"):
        rep = _write_report(
            tmp_path / f"wait-{status}.json",
            [{"name": "a", "job_id": "job-a", "status": status}],
            [], status="FAILED", exit_code=1,
        )
        code = cw.main(["--resume", str(rep), "--token", "dummy",
                        "--base", "http://127.0.0.1:1"])
        assert code == 1, status
        code = cw.main(["--resume", str(rep), "--token", "dummy",
                        "--base", "http://127.0.0.1:1", "--job-id", "dummy"])
        assert code == 1


def test_resume_timeout_queries_only_pending_and_keeps_previous_done(tmp_path, monkeypatch):
    rep = _write_report(
        tmp_path / "wait.json",
        [{"name": "a", "job_id": "job-a", "status": "SUCCEEDED"},
         {"name": "b", "job_id": "job-b", "status": "FAILED", "error": "boom"}],
        [{"name": "c", "job_id": "job-c", "status": "RUNNING", "terminal": False}],
        status="TIMEOUT", exit_code=2,
    )
    queried = []

    class FakeClient:
        def __init__(self, base, token, timeout=60):
            pass

        def job_status(self, job_id, wait_s=0, since_revision=None):
            queried.append(job_id)
            return {"status": "SUCCEEDED"}

        def job_full(self, job_id):
            queried.append(job_id)
            return {"status": "SUCCEEDED", "result": {"delivery": {
                "terminal": True,
                "drive": {"uploaded": 1, "failed": 0, "pending": 0},
                "index": {"indexed": 1, "failed": 0, "pending": 0},
            }}}

    monkeypatch.setattr(cw, "VeloxJobClient", FakeClient)
    out = tmp_path / "resume-out.json"
    code = cw.main(["--resume", str(rep), "--token", "dummy", "--poll-s", "0.01",
                    "--timeout-s", "5", "--json-out", str(out)])
    assert code == 1, "previous FAILED must keep cumulative exit 1"
    assert set(queried) == {"job-c"}, queried
    saved = json.loads(out.read_text())
    assert len(saved["done"]) == 3 and saved["pending"] == []


def test_resume_invalid_checkpoints_return_1(tmp_path):
    bad_docs = [
        {"done": "nope", "pending": []},
        {"done": [], "pending": []},
        {"done": [{"name": "", "job_id": "j", "status": "SUCCEEDED"}], "pending": []},
        {"done": [{"name": "a", "job_id": "j", "status": "SUCCEEDED"}],
         "pending": [{"name": "a", "job_id": "k", "status": "RUNNING"}]},
        {"done": [{"name": "a", "job_id": "j", "status": "RUNNING"}], "pending": []},
        {"done": [{"name": "a", "job_id": "j", "status": "SUCCEEDED"}],
         "pending": [{"name": "b", "job_id": "k", "status": "SUCCEEDED"}]},
        {"done": [{"name": "a", "job_id": "j", "status": "FAILED"}],
         "pending": [], "status": "OK", "exit_code": 0},
        {"done": [{"name": "a", "job_id": "j", "status": "SUCCEEDED"}],
         "pending": [], "status": "FAILED", "exit_code": 1},
    ]
    for i, doc in enumerate(bad_docs):
        p = tmp_path / f"bad{i}.json"
        p.write_text(json.dumps(doc))
        assert cw.main(["--resume", str(p), "--token", "dummy"]) == 1, doc


# --- ticket 07: live flushed output with redirected stdout ----------------
class _StateServer:
    def __init__(self):
        self.state = "RUNNING"
        self.fail_status = False
        self.lock = threading.Lock()
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_GET(self):
                with outer.lock:
                    if outer.fail_status:
                        self.send_response(503)
                        self.end_headers()
                        self.wfile.write(b"down")
                        return
                    state = outer.state
                if self.path.endswith("/status"):
                    body = {"status": state}
                else:
                    body = {"status": state, "result": {"delivery": {
                        "terminal": state == "SUCCEEDED",
                        "drive": {"uploaded": 1, "failed": 0, "pending": 0},
                        "index": {"indexed": 1, "failed": 0, "pending": 0},
                    }}}
                data = json.dumps(body).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

        self.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.httpd.server_address[1]}"
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def stop(self):
        self.httpd.shutdown()
        self.httpd.server_close()


def _run_wait_cli(tmp_path, server_url, extra_args):
    script = pathlib.Path(__file__).resolve().parents[1] / "clips_wait.py"
    log = tmp_path / "wait.log"
    out = tmp_path / "wait-result.json"
    env = dict(os.environ)
    env.pop("PYTHONUNBUFFERED", None)
    with open(log, "w") as fh:
        proc = subprocess.Popen(
            [sys.executable, str(script), "--job-id", "job-a", "--token", "dummy",
             "--base", server_url, "--poll-s", "0.05", "--json-out", str(out),
             *extra_args],
            stdout=fh, stderr=subprocess.STDOUT, env=env,
        )
    return proc, log, out


def test_cli_flushes_running_status_while_alive(tmp_path):
    srv = _StateServer()
    try:
        proc, log, out = _run_wait_cli(tmp_path, srv.url, ["--timeout-s", "15"])
        deadline = time.time() + 5
        while time.time() < deadline:
            text = log.read_text() if log.exists() else ""
            if "status=RUNNING" in text:
                break
            time.sleep(0.05)
        assert "status=RUNNING" in log.read_text(), "RUNNING must be flushed while process alive"
        assert proc.poll() is None
        with srv.lock:
            srv.state = "SUCCEEDED"
        assert proc.wait(timeout=10) == 0
        text = log.read_text()
        assert "ALL DONE" in text
        assert json.loads(out.read_text())["status"] == "OK"
    finally:
        srv.stop()


def test_cli_timeout_and_poll_error_are_flushed(tmp_path):
    srv = _StateServer()
    try:
        proc, log, _ = _run_wait_cli(tmp_path, srv.url, ["--timeout-s", "0.4"])
        assert proc.wait(timeout=10) == 2
        assert "TIMEOUT" in log.read_text()

        with srv.lock:
            srv.fail_status = True
        proc2, log2, _ = _run_wait_cli(tmp_path, srv.url, ["--timeout-s", "0.4"])
        deadline = time.time() + 5
        while time.time() < deadline and proc2.poll() is None:
            if "poll error" in (log2.read_text() if log2.exists() else ""):
                break
            time.sleep(0.05)
        assert "poll error" in log2.read_text()
        assert proc2.wait(timeout=10) == 2
    finally:
        srv.stop()
