"""Hermetic tests for the cross-locale Edge TTS language gate."""

import asyncio
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import AsyncMock, patch
import sys

BRIDGES_DIR = Path(__file__).resolve().parents[1]
if str(BRIDGES_DIR) not in sys.path:
    sys.path.insert(0, str(BRIDGES_DIR))

from edge_tts_bridge.language_gate import (
    MAX_SYNTHESIS_ATTEMPTS,
    language_detection_matches,
    requires_language_validation,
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

    def test_language_match_requires_confident_detection(self):
        self.assertEqual(
            language_detection_matches("it-IT", {"language": "it", "probability": 0.99}),
            (True, "it", 0.99),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "fr", "probability": 0.99}),
            (False, "fr", 0.99),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "it", "probability": 0.4}),
            (False, "it", 0.4),
        )

    def test_missing_or_malformed_detection_fails_closed(self):
        self.assertEqual(
            language_detection_matches("it", {"error": "model unavailable"}),
            (False, None, 0.0),
        )
        self.assertEqual(
            language_detection_matches("it", {"language": "it", "probability": "bad"}),
            (False, "it", 0.0),
        )

    def test_retry_budget_is_bounded(self):
        self.assertEqual(MAX_SYNTHESIS_ATTEMPTS, 12)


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
            self.assertEqual(detector.call_count, 12)
            self.assertFalse(output.exists())


if __name__ == "__main__":
    unittest.main()
