"""Hermetic tests for the cross-locale Edge TTS language gate."""

import asyncio
import importlib.util
import json
import queue
import sys
import tempfile
import threading
import types
import unittest
from pathlib import Path
from unittest.mock import AsyncMock, patch

BRIDGES_DIR = Path(__file__).resolve().parents[1]
if str(BRIDGES_DIR) not in sys.path:
    sys.path.insert(0, str(BRIDGES_DIR))

from edge_tts_bridge.language_gate import (
    MAX_SYNTHESIS_ATTEMPTS,
    language_detection_matches,
    requires_language_validation,
    synthesis_attempt_rate,
)
from edge_tts_bridge import server


class EdgeLanguageGateTests(unittest.TestCase):
    def test_foreign_locale_multilingual_voice_requires_validation(self):
        self.assertTrue(
            requires_language_validation(
                "it", "fr-FR-RemyMultilingualNeural"
            )
        )

    def test_same_locale_and_non_multilingual_voices_do_not_require_validation(self):
        self.assertFalse(
            requires_language_validation("it-IT", "it-IT-GiuseppeMultilingualNeural")
        )
        self.assertFalse(
            requires_language_validation("it", "it-IT-DiegoNeural")
        )

    def test_requested_language_is_accepted_at_any_probability(self):
        # The label is authoritative. On 2026-12-03 correct Italian was
        # detected as "it" with probability 0.43-0.46 and the old 0.60 floor
        # rejected audio that was already right, paying a synthesis+ASR retry
        # loop per chunk.
        self.assertEqual(
            language_detection_matches("it-IT", {"language": "it", "probability": 0.99}),
            (True, "it", 0.99),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "it", "probability": 0.4}),
            (True, "it", 0.4),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "fr", "probability": 0.99}),
            (False, "fr", 0.99),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "fr", "probability": 0.2}),
            (False, "fr", 0.2),
        )

    def test_missing_detection_fails_closed(self):
        self.assertEqual(
            language_detection_matches("it", {"error": "model unavailable"}),
            (False, None, 0.0),
        )
        # A malformed probability cannot veto an authoritative language label.
        self.assertEqual(
            language_detection_matches("it", {"language": "it", "probability": "bad"}),
            (True, "it", 0.0),
        )

    def test_retry_budget_is_bounded(self):
        # Remy's Italian output is intermittent even with explicit Italian
        # SSML, so retry enough times to avoid failing a whole episode on one
        # French provider response while still keeping the budget bounded.
        self.assertEqual(MAX_SYNTHESIS_ATTEMPTS, 12)

    def test_retries_change_prosody_instead_of_replaying_the_request(self):
        # Twelve byte-identical requests produced twelve French takes on
        # 2026-12-06. Each retry must be an independent draw.
        self.assertEqual(synthesis_attempt_rate("+5%", 1), "+5%")
        rates = [synthesis_attempt_rate("+5%", attempt) for attempt in range(2, 6)]
        self.assertEqual(len(set(rates)), len(rates), rates)
        self.assertNotIn("+5%", rates)


class EdgeFastLanguageDetectionTests(unittest.TestCase):
    """The gate must never decode a transcript when the model can classify.

    On 2026-12-03 every cross-locale chunk paid a full faster-whisper
    transcription of its first segment just to read the language label. The
    encoder + language head is the only work the gate needs.
    """

    class FastModel:
        def __init__(self):
            self.transcribe_calls = 0
            self.detect_inputs = []

        def detect_language(self, audio):
            # faster-whisper consumes a decoded ndarray, never a path string
            # ("'str' object has no attribute 'dtype'").
            self.detect_inputs.append(audio)
            return "it", 0.93, [("it", 0.93)]

        def transcribe(self, *_args, **_kwargs):
            self.transcribe_calls += 1
            raise AssertionError("transcribe must not run when detect_language is available")

    class LegacyModel:
        def __init__(self):
            self.transcribe_inputs = []

        def transcribe(self, audio, beam_size=1):
            self.transcribe_inputs.append(audio)
            return iter([object()]), types.SimpleNamespace(
                language="it", language_probability=0.51
            )

    def test_detect_language_is_used_without_transcription(self):
        model = self.FastModel()
        sample = [0.0] * 16
        with patch.object(server, "_language_sample", return_value=sample):
            self.assertEqual(
                server._detect_language_from_model(model, "chunk.mp3"),
                {"language": "it", "probability": 0.93},
            )
        self.assertEqual(model.detect_inputs, [sample])
        self.assertEqual(model.transcribe_calls, 0)

    def test_legacy_model_keeps_the_transcript_fallback(self):
        model = self.LegacyModel()
        sample = [0.0] * 16
        with patch.object(server, "_language_sample", return_value=sample):
            self.assertEqual(
                server._detect_language_from_model(model, "chunk.mp3"),
                {"language": "it", "probability": 0.51},
            )
        # The fallback must decode the bounded sample, never the whole chunk.
        self.assertEqual(model.transcribe_inputs, [sample])


class EdgeSynthesisLanguageRetryTests(unittest.TestCase):
    class Request:
        def __init__(self, payload):
            self.payload = payload

        async def json(self):
            return self.payload

    def _run(self, request):
        return asyncio.run(server.handle_synthesize(request))

    def test_french_chunk_is_discarded_and_italian_retry_is_published(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            output = Path(temp_dir) / "voice.mp3"
            syntheses = []

            class FakeCommunicate:
                def __init__(self, *_args, **_kwargs):
                    syntheses.append(True)

                async def stream(self):
                    yield {"type": "audio", "data": b"verified-audio"}

            request = self.Request({
                "text": "Testo italiano da verificare.",
                "lang": "it",
                "voice": "fr-FR-RemyMultilingualNeural",
                "out": str(output),
            })
            with patch.object(server, "Communicate", FakeCommunicate), \
                    patch.object(server, "resolve_voice", new=AsyncMock(return_value="fr-FR-RemyMultilingualNeural")), \
                    patch.object(server, "_detect_audio_language", side_effect=[
                        {"language": "fr", "probability": 0.99},
                        {"language": "it", "probability": 0.98},
                    ]):
                response = self._run(request)

            payload = json.loads(response.body.decode("utf-8"))
            self.assertEqual(response.status, 200)
            self.assertEqual(payload["synthesis_attempts"], 2)
            self.assertTrue(payload["language_verified"])
            self.assertEqual(payload["detected_language"], "it")
            self.assertAlmostEqual(payload["detected_language_probability"], 0.98)
            self.assertEqual(len(syntheses), 2)
            self.assertEqual(output.read_bytes(), b"verified-audio")

    def test_wrong_language_chunks_fail_closed_at_retry_limit(self):
        with tempfile.TemporaryDirectory() as temp_dir:
            output = Path(temp_dir) / "voice.mp3"

            class FakeCommunicate:
                async def stream(self):
                    yield {"type": "audio", "data": b"french-audio"}

            request = self.Request({
                "text": "Testo italiano da verificare.",
                "lang": "it",
                "voice": "fr-FR-RemyMultilingualNeural",
                "out": str(output),
            })
            with patch.object(server, "Communicate", return_value=FakeCommunicate()), \
                    patch.object(server, "resolve_voice", new=AsyncMock(return_value="fr-FR-RemyMultilingualNeural")), \
                    patch.object(server, "_detect_audio_language", return_value={
                        "language": "fr", "probability": 0.99,
                    }) as detector:
                response = self._run(request)

            payload = json.loads(response.body.decode("utf-8"))
            self.assertEqual(response.status, 422)
            self.assertIn("after 12 synthesis attempts", payload["error"])
            self.assertEqual(detector.call_count, MAX_SYNTHESIS_ATTEMPTS)
            self.assertFalse(output.exists())


class EdgeLanguageModelPoolTests(unittest.TestCase):
    """The cross-locale ASR gate must overlap detections instead of serializing.

    The 2026-12-03 starvation was a single module-wide model behind one lock:
    every concurrent TTS chunk queued behind the slowest CPU-bound pass.
    """

    class FakeModel:
        instances = []
        barrier = None

        def __init__(self, *args, **kwargs):
            type(self).instances.append(self)

        def transcribe(self, _path, beam_size=1):
            if type(self).barrier is not None:
                # Two slots means two holders must be able to meet here. A
                # serialized implementation times out and fails the test.
                type(self).barrier.wait(timeout=3)
            return iter([object()]), types.SimpleNamespace(
                language="it", language_probability=0.99
            )

    def setUp(self):
        self._saved_pool = server._LANGUAGE_MODEL_POOL
        self._saved_slots = server._LANGUAGE_MODEL_SLOTS
        self._saved_create_lock = server._LANGUAGE_MODEL_CREATE_LOCK
        self._saved_whisper_ready = server._WHISPER_SITE_PACKAGES_READY
        server._LANGUAGE_MODEL_POOL = queue.LifoQueue()
        server._LANGUAGE_MODEL_SLOTS = threading.BoundedSemaphore(2)
        server._LANGUAGE_MODEL_CREATE_LOCK = threading.Lock()
        # Force the import-availability probe to run against the fake module.
        server._WHISPER_SITE_PACKAGES_READY = False
        self.FakeModel.instances = []
        self.FakeModel.barrier = threading.Barrier(2, timeout=3)
        fake_module = types.ModuleType("faster_whisper")
        fake_module.WhisperModel = self.FakeModel
        # importlib.util.find_spec reads sys.modules[name].__spec__; a bare
        # ModuleType has __spec__ = None and find_spec raises ValueError.
        fake_module.__spec__ = importlib.util.spec_from_loader(
            "faster_whisper", loader=None, is_package=True
        )
        self._saved_module = sys.modules.get("faster_whisper")
        sys.modules["faster_whisper"] = fake_module

    def tearDown(self):
        server._LANGUAGE_MODEL_POOL = self._saved_pool
        server._LANGUAGE_MODEL_SLOTS = self._saved_slots
        server._LANGUAGE_MODEL_CREATE_LOCK = self._saved_create_lock
        server._WHISPER_SITE_PACKAGES_READY = self._saved_whisper_ready
        if self._saved_module is None:
            sys.modules.pop("faster_whisper", None)
        else:
            sys.modules["faster_whisper"] = self._saved_module

    def test_detections_overlap_and_pool_stays_bounded(self):
        results = []
        errors = []

        def run():
            try:
                results.append(server._detect_audio_language("chunk.mp3"))
            except Exception as exc:  # pragma: no cover - reported below
                errors.append(exc)

        threads = [threading.Thread(target=run, daemon=True) for _ in range(4)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join(6)

        self.assertFalse(errors, "concurrent detection failed: %r" % (errors,))
        self.assertEqual(len(results), 4)
        self.assertTrue(all(not thread.is_alive() for thread in threads))
        self.assertTrue(all(result["language"] == "it" for result in results))
        # Four concurrent detections, two slots: at most two models exist.
        self.assertLessEqual(len(self.FakeModel.instances), 2)


if __name__ == "__main__":
    unittest.main()
