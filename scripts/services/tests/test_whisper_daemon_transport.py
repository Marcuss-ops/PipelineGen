"""Transport-level tests for the resident Whisper daemon.

The unit tests in test_whisper_daemon.py cover handle_line/_bridge_reply only.
These tests boot the real Unix socket server (with the model call replaced) so
the NDJSON one-request-per-connection contract — and the request watchdog — are
exercised end to end without a GPU or a downloaded model.
"""

from __future__ import annotations

import json
import os
import socket
import tempfile
import threading
import time
import unittest

from scripts.services import whisper_daemon as daemon


class _ServerFixture:
    def __init__(self, transcribe):
        self.dir = tempfile.mkdtemp()
        self.path = os.path.join(self.dir, "whisper.sock")
        self._original = daemon.transcribe_request
        daemon.transcribe_request = transcribe
        self.server = daemon._Server(self.path, daemon._Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
        self.thread.start()

    def request(self, payload: dict, timeout: float = 5.0) -> dict:
        sock = socket.socket(socket.AF_UNIX)
        try:
            sock.settimeout(timeout)
            sock.connect(self.path)
            sock.sendall(json.dumps(payload).encode("utf-8") + b"\n")
            line = sock.makefile("rb").readline()
            if not line:
                raise AssertionError("daemon closed the connection without a reply")
            return json.loads(line)
        finally:
            sock.close()

    def close(self):
        daemon.transcribe_request = self._original
        self.server.shutdown()
        self.server.server_close()
        try:
            os.unlink(self.path)
        except OSError:
            pass


class WhisperDaemonTransportTest(unittest.TestCase):
    def test_unix_socket_round_trip(self):
        fixture = _ServerFixture(lambda path, language: {"text": "ok", "language": language or "it"})
        try:
            reply = fixture.request({"op": "transcribe", "path": "/tmp/clip.mp4", "language": "it"})
        finally:
            fixture.close()
        self.assertEqual(reply["text"], "ok")
        self.assertEqual(reply["language"], "it")

    def test_unsupported_op_is_a_typed_error(self):
        fixture = _ServerFixture(lambda path, language: {"text": "never"})
        try:
            reply = fixture.request({"op": "ping"})
        finally:
            fixture.close()
        self.assertIn("error", reply)
        self.assertIn("unsupported op", reply["error"])

    def test_request_watchdog_answers_without_waiting_for_inference(self):
        started = time.time()

        def slow(path, language):
            time.sleep(1.5)
            return {"text": "too late"}

        previous = os.environ.get("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT")
        os.environ["VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT"] = "0.2"
        fixture = _ServerFixture(slow)
        try:
            reply = fixture.request({"op": "transcribe", "path": "/tmp/slow.mp4"}, timeout=3.0)
        finally:
            fixture.close()
            if previous is None:
                os.environ.pop("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT", None)
            else:
                os.environ["VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT"] = previous

        elapsed = time.time() - started
        self.assertIn("error", reply)
        self.assertIn("timeout", reply["error"])
        self.assertLess(elapsed, 1.2, "the watchdog must answer before the inference finishes")

    def test_request_timeout_environment_is_parsed_safely(self):
        cases = {"0": 0.0, "12.5": 12.5, "-3": 0.0, "nonsense": 300.0}
        previous = os.environ.get("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT")
        try:
            for raw, want in cases.items():
                os.environ["VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT"] = raw
                self.assertEqual(daemon._request_timeout_seconds(), want, raw)
        finally:
            if previous is None:
                os.environ.pop("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT", None)
            else:
                os.environ["VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT"] = previous


if __name__ == "__main__":
    unittest.main()
