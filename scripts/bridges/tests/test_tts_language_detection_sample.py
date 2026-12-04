"""Hermetic tests for the bounded language-detection sample (tickets 26/29/34).

The cross-locale gate used to hand ``detect_language`` a PATH string, which
raises ``'str' object has no attribute 'dtype'``; the fallback then transcribed
the whole chunk autoregressively on CPU, making the gate the dominant TTS cost
and pushing synthesis past its 25s budget. These tests pin the two properties
that keep the gate cheap: the model receives a decoded ndarray, and the decoded
sample is capped to the first seconds of the clip.
"""

import sys
import types
import unittest
from pathlib import Path
from unittest.mock import patch

BRIDGES_DIR = Path(__file__).resolve().parents[1]
if str(BRIDGES_DIR) not in sys.path:
    sys.path.insert(0, str(BRIDGES_DIR))

from edge_tts_bridge import server


class _DetectModel:
    """Modern faster-whisper surface: detect_language(ndarray)."""

    def __init__(self):
        self.detect_inputs = []
        self.transcribe_inputs = []

    def detect_language(self, audio):
        self.detect_inputs.append(audio)
        return "it", 0.91

    def transcribe(self, audio, beam_size=1):  # pragma: no cover - must not run
        self.transcribe_inputs.append(audio)
        raise AssertionError("transcribe must not run when detect_language works")


class _LegacyModel:
    """Legacy surface: only transcribe(), still over the decoded ndarray."""

    def __init__(self):
        self.transcribe_inputs = []

    def transcribe(self, audio, beam_size=1):
        self.transcribe_inputs.append(audio)
        info = types.SimpleNamespace(language="it", language_probability=0.9)
        return iter([]), info


class LanguageDetectionSampleTests(unittest.TestCase):
    def test_detect_language_receives_the_decoded_sample(self):
        model = _DetectModel()
        sample = [0.0] * 1600
        with patch.object(server, "_language_sample", return_value=sample):
            got = server._detect_language_from_model(model, "/tmp/chunk.mp3")
        self.assertEqual(got, {"language": "it", "probability": 0.91})
        self.assertEqual(model.detect_inputs, [sample])
        self.assertEqual(model.transcribe_inputs, [])

    def test_legacy_model_transcribes_the_sample_not_the_whole_path(self):
        model = _LegacyModel()
        sample = [0.0] * 1600
        with patch.object(server, "_language_sample", return_value=sample):
            got = server._detect_language_from_model(model, "/tmp/chunk.mp3")
        self.assertEqual(got["language"], "it")
        self.assertEqual(model.transcribe_inputs, [sample])

    def test_language_sample_caps_the_decoded_head(self):
        calls = []

        def fake_decode(path, sampling_rate):
            calls.append((path, sampling_rate))
            return [0.0] * (sampling_rate * 30)

        audio_module = types.ModuleType("faster_whisper.audio")
        audio_module.decode_audio = fake_decode
        package = types.ModuleType("faster_whisper")
        package.audio = audio_module
        with patch.dict(sys.modules, {"faster_whisper": package, "faster_whisper.audio": audio_module}):
            sample = server._language_sample("/tmp/chunk.mp3")

        self.assertEqual(calls, [("/tmp/chunk.mp3", server._LANGUAGE_SAMPLE_RATE)])
        self.assertEqual(len(sample), int(server._LANGUAGE_SAMPLE_RATE * server._LANGUAGE_SAMPLE_MAX_SECONDS))

    def test_language_sample_returns_none_when_decoding_is_unavailable(self):
        with patch.dict(sys.modules, {"faster_whisper": None}):
            self.assertIsNone(server._language_sample("/tmp/chunk.mp3"))


if __name__ == "__main__":
    unittest.main()
