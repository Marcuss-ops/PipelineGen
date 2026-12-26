"""Tests for the canonical clip payload builder (tickets 01, 04, 05, 07)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from clips_payload_builder import (  # noqa: E402
    audit_coverage,
    build_files,
    mmss,
    round_end_down,
    sec,
    topic_terms,
    validate_payloads,
    validate_segment_metadata,
    write_result,
)


def _build_files(*args, **kwargs):
    """Adapt build_files' current (results, skipped) contract to the result
    dicts asserted by these tests. Keep the skipped list available for tests
    that need it, but never hide a real skip as a success."""
    out = build_files(*args, **kwargs)
    if isinstance(out, tuple) and len(out) == 2:
        rows, _skipped = out
        return [row[0] if isinstance(row, tuple) else row for row in rows]
    return out


def _write_transcript(job_dir, group, vid, cues):
    p = job_dir / "transcripts" / group / f"{vid}.json"
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps({
        "ok": True, "language": "it", "cues": [
            {"start_ms": int(s * 1000), "end_ms": int(e * 1000), "text": "x"}
            for s, e in cues
        ],
    }))


def _editorial(vid="VID12345678", group="test", clips=None, hooks=None, micro=None,
               duration_s=None, **extra):
    doc = {
        "group": group,
        "video_url": f"https://www.youtube.com/watch?v={vid}",
        "title": "Titolo test",
        "channel": "Canale",
        "celebrity": "Personaggio",
        "speakers": ["A"],
        "mentioned_people": [],
        "folder_id": "folder123",
        "subfolder_name": f"20261216-clips-{vid}",
        "clips": clips or [],
        "hooks": hooks or [],
        "micro": micro or [],
    }
    if duration_s:
        doc["duration_s"] = duration_s
    doc.update(extra)
    return doc


def _item(start, end, topic, ident=1):
    return {
        "clip_id": ident, "start": start, "end": end, "topic": topic,
        "vector_description": "descrizione test", "summary": "riassunto test",
    }


def _write_ed(job_dir, doc, name=None):
    p = job_dir / "editorial" / (name or f"{doc['group']}-{doc['video_url'].split('v=')[-1]}.json")
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps(doc))
    return p


def test_round_end_down_limits():
    assert round_end_down(35.59, 20.4, 15) == 35.0
    assert round_end_down(60.6, 20.4, 40) == 60.0
    assert round_end_down(35.4, 20.4, 15) == 35.0


def test_parsing_timestamps():
    assert sec("34:25") == 2065
    assert sec("1:02:03") == 3723
    assert sec(34.4) == 34.4
    assert mmss(1818.6) == "30:19"


def test_hook_rounding_exact_ticket_case(tmp_path):
    # editorial declares 30:04-30:18 (14s, max 15s); cue snap lands on
    # 30:03.19-30:18.59. Output must be 30:03-30:18 (15s), never 16s.
    _write_transcript(tmp_path, "test", "VID12345678", [
        (1803.19, 1806.42), (1806.43, 1809.94), (1809.95, 1812.42),
        (1812.43, 1815.46), (1815.47, 1818.58), (1818.59, 1820.66),
    ])
    ed = _editorial(hooks=[_item("30:04", "30:18", "Hook", 3)], duration_s=1825)
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    seg = results[0]["payload"]["segments"][0]
    assert (seg["start"], seg["end"]) == ("30:03", "30:18")
    assert sec(seg["end"]) - sec(seg["start"]) == 15


def test_snap_with_dot6_never_exceeds_limit(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [
        (0.0, 4.6), (4.7, 9.8), (9.9, 15.9), (16.0, 20.6),
    ])
    ed = _editorial(clips=[_item("00:00", "00:15", "Clip", 1)], duration_s=20,
                    max_clip=15)
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    seg = results[0]["payload"]["segments"][0]
    assert sec(seg["end"]) - sec(seg["start"]) <= 15
    assert sec(seg["end"]) - sec(seg["start"]) >= 4


def test_all_category_limits(tmp_path):
    # 40s clip, 15s hook, 15s micro; snap boundaries land on .6 values
    _write_transcript(tmp_path, "test", "VID12345678", [
        (0.0, 36.6), (36.7, 40.9), (41.0, 55.6), (55.7, 56.0),
        (57.0, 71.6), (71.7, 100.6),
    ])
    ed = _editorial(
        clips=[_item("00:00", "00:40", "Clip", 1)],
        hooks=[_item("01:00", "01:15", "Hook", 1)],
        micro=[_item("01:20", "01:35", "Micro", 1)],
        duration_s=101,
    )
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    segs = results[0]["payload"]["segments"]
    assert len(segs) == 3
    assert sec(segs[0]["end"]) - sec(segs[0]["start"]) <= 40
    assert sec(segs[1]["end"]) - sec(segs[1]["start"]) <= 15
    assert sec(segs[2]["end"]) - sec(segs[2]["start"]) <= 15


def test_short_duration_is_expanded(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(10.0, 11.0), (15.0, 20.0)])
    ed = _editorial(hooks=[_item("00:10", "00:11", "Corto", 1)], duration_s=25)
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    seg = results[0]["payload"]["segments"][0]
    assert sec(seg["end"]) - sec(seg["start"]) >= 4


def test_over_limit_editorial_fails_closed_without_writing(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 60.0)])
    ed = _editorial(clips=[_item("00:00", "00:55", "Troppo lunga", 1)], duration_s=60)
    path = _write_ed(tmp_path, ed)
    _rows, skipped = build_files(tmp_path, [path], enforce_coverage=False)
    assert skipped and "oltre il limite" in skipped[0]["reason"]
    assert not (tmp_path / "payloads").exists() or not list((tmp_path / "payloads").glob("*"))
    assert not (tmp_path / "output").exists() or not list((tmp_path / "output").glob("*"))


def test_validate_payloads_flags_over_limit(tmp_path):
    (tmp_path / "payloads").mkdir()
    (tmp_path / "payloads" / "x.json").write_text(json.dumps({"segments": [
        {"start": "00:00", "end": "00:16", "category": "hook", "name": "bad"},
        {"start": "00:00", "end": "00:15", "category": "hook", "name": "ok"},
    ]}))
    bad = validate_payloads(tmp_path)
    assert len(bad) == 1
    assert "16s" in bad[0]


def test_coverage_yaya_like_cases():
    def clip(i, minute, topic):
        return {"clip_id": i, "start": f"{minute:02d}:00", "end": f"{minute:02d}:30",
                "topic": topic}

    # 88 min, 6 clips spread: insufficient
    base = {
        "video_url": "https://www.youtube.com/watch?v=eaAHXmTPJEA",
        "clips": [clip(i, m, f"topic {i}") for i, m in enumerate([5, 12, 28, 55, 70, 85], 1)],
        "hooks": [{"start": "13:00", "end": "13:10", "topic": "h1"},
                  {"start": "29:00", "end": "29:10", "topic": "h2"}],
        "micro": [{"start": "55:00", "end": "55:08", "topic": "m1"},
                  {"start": "56:00", "end": "56:08", "topic": "m2"}],
    }
    report = audit_coverage(base, 88 * 60)
    assert report["status"] == "COVERAGE_INSUFFICIENT"
    assert "clips 6 < 20" in report["failures"]
    assert report["missing_buckets"]

    # 88 min, 40 clips spread over all buckets: OK
    minutes = [2 + i * 2 for i in range(40)]
    full = {
        "video_url": "https://www.youtube.com/watch?v=eaAHXmTPJEA",
        "clips": [clip(i, m, f"topic {i}") for i, m in enumerate(minutes, 1)],
        "hooks": [{"start": f"{m}:00", "end": f"{m}:10", "topic": f"h{i}"}
                  for i, m in enumerate(minutes[:9], 1)],
        "micro": [{"start": f"{m}:10", "end": f"{m}:20", "topic": f"m{i}"}
                  for i, m in enumerate(minutes[:9], 1)],
    }
    report = audit_coverage(full, 88 * 60)
    assert report["status"] == "OK"


def test_coverage_thresholds_buckets_and_duplicate_topics():
    tiny = {
        "video_url": "https://www.youtube.com/watch?v=X12345678AB",
        "clips": [{"start": "00:10", "end": "00:20", "topic": "same"},
                  {"start": "01:00", "end": "01:10", "topic": "Same"}],
        "hooks": [{"start": "00:10", "end": "00:20", "topic": "h"}],
        "micro": [{"start": "00:10", "end": "00:20", "topic": "m"}],
    }
    report = audit_coverage(tiny, 10 * 60)
    assert report["status"] == "COVERAGE_INSUFFICIENT"
    assert report["duplicate_topics"] == ["Same"]

    medium = {
        "clips": [{"start": f"00:{i*10:02d}", "end": f"00:{i*10+5:02d}", "topic": f"t{i}"}
                  for i in range(1, 9)],
        "hooks": [{"start": "00:01", "end": "00:05", "topic": "h1"},
                  {"start": "00:11", "end": "00:15", "topic": "h2"}],
        "micro": [{"start": "00:21", "end": "00:25", "topic": "m1"},
                  {"start": "00:31", "end": "00:35", "topic": "m2"}],
    }
    # all clips in the first 5 minutes of a 40 min video -> missing buckets
    report = audit_coverage(medium, 40 * 60)
    assert report["status"] == "COVERAGE_INSUFFICIENT"
    assert any("buckets" in f for f in report["failures"])


def test_coverage_override_records_reason(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 120.0)])
    ed = _editorial(clips=[_item("00:00", "00:10", "Solo una", 1)], duration_s=120)
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], allow_low_coverage=True,
                          override_reason="scelta operatore")
    assert results[0]["coverage"]["status"] == "COVERAGE_INSUFFICIENT"
    override = tmp_path / "output" / "test-VID12345678.coverage-override.json"
    assert override.exists()
    doc = json.loads(override.read_text())
    assert doc["reason"] == "scelta operatore"


def test_append_renumbers_and_merges(tmp_path):
    # existing canonical: 6 clips, 2 hooks, 2 micro
    existing = {
        "video_url": "https://www.youtube.com/watch?v=VID12345678",
        "title": "T", "channel": "C", "subject": "S",
        "clips": [{"clip_id": i, "start": f"{i*5:02d}:00", "end": f"{i*5:02d}:30",
                   "topic": f"old clip {i}"} for i in range(1, 7)],
        "hook_clips": [{"hook_id": i, "start": f"{i*5:02d}:00", "end": f"{i*5:02d}:10",
                        "topic": f"old hook {i}"} for i in range(1, 3)],
        "micro_clips": [{"micro_id": i, "start": f"{i*5:02d}:10", "end": f"{i*5:02d}:18",
                         "topic": f"old micro {i}"} for i in range(1, 3)],
    }
    out = tmp_path / "output" / "test-VID12345678.json"
    out.parent.mkdir(parents=True)
    out.write_text(json.dumps(existing))
    _write_transcript(tmp_path, "test", "VID12345678", [(i * 10.0, i * 10.0 + 5) for i in range(1, 200)])
    ed = _editorial(
        clips=[_item("01:00", "01:20", "new clip 1", 7),
               _item("02:00", "02:20", "new clip 2", 8),
               _item("03:00", "03:20", "new clip 3", 9)],
        hooks=[_item("04:00", "04:10", "new hook 1", 3)],
        micro=[_item("04:20", "04:28", "new micro 1", 3)],
        duration_s=300,
    )
    ed_path = _write_ed(tmp_path, ed, "test-VID12345678-more.json")
    results = _build_files(tmp_path, [ed_path], append=True, allow_low_coverage=True)
    res = results[0]
    out_doc = json.loads(out.read_text())
    assert [c["clip_id"] for c in out_doc["clips"]] == list(range(1, 10))
    assert [h["hook_id"] for h in out_doc["hook_clips"]] == [1, 2, 3]
    assert [m["micro_id"] for m in out_doc["micro_clips"]] == [1, 2, 3]
    assert (tmp_path / "output" / "test-VID12345678.base.json").exists()
    assert (tmp_path / "output" / "test-VID12345678-more.json").exists()
    assert (tmp_path / "payloads" / "test-VID12345678-more.json").exists()
    assert len(res["segments"]) == 5


def test_append_rejects_overlap(tmp_path):
    existing = {
        "video_url": "https://www.youtube.com/watch?v=VID12345678",
        "title": "T", "channel": "C", "subject": "S",
        "clips": [{"clip_id": 1, "start": "00:30", "end": "01:00", "topic": "old"}],
        "hook_clips": [], "micro_clips": [],
    }
    out = tmp_path / "output" / "test-VID12345678.json"
    out.parent.mkdir(parents=True)
    out.write_text(json.dumps(existing))
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 200.0)])
    ed = _editorial(clips=[_item("00:40", "01:10", "new overlapping", 2)], duration_s=200)
    ed_path = _write_ed(tmp_path, ed, "test-VID12345678-more.json")
    _rows, skipped = build_files(tmp_path, [ed_path], append=True, allow_low_coverage=True)
    assert skipped and "sovrapposizione" in skipped[0]["reason"]


def test_append_dry_run_is_idempotent_and_reports_counts(tmp_path):
    existing_full = {
        "video_url": "https://www.youtube.com/watch?v=VID12345678",
        "title": "T", "channel": "C", "subject": "S",
        "clips": [
            {"clip_id": 1, "start": "00:10", "end": "00:40", "topic": "old clip"},
            {"clip_id": 2, "start": "01:00", "end": "01:30", "topic": "new clip"},
        ],
        "hook_clips": [], "micro_clips": [],
    }
    out = tmp_path / "output" / "test-VID12345678.json"
    out.parent.mkdir(parents=True)
    out.write_text(json.dumps(existing_full))
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 200.0)])
    ed = _editorial(clips=[_item("01:00", "01:30", "new clip", 2)], duration_s=200)
    ed_path = _write_ed(tmp_path, ed, "test-VID12345678-more.json")
    results = _build_files(tmp_path, [ed_path], append=True, allow_low_coverage=True, dry_run=True)
    res = results[0]
    assert res["prior_counts"]["clips"] == 1
    assert res["new_counts"]["clips"] == 1
    assert res["overlaps"] == []
    assert out.read_text() == json.dumps(existing_full)  # dry run writes nothing


def test_max_clip_14_rejects_hook_15_without_writing(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 4.0), (10.0, 20.0), (60.0, 80.0)])
    ed = _editorial(hooks=[_item("00:10", "00:25", "Hook 15", 1)], duration_s=80,
                    max_clip=14)
    path = _write_ed(tmp_path, ed)
    _rows, skipped = build_files(tmp_path, [path], enforce_coverage=False)
    assert skipped and "oltre il limite 14s" in skipped[0]["reason"]
    assert not (tmp_path / "payloads").exists() or not list((tmp_path / "payloads").glob("*"))
    assert not (tmp_path / "output").exists() or not list((tmp_path / "output").glob("*"))


def test_max_clip_14_caps_all_categories_and_uses_editorial_policy(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [
        (0.0, 14.9), (20.0, 34.8), (50.0, 64.6), (90.0, 104.4),
    ])
    ed = _editorial(
        clips=[_item("00:00", "00:14", "Clip", 1)],
        hooks=[_item("00:20", "00:34", "Hook", 2)],
        micro=[_item("00:50", "01:04", "Micro", 3)],
        duration_s=120, max_clip=14,
    )
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    segs = results[0]["payload"]["segments"]
    assert len(segs) == 3
    for seg in segs:
        d = sec(seg["end"]) - sec(seg["start"])
        assert 4 <= d <= 14, seg
    assert validate_payloads(tmp_path) == []


def test_max_clip_invalid_values_rejected(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 20.0)])
    for bad_val in (15.5, "14", 3, True):
        ed = _editorial(clips=[_item("00:00", "00:10", "Clip", 1)], duration_s=20,
                        max_clip=bad_val)
        path = _write_ed(tmp_path, ed, f"test-VID12345678-{bad_val}.json")
        _rows, skipped = build_files(tmp_path, [path], enforce_coverage=False)
        assert skipped and path.name in skipped[0]["reason"] and "max_clip" in skipped[0]["reason"]


def test_validate_job_uses_editorial_max_clip_and_exits_one(tmp_path, capsys):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 20.0)])
    ed = _editorial(hooks=[_item("00:05", "00:19", "Hook", 1)], duration_s=20,
                    max_clip=14)
    _write_ed(tmp_path, ed)
    (tmp_path / "payloads").mkdir()
    (tmp_path / "payloads" / "test-VID12345678.json").write_text(json.dumps({
        "url": "https://www.youtube.com/watch?v=VID12345678",
        "segments": [{"start": "00:04", "end": "00:19", "category": "hook",
                      "name": "Hook 15"}],
    }))
    from clips_payload_builder import main as builder_main
    assert builder_main(["--job-dir", str(tmp_path), "--validate-job"]) == 1
    out = capsys.readouterr().out
    assert "fuori [4,14]" in out


def test_validate_job_batch_mixed_caps_and_historical_defaults(tmp_path):
    # video A cap 14, video B default 40/15, payload C without editorial -> defaults
    _write_transcript(tmp_path, "test", "VIDAAAAAAAA", [(0.0, 30.0)])
    _write_transcript(tmp_path, "test", "VIDBBBBBBBB", [(0.0, 30.0)])
    _write_ed(tmp_path, _editorial(vid="VIDAAAAAAAA", group="test", duration_s=30,
                                   max_clip=14,
                                   hooks=[_item("00:00", "00:14", "A hook", 1)]))
    _write_ed(tmp_path, _editorial(vid="VIDBBBBBBBB", group="test", duration_s=30,
                                   hooks=[_item("00:00", "00:15", "B hook", 1)]))
    (tmp_path / "payloads").mkdir()
    for vid, end in (("VIDAAAAAAAA", "00:15"), ("VIDBBBBBBBB", "00:15"), ("VIDCCCCCCCC", "00:15")):
        (tmp_path / "payloads" / f"test-{vid}.json").write_text(json.dumps({
            "url": f"https://www.youtube.com/watch?v={vid}",
            "segments": [{"start": "00:00", "end": end, "category": "hook", "name": "h"}],
        }))
    bad = validate_payloads(tmp_path)
    assert len(bad) == 1
    assert "test-VIDAAAAAAAA.json" in bad[0] and "fuori [4,14]" in bad[0]


def test_validate_job_ambiguous_or_invalid_editorial_is_violation(tmp_path):
    payload = {
        "url": "https://www.youtube.com/watch?v=VID12345678",
        "segments": [{"start": "00:00", "end": "00:10", "category": "hook", "name": "h"}],
    }
    (tmp_path / "payloads").mkdir()
    (tmp_path / "payloads" / "test-VID12345678.json").write_text(json.dumps(payload))
    _write_ed(tmp_path, _editorial(duration_s=20), "a.json")
    _write_ed(tmp_path, _editorial(duration_s=20), "b.json")
    bad = validate_payloads(tmp_path)
    assert any("ambiguo" in b for b in bad)
    # invalid max_clip in the only editorial reference
    (tmp_path / "editorial" / "b.json").unlink()
    doc = json.loads((tmp_path / "editorial" / "a.json").read_text())
    doc["max_clip"] = "quattordici"
    (tmp_path / "editorial" / "a.json").write_text(json.dumps(doc))
    bad = validate_payloads(tmp_path)
    assert any("max_clip" in b for b in bad)


def test_validate_job_append_uses_its_own_editorial_cap(tmp_path):
    existing = {
        "video_url": "https://www.youtube.com/watch?v=VID12345678",
        "title": "T", "channel": "C", "subject": "S",
        "clips": [{"clip_id": 1, "start": "00:00", "end": "00:14", "topic": "base"}],
        "hook_clips": [], "micro_clips": [],
    }
    out = tmp_path / "output" / "test-VID12345678.json"
    out.parent.mkdir(parents=True)
    out.write_text(json.dumps(existing))
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 60.0)])
    _write_ed(tmp_path, _editorial(clips=[_item("00:00", "00:14", "base", 1)],
                                   duration_s=60, max_clip=14))
    ed_more = _editorial(clips=[_item("00:20", "00:30", "more", 2)],
                         duration_s=60, max_clip=10)
    more_path = _write_ed(tmp_path, ed_more, "test-VID12345678-more.json")
    build_files(tmp_path, [more_path], append=True, allow_low_coverage=True)
    assert validate_payloads(tmp_path) == []
    # 14s clip in append payload respects the append editorial cap 10? base is 14,
    # -more payload only contains the new 10s clip; craft a violation in -more.
    more_payload = tmp_path / "payloads" / "test-VID12345678-more.json"
    doc = json.loads(more_payload.read_text())
    doc["segments"][0]["start"], doc["segments"][0]["end"] = "00:00", "00:12"
    more_payload.write_text(json.dumps(doc))
    bad = validate_payloads(tmp_path)
    assert len(bad) == 1 and "-more.json" in bad[0] and "fuori [4,10]" in bad[0]


def test_topic_terms_ignore_vector_description_boilerplate():
    item = {
        "topic": "Il tribunale respinge la richiesta di revisione.",
        "summary": "L'avvocato Mettica parla di nuove carte del 2009.",
        "vector_description": (
            "In questo video del canale YouTube Tag24 (Depistaggio e frode), "
            "dedicato a Garlasco, il segmento parla di: questo video canale "
            "YouTube dedicato segmento parla. Entit\u00e0 e parole chiave: poi, giudice."
        ),
    }
    tags = topic_terms(item, {"mentioned_people": ["Mettica"], "editorial_topics": ["garlasco"]})
    lowered = {t.casefold() for t in tags}
    for bad in ("questo", "video", "canale", "youtube", "dedicato", "segmento", "parla"):
        assert bad not in lowered
    assert "tribunale" in lowered and "mettica" in lowered


def test_built_segment_metadata_comes_from_topic_not_vector(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 20.0), (10.0, 30.0)])
    item = _item("00:00", "00:10", "Il procuratore cita tre atti del processo del 2019.", 1)
    item["vector_description"] = (
        "In questo video del canale YouTube Tag24, dedicato a Garlasco, "
        "il segmento parla di: questo video canale YouTube dedicato segmento parla."
    )
    ed = _editorial(clips=[item], duration_s=30)
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    seg = results[0]["payload"]["segments"][0]
    assert seg["name"] == "Il procuratore cita tre atti del processo del 2019."
    all_tags = {t.casefold() for t in seg["tags"] + seg["topics"]}
    assert not (all_tags & {"questo", "video", "canale", "youtube", "dedicato", "segmento", "parla"})
    assert validate_segment_metadata(seg) == []


def test_validate_segment_metadata_flags_attribution_boilerplate():
    errs = validate_segment_metadata({
        "name": "Una frase completa.",
        "tags": ["questo", "video", "garlasco"],
        "topics": ["Una frase completa.", "garlasco", "processo"],
    })
    assert any("attribution boilerplate" in e for e in errs)


def test_item_speakers_override_empty_and_absent_uses_video_level(tmp_path):
    _write_transcript(tmp_path, "test", "VID12345678", [(0.0, 20.0), (10.0, 30.0)])
    ed = _editorial(
        clips=[{**_item("00:00", "00:10", "uno", 1), "speakers": []},
               _item("00:10", "00:20", "due", 2)],
        duration_s=30, speakers=["Video Level"],
    )
    path = _write_ed(tmp_path, ed)
    results = _build_files(tmp_path, [path], enforce_coverage=False)
    segs = results[0]["payload"]["segments"]
    assert segs[0]["speakers"] == []
    assert segs[1]["speakers"] == ["Video Level"]
