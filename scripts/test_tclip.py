import unittest
import sys
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import tclip


class TClipDurationClampTests(unittest.TestCase):
    def test_clamps_end_to_measured_duration(self):
        segments = [{"start": "01:35", "end": "01:45", "name": "tail"}]
        got = tclip._clamp_segments(segments, 100.0)
        self.assertEqual(got[0]["start"], "00:01:35")
        self.assertEqual(got[0]["end"], "00:01:40")

    def test_rejects_segment_starting_after_source_end(self):
        with self.assertRaisesRegex(SystemExit, "inizia oltre la durata"):
            tclip._clamp_segments([{"start": 101, "end": 110, "name": "late"}], 100.0)

    def test_drops_segment_shorter_than_one_second_after_clamp(self):
        with self.assertRaisesRegex(SystemExit, "nessun segmento valido"):
            tclip._clamp_segments([{"start": 99.5, "end": 105, "name": "tiny"}], 100.0)

    def test_missing_or_invalid_duration_fails_closed(self):
        for duration in (None, 0, float("nan"), float("inf")):
            with self.subTest(duration=duration):
                with self.assertRaises(SystemExit):
                    tclip._clamp_segments([{"start": 10, "end": 20, "name": "clip"}], duration)

    def test_duration_lookup_requires_a_measured_positive_duration(self):
        with patch.object(tclip, "_request", return_value={"duration": 100.25}):
            self.assertEqual(tclip._source_duration_seconds("https://youtube.test/v"), 100.25)
        for response in ({}, {"duration": 0}, {"duration": "unknown"}):
            with self.subTest(response=response), patch.object(tclip, "_request", return_value=response):
                with self.assertRaises(SystemExit):
                    tclip._source_duration_seconds("https://youtube.test/v")
        with patch.object(tclip, "_request", side_effect=SystemExit("network unavailable")):
            with self.assertRaisesRegex(SystemExit, "network unavailable"):
                tclip._source_duration_seconds("https://youtube.test/v")


if __name__ == "__main__":
    unittest.main()
