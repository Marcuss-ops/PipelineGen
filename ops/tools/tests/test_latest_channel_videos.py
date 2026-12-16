"""Tests for the canonical channel discovery script (ticket 02)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
import latest_channel_videos as lcv  # noqa: E402


def test_discover_uses_full_per_video_metadata(tmp_path, monkeypatch):
    flat = "SEe2YzbubDQ\nKY2REyCqGBI\nGNxDNM72Hk4\n"
    full = {
        "SEe2YzbubDQ": "SEe2YzbubDQ\tGarlasco Speciale: Oltre 200 foto inedite, che permettono una nuova ricostruzione del 13 Agosto 2007\t1907\tBugalalla Crime\t20261216\thttps://www.youtube.com/watch?v=SEe2YzbubDQ",
        "KY2REyCqGBI": "KY2REyCqGBI\tGarlasco News: La Casta dei Consulenti chiamata a rispondere di fronte alla Procura di Pavia\t4359\tBugalalla Crime\t20261215\thttps://www.youtube.com/watch?v=KY2REyCqGBI",
        "GNxDNM72Hk4": "GNxDNM72Hk4\tSpeciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci\t3266\tBugalalla Crime\t20261214\thttps://www.youtube.com/watch?v=GNxDNM72Hk4",
    }

    calls = []

    def fake_runner(cmd, timeout=60, retries=2):
        calls.append(cmd)
        if "--flat-playlist" in cmd:
            return flat
        vid = cmd[-1].split("v=")[-1]
        return full[vid] + "\n"

    doc = lcv.discover(
        "https://www.youtube.com/@Bugalalla/videos", 3, group="bugalalla",
        folder_id="folder1", celebrity="Garlasco", path="Clips/Saggezza/Garlasco",
        runner=fake_runner,
    )
    rec = doc["bugalalla"]
    assert rec["titles"][2] == (
        "Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - "
        "Le prove che fermano Bruzzone e Soci"
    )
    assert rec["durations"] == [1907, 4359, 3266]
    assert rec["upload_dates"] == ["20261216", "20261215", "20261214"]
    assert all(not t.endswith("...") for t in rec["titles"])
    assert len(calls) == 4  # 1 flat playlist + 3 per-video


def test_fallback_api_when_ytdlp_fails(monkeypatch):
    def fail_runner(cmd, timeout=60, retries=2):
        raise lcv.DiscoveryError("yt-dlp failed")

    def fake_api(url, base=None, token=None, opener=None):
        return {
            "id": "GNxDNM72Hk4",
            "title": "Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci",
            "duration": 3266,
            "channel": "Bugalalla Crime",
            "upload_date": "2026-12-14",
            "webpage_url": url,
        }

    monkeypatch.setattr(lcv, "fetch_info_api", fake_api)
    meta = lcv.fetch_video_metadata("GNxDNM72Hk4", runner=fail_runner)
    assert meta["upload_date"] == "20261214"
    assert meta["duration"] == 3266
    assert not meta["title"].endswith("...")


def test_fallback_failure_is_explicit(monkeypatch):
    def fail_runner(cmd, timeout=60, retries=2):
        raise lcv.DiscoveryError("yt-dlp failed")

    def fail_api(*a, **k):
        raise lcv.DiscoveryError("api failed")

    monkeypatch.setattr(lcv, "fetch_info_api", fail_api)
    with pytest.raises(lcv.DiscoveryError):
        lcv.fetch_video_metadata("GNxDNM72Hk4", runner=fail_runner)


def test_validate_truncated_title_and_missing_date():
    doc = {"g": {
        "celebrity": "X", "channel": "Ch", "folder_id": "f", "path": "p",
        "urls": ["https://www.youtube.com/watch?v=GNxDNM72Hk4"],
        "titles": ["Speciale Esclusivo Versione 2: The Evidence Stopping Bruzzone and Associ..."],
        "durations": [3266],
        "upload_dates": ["NA"],
    }}
    errs = lcv.validate_sources(doc)
    assert any("troncato" in e for e in errs)
    assert any("upload_date" in e for e in errs)


def test_validate_check_cli_exit_code(tmp_path):
    bad = {
        "g": {
            "channel": "Ch", "folder_id": "f", "path": "p",
            "urls": ["https://www.youtube.com/watch?v=GNxDNM72Hk4"],
            "titles": ["Titolo..."], "durations": [100], "upload_dates": ["NA"],
        }
    }
    p = tmp_path / "sources.json"
    p.write_text(json.dumps(bad))
    assert lcv.main(["--check", str(p)]) == 1
    good = {
        "g": {
            "channel": "Ch", "folder_id": "f", "path": "p",
            "urls": ["https://www.youtube.com/watch?v=GNxDNM72Hk4"],
            "titles": ["Titolo completo"], "durations": [100], "upload_dates": ["20261214"],
        }
    }
    p.write_text(json.dumps(good))
    assert lcv.main(["--check", str(p)]) == 0


def test_order_must_be_descending(monkeypatch):
    def fake_runner(cmd, timeout=60, retries=2):
        if "--flat-playlist" in cmd:
            return "aaaa1111111\nbbbb2222222\n"
        if "aaaa1111111" in cmd[-1]:
            return "aaaa1111111\tOld title\t100\tCh\t20261210\thttps://www.youtube.com/watch?v=aaaa1111111\n"
        return "bbbb2222222\tNew title\t100\tCh\t20261212\thttps://www.youtube.com/watch?v=bbbb2222222\n"

    with pytest.raises(lcv.DiscoveryError):
        lcv.discover("https://www.youtube.com/@x/videos", 2, group="g", runner=fake_runner)


def test_sanitize_folder_name():
    name = lcv.sanitize_folder_name('Titolo: con / caratteri *?" pericolosi e molto lungo ' * 3,
                                    "SEe2YzbubDQ", "20261216")
    assert name.startswith("20261216-clips-SEe2YzbubDQ - ")
    assert len(name) <= 100
    for ch in '\\/:*?"<>|':
        assert ch not in name
