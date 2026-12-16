#!/usr/bin/env python3
"""Resident Whisper ASR daemon.

The Go adapter (`internal/platform/youtube/whisper_transcriber.go`) prefers a
resident process over the per-clip Python bridge because the bridge cold-loads
the CTranslate2 model on every invocation. This daemon keeps ONE model resident
and serves transcripts over a Unix socket.

Protocol (one request per connection, newline-delimited JSON):

    -> {"op": "transcribe", "path": "/abs/clip.mp4", "language": "en"}
    <- {"text": "...", "language": "en", "detected_language": "en",
        "language_forced": false, "confidence": 0.91,
        "language_probability": 0.91, "duration_ms": 60000, "cues": [...]}

The reply is byte-for-byte the same shape the subprocess bridge prints, so the
Go side has one parser for both transports. An error is reported as
`{"error": "..."}`; the Go adapter treats that as a typed transcription failure
and does NOT retry it through the cold bridge.

Environment:
    VELOX_WHISPER_DAEMON_SOCKET   socket path (default /run/velox-whisper/whisper.sock)
    VELOX_WHISPER_MODEL          model override (default: canonical registry model)
    VELOX_WHISPER_DEVICE         cuda|cpu|auto (default auto)
    VELOX_WHISPER_DAEMON_PARALLEL max in-flight transcriptions (default 1)
    VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT  per-request watchdog in seconds
                                  (default 300; 0 disables). The timer cannot
                                  interrupt CTranslate2, but it answers the
                                  client and frees the connection instead of
                                  letting every later request queue behind a
                                  stuck inference.
    VELOX_WHISPER_IDLE_UNLOAD_SECONDS  seconds without transcriptions before
                                  the resident model is unloaded from VRAM
                                  (default 120; 0 disables). The next request
                                  reloads the model transparently.
    VELOX_WHISPER_VAD_FILTER     0 disables VAD (default on)
"""

from __future__ import annotations

import gc
import json
import os
import signal
import socketserver
import sys
import threading
import time
import traceback
from pathlib import Path
from typing import Any, Callable, Optional

# The repository root, so `scripts.tools...` imports work when systemd starts
# this file directly (WorkingDirectory is the refactored/ tree).
_ROOT = Path(__file__).resolve().parents[2]
if str(_ROOT) not in sys.path:
    sys.path.insert(0, str(_ROOT))

DEFAULT_SOCKET = "/run/velox-whisper/whisper.sock"
_MAX_REQUEST_BYTES = 1 << 20
_VIDEO_EXTENSIONS = {".mp4", ".avi", ".mov", ".mkv", ".webm"}

# Runtime module (transcribe_detect_lang) is imported lazily: unit tests must be
# able to import this file without a CUDA host or a faster-whisper install.
_runtime: Any = None
_runtime_lock = threading.Lock()
_model_name = ""
_inference_slots = threading.BoundedSemaphore(1)
_runtime_ready = False
_active_requests = 0
_activity_lock = threading.Lock()
_last_activity = time.time()
_idle_stop = threading.Event()


def _log(message: str) -> None:
    print(f"[whisper-daemon] {message}", file=sys.stderr, flush=True)


def _load_runtime() -> Any:
    """Import the transcription helper once, after preparing the CUDA loader.

    `prepare_cuda_runtime()` may re-exec the process to put the CUDA 12
    libraries on LD_LIBRARY_PATH. It must run before faster-whisper is
    imported, otherwise CTranslate2 cannot find cuBLAS/cuDNN.
    """
    global _runtime, _runtime_ready
    if _runtime is not None:
        return _runtime
    with _runtime_lock:
        if _runtime is not None:
            return _runtime
        from scripts.tools.whisper_runtime import prepare_cuda_runtime

        prepare_cuda_runtime()
        from scripts.tools import transcribe_detect_lang as runtime

        _runtime = runtime
        _runtime_ready = True
        return _runtime


def _resolve_model_name(runtime: Any) -> str:
    override = os.environ.get("VELOX_WHISPER_MODEL", "").strip()
    return override or runtime.WHISPER_MODEL_NAME


def warm_model() -> str:
    """Load the model once and keep it resident. Returns the model name."""
    global _model_name
    runtime = _load_runtime()
    name = _resolve_model_name(runtime)
    started = time.time()
    runtime._get_model(name)  # cached in the helper's process-wide _MODEL_CACHE
    _model_name = name
    _log(f"model {name!r} resident in {time.time() - started:.1f}s")
    return name


def _idle_timeout_seconds() -> float:
    """Resolve the idle-unload timeout from the environment (0 disables)."""
    raw = os.environ.get("VELOX_WHISPER_IDLE_UNLOAD_SECONDS", "120").strip()
    try:
        return max(0.0, float(raw))
    except ValueError:
        return 120.0


def _touch_activity() -> None:
    global _last_activity
    with _activity_lock:
        _last_activity = time.time()


def unload_model() -> bool:
    """Drop the resident model and its CUDA memory; next request reloads it.

    The caller must guarantee no inference is in flight. Keeping this separate
    from warm_model() makes the return-to-idle path testable without a GPU.
    """
    runtime = _runtime
    if runtime is None:
        return False
    cache = getattr(runtime, "_MODEL_CACHE", None)
    if not cache:
        return False
    cache.clear()
    gc.collect()
    try:
        import torch  # type: ignore[import-not-found]

        if torch.cuda.is_available():
            torch.cuda.empty_cache()
    except Exception:  # noqa: BLE001 - optional cleanup only
        pass
    _log(f"idle for {_idle_timeout_seconds():.0f}s: model {_model_name!r} unloaded from VRAM")
    return True


def maybe_idle_unload() -> bool:
    """Unload the model when the daemon has been idle past the timeout."""
    timeout = _idle_timeout_seconds()
    if timeout <= 0:
        return False
    with _activity_lock:
        if _active_requests > 0:
            return False
        idle_for = time.time() - _last_activity
    if idle_for < timeout:
        return False
    return unload_model()


def _idle_reaper(interval: float = 5.0) -> None:
    while not _idle_stop.is_set():
        _idle_stop.wait(interval)
        if _idle_stop.is_set():
            break
        try:
            maybe_idle_unload()
        except Exception as exc:  # noqa: BLE001 - reaper must never die
            _log(f"idle-unload failed: {exc}")


def _empty_reply() -> dict[str, Any]:
    """The bridge's answer for a media file with no audio stream."""
    return {
        "text": "",
        "language": "und",
        "detected_language": "und",
        "language_forced": False,
        "confidence": 0.0,
        "language_probability": 0.0,
        "duration_ms": 0,
        "cues": [],
    }


def _bridge_reply(payload: dict[str, Any], language: str) -> dict[str, Any]:
    """Project the helper payload onto the bridge's transport shape.

    `language` is the language the text was decoded as; `detected_language` is
    the unforced detection. A forced decode echoes the requested tag, so the two
    facts must stay separate (the Go side records provenance from the second).
    """
    cues = []
    for cue in payload.get("cues") or []:
        try:
            start_ms = int(cue.get("start_ms", 0))
            end_ms = int(cue.get("end_ms", 0))
            text = str(cue.get("text", "")).strip()
        except (TypeError, ValueError):
            continue
        if text and end_ms > start_ms:
            cues.append({"start_ms": start_ms, "end_ms": end_ms, "text": text})

    transcript = payload.get("transcript_full") or payload.get("text") or ""
    used_language = str(payload.get("language") or "und")
    detected = str(payload.get("detected_language") or used_language)
    duration_seconds = float(payload.get("duration_seconds") or 0.0)
    probability = float(payload.get("probability") or 0.0)
    language_probability = float(payload.get("language_probability") or probability)
    return {
        "text": transcript,
        "language": used_language,
        "detected_language": detected,
        "language_forced": bool(payload.get("language_forced", bool(language))),
        "confidence": probability,
        "language_probability": language_probability,
        "duration_ms": int(round(duration_seconds * 1000)),
        "cues": cues,
    }


def transcribe_request(path: str, language: str) -> dict[str, Any]:
    """Transcribe one file with the resident model.

    Video inputs are decoded to a temporary 16 kHz mono WAV first: that is the
    exact path the cold bridge uses, so a daemon hit and a bridge fallback
    produce the same transcript for the same input.
    """
    runtime = _load_runtime()
    if not path or not os.path.isfile(path):
        return {"error": f"file not found: {path}"}

    global _active_requests
    with _activity_lock:
        _active_requests += 1
    _touch_activity()
    audio_path = path
    cleanup_path: Optional[str] = None
    try:
        if Path(path).suffix.lower() in _VIDEO_EXTENSIONS:
            if not runtime.has_audio_stream(path):
                return _empty_reply()
            audio_path = runtime.extract_audio(path)
            cleanup_path = audio_path

        with _inference_slots:
            payload = runtime.transcribe(audio_path, _model_name, language or None)
        if not isinstance(payload, dict):
            return {"error": "whisper helper returned a non-object payload"}
        if payload.get("error"):
            return {"error": str(payload["error"])}
        return _bridge_reply(payload, language)
    except Exception as exc:  # noqa: BLE001 - every failure must become a reply
        _log(f"transcription failed for {path}: {exc}\n{traceback.format_exc()}")
        return {"error": f"{type(exc).__name__}: {exc}"}
    finally:
        with _activity_lock:
            _active_requests = max(0, _active_requests - 1)
        _touch_activity()
        if cleanup_path:
            try:
                os.unlink(cleanup_path)
            except OSError:
                pass


def _request_timeout_seconds() -> float:
    """Resolve the per-request watchdog from the environment.

    Read on every request (not at import) so a test or an operator restart can
    change it without reloading the module. An unparseable value keeps the
    historical 300 s budget instead of disabling the guard silently.
    """
    raw = os.environ.get("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT", "300").strip()
    try:
        return max(0.0, float(raw))
    except ValueError:
        return 300.0


def handle_line(
    line: bytes | str,
    transcribe: Optional[Callable[[str, str], dict[str, Any]]] = None,
) -> dict[str, Any]:
    """Parse one NDJSON request and return the reply object.

    Pure apart from the injected `transcribe` callable, so the wire contract is
    testable without a model or a GPU. The callable is resolved at CALL time
    (not as a def-time default) so tests can replace
    `whisper_daemon.transcribe_request` and exercise the real socket server.
    """
    if transcribe is None:
        transcribe = transcribe_request
    if isinstance(line, bytes):
        try:
            line = line.decode("utf-8")
        except UnicodeDecodeError:
            return {"error": "request is not valid UTF-8"}
    raw = line.strip()
    if not raw:
        return {"error": "empty request"}
    try:
        request = json.loads(raw)
    except json.JSONDecodeError as exc:
        return {"error": f"invalid JSON: {exc}"}
    if not isinstance(request, dict):
        return {"error": "request must be a JSON object"}
    if request.get("op") != "transcribe":
        return {"error": f"unsupported op: {request.get('op')!r}"}
    path = request.get("path")
    if not isinstance(path, str) or not path.strip():
        return {"error": "path is required"}
    language = request.get("language") or ""
    if not isinstance(language, str):
        return {"error": "language must be a string"}
    language = language.strip().lower()
    if language and (len(language) > 16 or not all(c.isalpha() or c == "-" for c in language)):
        return {"error": f"invalid language: {language!r}"}
    return transcribe(path.strip(), language)


def _request_path(line: bytes | str) -> str:
    """Best-effort path for the completion log (never raises)."""
    try:
        raw = line.decode("utf-8") if isinstance(line, bytes) else line
        payload = json.loads(raw)
        if isinstance(payload, dict):
            path = payload.get("path")
            if isinstance(path, str) and path.strip():
                return path.strip()
    except (UnicodeDecodeError, json.JSONDecodeError):
        pass
    return "?"


class _Handler(socketserver.StreamRequestHandler):
    def _expire(self, timeout: float, finished: threading.Event, expired: threading.Event) -> None:
        """Answer the client when an inference outlives the request budget.

        The inference thread cannot be interrupted, but holding the connection
        (and every queued client behind it) is worse: emit a typed error and
        let the caller fail fast. `finished` is re-checked under no lock on
        purpose — a late timer that loses the race with a completed inference
        must do nothing.
        """
        if finished.is_set():
            return
        expired.set()
        try:
            self.wfile.write(
                json.dumps({"error": f"timeout after {timeout:.0f}s"}).encode("utf-8") + b"\n"
            )
            self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError, ValueError):
            return

    def handle(self) -> None:
        line = self.rfile.readline(_MAX_REQUEST_BYTES)
        if not line:
            return
        request_path = _request_path(line)
        started = time.time()
        timeout = _request_timeout_seconds()
        finished = threading.Event()
        expired = threading.Event()
        timer: Optional[threading.Timer] = None
        if timeout > 0:
            timer = threading.Timer(timeout, self._expire, args=(timeout, finished, expired))
            timer.daemon = True
            timer.start()
        try:
            reply = handle_line(line)
        finally:
            finished.set()
            if timer is not None:
                timer.cancel()
        if expired.is_set():
            # The client already received the watchdog reply; appending a
            # second JSON line to a stream it stopped reading would corrupt
            # the one-request/one-reply contract.
            return
        encoded = json.dumps(reply, ensure_ascii=False).encode("utf-8") + b"\n"
        try:
            self.wfile.write(encoded)
            self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError):
            return
        if "error" not in reply:
            _log(f"transcribed {request_path} in {time.time() - started:.2f}s")


class _Server(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True
    allow_reuse_address = True
    request_queue_size = 64


def _configure_slots() -> None:
    global _inference_slots
    raw = os.environ.get("VELOX_WHISPER_DAEMON_PARALLEL", "1").strip()
    try:
        slots = max(1, min(32, int(raw)))
    except ValueError:
        slots = 1
    _inference_slots = threading.BoundedSemaphore(slots)


def serve(socket_path: str) -> None:
    parent = os.path.dirname(socket_path)
    if parent:
        os.makedirs(parent, exist_ok=True)
    try:
        os.unlink(socket_path)
    except FileNotFoundError:
        pass

    _configure_slots()
    warm_model()
    _touch_activity()
    if _idle_timeout_seconds() > 0:
        threading.Thread(
            target=_idle_reaper,
            name="whisper-idle-reaper",
            daemon=True,
        ).start()

    server = _Server(socket_path, _Handler)
    os.chmod(socket_path, 0o660)

    def _stop(signum: int, _frame: Any) -> None:
        _log(f"signal {signum}: shutting down")
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, _stop)
    signal.signal(signal.SIGINT, _stop)

    _log(f"listening on {socket_path}")
    try:
        server.serve_forever(poll_interval=0.5)
    finally:
        _idle_stop.set()
        server.server_close()
        try:
            os.unlink(socket_path)
        except OSError:
            pass


def main() -> int:
    socket_path = os.environ.get("VELOX_WHISPER_DAEMON_SOCKET", DEFAULT_SOCKET).strip()
    if not socket_path:
        _log("VELOX_WHISPER_DAEMON_SOCKET is empty")
        return 2
    serve(socket_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
