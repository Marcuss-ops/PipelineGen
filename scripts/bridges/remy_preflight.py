#!/usr/bin/env python3
"""Synthesize and verify a short Italian Remy sample before a long job.

The probe uses the same Edge endpoint, Remy voice, and root-locale bridge patch
as the production TTS bridge. It compares both automatic language detection
and an Italian-conditioned transcript against the exact source text. Audio is
temporary and is removed whether the check passes or fails.
"""

import argparse
import asyncio
import json
import os
import re
import sys
import tempfile
import unicodedata
from importlib.metadata import PackageNotFoundError, version
from pathlib import Path

BRIDGES = Path(__file__).resolve().parent
REPO = BRIDGES.parents[1]
sys.path.insert(0, str(BRIDGES))

from edge_tts_bridge.compat import apply_edge_tts_compat, set_request_language  # noqa: E402

apply_edge_tts_compat()

from edge_tts import Communicate  # noqa: E402
from faster_whisper import WhisperModel  # noqa: E402
from faster_whisper.audio import decode_audio  # noqa: E402

VOICE = "fr-FR-RemyMultilingualNeural"
DEFAULT_PAYLOAD = REPO / "ops/jobs/generated/albano-romina-20261207-6scenes-r3-remy30.8c6d34da8236.json"
DEFAULT_MAX_WER = 0.25


def tokens(value: str) -> list[str]:
    normalized = unicodedata.normalize("NFKC", value).lower()
    return re.findall(r"[\w’'-]+", normalized, flags=re.UNICODE)


def word_error_rate(reference: str, hypothesis: str) -> float:
    ref, hyp = tokens(reference), tokens(hypothesis)
    if not ref:
        return 1.0
    previous = list(range(len(hyp) + 1))
    for index, token in enumerate(ref, 1):
        current = [index] + [0] * len(hyp)
        for column, spoken in enumerate(hyp, 1):
            current[column] = min(
                current[column - 1] + 1,
                previous[column] + 1,
                previous[column - 1] + (token != spoken),
            )
        previous = current
    return round(previous[-1] / max(1, len(ref)), 3)


def find_cached_small_model() -> Path:
    hf_home = Path(os.environ.get("HF_HOME", Path.home() / "AI_MODELS/huggingface"))
    model_root = hf_home / "hub/models--Systran--faster-whisper-small/snapshots"
    if not model_root.is_dir():
        raise FileNotFoundError(f"cached faster-whisper small model not found under {model_root}")
    refs = model_root.parent / "refs/main"
    if refs.is_file():
        candidate = model_root / refs.read_text(encoding="utf-8").strip()
        if (candidate / "model.bin").is_file():
            return candidate
    candidates = sorted(path for path in model_root.iterdir() if (path / "model.bin").is_file())
    if not candidates:
        raise FileNotFoundError(f"no complete faster-whisper small snapshot under {model_root}")
    return candidates[-1]


def scene_text(payload_path: Path, scene_id: str, word_limit: int) -> str:
    payload = json.loads(payload_path.read_text(encoding="utf-8"))
    segments = payload["items"][0]["script_params"]["segments"]
    segment = next((item for item in segments if item.get("id") == scene_id), None)
    if segment is None:
        raise ValueError(f"scene {scene_id!r} not found in {payload_path}")
    return " ".join(segment["source_text"].split()[:word_limit])


async def synthesize(text: str, output_path: Path) -> None:
    communicate = Communicate(text, VOICE, rate="+0%")
    set_request_language(communicate, "it-IT")
    with output_path.open("wb") as audio_file:
        async for chunk in communicate.stream():
            if chunk["type"] == "audio":
                audio_file.write(chunk["data"])


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--payload", type=Path, default=DEFAULT_PAYLOAD)
    parser.add_argument("--scene", default="scene-1-incontro")
    parser.add_argument("--words", type=int, default=120)
    parser.add_argument("--max-wer", type=float, default=DEFAULT_MAX_WER)
    args = parser.parse_args()
    if not 80 <= args.words <= 180:
        parser.error("--words must be 80–180 so the probe is about 30–60 seconds")
    if not 0.0 <= args.max_wer <= 1.0:
        parser.error("--max-wer must be between 0 and 1")

    audio_path = None
    try:
        text = scene_text(args.payload, args.scene, args.words)
        model_path = find_cached_small_model()
        device = os.environ.get("VELOX_WHISPER_DEVICE", "cpu")
        compute_type = os.environ.get("VELOX_TTS_PREFLIGHT_COMPUTE_TYPE", "float16" if device == "cuda" else "int8")
        model = WhisperModel(str(model_path), device=device, compute_type=compute_type)
        with tempfile.NamedTemporaryFile(prefix="remy-preflight-", suffix=".mp3", delete=False) as audio_file:
            audio_path = Path(audio_file.name)
        asyncio.run(synthesize(text, audio_path))
        audio = decode_audio(str(audio_path), sampling_rate=16000)
        detected_language, probability, _ = model.detect_language(audio)
        auto_segments, _ = model.transcribe(audio, beam_size=3)
        forced_segments, _ = model.transcribe(audio, beam_size=3, language="it")
        auto_text = " ".join(item.text for item in auto_segments).strip()
        forced_text = " ".join(item.text for item in forced_segments).strip()
        auto_wer = word_error_rate(text, auto_text)
        forced_wer = word_error_rate(text, forced_text)
        # A French automatic label may reflect Remy's accent. Allow the
        # Italian-conditioned transcript to resolve that case, but only when
        # it closely matches the exact source text.
        passed = forced_wer <= args.max_wer
        try:
            edge_version = version("edge-tts")
        except PackageNotFoundError:
            edge_version = "unknown"
        print(json.dumps({
            "ok": passed,
            "voice": VOICE,
            "edge_tts_version": edge_version,
            "scene": args.scene,
            "words": len(tokens(text)),
            "audio_seconds": round(len(audio) / 16000, 1),
            "detected_language": detected_language,
            "automatic_language_matches": detected_language == "it",
            "language_probability": round(float(probability), 3),
            "automatic_transcript_wer": auto_wer,
            "forced_italian_transcript_wer": forced_wer,
            "max_wer": args.max_wer,
            "forced_italian_transcript": forced_text,
        }, ensure_ascii=False))
        return 0 if passed else 2
    except Exception as exc:
        print(json.dumps({"ok": False, "voice": VOICE, "error": str(exc)}, ensure_ascii=False))
        return 2
    finally:
        if audio_path is not None:
            audio_path.unlink(missing_ok=True)


if __name__ == "__main__":
    raise SystemExit(main())
