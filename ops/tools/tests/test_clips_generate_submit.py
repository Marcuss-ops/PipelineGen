import importlib.util
import json
import pathlib
import re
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


generate = load("clips_generate")
submit = load("clips_submit")

VALID_CFG = {
    "schema_version": 1,
    "batch_id": "malanga-interviste-20261222",
    "editorial": {"subject": "Corrado Malanga", "language": "it"},
    "discovery": {"require_original_transcript": True},
    "limits": {"clip_max_s": 40, "hook_max_s": 15, "micro_max_s": 10, "max_segments_per_video": 40},
    "copyright": {"zoom_percent": 5, "mirror": True, "old_tv_audio": True},
    "verification": {"inventory_scope": "batch_subset", "allow_missing_receipt": False},
    "revision": 1,
}


def test_validate_config_accepts_valid():
    assert generate.validate_config(VALID_CFG) == []


def test_validate_config_rejects_bad_limits_and_permissive_flag():
    cfg = dict(VALID_CFG)
    cfg["limits"] = dict(VALID_CFG["limits"], hook_max_s=60)
    cfg["verification"] = dict(VALID_CFG["verification"], allow_missing_receipt=True)
    errors = generate.validate_config(cfg)
    assert any("hook_max_s" in e for e in errors)
    assert any("allow_missing_receipt" in e for e in errors)


def test_build_plan_filters_translated_when_original_required():
    sources = [
        {"video_id": "A", "status": "USABLE_ORIGINAL"},
        {"video_id": "B", "status": "USABLE_TRANSLATED", "language_detected": "en"},
        {"video_id": "C", "status": "TRANSCRIPT_EMPTY"},
    ]
    plan = generate.build_plan(pathlib.Path("/tmp/unused"), VALID_CFG, sources)
    assert [item["video_id"] for item in plan["items"]] == ["A"]
    assert plan["batch_id"] == "malanga-interviste-20261222"


def test_idempotency_key_is_deterministic_and_revision_scoped():
    a = submit.idempotency_key(VALID_CFG, "VID123")
    b = submit.idempotency_key(VALID_CFG, "VID123")
    assert a == b
    assert a.startswith("malanga-interviste-20261222-r1-VID123-")
    cfg2 = dict(VALID_CFG, revision=2)
    assert submit.idempotency_key(cfg2, "VID123") != a


def test_source_id_from_payload():
    payload = {"video_url": "https://www.youtube.com/watch?v=LJetayjy8y4&t=3"}
    assert submit.source_id_from_payload(payload) == "LJetayjy8y4"


def test_generated_key_matches_narrow_allowlist_regex():
    pattern = re.compile(
        r'^[A-Za-z0-9-]+-r[0-9]+-[A-Za-z0-9_-]+-[a-f0-9]{16}$'
    )
    key = submit.idempotency_key(VALID_CFG, "VID123")
    assert pattern.match(key)
    assert not pattern.match("a1b2c3d4e5f67890a1b2c3d4e5f67890a1b2c3d4e5f67890a1b2c3d4e5f67890")


def test_canonical_caps_reject_overlong_hooks_and_micro():
    cfg = dict(VALID_CFG)
    cfg["limits"] = dict(VALID_CFG["limits"], hook_max_s=20, micro_max_s=18)
    errors = generate.validate_config(cfg)
    assert any("hook_max_s" in e and "15s" in e for e in errors)
    assert any("micro_max_s" in e and "15s" in e for e in errors)


def test_legacy_sources_document_title_in_subfolder(tmp_path):
    job_dir = tmp_path / "batch"
    job_dir.mkdir()
    (job_dir / "sources.json").write_text(json.dumps({
        "bugalalla": {
            "urls": ["https://www.youtube.com/watch?v=VID12345678"],
            "titles": ["Garlasco News: il sasso/le prove"],
        }
    }))
    cfg = dict(VALID_CFG)
    cfg["limits"] = dict(VALID_CFG["limits"],
                         subfolder_prefix="20261222-clips-")
    sources = generate.load_sources(job_dir)
    plan = generate.build_plan(job_dir, cfg, sources)
    assert sources[0]["video_id"] == "VID12345678"
    assert plan["items"][0]["subfolder_name"] == (
        "20261222-clips-VID12345678 - Garlasco News: il sasso-le prove")
