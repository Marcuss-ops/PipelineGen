"""Tests for canonical textual YouTube search discovery (ticket 08)."""
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
import youtube_search_videos as ysv  # noqa: E402
import latest_channel_videos as lcv  # noqa: E402
import clips_fetch_transcripts as cft  # noqa: E402

V1 = "OLDVID12345"
V2 = "NEWVID67890"
V3 = "UNINDEXED01"
V4 = "CATERR00002"
V5 = "FRESHVID003"


class FakeRunner:
    def __init__(self, flat, metas, fail_vids=()):
        self.flat = flat
        self.metas = metas
        self.fail_vids = set(fail_vids)
        self.calls = []

    def __call__(self, cmd, timeout=60, retries=2):
        self.calls.append(list(cmd))
        if "--flat-playlist" in cmd:
            return self.flat
        vid = cmd[-1].split("v=")[-1]
        if vid in self.fail_vids:
            raise lcv.DiscoveryError("private/unavailable")
        return self.metas[vid] + "\n"


def _meta_line(vid, title, dur, channel, date):
    return (f"{vid}\t{title}\t{dur}\t{channel}\t{date}\t"
            f"https://www.youtube.com/watch?v={vid}")


def _fixture_runner(extra_flat=""):
    flat = "\n".join([
        f"{V1}\tYoutube\thttps://www.youtube.com/watch?v={V1}",
        "PLplaylist123\tYoutubePlaylist\thttps://www.youtube.com/playlist?list=PLplaylist123",
        f"{V1}\tYoutube\thttps://www.youtube.com/watch?v={V1}",
        "not a valid id!",
        f"{V2}\tYoutube\thttps://www.youtube.com/watch?v={V2}",
        extra_flat,
    ])
    metas = {
        V1: _meta_line(V1, "Titolo lungo completo " * 8, 120, "Canale Uno", "20261210"),
        V2: _meta_line(V2, "Secondo video " + "x" * 120, 240, "Canale Due", "20261212"),
        V3: _meta_line(V3, "Video non indicizzato", 60, "Canale Tre", "20261211"),
        V5: _meta_line(V5, "Video fresco", 90, "Canale Cinque", "20261213"),
    }
    return FakeRunner(flat, metas)


class FakeCatalog:
    def __init__(self, known=(), error=()):
        self.known = set(known)
        self.error = set(error)
        self.checked = []

    def is_known(self, vid):
        self.checked.append(vid)
        if vid in self.error:
            raise ysv.CatalogError("catalog down")
        return vid in self.known


def test_search_url_and_sort_order_rank_vs_date():
    assert ysv.build_search_url("garlasco", "date") == (
        "https://www.youtube.com/results?search_query=garlasco&sp=CAI%3D")
    assert "sp=" not in ysv.build_search_url("garlasco", "relevance")

    runner = _fixture_runner()
    doc_rel, stats_rel = ysv.discover("garlasco", 2, sort="relevance", lang="it",
                                      runner=runner, api_fallback=False)
    ids_rel = [u.split("v=")[-1] for u in doc_rel["search"]["urls"]]
    assert ids_rel == [V1, V2]
    assert stats_rel["duplicates"] == 1 and stats_rel["ignored_entities"] == 2

    doc_date, stats_date = ysv.discover("garlasco", 2, sort="date", lang="it",
                                        runner=runner, api_fallback=False)
    ids_date = [u.split("v=")[-1] for u in doc_date["search"]["urls"]]
    assert ids_date == [V2, V1], "date sort must override rank"
    assert doc_date["search"]["channels"] == ["Canale Due", "Canale Uno"]
    assert doc_date["search"]["titles"][0] == "Secondo video " + "x" * 120
    # metadata command carries the requested localization
    meta_cmds = [c for c in runner.calls if "--flat-playlist" not in c]
    assert any("youtube:lang=it" in " ".join(c) for c in meta_cmds)
    # flat search URL encoded once
    flat_cmds = [c for c in runner.calls if "--flat-playlist" in c]
    assert any("search_query=garlasco&sp=CAI%3D" in c[-1] for c in flat_cmds)


def test_repeat_is_deterministic_and_consumer_contract(tmp_path):
    doc1, st1 = ysv.discover("garlasco", 2, sort="date", lang="it",
                             runner=_fixture_runner(), api_fallback=False)
    doc2, st2 = ysv.discover("garlasco", 2, sort="date", lang="it",
                             runner=_fixture_runner(), api_fallback=False)
    assert doc1 == doc2
    assert st1["returned"] == st2["returned"] == 2
    out = tmp_path / "sources.json"
    out.write_text(json.dumps(doc1))
    targets = cft.load_sources(tmp_path)
    assert [t[1] for t in targets] == doc1["search"]["urls"]
    assert all(t[2] for t in targets)


def test_private_or_invalid_video_is_rejected_not_emitted():
    runner = _fixture_runner()
    runner.fail_vids.add(V2)
    doc, stats = ysv.discover("garlasco", 2, sort="relevance", runner=runner,
                              api_fallback=False)
    ids = [u.split("v=")[-1] for u in doc["search"]["urls"]]
    assert V2 not in ids
    assert any(r["id"] == V2 for r in stats["rejected"])
    assert stats["returned"] == 1


def test_exclude_known_manifest_catalog_unindexed_and_catalog_error(tmp_path):
    manifest_root = tmp_path / "jobs"
    (manifest_root / "batch1").mkdir(parents=True)
    (manifest_root / "batch1" / "sources.json").write_text(json.dumps({
        "g": {"urls": [f"https://www.youtube.com/watch?v={V1}"]}
    }))
    flat = "\n".join(f"{v}\tYoutube\thttps://www.youtube.com/watch?v={v}"
                     for v in (V1, V3, V4, V5))
    runner = FakeRunner(flat, _fixture_runner().metas)
    catalog = FakeCatalog(known=(), error=(V4,))
    # unindexed asset: search false but operator true -> simulate via subclass
    class UnindexedCatalog(FakeCatalog):
        def is_known(self, vid):
            self.checked.append(vid)
            if vid in self.error:
                raise ysv.CatalogError("catalog down")
            return vid in self.known or vid == V3

    catalog = UnindexedCatalog(known=(), error=(V4,))
    doc, stats = ysv.discover("garlasco", 5, sort="date", exclude_known=True,
                              runner=runner, api_fallback=False, catalog=catalog,
                              manifest_root=manifest_root)
    ids = [u.split("v=")[-1] for u in doc["search"]["urls"]]
    assert ids == [V5], ids
    assert stats["known_manifest"] == 1
    assert stats["known_catalog"] == 1
    assert stats["catalog_errors"] == 1
    assert any(r["id"] == V4 and "catalog_error" in r["reason"] for r in stats["rejected"])


def test_catalog_client_exact_match_and_non_indexed_operator():
    responses = []

    class FakeOpener:
        def __init__(self, seq):
            self.seq = list(seq)

        def __call__(self, req, timeout=60):
            status, body = self.seq.pop(0)
            if isinstance(body, Exception):
                raise body
            return _Resp(body)

    class _Resp:
        def __init__(self, body):
            self.body = json.dumps(body).encode()

        def read(self):
            return self.body

        def __enter__(self):
            return self

        def __exit__(self, *a):
            pass

    # media search returns other video only -> false; operator returns non-indexed exact -> true
    opener = FakeOpener([
        (200, {"items": [{"asset_id": f"yt_OTHERVID000_0_8_v1"}], "next_cursor": ""}),
        (200, {"items": [{"id": f"yt_{V3}_0_9_v1", "index_state": "PENDING"}], "next_cursor": ""}),
    ])
    c = ysv.CatalogClient(base="http://x", token="t", opener=opener)
    assert c.is_known(V3) is True

    # search error -> CatalogError
    import urllib.error

    class ErrOpener:
        def __call__(self, req, timeout=60):
            raise urllib.error.URLError("down")

    with pytest.raises(ysv.CatalogError):
        ysv.CatalogClient(base="http://x", token="t", opener=ErrOpener()).is_known(V3)


def test_zero_results_distinct_from_provider_failure():
    class EmptyRunner:
        def __call__(self, cmd, timeout=60, retries=2):
            return ""

    with pytest.raises(ysv.NoResultsError):
        ysv.discover("garlasco", 2, runner=EmptyRunner())

    class BrokenRunner:
        def __call__(self, cmd, timeout=60, retries=2):
            raise lcv.DiscoveryError("network down")

    with pytest.raises(lcv.DiscoveryError) as exc:
        ysv.discover("garlasco", 2, runner=BrokenRunner())
    assert not isinstance(exc.value, ysv.NoResultsError)
