import importlib.util
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))
spec = importlib.util.spec_from_file_location("clips_preflight", TOOLS / "clips_preflight.py")
preflight = importlib.util.module_from_spec(spec)
sys.modules["clips_preflight"] = preflight
spec.loader.exec_module(preflight)


def test_classifies_explicit_statuses():
    candidates = [
        {"video_id": "A", "fetch_status": "TRANSCRIPT_EMPTY"},
        {"video_id": "B", "fetch_status": "YTDLP_BAD_RESPONSE"},
        {"video_id": "C", "fetch_attempts": 4},
    ]
    result = preflight.preflight(candidates, known=set(), require_original=True, transcript_dir=None)
    assert result["A"]["status"] == "TRANSCRIPT_EMPTY"
    assert result["B"]["status"] == "BAD_RESPONSE"
    assert result["C"]["status"] == "BAD_RESPONSE"


def test_translated_rejected_when_original_required():
    candidates = [{"video_id": "T", "transcript": {"language": "en", "translated": True, "cues": [{"t": 0}]}}]
    required = preflight.preflight(candidates, known=set(), require_original=True, transcript_dir=None)
    allowed = preflight.preflight(candidates, known=set(), require_original=False, transcript_dir=None)
    assert required["T"]["status"] == "USABLE_TRANSLATED"
    assert "not allowed" in required["T"]["reason"]
    assert allowed["T"]["status"] == "USABLE_TRANSLATED"


def test_resume_keeps_persisted_candidates(tmp_path):
    candidates = [{"video_id": "A", "fetch_status": "TIMEOUT"}, {"video_id": "B", "transcript": {"cues": [1]}}]
    previous = {"A": {"video_id": "A", "status": "USABLE_ORIGINAL", "reason": "ok"}}
    result = preflight.preflight(candidates, known=set(), require_original=True,
                                 transcript_dir=None, previous=previous)
    assert result["A"]["status"] == "USABLE_ORIGINAL"
    assert result["B"]["status"] == "USABLE_ORIGINAL"


def test_already_indexed_and_duplicate():
    candidates = [
        {"video_id": "K"},
        {"video_id": "D"},
        {"video_id": "D"},
    ]
    result = preflight.preflight(candidates, known={"K"}, require_original=True, transcript_dir=None)
    assert result["K"]["status"] == "ALREADY_INDEXED"
    assert result["D"]["status"] == "DUPLICATE"
