import datetime as dt
import importlib.util
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))
spec = importlib.util.spec_from_file_location("clips_inventory_scope", TOOLS / "clips_inventory_scope.py")
scope = importlib.util.module_from_spec(spec)
sys.modules["clips_inventory_scope"] = scope
spec.loader.exec_module(scope)


def test_state_status_missing_is_unavailable(tmp_path):
    status = scope.state_status(tmp_path / "missing.json")
    assert status["available"] is False
    assert status["reason"] == "missing"


def test_state_status_fresh_and_stale(tmp_path):
    now = dt.datetime.now(dt.timezone.utc)
    path = tmp_path / "state.json"
    path.write_text(json.dumps({
        "generated_at": now.isoformat(),
        "asset_count": 10,
    }))
    assert scope.state_status(path, now=now)["fresh"] is True
    stale = now + dt.timedelta(hours=200)
    assert scope.state_status(path, now=stale)["fresh"] is False


def test_apply_scope_policy_suppresses_unexpected_without_state(tmp_path):
    report = {"issues": ["folder x: segmento inatteso A 1-2", "missing receipt"], "ok": False}
    state = scope.state_status(tmp_path / "missing.json")
    result = scope.apply_scope_policy(report, inventory_scope="full_folder", state=state)
    assert result["issues"] == ["missing receipt"]
    assert result["suppressed_unexpected_issues"] == 1
    assert result["ok"] is False


def test_batch_subset_never_suppresses(tmp_path):
    report = {"issues": ["folder x: segmento inatteso A 1-2"], "ok": False}
    state = scope.state_status(tmp_path / "missing.json")
    result = scope.apply_scope_policy(report, inventory_scope="batch_subset", state=state)
    assert len(result["issues"]) == 1
    assert result["suppressed_unexpected_issues"] == 0


def test_regenerate_state_is_local_only(tmp_path):
    job = tmp_path / "batch"
    job.mkdir()
    (job / "verify-result.json").write_text(json.dumps({
        "inventory": {"VID1": {"expected": 3}, "VID2": {"expected": 4}}
    }))
    state = scope.regenerate_state(tmp_path, tmp_path / "state.json")
    assert state["asset_count"] == 7
    assert state["authority"] == "local_only"
    assert state["needs_drive_refresh"] is True
