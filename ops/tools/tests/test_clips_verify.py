"""Tests for the canonical clip batch verifier (ticket 08)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from clips_verify import APIError, verify_batch  # noqa: E402


class FakeClient:
    def __init__(self, jobs, media, inventory, fail_job=None, asset_details=None):
        self.jobs = jobs          # job_id -> full job doc
        self.media = media        # actual drive folder id -> list items
        self.inventory = inventory  # vid -> list assets
        self.fail_job = fail_job
        self.asset_details = asset_details or {}
        self.asset_calls = []

    def asset_detail(self, asset_id):
        self.asset_calls.append(asset_id)
        return self.asset_details.get(asset_id, {"metadata": {}})

    def job_full(self, job_id):
        if self.fail_job == job_id:
            raise APIError("network down")
        return self.jobs[job_id]

    def media_search(self, folder_id):
        return self.media.get(folder_id, [])

    def inventory_indexed(self, vid):
        return self.inventory.get(vid, [])


def _mmss(sec):
    return f"{sec // 60:02d}:{sec % 60:02d}"


def _setup_job(tmp_path, specs, sources=None):
    """specs: list of dict(name, job_id, vid, n, folder, subfolder, upload_folder)"""
    jobs = {}
    client_jobs = {}
    media = {}
    inventory = {}
    offsets = {}
    for s in specs:
        name, jid, vid, n = s["name"], s["job_id"], s["vid"], s["n"]
        jobs[name] = jid
        upload_folder = s.get("upload_folder", f"sub-{vid}")
        folder = s.get("folder", f"parent-{vid}")
        subfolder = s.get("subfolder", f"20261216-clips-{vid}")
        off = offsets.get((vid, folder), 0)
        segs = []
        items = []
        for i in range(n):
            start = off + i * 10
            end = start + 8
            segs.append({"start": _mmss(start), "end": _mmss(end)})
            aid = f"yt_{vid}_{start}_{end}_v1"
            items.append({
                "id": aid, "start": _mmss(start), "end": _mmss(end),
                "start_seconds": start, "end_seconds": end, "duration_seconds": 8,
                "status": "processed", "drive_folder_id": upload_folder,
            })
        offsets[(vid, folder)] = off + n * 10
        payload = {
            "url": f"https://www.youtube.com/watch?v={vid}",
            "destination": {
                "folder_id": folder,
                "subfolder_name": subfolder,
                "create_subfolder": True,
            },
            "segments": segs,
        }
        (tmp_path / "payloads").mkdir(exist_ok=True)
        (tmp_path / "payloads" / f"{name}.json").write_text(json.dumps(payload))
        client_jobs[jid] = {
            "status": s.get("status", "SUCCEEDED"),
            "result": {
                "drive_folder_id": upload_folder,
                "items": items,
                "delivery": {
                    "terminal": True,
                    "drive": {"uploaded": n, "failed": 0, "pending": 0},
                    "index": {"indexed": n, "failed": 0, "pending": 0},
                },
            },
        }
        media.setdefault(upload_folder, [])
        media[upload_folder].extend(
            {"asset_id": it["id"], "assembly_ready": True}
            for it in items
        )
        inventory.setdefault(vid, [])
        inventory[vid].extend(
            {"id": it["id"], "index_state": "INDEXED", "assembly_ready": True}
            for it in items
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



def test_mismatched_interval_is_not_green(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    payload = {
        "url": "https://www.youtube.com/watch?v=VID12345678",
        "destination": {"folder_id": "parent-VID12345678",
                        "subfolder_name": "20261216-clips-VID12345678"},
        "segments": [{"start": "00:00", "end": "00:20"}],
    }
    (tmp_path / "payloads" / "g-VID12345678.json").write_text(json.dumps(payload))
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("manca segmento" in i or "mancante" in i for i in report["issues"])
    outcomes = {row["outcome"] for row in report["segments"]}
    assert "missing" in outcomes


def test_same_counts_but_wrong_interval_asset_is_unexpected(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    # replace the expected 00:00-00:08 asset with 00:00-00:12 everywhere
    old = "yt_VID12345678_0_8_v1"
    new = "yt_VID12345678_0_12_v1"
    for item in client.media["sub-VID12345678"]:
        if item["asset_id"] == old:
            item["asset_id"] = new
    for item in client.inventory["VID12345678"]:
        if item["id"] == old:
            item["id"] = new
    for item in client.jobs["j1"]["result"]["items"]:
        if item["id"] == old:
            item.update({"id": new, "end": "00:12", "end_seconds": 12,
                         "duration_seconds": 12})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("segmento inatteso" in i for i in report["issues"])
    assert any("manca segmento" in i for i in report["issues"])


def test_append_valid_union_and_duplicate_key(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "v-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 2,
         "upload_folder": "f-v", "subfolder": "sub-v"},
        {"name": "v-VID12345678-more", "job_id": "j2", "vid": "VID12345678", "n": 3,
         "upload_folder": "f-v", "subfolder": "sub-v"},
    ])
    report = verify_batch(tmp_path, client, check_drive=True,
                          drive_counter=lambda fid: 5)
    assert report["ok"], report["issues"]
    assert report["segments_total"] == 5
    # duplicate expected key across two jobs in the same folder -> issue
    p2 = json.loads((tmp_path / "payloads" / "v-VID12345678-more.json").read_text())
    p2["segments"][0] = {"start": "00:00", "end": "00:08"}
    (tmp_path / "payloads" / "v-VID12345678-more.json").write_text(json.dumps(p2))
    report2 = verify_batch(tmp_path, client)
    assert not report2["ok"]
    assert any("chiave attesa duplicata" in i for i in report2["issues"])


def test_video_id_with_underscores_is_parsed_as_unit(tmp_path):
    vid = "VID_12_AB"
    client = _setup_job(tmp_path, [
        {"name": f"g-{vid}", "job_id": "j1", "vid": vid, "n": 2},
    ])
    report = verify_batch(tmp_path, client)
    assert report["ok"], report["issues"]
    assert report["inventory"][vid]["matched"] == 2


def test_explicit_dedup_cache_hit_is_accepted(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    client.jobs["j1"]["result"]["items"][0]["cache_hit"] = True
    report = verify_batch(tmp_path, client)
    assert report["ok"], report["issues"]
    row = report["segments"][0]
    assert row["outcome"] == "dedup"


def test_duplicate_assets_ambiguous_and_wrong_leaf(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    # duplicate same-key asset in media (ambiguous)
    client.media["sub-VID12345678"].append(
        {"asset_id": "yt_VID12345678_0_8_v1", "assembly_ready": True})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("ambigue" in i for i in report["issues"])
    # wrong leaf in result item
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    client.jobs["j1"]["result"]["items"][0]["drive_folder_id"] = "other-leaf"
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("leaf" in i for i in report["issues"])


def test_partial_inventory_scope_reports_surrounding_extras(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    client.media["sub-VID12345678"].append(
        {"asset_id": "yt_OTHERVDO_0_8_v1", "assembly_ready": True})
    report = verify_batch(tmp_path, client, inventory_scope="batch_subset")
    folder = list(report["folders"].values())[0]
    assert folder["surrounding_assets"]
    # search count mismatch still reported, but no unexpected issue for the extra
    assert not any("segmento inatteso" in i for i in report["issues"])


def _add_copyright(tmp_path, client, policy=None, receipt_patch=None, metadata_patch=None):
    policy = policy or {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
    payload_path = next((tmp_path / "payloads").glob("*.json"))
    payload = json.loads(payload_path.read_text())
    payload["copyright"] = policy
    payload_path.write_text(json.dumps(payload))
    for folder, items in client.media.items():
        for item in items:
            aid = item["asset_id"]
            receipt = {
                "profile_revision": "copyright.v1",
                "zoom_percent": policy["zoom_percent"],
                "mirror": policy["mirror"],
                "old_tv_audio": policy["old_tv_audio"],
                "video_filter_applied": True,
                "audio_filter_applied": policy["old_tv_audio"],
                "audio_status": "applied" if policy["old_tv_audio"] else "not_requested",
                "output_sha256": "a" * 64,
            }
            if receipt_patch:
                receipt.update(receipt_patch)
            meta = {"content_hash": "a" * 64, "copyright_receipt": receipt}
            if metadata_patch:
                meta.update(metadata_patch)
            meta = {k: v for k, v in meta.items() if v is not None}
            client.asset_details[aid] = {"metadata": meta}


def test_copyright_receipt_matching_is_green(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 3},
    ])
    _add_copyright(tmp_path, client)
    report = verify_batch(tmp_path, client)
    assert report["ok"], report["issues"]
    assert len(report["copyright"]) == 3
    assert all(c["outcome"] == "verified" for c in report["copyright"])


def test_copyright_receipt_missing_fails_strict_and_indeterminate_legacy(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 2},
    ])
    _add_copyright(tmp_path, client, metadata_patch={"copyright_receipt": None})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("copyright missing" in i for i in report["issues"])
    legacy = verify_batch(tmp_path, client, allow_missing_copyright_receipt=True)
    assert legacy["ok"], legacy["issues"]
    assert len(legacy["copyright_indeterminate"]) == 2
    assert all(c["copyright"]["outcome"] == "indeterminate" for c in legacy["segments"] if c.get("copyright"))


def test_copyright_receipt_field_mismatch(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    _add_copyright(tmp_path, client, receipt_patch={"mirror": False})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("copyright mismatch" in i and "policy diversa" in i for i in report["issues"])


def test_copyright_receipt_checksum_mismatch(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    _add_copyright(tmp_path, client, receipt_patch={"output_sha256": "b" * 64})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("output_sha256" in i for i in report["issues"])


def test_copyright_audio_not_applied_is_mismatch(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 1},
    ])
    _add_copyright(tmp_path, client,
                   receipt_patch={"audio_status": "unavailable_no_audio", "audio_filter_applied": False})
    report = verify_batch(tmp_path, client)
    assert not report["ok"]
    assert any("audio non applicato" in i for i in report["issues"])


def test_no_policy_skips_receipt_check(tmp_path):
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j1", "vid": "VID12345678", "n": 2},
    ])
    report = verify_batch(tmp_path, client)
    assert report["ok"]
    assert client.asset_calls == []
    assert report["copyright"] == [] if "copyright" in report else False


def test_explicit_jobs_path_overrides_default(tmp_path):
    """RJ-04: --jobs-json must swap the job map used by verify_batch."""
    client = _setup_job(tmp_path, [
        {"name": "g-VID12345678", "job_id": "j-v1", "vid": "VID12345678", "n": 4},
    ])
    alt = {"g-VID12345678": "j-v2"}
    (tmp_path / "jobs-v2.json").write_text(json.dumps(alt))
    client.jobs["j-v2"] = client.jobs.pop("j-v1")
    report = verify_batch(
        tmp_path, client, check_drive=True, drive_counter=lambda _fid: 4,
        jobs_path=tmp_path / "jobs-v2.json",
    )
    assert report["ok"], report["issues"]
    assert report["jobs"]["g-VID12345678"]["job_id"] == "j-v2"
