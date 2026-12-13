#!/usr/bin/env python3
"""Tests for benchmark_gold_score.py.

Run: python3 -m unittest semantic_acceptance/test_benchmark_gold_score.py
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCORER = os.path.join(HERE, "benchmark_gold_score.py")
THRESHOLDS = os.path.join(HERE, "benchmark_thresholds.json")

TEXT = "Mario Rossi vive a Roma nel 2005."


def write_case(root: str, gold: dict, manifest: dict | None, alias_ok: bool = True) -> None:
    os.makedirs(os.path.join(root, "corpus", "gold"), exist_ok=True)
    os.makedirs(os.path.join(root, "corpus", "requests"), exist_ok=True)
    os.makedirs(os.path.join(root, "results"), exist_ok=True)
    case = gold["case_id"]
    with open(os.path.join(root, "corpus", "gold", case + ".json"), "w", encoding="utf-8") as handle:
        json.dump(gold, handle, ensure_ascii=False)
    with open(os.path.join(root, "corpus", "requests", case + ".json"), "w", encoding="utf-8") as handle:
        json.dump({"operation": "analyze_script", "language": "it", "scenes": [{"scene_id": "s01", "text": TEXT}]}, handle, ensure_ascii=False)
    if manifest is not None:
        with open(os.path.join(root, "results", case + ".json"), "w", encoding="utf-8") as handle:
            json.dump({"ok": True, "manifest": manifest}, handle, ensure_ascii=False)


def manifest(mario_surface: str = "Mario Rossi", roma_type: str = "LOCATION") -> dict:
    start = TEXT.index(mario_surface) if mario_surface in TEXT else 0
    return {
        "fingerprint": "fp-1",
        "scenes": [{
            "scene_id": "s01",
            "status": "valid",
            "entities": [
                {"id": "person_01", "text": mario_surface, "type": "PERSON", "start_byte": start, "end_byte": start + len(mario_surface)},
                {"id": "loc_02", "text": "Roma", "type": roma_type, "start_byte": 19, "end_byte": 23},
            ],
            "identities": [{
                "id": "person_01", "canonical_id": "person:mario-rossi", "canonical_surface": mario_surface,
                "type": "PERSON",
                "mentions": [{"scene_id": "s01", "surface": mario_surface, "start_byte": start, "end_byte": start + len(mario_surface)}],
            }],
        }],
        "entities": [],
    }


def gold(expectations: dict | None = None, expect_no_person: bool = False) -> dict:
    persons = [] if expect_no_person else [{
        "canonical": "Mario Rossi", "type": "PERSON",
        "mentions_by_scene": {"s01": ["Mario Rossi"]},
    }]
    return {
        "case_id": "case-01",
        "language": "it",
        "annotation_status": "proposed_reference_review_required",
        "primary_persons": persons,
        "other_entities_to_review": ["Roma"],
        "expect_no_person": expect_no_person,
        "expectations": expectations or {},
    }


class ScorerTest(unittest.TestCase):
    def run_scorer(self, root: str) -> tuple[int, dict, str]:
        out = os.path.join(root, "score.json")
        proc = subprocess.run(
            [sys.executable, SCORER, "--corpus", os.path.join(root, "corpus"),
             "--results", os.path.join(root, "results"), "--out", out, "--thresholds", THRESHOLDS],
            capture_output=True, text=True,
        )
        report = {}
        if os.path.exists(out):
            with open(out, encoding="utf-8") as handle:
                report = json.load(handle)
        return proc.returncode, report, proc.stdout + proc.stderr

    def test_green_case_passes_with_explicit_not_run(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold({"types": {"Roma": ["LOCATION", "GPE"]}}), manifest())
            code, report, output = self.run_scorer(root)
            self.assertEqual(code, 0, output)
            self.assertIn("SEMANTIC_PASS", output)
            self.assertEqual(report["status"], "PASS")
            # No dates/numbers/images in the gold: NOT_RUN, never PASS.
            self.assertIn("date_coverage", report["not_run"])
            self.assertIn("required_persons_with_image", report["not_run"])
            self.assertEqual(report["gold_status"], "PROVISIONAL")

    def test_missing_person_fails(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold(), manifest(mario_surface="Luigi Verdi"))
            code, report, output = self.run_scorer(root)
            self.assertEqual(code, 1, output)
            self.assertEqual(report["status"], "FAIL")
            self.assertTrue(any("primary_person_recall" in failure for failure in report["failures"]))

    def test_negative_case_blocks_on_false_person(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold(expect_no_person=True), manifest())
            code, report, output = self.run_scorer(root)
            self.assertEqual(code, 1, output)
            self.assertTrue(any("critical_false_person" in failure for failure in report["failures"]))

    def test_wrong_type_fails_type_coverage(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold({"types": {"Roma": ["LOCATION", "GPE"]}}), manifest(roma_type="PERSON"))
            code, report, output = self.run_scorer(root)
            self.assertEqual(code, 1, output)
            self.assertTrue(any("type_coverage" in failure for failure in report["failures"]))

    def test_containing_event_does_not_satisfy_place_type_expectation(self):
        with tempfile.TemporaryDirectory() as root:
            result = manifest()
            result["scenes"][0]["entities"] = [
                result["scenes"][0]["entities"][0],
                {"id": "event_02", "text": "Grande Prêmio de Roma", "type": "AWARD", "start_byte": 0, "end_byte": 20},
            ]
            write_case(root, gold({"types": {"Roma": ["LOCATION", "GPE"]}}), result)
            code, report, output = self.run_scorer(root)
            self.assertEqual(code, 1, output)
            self.assertEqual(report["cases"][0]["types"][0]["actual"], "MISSING")

    def test_missing_manifest_is_not_run_and_never_green(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold(), None)
            code, _, output = self.run_scorer(root)
            self.assertEqual(code, 1, output)

    def test_missing_thresholds_file_is_setup_error(self):
        with tempfile.TemporaryDirectory() as root:
            write_case(root, gold(), manifest())
            proc = subprocess.run(
                [sys.executable, SCORER, "--corpus", os.path.join(root, "corpus"),
                 "--results", os.path.join(root, "results"),
                 "--thresholds", os.path.join(root, "missing.json")],
                capture_output=True, text=True,
            )
            self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
