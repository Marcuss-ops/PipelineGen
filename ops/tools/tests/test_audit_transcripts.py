"""Tests for the transcript provenance audit (ticket 09)."""
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from audit_transcripts import audit  # noqa: E402


def test_audit_flags_translations(tmp_path):
    d = tmp_path / "transcripts" / "charleston"
    d.mkdir(parents=True)
    (d / "VID11111111.json").write_text(json.dumps({
        "ok": True, "language": "en", "source_language": "en",
        "is_original": True, "translated": False, "cues": [{}],
    }))
    (d / "VID22222222.json").write_text(json.dumps({
        "ok": True, "language": "it", "source_language": "en",
        "is_original": False, "translated": True, "cues": [{}],
    }))
    report = audit(tmp_path)
    assert report["total"] == 2
    assert report["translated"] == 1
    assert report["flagged"][0]["video_id"] == "VID22222222"
    assert report["by_group"]["charleston"] == {"total": 2, "translated": 1}


def test_audit_flags_incompatible_expected_language(tmp_path):
    d = tmp_path / "transcripts" / "garlasco"
    d.mkdir(parents=True)
    (d / "VID11111111.json").write_text(json.dumps({
        "ok": True, "language": "en", "source_language": "en",
        "is_original": True, "translated": False, "cues": [{}],
    }))
    (d / "VID22222222.json").write_text(json.dumps({
        "ok": True, "language": "it-IT", "source_language": "it",
        "is_original": True, "translated": False, "cues": [{}],
    }))
    (tmp_path / "sources.json").write_text(json.dumps({
        "garlasco": {"expected_language": "it", "urls": [], "titles": []}
    }))
    report = audit(tmp_path)
    assert report["total"] == 2
    assert report["translated"] == 1
    bad = [r for r in report["rows"] if r["video_id"] == "VID11111111"][0]
    assert bad["incompatible_language"] is True
