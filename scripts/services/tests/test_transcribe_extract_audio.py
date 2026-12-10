"""Regression tests for the FFmpeg audio extraction used by the ASR daemon.

2026-12-10: the warm large-v3-turbo daemon owns ~59 threads. FFmpeg's default
thread pool is ~1.5x the core count, so under the unit's 64-task cgroup the
audio encoder could not open (exit 245, "Could not open encoder before EOF",
-22). The daemon returned a typed error and the Go adapter fell back to the
cold bridge. The extraction now carries an explicit small thread budget; these
tests pin that budget so a future refactor cannot reintroduce the failure.
"""

from __future__ import annotations

import os
import unittest
from unittest import mock

from scripts.tools import transcribe_detect_lang as runtime


class ExtractAudioThreadBudgetTest(unittest.TestCase):
    def test_extraction_runs_ffmpeg_with_a_bounded_thread_budget(self):
        captured = {}

        def fake_run(command, **kwargs):
            captured["command"] = command
            captured["kwargs"] = kwargs
            return mock.Mock(returncode=0)

        with mock.patch.object(runtime.subprocess, "run", side_effect=fake_run):
            output = runtime.extract_audio("clip.mp4")

        try:
            command = captured["command"]
            self.assertEqual(command[0], "ffmpeg")
            self.assertIn("-threads", command)
            self.assertEqual(command[command.index("-threads") + 1], "2")
            self.assertIn("-filter_threads", command)
            self.assertEqual(command[command.index("-filter_threads") + 1], "1")
            # The budget must be an INPUT option: emitted before `-i`, so it
            # applies to decoding/filtering rather than only to the encoder.
            self.assertLess(command.index("-threads"), command.index("-i"))
            self.assertIn("-vn", command)
            self.assertIn("pcm_s16le", command)
            self.assertTrue(captured["kwargs"].get("check"))
            self.assertTrue(os.path.isfile(output), "extraction must return the temp WAV path")
        finally:
            if os.path.exists(output):
                os.unlink(output)


if __name__ == "__main__":
    unittest.main()
