"""Tests for the canonical cue tool (ticket 07)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from clip_cues import main, parse_ts, parse_range, validate_editorial  # noqa: E402


def _transcript(tmp_path):
    p = tmp_path / "t.json"
    p.write_text(json.dumps({"ok": True, "cues": [
        {"start_ms": 2_060_000, "end_ms": 2_065_000, "text": "Prima cue"},
        {"start_ms": 2_065_000, "end_ms": 2_070_000, "text": "Chi ha chiamato casa K alle 17:27?"},
        {"start_ms": 2_070_000, "end_ms": 2_075_000, "text": "E l'ha chiamata l'avvocato, però"},
        {"start_ms": 2_335_000, "end_ms": 2_340_000, "text": "Vicina di casa"},
    ]}))
    return p


def test_parse_ts_formats():
    assert parse_ts("00:00") == 0
    assert parse_ts("59:59") == 3599
    assert parse_ts("1:02:03") == 3723
    assert parse_ts("34.4") == 34.4
    assert parse_ts("2065") == 2065
    assert parse_range("34:10-35:20") == (2050, 2120)


def test_range_overlap_default_and_contained(tmp_path):
    p = _transcript(tmp_path)
    # 34:25-35:05 overlaps cue at 34:20-34:25? no, starts at 34:20 ends 34:25
    # use 34:20-34:30 -> cue 2060-2065 ends at start boundary (not >a) and
    # cue 2065-2070 starts before b -> overlap included
    assert main(["--transcript", str(p), "range", "34:20-34:30"]) == 0
    # cue straddling the range boundary is included by default, excluded by --contained
    assert main(["--transcript", str(p), "range", "34:22-34:23"]) == 0
    assert main(["--transcript", str(p), "range", "34:22-34:23", "--contained"]) == 1
    assert main(["--transcript", str(p), "range", "00:00-00:01"]) == 1


def test_find_accents_and_apostrophes(tmp_path):
    p = _transcript(tmp_path)
    assert main(["--transcript", str(p), "find", "però"]) == 0
    assert main(["--transcript", str(p), "find", "l'avvocato"]) == 0
    assert main(["--transcript", str(p), "find", "inesistente frase"]) == 1


def test_around(tmp_path):
    p = _transcript(tmp_path)
    assert main(["--transcript", str(p), "around", "34:25", "--window", "5"]) == 0
    assert main(["--transcript", str(p), "around", "00:00", "--window", "1"]) == 1


def test_validate_editorial_violations(tmp_path):
    p = _transcript(tmp_path)
    doc, cues = None, json.loads(p.read_text())["cues"]
    cues = [{"start": c["start_ms"] / 1000, "end": c["end_ms"] / 1000, "text": c["text"]}
            for c in cues]
    duration = cues[-1]["end"]
    good = {
        "clips": [{"clip_id": 1, "start": "34:25", "end": "34:50", "topic": "ok"}],
        "hooks": [{"hook_id": 1, "start": "34:25", "end": "34:35", "topic": "ok"}],
        "micro": [{"micro_id": 1, "start": "34:25", "end": "34:32", "topic": "ok"}],
    }
    assert validate_editorial(good, cues, duration) == []

    bad = {
        "clips": [
            {"clip_id": 1, "start": "34:50", "end": "34:25", "topic": "invertita"},
            {"clip_id": 2, "start": "34:25", "end": "35:20", "topic": "55s"},
            {"clip_id": 3, "start": "38:50", "end": "39:10", "topic": "oltre durata"},
        ],
        "hooks": [
            {"hook_id": 1, "start": "34:20", "end": "34:45", "topic": "25s"},
        ],
    }
    violations = validate_editorial(bad, cues, duration)
    joined = " | ".join(violations)
    assert "start 34:50 >= end 34:25" in joined
    assert "durata 55.0s > limite 40s" in joined
    assert "oltre durata" in joined
    assert "durata 25.0s > limite 15s" in joined


def test_validate_editorial_output_schema_and_overlap(tmp_path):
    p = _transcript(tmp_path)
    cues = [{"start": c["start_ms"] / 1000, "end": c["end_ms"] / 1000, "text": c["text"]}
            for c in json.loads(p.read_text())["cues"]]
    doc = {
        "clips": [
            {"clip_id": 1, "start": "34:20", "end": "34:40", "topic": "a"},
            {"clip_id": 2, "start": "34:35", "end": "34:55", "topic": "b"},
        ],
        "hook_clips": [], "micro_clips": [],
    }
    violations = validate_editorial(doc, cues, cues[-1]["end"])
    assert any("sovrapposte" in v for v in violations)


def test_validate_cli_exit_code(tmp_path):
    p = _transcript(tmp_path)
    ed = tmp_path / "ed.json"
    ed.write_text(json.dumps({"clips": [
        {"clip_id": 1, "start": "34:25", "end": "34:50", "topic": "ok"}
    ]}))
    assert main(["--transcript", str(p), "validate-editorial", str(ed)]) == 0
    ed.write_text(json.dumps({"clips": [
        {"clip_id": 1, "start": "34:25", "end": "36:00", "topic": "lunga"}
    ]}))
    assert main(["--transcript", str(p), "validate-editorial", str(ed)]) == 1
