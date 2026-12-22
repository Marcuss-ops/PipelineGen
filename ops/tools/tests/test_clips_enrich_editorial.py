import importlib.util
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
TOOLS = ROOT / "ops" / "tools"
sys.path.insert(0, str(TOOLS))

spec = importlib.util.spec_from_file_location(
    "clips_enrich_editorial", TOOLS / "clips_enrich_editorial.py")
enrich = importlib.util.module_from_spec(spec)
sys.modules["clips_enrich_editorial"] = enrich
spec.loader.exec_module(enrich)


EDITORIAL = {
    "group": "bugalalla",
    "video_url": "https://www.youtube.com/watch?v=VID12345678",
    "title": "Garlasco News: il sasso nel bagno dei Poggi",
    "channel": "Bugalalla Crime",
    "celebrity": "Garlasco",
    "mentioned_people": ["Chiara Poggi", "Andrea Sempio"],
    "clips": [{
        "clip_id": 1,
        "start": "01:00",
        "end": "01:20",
        "topic": "Un sasso mai repertato nel bagno dei Poggi",
        "summary": "Luigi Grimaldi spiega che il sasso non è mai stato repertato.",
        "vector_description": "sasso bagno poggi",
    }],
    "hooks": [],
    "micro": [],
}


def make_job_dir(tmp_path, *, with_transcript=True):
    job_dir = tmp_path / "batch"
    (job_dir / "editorial").mkdir(parents=True)
    (job_dir / "editorial" / "clip.json").write_text(json.dumps(EDITORIAL))
    if with_transcript:
        (job_dir / "transcripts" / "bugalalla").mkdir(parents=True)
        (job_dir / "transcripts" / "bugalalla" / "VID12345678.json").write_text(json.dumps({
            "cues": [
                {"start_ms": 1000, "end_ms": 4000, "text": "Buongiorno a tutti."},
                {"start_ms": 60000, "end_ms": 68000,
                 "text": "Il sasso nel bagno dei Poggi non è mai stato repertato e analizzato."},
                {"start_ms": 70000, "end_ms": 79000, "text": "Questa è una questione molto grave."},
            ]
        }))
    return job_dir


def test_description_is_dense_attributed_and_quoted(tmp_path):
    job_dir = make_job_dir(tmp_path)
    total, changed = enrich.enrich_file(
        job_dir / "editorial" / "clip.json", job_dir,
        min_words=30, max_chars=950, dry_run=False)
    assert (total, changed) == (1, 1)
    doc = json.loads((job_dir / "editorial" / "clip.json").read_text())
    desc = doc["clips"][0]["vector_description"]
    assert enrich.words(desc) >= 30
    assert "canale YouTube Bugalalla Crime" in desc
    assert "Garlasco News" in desc
    assert "Nel segmento si dice" in desc
    assert "sasso" in desc.lower()


def test_enrichment_is_idempotent(tmp_path):
    job_dir = make_job_dir(tmp_path)
    args = dict(min_words=30, max_chars=950, dry_run=False)
    enrich.enrich_file(job_dir / "editorial" / "clip.json", job_dir, **args)
    _, second = enrich.enrich_file(job_dir / "editorial" / "clip.json", job_dir, **args)
    assert second == 0


def test_no_transcript_does_not_fabricate_quote(tmp_path):
    job_dir = make_job_dir(tmp_path, with_transcript=False)
    enrich.enrich_file(job_dir / "editorial" / "clip.json", job_dir,
                       min_words=30, max_chars=950, dry_run=False)
    desc = json.loads((job_dir / "editorial" / "clip.json").read_text())["clips"][0]["vector_description"]
    assert "Nel segmento si dice" not in desc
    assert "presentato con il titolo" in desc
    assert enrich.words(desc) >= 30
