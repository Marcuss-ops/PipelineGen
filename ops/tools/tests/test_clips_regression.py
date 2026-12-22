import importlib.util
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))
spec = importlib.util.spec_from_file_location("clips_regression", TOOLS / "clips_regression.py")
regression = importlib.util.module_from_spec(spec)
sys.modules["clips_regression"] = regression
spec.loader.exec_module(regression)


def test_inventory_is_read_only_and_counts_jobs(tmp_path):
    job_dir = tmp_path / "malanga_interviste_20261222"
    job_dir.mkdir()
    (job_dir / "jobs.json").write_text(json.dumps({"a": {"job_id": "job_1"}, "b": {"job_id": "job_2"}}))
    report = regression.inventory(tmp_path)
    batch = report["batches"]["malanga_interviste_20261222"]
    assert report["read_only"] is True
    assert batch["job_ids"] == 2
    assert batch["expected"]["jobs"] == 11


def test_collect_unique_items_dedupes(tmp_path):
    job_dir = tmp_path / "b"
    job_dir.mkdir()
    (job_dir / "attempts.jsonl").write_text("\n".join([
        json.dumps({"jobs": [{"items": [
            {"asset_id": "yt_V_1_2_v1", "start": "1", "end": "2"},
            {"asset_id": "yt_V_1_2_v1", "start": "1", "end": "2"},
            {"asset_id": "yt_V_3_4_v1", "start": "3", "end": "4"},
        ]}]}),
    ]))
    unique, duplicates = regression.collect_unique_items(job_dir)
    assert unique == 2
    assert duplicates == 1


def test_canary_gate_requires_zero_changes_and_clean_verify():
    good = regression.canary_gate({"changed": 0}, {
        "ok": True, "issues": [], "inventory_state": {"scope": "batch_subset"},
    })
    assert good["passed"] is True
    bad = regression.canary_gate({"changed": 2}, {
        "ok": True, "issues": [], "inventory_state": {"scope": "batch_subset"},
    })
    assert bad["passed"] is False
    assert bad["checks"]["finalize_changed_zero"] is False


def test_apply_requires_isolated_env(tmp_path, monkeypatch):
    monkeypatch.delenv("VELOX_REGRESSION_ENV", raising=False)
    code = regression.main(["--job-root", str(tmp_path), "--apply"])
    assert code == 2
