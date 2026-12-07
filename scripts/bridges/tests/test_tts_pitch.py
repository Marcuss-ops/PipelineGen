"""Hermetic tests for the Edge TTS pitch contract at the bridge boundary."""

import sys
import unittest
from pathlib import Path

BRIDGES_DIR = Path(__file__).resolve().parents[1]
if str(BRIDGES_DIR) not in sys.path:
    sys.path.insert(0, str(BRIDGES_DIR))

from edge_tts_bridge import request as edge_request


class EdgePitchRequestTests(unittest.TestCase):
    def _parse(self, pitch):
        return edge_request.SynthesizeRequest.from_dict(
            {"text": "hello", "out": "/tmp/pitch.mp3", "pitch": pitch}
        )

    def test_empty_pitch_preserves_natural_voice(self):
        self.assertEqual(self._parse("").pitch, "")

    def test_valid_pitches_are_canonicalised(self):
        cases = {
            "+0Hz": "+0Hz",
            "-0Hz": "+0Hz",
            "-12Hz": "-12Hz",
            "-12hz": "-12Hz",
            "+25Hz": "+25Hz",
            "-100Hz": "-100Hz",
            "+100Hz": "+100Hz",
        }
        for raw, want in cases.items():
            with self.subTest(raw=raw):
                self.assertEqual(self._parse(raw).pitch, want)

    def test_invalid_pitches_fail_closed(self):
        for raw in ("12Hz", "-12", "-12.5Hz", "-101Hz", "+101Hz", "abc", "-12%"):
            with self.subTest(raw=raw):
                with self.assertRaises(edge_request.SynthesizeRequestError):
                    self._parse(raw)


if __name__ == "__main__":
    unittest.main()
