"""Tests for the canonical clip batch verifier (ticket 08)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from clips_verify import APIError, verify_batch  # noqa: E402


class FakeClient:
    def __init__(self, jobs, media, inventory, fail_job=None):
        self.jobs = jobs          # job_id -> full job doc
        self.media = media        # actual drive folder id -> list items
        self.inventory = inventory  # vid -> list assets
        self.fail_job = fail_job

    def job_full(self, job_id):
        if self.fail_job == job_id:
            raise APIError("network down")
        return self.jobs[job_id]

    def media_search(self, folder_id):
        return self.media.get(folder_id, [])

    def inventory_indexed(self, vid):
        return self.inventory.get(vid, [])


def _setup_job(tmp_path, specs, sources=None):
    """specs: list of dict(name, job_id, vid, n, folder, subfolder, upload_folder)"""
    jobs = {}
    client_jobs = {}
    media = {}
    inventory = {}
    for s in specs:
        name, jid, vid, n = s["name"], s["job_id"], s["vid"], s["n"]
        jobs[name] = jid
        upload_folder = s.get("upload_folder", f"sub-{vid}")
        payload = {
            "url": f"https://www.youtube.com/watch?v={vid}",
            "destination": {
                "folder_id": s.get("folder", f"parent-{vid}"),
                "subfolder_name": s.get("subfolder", f"20261216-clips-{vid}"),
                "create_subfolder": True,
            },
            "segments": [{"start": "00:00", "end": "00:20"} for _ in range(n)],
        }
        (tmp_path / "payloads").mkdir(exist_ok=True)
        (tmp_path / "payloads" / f"{name}.json").write_text(json.dumps(payload))
        client_jobs[jid] = {
            "status": s.get("status", "SUCCEEDED"),
            "result": {
                "drive_folder_id": upload_folder,
                "delivery": {
                    "terminal": True,
                    "drive": {"uploaded": n, "failed": 0, "pending": 0},
                    "index": {"indexed": n, "failed": 0, "pending": 0},
                },
            },
        }
        media.setdefault(upload_folder, [])
        base = len(media[upload_folder])
        media[upload_folder].extend(
            {"asset_id": f"yt_{vid}_{10*(base+i)}_{10*(base+i)+8}_v1", "assembly_ready": True}
            for i in range(n)
        )
        inventory.setdefault(vid, [])
        ibase = len(inventory[vid])
        inventory[vid].extend(
            {"id": f"yt_{vid}_{10*(ibase+i)}_{10*(ibase+i)+8}_v1", "index_state": "INDEXED",
             "assembly_ready": True}
            for i in range(n)
        )
    (tmp_path / "jobs.json").write_text(json.dumps(jobs))
    if sources is not None:
        (tmp_path / "sources.json").write_text(json.dumps(sources))
    return FakeClient(client_jobs, media, inventory)


def test_single_job_green(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 10},
    ])
    report = verify_batch(tmp_path, client, check_drive=True,
                          drive_counter=lambda fid: 10)
    assert report["ok"], report["issues"]
    assert report["segments_total"] == 10
    assert report["folders"][list(report["folders"])[0]]["drive_files"] == 10


def test_two_jobs_same_folder_aggregate(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "yaya-eaAHXmTPJEA", "job_id": "j1", "vid": "eaAHXmTPJEA", "n": 10,
         "upload_folder": "f-yaya"},
        {"name": "yaya-eaAHXmTPJEA-more", "job_id": "j2", "vid": "eaAHXmTPJEA", "n": 48,
         "upload_folder": "f-yaya"},
    ])
    report = verify_batch(tmp_path, client, check_drive=True,
                          drive_counter=lambda fid: 58)
    assert report["ok"], report["issues"]
    assert report["segments_total"] == 58
    assert report["inventory"]["eaAHXmTPJEA"]["matched"] == 58
    # one missing asset -> mismatch
    client.media["f-yaya"].pop()
    report = verify_batch(tmp_path, client, check_drive=True,
                          drive_counter=lambda fid: 57)
    assert not report["ok"]
    assert any("search=57" in i for i in report["issues"])
    assert any("drive_files=57" in i for i in report["issues"])


def test_missing_asset_or_not_ready(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 3},
    ])
    fid = "sub-VID12345678"
    client.media[fid][0]["assembly_ready"] = False
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("assembly_ready" in i for i in report["issues"])
    client.inventory["VID12345678"].pop()
    report = verify_batch(tmp_path, client)
    assert any("inventory VID12345678" in i for i in report["issues"])


def test_failed_job_flagged(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 2,
         "status": "FAILED"},
    ])
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("status FAILED" in i for i in report["issues"])


def test_same_video_different_folders_is_config_error(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678-a", "job_id": "j1", "vid": "VID12345678", "n": 1,
         "folder": "folder-A", "upload_folder": "fa"},
        {"name": "g-VID12345678-b", "job_id": "j2", "vid": "VID12345678", "n": 1,
         "folder": "folder-B", "upload_folder": "fb"},
    ])
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("folder_id diversi" in i for i in report["issues"])


def test_sources_folder_validation(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1,
         "folder": "folder-A"},
    ])
    sources = {"g": {"folder_id": "folder-A",
                     "urls": ["https://www.youtube.com/watch?v=VID12345678"]}}
    report = verify_batch(tmp_path, client, sources=sources)
    assert report["ok"], report["issues"]
    sources["g"]["folder_id"] = "folder-WRONG"
    report = verify_batch(tmp_path, client, sources=sources)
    assert not report["ok"]
    assert any("!= sources" in i for i in report["issues"])


def test_drive_skipped_is_not_green(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    report = verify_batch(tmp_path, client, check_drive=True,
                          drive_counter=lambda fid: None)
    assert not report["ok"]
    assert any("SKIPPED_DRIVE" in i for i in report["issues"])


def test_api_error_propagates(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    client.fail_job = "j1"
    with pytest.raises(APIError):
        verify_batch(tmp_path, client)
