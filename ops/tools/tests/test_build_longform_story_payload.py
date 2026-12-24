"""Tests for the story-first longform payload builder (QT-03/04/05)."""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "scripts"))
import build_longform_story_payload as b  # noqa: E402


def episode(**overrides):
    ep = {
        "project": "test_story_20261224",
        "title": "Il caso di prova",
        "tone": "Documentaristico, teso.",
        "style": "Ritmo serrato, lingua parlata.",
        "theme": "il caso di prova",
        "hook": "La porta sfondata alle sei del mattino.",
        "thesis": "Chi parlava per la famiglia ha esposto la famiglia.",
        "stakes": "La famiglia fuori, il processo dentro.",
        "closing_question": "Riuscirà la famiglia a restare fuori dalla storia?",
        "beats": [
            {"kind": "cold_open", "topic": "La scena", "facts": "Il 22 ottobre 2026 la casa viene perquisita. «Non ho fatto niente».", "quote": "", "clips": ["yt_a"], "target_words": 200},
            {"kind": "context", "topic": "Il contesto", "facts": "Nel 2018 la condanna a 40 anni, poi il carcere al 63° anno.", "quote": "", "clips": ["yt_b"], "target_words": 220},
            {"kind": "escalation", "topic": "La svolta", "facts": "I figli contano 1.111 giorni di visite.", "quote": "", "clips": ["yt_c"], "target_words": 220},
            {"kind": "turn", "topic": "Il rovescio", "facts": "La registrazione del 2020 cambia la lettura degli atti.", "quote": "", "clips": ["yt_d"], "target_words": 220},
            {"kind": "closing", "topic": "La domanda", "facts": "La famiglia resta in silenzio. «Chiedete al tribunale».", "quote": "", "clips": ["yt_e"], "target_words": 200},
        ],
    }
    ep.update(overrides)
    return ep


def test_valid_episode_builds_story_payload():
    payload = b.build(episode())
    item = payload["items"][0]
    segs = item["script_params"]["segments"]
    assert len(segs) == 5
    assert "Tesi:" in item["source"]["source_text"]
    assert "cold open" in item["script_params"]["guidelines"].lower()
    assert item["script_params"]["min_total_words"] == int(sum(s["target_words"] for s in segs) * 0.9)
    assert segs[0]["id"] == "beats-01"
    assert b.validate(episode()) == []


def test_validate_rejects_missing_arc_and_meta_language():
    ep = episode()
    ep["beats"] = ep["beats"][1:]
    errs = b.validate(ep)
    assert any("cold_open" in e for e in errs)
    assert any("missing beat kind=cold_open" in e for e in errs)

    meta = episode()
    meta["beats"][0]["facts"] = "Una dichiarazione va mantenuta nel suo contesto. 2026, 40, 10."
    assert any("meta" in e for e in b.validate(meta))


def test_validate_rejects_duplicate_or_consecutive_clips():
    ep = episode()
    ep["beats"][1]["clips"] = ["yt_a"]
    errs = b.validate(ep)
    assert any("repeats the previous" in e for e in errs)
    assert any("reused" in e for e in errs)


def test_clip_matches_beat_requires_shared_token():
    beat_text = "Il 22 ottobre 2026 la casa di DeKalb County viene perquisita."
    assert b.clip_matches_beat({"title": "DeKalb County perquisizione"}, beat_text)
    assert not b.clip_matches_beat({"title": "Notizie di sport"}, beat_text)
