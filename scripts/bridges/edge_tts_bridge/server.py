"""Edge TTS persistent HTTP sidecar.

VO-DECOMPOSITION-2026-07-04 P0 #1: replaces the spawn-per-call
`exec.CommandContext("python3", "tts_edge.py", ...)` with a long-lived
async HTTP server (aiohttp). The Go side manages the subprocess lifecycle
and communicates via standard HTTP (POST /synthesize, GET /health,
POST /quit).

Protocol:
  POST /synthesize  {"text":"...", "lang":"en", "voice":"...", "out":"/path.mp3",
                    "boundary":"word"}
    → {"ok":true, "voice":"en-US-RogerNeural", "path":"/abs/path.mp3",
       "metadata_path":"/abs/path.mp3.metadata.jsonl", "boundary_count":187}
    → {"ok":false, "error":"Edge TTS error message"}

Timing capture: WordBoundary is requested EXPLICITLY (edge-tts defaults
synthetically to SentenceBoundary) and audio + word boundaries are
captured from the SAME stream in one synthesis pass. Audio is streamed
to <out>.part and boundaries are normalized once from Edge ticks (100ns)
to microseconds into <out>.metadata.jsonl.part; on success both partials
are atomically renamed, on any failure both are removed so no half-valid
artifact survives. metadata_path is empty when zero boundaries were
captured (callers decide required vs best-effort from their policy).

  GET /health  → 200 {"status":"ok"}
  POST /quit   → 200 {"status":"shutting_down"} (then exits)

Startup: pre-binds a TCP socket to port 0 (OS-assigned), prints the
assigned port on a single line to stdout (e.g. "PORT=12345"), then
starts the aiohttp server. The Go side reads that line to discover
the port. No private-attribute access — the port is known before
the server starts.

Graceful shutdown: POST /quit sets a shutdown event, which unblocks
the startup() coroutine and triggers runner.cleanup(). The Go side
sends quit, waits 5s, then sends SIGKILL if still alive.
"""

import argparse
import asyncio
import importlib.util
import json
import os
import queue
import socket
import sys
import subprocess
import tempfile
import threading
import time
from pathlib import Path

from aiohttp import web

from .compat import apply_edge_tts_compat, set_request_language

apply_edge_tts_compat()

from edge_tts import Communicate

from .boundaries import boundary_line, remove_partials
from .language_gate import (
    MAX_SYNTHESIS_ATTEMPTS,
    language_detection_matches,
    synthesis_attempt_rate,
    requires_language_validation,
)
from .request import SynthesizeRequest, SynthesizeRequestError, edge_boundary_mode
from .voice_resolver import VoiceResolutionError, resolve_voice

# Cross-locale voice validation runs one faster-whisper tiny pass per
# synthesis attempt. A single module-wide model guarded by one lock serialized
# EVERY concurrent TTS request behind the slowest CPU-bound ASR pass: on
# 2026-12-03 the Italian jobs held that lock for minutes at a time. The pool
# keeps the memory bound (models are ~int8 tiny) while allowing the configured
# number of detections to overlap. Values are clamped: one slot is the
# sequential rollback, eight is the ceiling a single sidecar should own.
_LANGUAGE_MODEL_POOL_SIZE = max(
    1, min(int(os.environ.get("VELOX_TTS_LANGUAGE_MODEL_POOL", "6") or 6), 8)
)
_LANGUAGE_MODEL_POOL: "queue.LifoQueue[object]" = queue.LifoQueue()
_LANGUAGE_MODEL_SLOTS = threading.BoundedSemaphore(_LANGUAGE_MODEL_POOL_SIZE)
_LANGUAGE_MODEL_CREATE_LOCK = threading.Lock()
_WHISPER_SITE_PACKAGES_READY = False


def _new_language_model():
    """Construct one faster-whisper tiny model without downloading weights."""
    from faster_whisper import WhisperModel

    return WhisperModel(
        "tiny",
        device="cpu",
        compute_type="int8",
        local_files_only=True,
    )


def _borrow_language_model():
    """Take a pooled model, or build one when the pool is still cold."""
    global _WHISPER_SITE_PACKAGES_READY
    if not _WHISPER_SITE_PACKAGES_READY:
        _WHISPER_SITE_PACKAGES_READY = True
        if importlib.util.find_spec("faster_whisper") is None:
            whisper_python = os.environ.get("VELOX_WHISPER_PYTHON", "").strip()
            if whisper_python:
                try:
                    completed = subprocess.run(
                        [
                            whisper_python,
                            "-c",
                            "import site; print(site.getsitepackages()[0])",
                        ],
                        check=True,
                        capture_output=True,
                        text=True,
                        timeout=10,
                    )
                    site_packages = completed.stdout.strip().splitlines()[-1]
                    if (Path(site_packages) / "faster_whisper").is_dir():
                        sys.path.insert(0, site_packages)
                except (OSError, subprocess.SubprocessError, IndexError):
                    pass
    try:
        return _LANGUAGE_MODEL_POOL.get_nowait()
    except queue.Empty:
        with _LANGUAGE_MODEL_CREATE_LOCK:
            return _new_language_model()


def _return_language_model(model) -> None:
    _LANGUAGE_MODEL_POOL.put(model)


# Language identification needs a phoneme distribution, not a transcript:
# ten seconds at Whisper's native rate is ample for a language label, while
# decoding a whole chunk was the CPU cost that starved the whole bridge.
_LANGUAGE_SAMPLE_RATE = 16000
_LANGUAGE_SAMPLE_MAX_SECONDS = 10.0


def _language_sample(audio_path: str):
    """Decode only the head of the clip into the ndarray the model expects.

    ``model.detect_language`` and ``model.transcribe`` both consume a decoded
    float32 array; passing the path string raised
    ``'str' object has no attribute 'dtype'``. Decoding here (and capping the
    length) keeps the gate memory-bounded and independent of clip duration.
    Returns None when the runtime cannot decode, so the caller can still fall
    back to a path-based transcribe on legacy installations.
    """
    try:
        from faster_whisper.audio import decode_audio  # pylint: disable=import-outside-toplevel

        samples = decode_audio(audio_path, sampling_rate=_LANGUAGE_SAMPLE_RATE)
    except Exception:  # pylint: disable=broad-except
        return None
    limit = int(_LANGUAGE_SAMPLE_RATE * _LANGUAGE_SAMPLE_MAX_SECONDS)
    if len(samples) > limit:
        samples = samples[:limit]
    return samples


def _detect_language_from_model(model, audio_path: str) -> dict:
    """Detect the language without decoding a transcript when the model can.

    faster-whisper >= 1.0 exposes ``detect_language``, which runs the encoder
    and the language head only. The previous ``transcribe`` call decoded the
    whole first segment autoregressively on CPU just to read its label; on the
    Ivy Bridge host that made the cross-locale gate the dominant TTS cost.

    Both fast paths consume a decoded ndarray, never the path string: passing a
    path is what produced ``'str' object has no attribute 'dtype'`` and forced
    the expensive transcript fallback on every single chunk (tickets 26/29).
    """
    sample = _language_sample(audio_path)
    detect = getattr(model, "detect_language", None)
    if callable(detect) and sample is not None:
        try:
            detected = detect(sample)
        except (AttributeError, TypeError, ValueError):
            # A runtime whose detect_language rejects ndarray input keeps
            # working through the bounded transcribe fallback below.
            detected = None
        if detected is not None:
            if isinstance(detected, (tuple, list)):
                language = detected[0] if detected else ""
                probability = detected[1] if len(detected) > 1 else 0.0
            else:
                language, probability = detected, 0.0
            return {
                "language": language,
                "probability": float(probability),
            }

    # Legacy path: transcribe the DECODED HEAD, never the whole file. A
    # legacy model that still refuses the array gets the path as a last
    # resort so the gate keeps working on every pinned runtime.
    if sample is not None:
        try:
            segments, info = model.transcribe(sample, beam_size=1)
        except (AttributeError, TypeError, ValueError):
            segments, info = model.transcribe(audio_path, beam_size=1)
    else:
        segments, info = model.transcribe(audio_path, beam_size=1)
    # Materialize the first segment so a legacy model performs detection.
    next(iter(segments), None)
    return {
        "language": info.language,
        "probability": float(info.language_probability),
    }


def _detect_audio_language(audio_path: str) -> dict:
    """Detect language with the local faster-whisper tiny model, without downloads.

    Concurrency is bounded by ``_LANGUAGE_MODEL_SLOTS`` (env
    ``VELOX_TTS_LANGUAGE_MODEL_POOL``, default 6), not by a single global
    lock. Each slot owns at most one model instance, so peak memory stays
    proportional to the slot count.
    """
    _LANGUAGE_MODEL_SLOTS.acquire()
    model = None
    try:
        model = _borrow_language_model()
        return _detect_language_from_model(model, audio_path)
    finally:
        if model is not None:
            _return_language_model(model)
        _LANGUAGE_MODEL_SLOTS.release()


async def handle_synthesize(request: web.Request) -> web.Response:
    """POST /synthesize — generate TTS audio via edge-tts.

    JSON-RPC body schema is enforced by SynthesizeRequest.from_dict;
    the 400 surfaces a structured `error` message.

    Timing capture (one synthesis pass): audio chunks are streamed to
    <out>.part while WordBoundary chunks are normalized once from Edge
    ticks to microseconds and appended to <out>.metadata.jsonl.part.
    Success atomically renames both; failure removes both partials so
    no half-valid artifact survives.
    """
    try:
        body = await request.json()
    except Exception:
        return web.json_response(
            {"ok": False, "error": "invalid JSON body"},
            status=400,
        )

    try:
        parsed = SynthesizeRequest.from_dict(body)
    except SynthesizeRequestError as exc:
        # Response shape stays byte-equivalent with the pre-fix 400
        # surface: only `ok` + `error` keys (no `code` fields).
        return web.json_response(
            {"ok": False, "error": exc.message},
            status=400,
        )

    resolve_started = time.monotonic()
    allow_fallback = parsed.allow_voice_fallback if hasattr(parsed, 'allow_voice_fallback') else False
    try:
        voice = await resolve_voice(parsed.lang, parsed.voice or None, allow_fallback=allow_fallback)
    except VoiceResolutionError as exc:
        return web.json_response(
            {"ok": False, "error": str(exc)},
            status=400,
        )
    voice_resolve_ms = round((time.monotonic() - resolve_started) * 1000)

    out_dir = os.path.dirname(os.path.abspath(parsed.out))
    if out_dir:
        os.makedirs(out_dir, exist_ok=True)

    out_path = os.path.abspath(parsed.out)
    meta_path = out_path + ".metadata.jsonl"

    verify_language = requires_language_validation(parsed.lang, voice)
    max_attempts = MAX_SYNTHESIS_ATTEMPTS if verify_language else 1
    boundary_count = 0
    attempts = 0
    last_detected_language = "unknown"
    last_probability = 0.0
    stream_ms = 0
    language_validation_ms = 0
    for attempts in range(1, max_attempts + 1):
        # A multilingual voice that drifts to its primary locale produces the
        # same wrong audio across repeated rate variants (Remy: twelve French
        # takes of Italian text on 2026-12-06). Vary prosody once on retry,
        # then fail closed instead of replaying the same mismatch all day.
        attempt_rate = synthesis_attempt_rate(parsed.rate, attempts)
        audio_fd, audio_attempt = tempfile.mkstemp(
            prefix=f".{os.path.basename(out_path)}.attempt-",
            suffix=".mp3",
            dir=out_dir,
        )
        os.close(audio_fd)
        meta_attempt = audio_attempt + ".metadata.jsonl.part"
        boundary_count = 0
        attempt_started = time.monotonic()
        try:
            communicate = Communicate(
                parsed.text, voice, boundary=edge_boundary_mode(parsed.boundary),
                **({"rate": attempt_rate} if attempt_rate else {}),
                **({"pitch": parsed.pitch} if parsed.pitch else {}))
            set_request_language(communicate, parsed.lang)
            with open(audio_attempt, "wb") as audio_fh, \
                    open(meta_attempt, "w", encoding="utf-8") as meta_fh:
                async for chunk in communicate.stream():
                    if chunk["type"] == "audio":
                        audio_fh.write(chunk["data"])
                    elif chunk["type"] == "WordBoundary":
                        meta_fh.write(boundary_line(chunk))
                        meta_fh.write("\n")
                        boundary_count += 1
        except Exception as exc:  # pylint: disable=broad-except
            remove_partials(audio_attempt, meta_attempt)
            return web.json_response({
                "ok": False,
                "error": str(exc),
            })
        stream_ms += round((time.monotonic() - attempt_started) * 1000)

        if not os.path.exists(audio_attempt) or os.path.getsize(audio_attempt) == 0:
            remove_partials(audio_attempt, meta_attempt)
            return web.json_response({
                "ok": False,
                "error": "generated file is empty or missing",
            })

        if not verify_language:
            break

        validation_started = time.monotonic()
        try:
            detection = await asyncio.to_thread(_detect_audio_language, audio_attempt)
        except Exception as exc:  # pylint: disable=broad-except
            remove_partials(audio_attempt, meta_attempt)
            return web.json_response({
                "ok": False,
                "error": f"voice language verification unavailable: {exc}",
            }, status=503)
        language_validation_ms += round((time.monotonic() - validation_started) * 1000)
        matches, detected, probability = language_detection_matches(parsed.lang, detection)
        last_detected_language = detected or "unknown"
        last_probability = probability
        if matches:
            break
        remove_partials(audio_attempt, meta_attempt)
    else:
        remove_partials(audio_attempt, meta_attempt)
        return web.json_response({
            "ok": False,
            "error": (
                f"voice language mismatch after {max_attempts} synthesis attempts: "
                f"expected {parsed.lang}, detected {last_detected_language} "
                f"({last_probability:.2f})"
            ),
        }, status=422)

    os.replace(audio_attempt, out_path)
    if boundary_count > 0 and os.path.exists(meta_attempt):
        os.replace(meta_attempt, meta_path)
    else:
        # Zero boundaries: drop the empty/stale metadata file so callers
        # can distinguish "timing unavailable" from "timing captured".
        remove_partials(meta_attempt, meta_path)

    return web.json_response({
        "ok": True,
        "voice": voice,
        "path": out_path,
        "metadata_path": meta_path if boundary_count > 0 else "",
        "boundary_count": boundary_count,
        "voice_resolve_ms": voice_resolve_ms,
        "stream_ms": stream_ms,
        "synthesis_attempts": attempts,
        "language_verified": verify_language,
        "language_validation_ms": language_validation_ms,
        # The language the detector actually heard. Without this the job
        # result can only repeat the requested language, which is exactly how
        # six videos were published as `it` while the audio was French.
        "detected_language": last_detected_language,
        "detected_language_probability": last_probability,
    })


async def handle_health(_request: web.Request) -> web.Response:
    """GET /health — liveness probe."""
    return web.json_response({"status": "ok"})


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Edge TTS persistent HTTP server")
    parser.add_argument(
        "--host", default="127.0.0.1",
        help="Bind host (default: 127.0.0.1)")
    parser.add_argument(
        "--port", type=int, default=0,
        help="Bind port (default: 0 = OS-assigned)")
    args = parser.parse_args()

    # Pre-bind a TCP socket to discover the port before starting aiohttp.
    # We use web.SockSite below to pass the pre-bound socket directly to
    # aiohttp 3.14+, preventing the EADDRINUSE-on-TIME_WAIT trap that
    # internal socket.close + immediate rebind can hit on rapid restarts.
    # SO_REUSEADDR=1 lets the kernel reclaim the port while the previous
    # TCP connection is in TIME_WAIT — preserves the original behavior
    # (godlike/07 minimum-blast-radius: same intent as the pre-fix code,
    # different aiohttp 3.14 API path).
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    try:
        sock.bind((args.host, args.port))
    except OSError as exc:
        print(f"FATAL: bind failed on {args.host}:{args.port}: {exc}",
              flush=True)
        raise SystemExit(1)
    actual_port = sock.getsockname()[1]

    # Print port to stdout — the Go side reads this line.
    print(f"PORT={actual_port}", flush=True)

    # Shutdown event — set by POST /quit.
    shutdown_event = asyncio.Event()

    app = web.Application()
    app.router.add_post("/synthesize", handle_synthesize)
    app.router.add_get("/health", handle_health)

    async def handle_quit(_request: web.Request) -> web.Response:
        """POST /quit — graceful shutdown."""
        shutdown_event.set()
        return web.json_response({"status": "shutting_down"})

    app.router.add_post("/quit", handle_quit)

    runner = web.AppRunner(app)

    async def startup():
        await runner.setup()
        # aiohttp 3.14+ removed `sock=` from web.TCPSite; the canonical
        # API to wrap a pre-bound socket is web.SockSite (stable since
        # aiohttp 3.x). Keeps the pre-bind free of TOCTOU (the kernel
        # still owns the bound fd when SockSite.start() engages).
        site = web.SockSite(runner, sock)
        await site.start()

        print("SERVER_READY", flush=True)

        # Block until shutdown is requested.
        await shutdown_event.wait()

        # Graceful cleanup.
        await runner.cleanup()

    try:
        asyncio.run(startup())
    except KeyboardInterrupt:
        pass
    return 0


if __name__ == "__main__":
    # godlike/07 NO-FAKE-AVAILABILITY: propagate main()'s return code (or
    # any SystemExit raised inside) so CI gates + the --fail-on-unreachable
    # probe at commit 1b553274 can detect bind/boot failures via exit code.
    sys.exit(main())
