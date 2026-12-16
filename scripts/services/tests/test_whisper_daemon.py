#!/usr/bin/env python3
"""Wire-contract tests for scripts/services/whisper_daemon.py.

These do not load a model: `handle_line` receives an injected fake transcriber,
so the suite runs on any host and pins the exact NDJSON contract the Go adapter
parses.
"""

from __future__ import annotations

import json
import unittest

from scripts.services import whisper_daemon as daemon


class HandleLineTest(unittest.TestCase):
    def test_transcribe_request_reaches_the_transcriber(self) -> None:
        calls: list[tuple[str, str]] = []

        def fake(path: str, language: str) -> dict:
            calls.append((path, language))
            return {
                "text": "ciao",
                "language": "it",
                "detected_language": "it",
                "language_forced": False,
                "confidence": 0.9,
                "language_probability": 0.9,
                "duration_ms": 1200,
                "cues": [{"start_ms": 0, "end_ms": 1200, "text": "ciao"}],
            }

        reply = daemon.handle_line(
            b'{"op":"transcribe","path":"/tmp/clip.mp4","language":"IT"}',
            transcribe=fake,
        )

        self.assertEqual(calls, [("/tmp/clip.mp4", "it")])
        self.assertEqual(reply["text"], "ciao")
        self.assertEqual(reply["language"], "it")
        self.assertEqual(len(reply["cues"]), 1)

    def test_empty_language_means_autodetect(self) -> None:
        seen: list[str] = []

        def fake(_path: str, language: str) -> dict:
            seen.append(language)
            return {"text": "", "language": "und"}

        daemon.handle_line('{"op":"transcribe","path":"/tmp/a.mp4"}', transcribe=fake)
        self.assertEqual(seen, [""])

    def test_rejects_unknown_op(self) -> None:
        reply = daemon.handle_line('{"op":"ping"}', transcribe=lambda *_: {})
        self.assertIn("unsupported op", reply["error"])

    def test_rejects_invalid_json(self) -> None:
        reply = daemon.handle_line(b"not json", transcribe=lambda *_: {})
        self.assertIn("invalid JSON", reply["error"])

    def test_rejects_path_traversal_language(self) -> None:
        reply = daemon.handle_line(
            '{"op":"transcribe","path":"/tmp/a.mp4","language":"en;rm"}',
            transcribe=lambda *_: {},
        )
        self.assertIn("invalid language", reply["error"])

    def test_bridge_reply_keeps_forced_language_separate(self) -> None:
        payload = {
            "transcript_full": "hello",
            "language": "en",
            "detected_language": "de",
            "language_forced": True,
            "probability": 0.4,
            "language_probability": 0.8,
            "duration_seconds": 2.5,
            "cues": [
                {"start_ms": 0, "end_ms": 1000, "text": "hello"},
                {"start_ms": 1000, "end_ms": 1000, "text": "dropped"},
                {"start_ms": 0, "end_ms": 500, "text": "  "},
            ],
        }

        reply = daemon._bridge_reply(payload, "en")

        self.assertEqual(reply["language"], "en")
        self.assertEqual(reply["detected_language"], "de")
        self.assertTrue(reply["language_forced"])
        self.assertEqual(reply["duration_ms"], 2500)
        self.assertEqual(len(reply["cues"]), 1)


class IdleUnloadTest(unittest.TestCase):
    def setUp(self) -> None:
        import os

        self._old_timeout = os.environ.get("VELOX_WHISPER_IDLE_UNLOAD_SECONDS")
        self._old_runtime = daemon._runtime
        self._old_active = daemon._active_requests
        self._old_last = daemon._last_activity

    def tearDown(self) -> None:
        import os

        daemon._runtime = self._old_runtime
        daemon._active_requests = self._old_active
        daemon._last_activity = self._old_last
        if self._old_timeout is None:
            os.environ.pop("VELOX_WHISPER_IDLE_UNLOAD_SECONDS", None)
        else:
            os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = self._old_timeout

    def test_idle_timeout_parses_and_disables(self) -> None:
        import os

        os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = "45"
        self.assertEqual(daemon._idle_timeout_seconds(), 45.0)
        os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = "0"
        self.assertEqual(daemon._idle_timeout_seconds(), 0.0)
        os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = "nope"
        self.assertEqual(daemon._idle_timeout_seconds(), 120.0)

    def test_unload_clears_model_cache_only_when_idle(self) -> None:
        import os
        import time

        class FakeRuntime:
            _MODEL_CACHE = {"large-v3-turbo": object()}

        daemon._runtime = FakeRuntime()
        os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = "30"
        daemon._active_requests = 0
        daemon._last_activity = time.time() - 120

        self.assertTrue(daemon.maybe_idle_unload())
        self.assertEqual(FakeRuntime._MODEL_CACHE, {})

        FakeRuntime._MODEL_CACHE = {"large-v3-turbo": object()}
        daemon._last_activity = time.time()
        self.assertFalse(daemon.maybe_idle_unload())
        self.assertEqual(len(FakeRuntime._MODEL_CACHE), 1)

        daemon._active_requests = 1
        daemon._last_activity = time.time() - 120
        self.assertFalse(daemon.maybe_idle_unload())
        self.assertEqual(len(FakeRuntime._MODEL_CACHE), 1)

    def test_unload_disabled_with_zero(self) -> None:
        import os
        import time

        class FakeRuntime:
            _MODEL_CACHE = {"large-v3-turbo": object()}

        daemon._runtime = FakeRuntime()
        os.environ["VELOX_WHISPER_IDLE_UNLOAD_SECONDS"] = "0"
        daemon._active_requests = 0
        daemon._last_activity = time.time() - 120
        self.assertFalse(daemon.maybe_idle_unload())
        self.assertEqual(len(FakeRuntime._MODEL_CACHE), 1)


if __name__ == "__main__":
    unittest.main()
