import importlib.util
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))
spec = importlib.util.spec_from_file_location("clips_finalize", TOOLS / "clips_finalize.py")
clips_finalize = importlib.util.module_from_spec(spec)
sys.modules["clips_finalize"] = clips_finalize
spec.loader.exec_module(clips_finalize)


class FakeClient:
    def __init__(self, jobs, assets):
        self.jobs = jobs
        self.assets = assets

    def job_full(self, job_id):
        return {"result": self.jobs[job_id]}

    def asset_detail(self, asset_id):
        return {"asset": self.assets[asset_id]}


def make_job_dir(tmp_path):
    job_dir = tmp_path / "batch"
    job_dir.mkdir()
    (job_dir / "jobs.json").write_text(json.dumps({
        "job_1": {"job_id": "job_1"},
        "job_2": {"job_id": "job_2"},
    }))
    return job_dir


def result_item(asset_id, sha, **extra):
    item = {
        "asset_id": asset_id, "id": asset_id, "status": "processed",
        "content_sha256": sha, "start_seconds": 10, "end_seconds": 24,
    }
    item.update(extra)
    return item


def test_dedupes_retry_items(tmp_path):
    job_dir = make_job_dir(tmp_path)
    item = result_item("yt_VID_10_24_v1", "sha")
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [item]},
        "job_2": {"video_id": "VID", "items": [dict(item, drive_file_id="drive-1")]},
    }, {
        "yt_VID_10_24_v1": {"metadata_json": {"copyright_receipt": {"profile_revision": "copyright.v1", "output_sha256": "sha"}}}
    })
    report = clips_finalize.analyze(job_dir, client, allow_reconstructed=False)
    assert report["jobs"] == 2
    assert report["checked"] == 1
    assert len(report["duplicates"]) == 1
    assert report["changed"] == 0
    assert report["anomalies"] == []


def test_string_receipt_produces_structured_action(tmp_path):
    job_dir = make_job_dir(tmp_path)
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [result_item("yt_VID_10_24_v1", "sha")]},
        "job_2": {"video_id": "VID", "items": []},
    }, {
        "yt_VID_10_24_v1": {"metadata_json": {"copyright_receipt": '{"profile_revision":"copyright.v1","output_sha256":"sha"}'}}
    })
    report = clips_finalize.analyze(job_dir, client, allow_reconstructed=False)
    assert report["changed"] == 1
    action = report["actions"][0]
    assert action["provenance"] == "reconstructed_from_job_result"
    assert isinstance(action["metadata_patch"]["copyright_receipt"], dict)


def test_missing_receipt_without_proof_is_anomaly(tmp_path):
    job_dir = make_job_dir(tmp_path)
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [result_item("yt_VID_10_24_v1", "sha")]},
        "job_2": {"video_id": "VID", "items": []},
    }, {"yt_VID_10_24_v1": {"metadata_json": {}}})
    report = clips_finalize.analyze(job_dir, client, allow_reconstructed=False)
    assert report["changed"] == 0
    assert report["anomalies"][0]["code"] == "RECEIPT_MISSING_NO_PROOF"


def test_structured_receipt_is_idempotent(tmp_path):
    job_dir = make_job_dir(tmp_path)
    receipt = {"profile_revision": "copyright.v1", "output_sha256": "sha"}
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [result_item("yt_VID_10_24_v1", "sha")]},
        "job_2": {"video_id": "VID", "items": []},
    }, {"yt_VID_10_24_v1": {"metadata_json": {"copyright_receipt": receipt}}})
    first = clips_finalize.analyze(job_dir, client, allow_reconstructed=False)
    second = clips_finalize.analyze(job_dir, client, allow_reconstructed=False)
    assert first["changed"] == second["changed"] == 0
    assert first["actions"] == second["actions"] == []


def _job_dir_with_payload(tmp_path, copyright):
    job_dir = make_job_dir(tmp_path)
    (job_dir / "payloads").mkdir()
    (job_dir / "payloads" / "clip.json").write_text(json.dumps({
        "url": "https://www.youtube.com/watch?v=VID",
        "copyright": copyright,
        "segments": [],
    }))
    return job_dir


def test_reconstructed_receipt_uses_payload_policy(tmp_path):
    job_dir = _job_dir_with_payload(tmp_path, {
        "zoom_percent": 8, "mirror": False, "old_tv_audio": False,
    })
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [result_item("yt_VID_10_24_v1", "sha")]},
        "job_2": {"video_id": "VID", "items": []},
    }, {"yt_VID_10_24_v1": {"metadata_json": {}}})
    report = clips_finalize.analyze(job_dir, client, allow_reconstructed=True)
    assert report["changed"] == 1
    receipt = report["actions"][0]["metadata_patch"]["copyright_receipt"]
    assert receipt["zoom_percent"] == 8
    assert receipt["mirror"] is False
    assert receipt["old_tv_audio"] is False
    assert receipt["audio_status"] == "not_requested"
    assert receipt["audio_filter_applied"] is False
    assert receipt["output_sha256"] == "sha"


def test_reconstructed_actions_are_written_to_manifest(tmp_path):
    job_dir = _job_dir_with_payload(tmp_path, {
        "zoom_percent": 5, "mirror": True, "old_tv_audio": True,
    })
    client = FakeClient({
        "job_1": {"video_id": "VID", "items": [result_item("yt_VID_10_24_v1", "sha")]},
        "job_2": {"video_id": "VID", "items": []},
    }, {"yt_VID_10_24_v1": {"metadata_json": {}}})
    report = clips_finalize.analyze(job_dir, client, allow_reconstructed=True)
    manifest = json.loads(clips_finalize.write_manifest(job_dir, report).read_text())
    assert len(manifest["items"]) == 1
    assert manifest["items"][0]["asset_id"] == "yt_VID_10_24_v1"
    assert manifest["items"][0]["metadata_patch"]["copyright_receipt"]["output_sha256"] == "sha"
