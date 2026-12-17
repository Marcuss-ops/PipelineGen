"""Tests for the canonical transcript client (tickets 03, 09)."""
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
import clips_fetch_transcripts as cft  # noqa: E402


def _doc(lang="en", source="en", is_original=True, cues=10, text_len=500):
    return {
        "ok": True, "language": lang, "source_language": source,
        "source_type": "youtube_subtitle", "is_original": is_original,
        "provider": "yt-dlp",
        "text": "x" * text_len,
        "cues": [{"start_ms": i * 1000, "end_ms": i * 1000 + 900, "text": "c"}
                 for i in range(cues)],
    }


class FakeClient:
    def __init__(self, responder):
        self.responder = responder
        self.calls = []

    def fetch(self, url, language=None, *, prefer_original=True):
        self.calls.append((url, language))
        return self.responder(url, language)


class FakeDaemon:
    def __call__(self, path, language="", socket_path=None, timeout=900):
        return {
            "text": "ciao mondo " * 80,
            "language": "it",
            "detected_language": "it",
            "cues": [{"start_ms": i * 1000, "end_ms": i * 1000 + 900, "text": "ciao"}
                     for i in range(10)],
        }


def _job(tmp_path, urls):
    (tmp_path / "sources.json").write_text(json.dumps({
        "g": {"urls": urls, "titles": ["titolo"] * len(urls)}
    }))


def test_prefers_original_and_removes_it_first_order(tmp_path):
    _job(tmp_path, ["https://www.youtube.com/watch?v=VID12345678"])

    def responder(url, language):
        if language is None:
            return _doc("en", "en", True)
        return _doc("it", "en", False)

    client = FakeClient(responder)
    results, _ = cft.process_batch(tmp_path, client)
    assert results[0]["ok"] and results[0]["is_original"] and not results[0]["translated"]
    assert results[0]["language"] == "en"
    # no fixed ?language=it loop: first call has language=None
    assert client.calls[0][1] is None
    saved = json.loads((tmp_path / "transcripts/g/VID12345678.json").read_text())
    assert saved["is_original"] is True and saved["translated"] is False


def test_translation_fallback_requires_flag_or_original(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job(tmp_path, [url])

    def responder(url, language):
        if language is None:
            return _doc("it", "en", False)
        if language == "en":
            return _doc("en", "en", True)
        return {"ok": False, "error_class": "SUBTITLES_UNAVAILABLE", "retryable": False}

    client = FakeClient(responder)
    results, _ = cft.process_batch(tmp_path, client)
    assert results[0]["ok"] and results[0]["is_original"]
    assert results[0]["language"] == "en"
    assert (url, "en") in client.calls


def test_translation_only_is_rejected_without_flag_and_accepted_with_flag(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job(tmp_path, [url])

    def responder(u, language):
        if language is None or language == "en":
            return _doc("it", "en", False)
        return {"ok": False, "error_class": "SUBTITLES_UNAVAILABLE", "retryable": False}

    client = FakeClient(responder)
    results, _ = cft.process_batch(tmp_path, client)
    assert not results[0]["ok"]
    assert results[0]["error_class"] == "TRANSLATION_ONLY"
    assert (tmp_path / "transcripts/g/VID12345678.translated.json").exists()

    results, _ = cft.process_batch(tmp_path, client, allow_translated=True)
    assert results[0]["ok"] and results[0]["translated"] and not results[0]["is_original"]
    saved = json.loads((tmp_path / "transcripts/g/VID12345678.json").read_text())
    assert saved["translated"] is True
    assert saved["translated_from"] == "en" and saved["translated_to"] == "it"


def test_retry_and_structured_failure(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"

    class RetryClient(cft.TranscriptClient):
        def __init__(self):
            super().__init__("http://fake", "tok", retry_delays=(0, 0), sleep=lambda d: None)
            self.calls = 0

        def _request_raw(self, api_url):
            self.calls += 1
            if self.calls < 3:
                return 502, {"ok": False, "error": "yt-dlp failed"}, "yt-dlp failed"
            return 200, _doc(), ""

    c = RetryClient()
    doc = c.fetch(url, None)
    assert doc["ok"] and doc["_attempts"] == 3

    class AlwaysFail(cft.TranscriptClient):
        def __init__(self):
            super().__init__("http://fake", "tok", retry_delays=(0, 0), sleep=lambda d: None)

        def _request_raw(self, api_url):
            return 502, {"ok": False, "error": "yt-dlp failed"}, "yt-dlp failed"

    res = AlwaysFail().fetch(url, None)
    assert not res["ok"]
    assert res["error_class"] == "YTDLP_BAD_RESPONSE"
    assert res["attempts"] == 3 and res["retryable"] is True
    assert res["http_status"] == 502


def test_404_is_not_retried_and_classified(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"

    class NoCaptions(cft.TranscriptClient):
        def __init__(self):
            super().__init__("http://fake", "tok", retry_delays=(0, 0), sleep=lambda d: None)
            self.calls = 0

        def _request_raw(self, api_url):
            self.calls += 1
            return 404, {"ok": False, "reason": "no_captions_on_video"}, ""

    c = NoCaptions()
    res = c.fetch(url, None)
    assert res["error_class"] == "SUBTITLES_UNAVAILABLE"
    assert res["retryable"] is False
    assert c.calls == 1


def test_bot_check_is_not_retried():
    url = "https://www.youtube.com/watch?v=VID12345678"

    class Bot(cft.TranscriptClient):
        def __init__(self):
            super().__init__("http://fake", "tok", retry_delays=(0, 0), sleep=lambda d: None)
            self.calls = 0

        def _request_raw(self, api_url):
            self.calls += 1
            return 503, {"ok": False, "reason": "auth_required"}, "Sign in to confirm you're not a bot"

    c = Bot()
    res = c.fetch(url, None)
    assert res["error_class"] == "YTDLP_BOT_CHECK"
    assert res["retryable"] is False
    assert c.calls == 1


def test_audio_fallback_produces_whisper_cues(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job(tmp_path, [url])

    def responder(u, language):
        return {"ok": False, "error_class": "SUBTITLES_UNAVAILABLE",
                "http_status": 404, "attempts": 1, "retryable": False, "detail": "no subs"}

    def fake_fetcher(u, vid, language="", work_dir=None):
        return cft.whisper_transcript(
            u, vid, language=language, work_dir=tmp_path / "audio",
            runner=lambda cmd, timeout=300, retries=1: (
                (tmp_path / "audio").mkdir(parents=True, exist_ok=True)
                or (tmp_path / "audio" / f"{vid}.m4a").write_bytes(b"x")
            ),
            daemon=FakeDaemon(),
        )

    results, _ = cft.process_batch(tmp_path, FakeClient(responder),
                                   fallback_audio=True, fetcher=fake_fetcher)
    assert results[0]["ok"]
    assert results[0]["source_type"] == "whisper_asr"
    assert results[0]["fallback"] == "audio"
    saved = json.loads((tmp_path / "transcripts/g/VID12345678.json").read_text())
    assert saved["source_type"] == "whisper_asr"
    assert len(saved["cues"]) == 10


def test_asr_failure_is_tracked(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job(tmp_path, [url])

    def responder(u, language):
        return {"ok": False, "error_class": "SUBTITLES_UNAVAILABLE",
                "http_status": 404, "attempts": 1, "retryable": False, "detail": "no subs"}

    def fail_fetcher(*a, **k):
        raise cft.TranscriptError("daemon down")

    results, _ = cft.process_batch(tmp_path, FakeClient(responder),
                                   fallback_audio=True, fetcher=fail_fetcher)
    assert not results[0]["ok"]
    assert results[0]["error_class"] == "ASR_FAILED"
    assert "daemon down" in results[0]["fallback_error"]


def test_retry_failed_only_retries_ko_records(tmp_path):
    url1 = "https://www.youtube.com/watch?v=VID11111111"
    url2 = "https://www.youtube.com/watch?v=VID22222222"
    _job(tmp_path, [url1, url2])
    (tmp_path / "transcripts-index.json").write_text(json.dumps([
        {"group": "g", "url": url1, "title": "t1", "video_id": "VID11111111", "ok": True,
         "language": "en", "is_original": True, "cues": 10},
        {"group": "g", "url": url2, "title": "t2", "video_id": "VID22222222", "ok": False,
         "error_class": "YTDLP_BAD_RESPONSE", "attempts": 3, "retryable": True},
    ]))

    def responder(u, language):
        assert "VID22222222" in u
        return _doc("en", "en", True)

    # VID1 has its local transcript file (valid, compatible): only KO/retryable
    (tmp_path / "transcripts" / "g").mkdir(parents=True)
    (tmp_path / "transcripts" / "g" / "VID11111111.json").write_text(json.dumps(
        _doc("en", "en", True)))
    client = FakeClient(responder)
    results, new_records = cft.process_batch(tmp_path, client, retry_failed=True)
    assert len(new_records) == 1
    assert new_records[("g", "VID22222222")]["ok"]
    by_vid = {r["video_id"]: r for r in results}
    assert by_vid["VID11111111"]["ok"]
    assert by_vid["VID22222222"]["ok"]


def test_index_records_failures_with_all_fields(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job(tmp_path, [url])

    class FailClient(cft.TranscriptClient):
        def __init__(self):
            super().__init__("http://fake", "tok", retry_delays=(0, 0), sleep=lambda d: None)

        def _request_raw(self, api_url):
            return 502, {"ok": False, "error": "yt-dlp failed"}, "yt-dlp failed"

    results, _ = cft.process_batch(tmp_path, FailClient())
    idx = json.loads((tmp_path / "transcripts-index.json").read_text())
    assert len(idx) == 1 and idx[0]["ok"] is False
    for field in ("error_class", "attempts", "http_status", "retryable"):
        assert field in idx[0]


def _job_lang(tmp_path, urls, expected="it"):
    (tmp_path / "sources.json").write_text(json.dumps({
        "g": {"urls": urls, "titles": ["titolo"] * len(urls),
              "expected_language": expected}
    }))


def test_expected_language_rejects_english_original_and_uses_italian_asr(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job_lang(tmp_path, [url], "it")
    calls = []

    def responder(u, language):
        calls.append(language)
        return _doc("en", "en", True)  # the server's wrong English "original"

    def fetcher(u, vid, language="", work_dir=None):
        assert language == "it", "expected_language must be propagated to ASR"
        return cft.whisper_transcript(
            u, vid, language=language, work_dir=tmp_path / "audio",
            runner=lambda cmd, timeout=300, retries=1: (
                (tmp_path / "audio").mkdir(parents=True, exist_ok=True)
                or (tmp_path / "audio" / f"{vid}.m4a").write_bytes(b"x")),
            daemon=FakeDaemon(),
        )

    results, _ = cft.process_batch(tmp_path, FakeClient(responder),
                                   fallback_audio=True, fetcher=fetcher)
    assert results[0]["ok"], results[0]
    assert results[0]["source_type"] == "whisper_asr"
    assert results[0]["language"] == "it"
    assert results[0]["requested_language"] == "it"
    assert "fallback_reason" in results[0]
    assert calls == ["it"]
    saved = json.loads((tmp_path / "transcripts/g/VID12345678.json").read_text())
    assert saved["language"] == "it" and saved["source_type"] == "whisper_asr"
    idx = json.loads((tmp_path / "transcripts-index.json").read_text())
    assert idx[0]["requested_language"] == "it"
    assert idx[0]["provenance"] == "whisper_asr"


def test_incompatible_cached_file_is_quarantined_and_refetched(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job_lang(tmp_path, [url], "it")
    d = tmp_path / "transcripts" / "g"
    d.mkdir(parents=True)
    (d / "VID12345678.json").write_text(json.dumps(_doc("en", "en", True)))
    (tmp_path / "transcripts-index.json").write_text(json.dumps([
        {"group": "g", "url": url, "title": "t", "video_id": "VID12345678",
         "ok": True, "language": "en", "is_original": True, "cues": 10}
    ]))

    def responder(u, language):
        assert language == "it"
        return {"ok": False, "error_class": "SUBTITLES_UNAVAILABLE", "http_status": 404,
                "attempts": 1, "retryable": False, "detail": "no subs"}

    def fetcher(u, vid, language="", work_dir=None):
        return {"ok": True, "language": "it", "source_language": "it",
                "source_type": "whisper_asr", "is_original": True, "translated": False,
                "provider": "whisper-daemon", "text": "ciao " * 120,
                "cues": [{"start_ms": i * 1000, "end_ms": i * 1000 + 900, "text": "ciao"}
                         for i in range(10)]}

    results, _ = cft.process_batch(tmp_path, FakeClient(responder),
                                   fallback_audio=True, fetcher=fetcher)
    assert results[0]["ok"] and results[0]["language"] == "it"
    assert (d / "VID12345678.incompatible.json").exists()
    assert not (d / "VID12345678.json").exists() or json.loads(
        (d / "VID12345678.json").read_text())["language"] == "it"


def test_asr_wrong_language_is_rejected(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job_lang(tmp_path, [url], "it")

    def responder(u, language):
        return _doc("en", "en", True)

    def wrong_fetcher(u, vid, language="", work_dir=None):
        return {"ok": True, "language": "en", "source_language": "en",
                "source_type": "whisper_asr", "is_original": True, "translated": False,
                "text": "hello " * 120,
                "cues": [{"start_ms": i * 1000, "end_ms": i * 1000 + 900, "text": "hi"}
                         for i in range(10)]}

    results, _ = cft.process_batch(tmp_path, FakeClient(responder),
                                   fallback_audio=True, fetcher=wrong_fetcher)
    assert not results[0]["ok"]
    assert results[0]["error_class"] == "ASR_LANGUAGE_MISMATCH"


def test_expected_language_translation_rules(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job_lang(tmp_path, [url], "it")

    def responder(u, language):
        return _doc("it", "en", False)  # translation it from en

    results, _ = cft.process_batch(tmp_path, FakeClient(responder))
    assert not results[0]["ok"] and results[0]["error_class"] == "TRANSLATION_ONLY"

    results, _ = cft.process_batch(tmp_path, FakeClient(responder), allow_translated=True)
    assert results[0]["ok"] and results[0]["translated"] and not results[0]["is_original"]
    assert results[0]["language"] == "it"
    assert results[0]["source_language"] == "en"
    assert results[0]["requested_language"] == "it"
    assert results[0]["fallback_reason"]


def test_translation_is_not_accepted_when_language_incompatible(tmp_path):
    url = "https://www.youtube.com/watch?v=VID12345678"
    _job_lang(tmp_path, [url], "it")

    def responder(u, language):
        return _doc("fr", "en", False)

    results, _ = cft.process_batch(tmp_path, FakeClient(responder), allow_translated=True)
    assert not results[0]["ok"]
    assert results[0]["error_class"] in ("LANGUAGE_MISMATCH", "TRANSLATION_ONLY")


def test_retry_failed_includes_missing_and_incompatible_caches(tmp_path):
    urls = [f"https://www.youtube.com/watch?v=VID0000000{i}" for i in range(1, 5)]
    _job_lang(tmp_path, urls, "it")
    d = tmp_path / "transcripts" / "g"
    d.mkdir(parents=True)
    # 1: ok it file
    (d / "VID00000001.json").write_text(json.dumps({
        **_doc("it", "it", True), "source_type": "whisper_asr"}))
    # 2: index ok but incompatible English cache
    (d / "VID00000002.json").write_text(json.dumps(_doc("en", "en", True)))
    # 3: missing file (no cache, no index)
    # 4: failed index record, no file
    (tmp_path / "transcripts-index.json").write_text(json.dumps([
        {"group": "g", "url": urls[0], "title": "t", "video_id": "VID00000001",
         "ok": True, "language": "it", "is_original": True, "cues": 10},
        {"group": "g", "url": urls[1], "title": "t", "video_id": "VID00000002",
         "ok": True, "language": "en", "is_original": True, "cues": 10},
        {"group": "g", "url": urls[3], "title": "t", "video_id": "VID00000004",
         "ok": False, "error_class": "SUBTITLES_UNAVAILABLE", "cues": 0},
    ]))
    fetched = []

    def responder(u, language):
        fetched.append((u.split("v=")[-1], language))
        return _doc("it", "it", True)

    results, new_records = cft.process_batch(tmp_path, FakeClient(responder),
                                             retry_failed=True)
    assert {v for v, _ in fetched} == {"VID00000002", "VID00000003", "VID00000004"}
    assert all(lang == "it" for _, lang in fetched)
    assert len(new_records) == 3
    by_vid = {r["video_id"]: r for r in results}
    assert by_vid["VID00000001"]["ok"]
    assert "VID00000001" not in {v for v, _ in fetched}
