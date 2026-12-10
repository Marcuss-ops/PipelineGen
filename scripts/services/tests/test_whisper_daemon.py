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


if __name__ == "__main__":
    unittest.main()
