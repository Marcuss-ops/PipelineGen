import importlib.util
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))


def load(name):
    spec = importlib.util.spec_from_file_location(name, TOOLS / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


batch = load("clips_batch")
report = load("clips_report")
wait = load("clips_wait")


def test_dry_run_does_not_write_state(tmp_path):
    job_dir = tmp_path / "batch"
    job_dir.mkdir()
    (job_dir / "batch.json").write_text(json.dumps({"batch_id": "b", "revision": 1}))
    state = batch.run_phases(job_dir, mode="run", apply=False)
    assert all(entry["status"] == "planned" for entry in state["phases"].values())
    assert not (job_dir / "batch-state.json").exists()


def test_resume_skips_done_phases(tmp_path, capsys):
    job_dir = tmp_path / "batch"
    job_dir.mkdir()
    (job_dir / "batch.json").write_text(json.dumps({"batch_id": "b", "revision": 1}))
    state = {"schema_version": 1, "config_sha256": batch.config_sha256(job_dir),
             "phases": {p: {"status": "done"} for p in batch.PHASES[:3]}}
    (job_dir / "batch-state.json").write_text(json.dumps(state))
    batch.run_phases(job_dir, mode="resume", apply=False)
    out = capsys.readouterr().out
    assert out.count("SKIP") == 3


def test_config_change_invalidates_state(tmp_path):
    job_dir = tmp_path / "batch"
    job_dir.mkdir()
    cfg = job_dir / "batch.json"
    cfg.write_text(json.dumps({"batch_id": "b", "revision": 1}))
    old = batch.config_sha256(job_dir)
    state = {"schema_version": 1, "config_sha256": old,
             "phases": {"01_config_validation": {"status": "done"}}}
    (job_dir / "batch-state.json").write_text(json.dumps(state))
    cfg.write_text(json.dumps({"batch_id": "b", "revision": 2}))
    result = batch.run_phases(job_dir, mode="resume", apply=False)
    assert result["phases"]["01_config_validation"]["status"] == "planned"


def test_report_uses_artifacts_only(tmp_path):
    job_dir = tmp_path / "batch"
    (job_dir / "editorial").mkdir(parents=True)
    (job_dir / "batch.json").write_text(json.dumps({"batch_id": "b", "revision": 2}))
    (job_dir / "sources.json").write_text(json.dumps({
        "A": {"status": "USABLE_ORIGINAL"}, "B": {"status": "TRANSCRIPT_EMPTY"},
    }))
    (job_dir / "editorial" / "plan.json").write_text(json.dumps({"items": [{"video_id": "A"}]}))
    (job_dir / "jobs.json").write_text(json.dumps({"j": {"job_id": "job_1"}}))
    (job_dir / "finalize-result.json").write_text(json.dumps({"changed": 0, "anomalies": []}))
    (job_dir / "verify-result.json").write_text(json.dumps({"ok": True, "issues": []}))
    text = report.generate(job_dir)
    assert "revisione: `2`" in text
    assert "sorgenti utilizzabili: `1`" in text
    assert "candidati esclusi: `1`" in text
    assert "ok=`True`" in text


class FakeClock:
    def __init__(self):
        self.t = 0.0

    def __call__(self):
        return self.t


class FakeClient:
    def job_full(self, job_id):
        return {"status": "RUNNING", "result": {}}


def test_wait_emits_heartbeat_every_60s(capsys):
    clock = FakeClock()
    printed = []

    def fake_sleep(seconds):
        clock.t += seconds

    code, result = wait.wait_jobs(
        [{"name": "a", "job_id": "job_1"}], FakeClient(),
        timeout_s=130, poll_s=30, sleep_fn=fake_sleep, clock_fn=clock,
        print_fn=lambda *a: printed.append(" ".join(str(x) for x in a)),
    )
    out = "\n".join(printed)
    assert code == 2  # timeout
    assert "heartbeat" in out
    assert out.count("heartbeat") >= 2
    assert "deferred_count" in result
