#!/usr/bin/env python3
"""Canonical transcript acquisition client for clip batches (tickets 03, 09).

- Prefers the ORIGINAL track (`is_original: true`, no forced ?language=it
  first); translations are only a labelled fallback (`--allow-translated`).
- Retries transient HTTP/network errors with exponential backoff and exposes
  structured failures (`error_class`, `attempts`, `http_status`, `retryable`)
  in `transcripts-index.json`.
- Optional `--fallback-audio`: downloads the audio and asks the resident
  Whisper daemon (NDJSON over unix socket) for timed cues.
- `--retry-failed`: retries only records `ok:false` from the index.
- Exit code 0 only when every target video is ok or explicitly skipped.

Usage (inside scripts/with-velox-auth):
  python3 ops/tools/clips_fetch_transcripts.py --job-dir ops/jobs/<job> \
      [--fallback-audio] [--retry-failed] [--allow-translated]
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

BAD_LANGS = {"aa", "aa-it", "ceb", "haw", "hmn"}


def normalize_lang(value: str) -> str:
    return str(value or "").strip().lower().replace("_", "-")


def language_matches(expected: str, actual: str) -> bool:
    """Compatible BCP-47 match: it matches it, it-IT, it-CH; it-IT != fr.

    A bare language matches any regional variant; two different regions are
    not compatible (it-IT vs it-CH stays false).
    """
    exp = normalize_lang(expected)
    act = normalize_lang(actual)
    if not exp or not act:
        return False
    if exp == act:
        return True
    eb, _, er = exp.partition("-")
    ab, _, ar = act.partition("-")
    if eb != ab:
        return False
    if not er or not ar:
        return True
    return er == ar


def compatible_with_expected(doc: dict, expected_language: str) -> bool:
    if not expected_language:
        return True
    lang = doc.get("language") or doc.get("source_language") or ""
    return language_matches(expected_language, lang)
DEFAULT_RETRY_DELAYS = (1.0, 3.0)
DEFAULT_SOCKET = "/run/velox-whisper/whisper.sock"


class TranscriptError(Exception):
    pass


def video_id(url: str) -> str:
    m = re.search(r"v=([A-Za-z0-9_-]{6,})", url)
    return m.group(1) if m else url.rstrip("/").rsplit("/", 1)[-1]


def classify_failure(status, body, raw_error: str = "") -> tuple[str, bool]:
    body = body or {}
    if body.get("error_class"):
        return str(body["error_class"]), bool(body.get("retryable", True))
    reason = str(body.get("reason") or "")
    detail = (raw_error or body.get("error") or "").lower()
    if reason == "auth_required" or "sign in to confirm" in detail or "not a bot" in detail:
        return "YTDLP_BOT_CHECK", False
    if status == 404:
        return "SUBTITLES_UNAVAILABLE", False
    if status == 400:
        return "BAD_REQUEST", False
    if status in (408, 429, 500, 502, 503, 504):
        if "timeout" in detail or "deadline" in detail:
            return "YTDLP_TIMEOUT", True
        return "YTDLP_BAD_RESPONSE", True
    if status is None:
        if "timeout" in detail:
            return "NETWORK_TIMEOUT", True
        return "NETWORK_ERROR", True
    return "TRANSCRIPT_INTERNAL", True


def usable(d: dict, require_original: bool = True,
           min_cues: int = 8, min_text: int = 400,
           expected_language: str = "") -> bool:
    if not d or not d.get("ok"):
        return False
    lang = str(d.get("language") or "").lower()
    if lang in BAD_LANGS:
        return False
    if not compatible_with_expected(d, expected_language):
        return False
    if require_original:
        source = str(d.get("source_language") or "").lower()
        is_orig = d.get("is_original")
        if is_orig is False:
            return False
        if is_orig is None and source and lang and lang != source:
            return False
        # A legacy/unknown-provenance subtitle is not a verified original when
        # an explicit expected language is required and its own flag is absent.
        if expected_language and d.get("source_type") == "youtube_subtitle" \
                and is_orig is None:
            return False
    cues = d.get("cues") or []
    return len(cues) >= min_cues and len(d.get("text") or "") >= min_text


def is_translation(d: dict) -> bool:
    if not d:
        return False
    if d.get("is_original") is False:
        return True
    source = str(d.get("source_language") or "").lower()
    lang = str(d.get("language") or "").lower()
    return bool(source and lang and source != lang)


def enrich_transcript(doc: dict, *, translated: bool = False,
                      translated_from: str = "", translated_to: str = "") -> dict:
    out = dict(doc)
    out["is_original"] = not translated and doc.get("is_original") is not False
    out["translated"] = bool(translated)
    if translated:
        out["translated_from"] = translated_from or doc.get("source_language") or ""
        out["translated_to"] = translated_to or doc.get("language") or ""
    else:
        out.pop("translated_from", None)
        out.pop("translated_to", None)
    out.setdefault("source_language", out.get("language") or "")
    return out


class TranscriptClient:
    """HTTP client with retry for `GET /api/clips/transcript`."""

    def __init__(self, base: str, token: str, timeout: int = 600,
                 retry_delays=DEFAULT_RETRY_DELAYS, sleep=time.sleep):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout
        self.retry_delays = tuple(retry_delays)
        self.sleep = sleep

    def build_url(self, url: str, language, prefer_original: bool = True) -> str:
        params = {"url": url}
        if language:
            params["language"] = language
        if prefer_original:
            params["prefer_original"] = "1"
        return f"{self.base}/api/clips/transcript?{urllib.parse.urlencode(params)}"

    def _request_raw(self, url: str):
        """Return (status_or_None, body_dict_or_None, raw_error)."""
        req = urllib.request.Request(url, headers={"X-Velox-Admin-Token": self.token})
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as r:
                return r.status, json.loads(r.read().decode()), ""
        except urllib.error.HTTPError as exc:
            raw = exc.read().decode(errors="replace")
            try:
                body = json.loads(raw)
            except Exception:
                body = None
            return exc.code, body, raw[:500]
        except Exception as exc:  # noqa: BLE001 - network/timeout
            return None, None, f"{type(exc).__name__}: {exc}"

    def fetch(self, url: str, language=None, *, prefer_original: bool = True) -> dict:
        api_url = self.build_url(url, language, prefer_original)
        attempts = 0
        last = {}
        max_attempts = len(self.retry_delays) + 1
        for i in range(max_attempts):
            attempts += 1
            status, body, raw = self._request_raw(api_url)
            if status is not None and 200 <= status < 300 and isinstance(body, dict):
                body = dict(body)
                body["_http_status"] = status
                body["_attempts"] = attempts
                return body
            error_class, retryable = classify_failure(status, body, raw)
            last = {
                "ok": False,
                "video_id": video_id(url),
                "error_class": error_class,
                "http_status": status,
                "attempts": attempts,
                "retryable": retryable,
                "detail": str((body or {}).get("error") or raw or "")[:500],
                "language": (body or {}).get("language") if isinstance(body, dict) else None,
            }
            if not retryable or i == len(self.retry_delays):
                break
            delay = self.retry_delays[i]
            if delay:
                self.sleep(delay)
        last["attempts"] = attempts
        return last


def whisper_daemon_transcribe(audio_path: str, language: str = "",
                              socket_path: str | None = None,
                              timeout: float = 900) -> dict:
    sock_path = socket_path or os.environ.get("VELOX_WHISPER_DAEMON_SOCKET", DEFAULT_SOCKET)
    request = json.dumps({"op": "transcribe", "path": str(audio_path),
                          "language": language or ""}) + "\n"
    try:
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as s:
            s.settimeout(timeout)
            s.connect(sock_path)
            s.sendall(request.encode())
            chunks = []
            while True:
                chunk = s.recv(65536)
                if not chunk:
                    break
                chunks.append(chunk)
                if b"\n" in chunk:
                    break
    except Exception as exc:  # noqa: BLE001
        raise TranscriptError(f"whisper daemon: {type(exc).__name__}: {exc}") from exc
    raw = b"".join(chunks).decode(errors="replace").strip()
    if not raw:
        raise TranscriptError("whisper daemon: risposta vuota")
    try:
        data = json.loads(raw.splitlines()[0])
    except Exception as exc:  # noqa: BLE001
        raise TranscriptError(f"whisper daemon: risposta non JSON: {raw[:200]}") from exc
    if data.get("error"):
        raise TranscriptError(f"whisper daemon: {data['error']}")
    return data


def download_audio(url: str, vid: str, work_dir: pathlib.Path,
                   yt_dlp: str = "yt-dlp",
                   runner=None, timeout: int = 300) -> pathlib.Path:
    work_dir.mkdir(parents=True, exist_ok=True)
    out_tpl = str(work_dir / f"{vid}.%(ext)s")
    cmd = [yt_dlp, "--no-warnings", "-f", "bestaudio/best", "-o", out_tpl, url]
    if runner is None:
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout)
        if proc.returncode != 0:
            raise TranscriptError(
                f"yt-dlp audio fallito: {(proc.stderr or proc.stdout).strip()[-300:]}"
            )
    else:
        runner(cmd, timeout=timeout, retries=1)
    files = sorted(p for p in work_dir.iterdir()
                   if p.is_file() and p.name.startswith(f"{vid}."))
    if not files:
        raise TranscriptError(f"yt-dlp audio: nessun file per {vid}")
    return files[0]


def whisper_transcript(url: str, vid: str, language: str = "",
                       work_dir: pathlib.Path | None = None,
                       *, yt_dlp: str = "yt-dlp", runner=None,
                       socket_path: str | None = None,
                       daemon=whisper_daemon_transcribe) -> dict:
    """Download audio and transcribe it with the resident Whisper daemon."""
    import tempfile
    tmp_ctx = None
    if work_dir is None:
        tmp_ctx = tempfile.TemporaryDirectory(prefix="velox-asr-")
        work_dir = pathlib.Path(tmp_ctx.name)
    try:
        audio = download_audio(url, vid, pathlib.Path(work_dir), yt_dlp=yt_dlp, runner=runner)
        reply = daemon(str(audio), language=language, socket_path=socket_path)
        cues = reply.get("cues") or []
        text = reply.get("text") or ""
        detected = reply.get("detected_language") or reply.get("language") or language or "und"
        if not cues or not text.strip():
            raise TranscriptError("whisper: trascrizione vuota")
        return {
            "ok": True,
            "video_id": vid,
            "language": detected,
            "source_language": detected,
            "source_type": "whisper_asr",
            "is_original": True,
            "translated": False,
            "provider": "whisper-daemon",
            "text": text,
            "cues": cues,
        }
    finally:
        if tmp_ctx is not None:
            tmp_ctx.cleanup()


def _save_transcript(path: pathlib.Path, doc: dict):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(doc, ensure_ascii=False))


def _transcript_doc_acceptable(doc: dict, *, expected_language: str,
                               allow_translated: bool) -> bool:
    if not usable(doc, require_original=False, expected_language=expected_language):
        return False
    if is_translation(doc) or doc.get("is_original") is False:
        return bool(allow_translated)
    if expected_language and doc.get("is_original") is not True:
        # explicit language requires verified original provenance
        return False
    return True


def _quarantine_incompatible(path: pathlib.Path, doc: dict, expected_language: str):
    try:
        target = path.with_suffix(".incompatible.json")
        target.write_text(json.dumps({
            "expected_language": expected_language,
            "reason": "incompatible_cache",
            "recorded_language": doc.get("language"),
            "recorded_is_original": doc.get("is_original"),
            "original_file": path.name,
            "cached_doc": doc,
        }, ensure_ascii=False))
        path.unlink()
    except Exception:
        pass


def _record(group: str, url: str, title: str, vid: str, doc: dict, *,
            requested_language: str = "", attempts: int = 0, cached: bool = False,
            fallback_reason: str = "", fallback: str = "") -> dict:
    rec = {
        "group": group, "url": url, "title": title, "video_id": vid,
        "ok": True,
        "language": doc.get("language"),
        "source_language": doc.get("source_language", doc.get("language")),
        "source_type": doc.get("source_type"),
        "provenance": doc.get("provenance") or doc.get("source_type"),
        "is_original": doc.get("is_original") is not False
        and not bool(doc.get("translated", False)),
        "translated": bool(doc.get("translated", False)),
        "provider": doc.get("provider"),
        "cues": len(doc.get("cues") or []),
        "requested_language": requested_language or None,
        "cached": cached,
    }
    if attempts:
        rec["attempts"] = attempts
    if fallback:
        rec["fallback"] = fallback
    if fallback_reason:
        rec["fallback_reason"] = fallback_reason
    if doc.get("translated"):
        rec["translated_from"] = doc.get("translated_from")
        rec["translated_to"] = doc.get("translated_to")
    return rec


def _try_asr(url: str, vid: str, *, expected_language: str, fetcher,
             work_dir) -> tuple[dict | None, str]:
    """Run Whisper ASR and validate its language against expected_language."""
    try:
        asr_doc = fetcher(url, vid, language=expected_language or "", work_dir=work_dir)
    except Exception as exc:  # noqa: BLE001
        return None, f"asr error: {type(exc).__name__}: {exc}"
    if not asr_doc.get("ok") or not asr_doc.get("cues"):
        return None, "asr empty result"
    asr_doc = dict(asr_doc)
    asr_doc.setdefault("source_language", asr_doc.get("language"))
    asr_doc.setdefault("is_original", True)
    asr_doc.setdefault("translated", False)
    asr_doc.setdefault("source_type", "whisper_asr")
    asr_doc.setdefault("provenance", "whisper_asr")
    if not compatible_with_expected(asr_doc, expected_language):
        return None, (f"asr language mismatch: got {asr_doc.get('language')} "
                      f"expected {expected_language}")
    if not usable(asr_doc, require_original=True, expected_language=expected_language):
        return None, "asr result unusable (too short)"
    return asr_doc, ""


def fetch_one(group: str, url: str, title: str, job_dir: pathlib.Path,
              client: TranscriptClient, *, allow_translated: bool = False,
              fallback_audio: bool = False, fetcher=whisper_transcript,
              work_dir: pathlib.Path | None = None,
              expected_language: str = "") -> tuple[dict, dict | None]:
    """Fetch one transcript. Returns (index_record, transcript_doc_or_None)."""
    vid = video_id(url)
    path = job_dir / "transcripts" / group / f"{vid}.json"
    expected_language = normalize_lang(expected_language)
    if path.exists():
        try:
            cached = json.loads(path.read_text())
            if _transcript_doc_acceptable(cached, expected_language=expected_language,
                                          allow_translated=allow_translated) \
                    and usable(cached, require_original=not is_translation(cached),
                               expected_language=expected_language):
                return _record(group, url, title, vid, cached,
                               requested_language=expected_language, cached=True), None
            _quarantine_incompatible(path, cached, expected_language)
        except Exception:
            pass

    total_attempts = 0
    primary = client.fetch(url, expected_language or None)
    total_attempts += int(primary.get("attempts") or 1)

    if usable(primary, require_original=True, expected_language=expected_language):
        doc = enrich_transcript(primary, translated=False)
        doc["provenance"] = doc.get("provenance") or doc.get("source_type")
        _save_transcript(path, doc)
        return _record(group, url, title, vid, doc,
                       requested_language=expected_language,
                       attempts=total_attempts), doc

    translation = None
    translation_reject_reason = ""
    if primary.get("ok") and usable(primary, require_original=False,
                                    expected_language=expected_language) \
            and is_translation(primary):
        translation = primary
        source_lang = primary.get("source_language") or ""
        # Only try to recover an original in the requested language (or in the
        # source language when no explicit expected language was given).
        retry_lang = expected_language if expected_language else source_lang
        if retry_lang and (not expected_language or language_matches(expected_language, retry_lang)):
            if not expected_language or language_matches(expected_language, retry_lang):
                original = client.fetch(url, retry_lang)
                total_attempts += int(original.get("attempts") or 1)
                if usable(original, require_original=True,
                          expected_language=expected_language):
                    doc = enrich_transcript(original, translated=False)
                    doc["provenance"] = doc.get("provenance") or doc.get("source_type")
                    _save_transcript(path, doc)
                    return _record(group, url, title, vid, doc,
                                   requested_language=expected_language,
                                   attempts=total_attempts), doc
        translated_path = path.with_suffix(".translated.json")
        _save_transcript(translated_path, primary)

    # Try ASR before accepting a translation or giving up.
    fallback_reason = ""
    failure_class = "SUBTITLES_UNAVAILABLE"
    failure_detail = ""
    failure_http = primary.get("_http_status")
    failure_retryable = bool(primary.get("retryable", False))
    if primary.get("ok"):
        failure_class = "TRANSCRIPT_EMPTY"
        failure_detail = (f"cues={len(primary.get('cues') or [])} "
                          f"text={len(primary.get('text') or '')}")
    else:
        failure_class = primary.get("error_class") or "SUBTITLES_UNAVAILABLE"
        failure_detail = primary.get("detail") or ""
    if expected_language and primary.get("ok") and not compatible_with_expected(primary, expected_language):
        fallback_reason = (f"language mismatch: got {primary.get('language')} "
                           f"expected {expected_language}")
        failure_class = "LANGUAGE_MISMATCH"

    failure_asr = ""
    if fallback_audio:
        asr_doc, asr_err = _try_asr(url, vid, expected_language=expected_language,
                                    fetcher=fetcher, work_dir=work_dir)
        if asr_doc is not None:
            _save_transcript(path, asr_doc)
            rec = _record(group, url, title, vid, asr_doc,
                          requested_language=expected_language,
                          attempts=total_attempts, fallback="audio",
                          fallback_reason=fallback_reason or "subtitle not usable")
            rec["source_type"] = "whisper_asr"
            return rec, asr_doc
        if asr_err:
            failure_asr = asr_err
            failure_detail = (failure_detail + "; " if failure_detail else "") + asr_err
            if asr_err.startswith("asr language mismatch"):
                failure_class = "ASR_LANGUAGE_MISMATCH"
                fallback_reason = asr_err
            elif asr_err.startswith("asr error") or asr_err == "asr empty result":
                if failure_class in ("SUBTITLES_UNAVAILABLE", "TRANSCRIPT_EMPTY"):
                    failure_class = "ASR_FAILED"
                fallback_reason = asr_err

    if translation is not None:
        if allow_translated and _transcript_doc_acceptable(
                translation, expected_language=expected_language, allow_translated=True):
            doc = enrich_transcript(
                translation, translated=True,
                translated_from=translation.get("source_language") or "",
                translated_to=translation.get("language") or "",
            )
            doc["provenance"] = doc.get("provenance") or doc.get("source_type")
            _save_transcript(path, doc)
            return _record(group, url, title, vid, doc,
                           requested_language=expected_language,
                           attempts=total_attempts, fallback="translated",
                           fallback_reason=fallback_reason or "only translation available"), doc
        if not allow_translated:
            failure_class = "TRANSLATION_ONLY"
            failure_detail = (f"trovata solo traduzione {translation.get('language')} "
                              f"da {translation.get('source_language')}")
        else:
            translation_reject_reason = (f"translation {translation.get('language')} "
                                         f"non conforme a {expected_language}")
            failure_detail = translation_reject_reason
            failure_class = "LANGUAGE_MISMATCH"

    rec = {
        "group": group, "url": url, "title": title, "video_id": vid,
        "ok": False,
        "error_class": failure_class,
        "http_status": failure_http,
        "attempts": total_attempts,
        "retryable": failure_retryable,
        "detail": failure_detail,
        "language": primary.get("language"),
        "requested_language": expected_language or None,
    }
    if translation is not None:
        rec["translated_file"] = path.with_suffix(".translated.json").name
    if fallback_reason:
        rec["fallback_reason"] = fallback_reason
    if failure_asr:
        rec["fallback_error"] = failure_asr
    return rec, None

def load_sources(job_dir: pathlib.Path):
    """Return [(group, url, title, expected_language)] from sources.json."""
    src = json.loads((job_dir / "sources.json").read_text())
    targets = []
    for group, value in src.items():
        if not isinstance(value, dict) or "urls" not in value:
            continue
        expected = normalize_lang(value.get("expected_language") or "")
        for url, title in zip(value["urls"], value.get("titles") or [""] * len(value["urls"])):
            targets.append((group, url, title or "", expected))
    return targets


def _normalize_target(t):
    if len(t) >= 4:
        return t[0], t[1], t[2], normalize_lang(t[3] or "")
    return t[0], t[1], t[2], ""


def _needs_retry(job_dir: pathlib.Path, group: str, url: str, expected_language: str,
                 by_key: dict, allow_translated: bool) -> bool:
    vid = video_id(url)
    rec = by_key.get((group, vid))
    path = job_dir / "transcripts" / group / f"{vid}.json"
    if rec is None or not rec.get("ok"):
        return True
    if not path.exists():
        return True
    try:
        doc = json.loads(path.read_text())
    except Exception:
        return True
    return not (_transcript_doc_acceptable(doc, expected_language=expected_language,
                                           allow_translated=allow_translated)
                and usable(doc, require_original=not is_translation(doc),
                           expected_language=expected_language))


def process_batch(job_dir: pathlib.Path, client: TranscriptClient, *,
                  allow_translated: bool = False, fallback_audio: bool = False,
                  retry_failed: bool = False, fetcher=whisper_transcript,
                  work_dir: pathlib.Path | None = None,
                  targets_override=None):
    index_path = job_dir / "transcripts-index.json"
    existing = []
    if index_path.exists():
        try:
            existing = json.loads(index_path.read_text())
        except Exception:
            existing = []
    by_key = {(r.get("group"), r.get("video_id")): r for r in existing}

    if targets_override is not None:
        targets = [_normalize_target(t) for t in targets_override]
    elif retry_failed:
        targets = []
        for group, url, title, expected in load_sources(job_dir):
            if _needs_retry(job_dir, group, url, expected, by_key, allow_translated):
                targets.append((group, url, title, expected))
        # failed index rows with no local source entry are also retried
        known = {(t[0], video_id(t[1])) for t in targets}
        for r in existing:
            if not r.get("ok"):
                key = (r.get("group", ""), r.get("video_id", ""))
                if key not in known and r.get("url"):
                    targets.append((r.get("group", ""), r.get("url", ""),
                                    r.get("title", ""),
                                    normalize_lang(r.get("requested_language") or "")))
    else:
        targets = load_sources(job_dir)

    results_map = {k: v for k, v in by_key.items()}
    order = [(r.get("group"), r.get("video_id")) for r in existing]
    new_records = {}
    for group, url, title, expected in targets:
        vid = video_id(url)
        rec, _ = fetch_one(
            group, url, title, job_dir, client,
            allow_translated=allow_translated, fallback_audio=fallback_audio,
            fetcher=fetcher, work_dir=work_dir,
            expected_language=expected,
        )
        key = (group, vid)
        new_records[key] = rec
        results_map[key] = rec
        if key not in order:
            order.append(key)

    if targets_override is not None and not existing:
        order = list(new_records.keys())
    results = []
    for key in order:
        if key in results_map:
            results.append(results_map[key])
    for key, rec in new_records.items():
        if key not in order:
            results.append(rec)
    index_path.write_text(json.dumps(results, indent=1, ensure_ascii=False) + "\n")
    return results, new_records


def main(argv=None, default_job_dir=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clips transcript fetcher")
    parser.add_argument("--job-dir", default=str(default_job_dir or "."))
    parser.add_argument("--fallback-audio", action="store_true")
    parser.add_argument("--retry-failed", action="store_true")
    parser.add_argument("--allow-translated", action="store_true")
    parser.add_argument("--base", default=os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000"))
    parser.add_argument("--token", default=os.environ.get("VELOX_ADMIN_TOKEN", ""))
    parser.add_argument("--retries", type=int, default=2)
    args = parser.parse_args(argv)

    if not args.token:
        print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
        return 2
    job_dir = pathlib.Path(args.job_dir).resolve()
    delays = DEFAULT_RETRY_DELAYS if args.retries >= 2 else DEFAULT_RETRY_DELAYS[:args.retries]
    client = TranscriptClient(args.base, args.token, retry_delays=delays)
    try:
        results, new_records = process_batch(
            job_dir, client,
            allow_translated=args.allow_translated,
            fallback_audio=args.fallback_audio,
            retry_failed=args.retry_failed,
        )
    except Exception as exc:  # noqa: BLE001
        print(f"ERRORE: {exc}", file=sys.stderr)
        return 2

    for rec in results:
        if rec.get("ok"):
            print(f"OK  {rec.get('group',''):12s} {rec.get('video_id',''):12s} "
                  f"lang={rec.get('language')} orig={rec.get('is_original')} "
                  f"translated={rec.get('translated')} cues={rec.get('cues')}"
                  f"{' cached' if rec.get('cached') else ''}")
        else:
            print(f"KO  {rec.get('group',''):12s} {rec.get('video_id',''):12s} "
                  f"{rec.get('error_class')} http={rec.get('http_status')} "
                  f"attempts={rec.get('attempts')} retryable={rec.get('retryable')} "
                  f"{str(rec.get('detail',''))[:100]}")
    failed = [r for r in results if not r.get("ok") and not r.get("skipped")]
    print(f"totale {len(results)} | ok {sum(1 for r in results if r.get('ok'))} "
          f"| falliti {len(failed)}")
    return 0 if not failed else 1


if __name__ == "__main__":
    sys.exit(main())
