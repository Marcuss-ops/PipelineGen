"""Tests for the story-first longform payload builder (QT-03/04/05)."""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "scripts"))
import build_longform_story_payload as b  # noqa: E402
from longform_text_contract import (  # noqa: E402
    act_beat,
    clean_asr_beat,
    clean_asr_sentence,
    dedupe_topic,
    overlay_for_beat,
    validate_epilogue,
    normalize_topic,
    safe_quote,
    validate_source_text,
)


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


def test_qt_reg_text_contract_normalizes_asr_topics():
    assert normalize_topic("Allora ascoltate bene perch adesso mand.", "Garlasco 09:35") == "Garlasco 09:35"
    assert normalize_topic("Vabbè, se ho avuto questo dato nel 2007", "fallback").startswith("Se ho avuto")
    assert normalize_topic("bugalalla crime racconta Pavia", "fallback").startswith("Bugalalla Crime")


def test_qt_reg_safe_quote_closes_or_drops_truncated_citation():
    complete = safe_quote("Ad avanzare la richiesta era stata l'avvocato Valeria Mettica.")
    assert complete.startswith("«") and complete.endswith("»")
    assert safe_quote("«E non è l'unica contestazione mossa.") == ""
    assert safe_quote("«Ascoltate bene perch adesso mand") == ""


def test_qt_reg_builder_rejects_template_and_unbalanced_quotes():
    ep = episode()
    ep["beats"][0]["facts"] = (
        "Nel capitolo 1, tratto da Bugalalla Crime, l'attenzione si concentra su Pavia. "
        "Il tribunale respinge la richiesta nel 2019."
    )
    errs = b.validate(ep)
    assert any("template connector" in e for e in errs)

    ep = episode()
    ep["beats"][0]["facts"] = "Il tribunale respinge la richiesta: «E non è l'unica contestazione mossa."
    errs = b.validate(ep)
    assert any("unbalanced" in e for e in errs)
    assert any("unbalanced" in e for e in validate_source_text(ep["beats"][0]["facts"]))


def test_qs02_clean_asr_beat_returns_complete_sentences_only():
    assert clean_asr_beat("dal mio punto di vista io ho insegnato chimica organica.") == (
        "dal mio punto di vista io ho insegnato chimica organica."
    )
    assert clean_asr_beat("Eh, dunque, dal mio punto di vista io ho insegnato chimica organica.") == "il punto decisivo"
    assert clean_asr_beat("Adesso mand.", "fallback") == "fallback"
    assert clean_asr_beat("parolatagliata …", "fallback") == "fallback"


def test_qs02_normalize_topic_and_quote_never_emit_ellipsis():
    long_topic = normalize_topic(
        "Il procuratore di Catania ha spiegato che la richiesta era stata presentata nel 2022 "
        "dalla difesa e respinta dopo pochi mesi dalla corte",
        "fallback",
    )
    assert "…" not in long_topic and len(long_topic.split()) >= 10
    assert safe_quote("Ascoltate bene perch adesso mand…") == ""
    assert safe_quote("«E non è l'unica contestazione mossa.") == ""


def test_qs02_validate_source_text_flags_raw_asr_and_topic_echo():
    errs = validate_source_text("Il tribunale respinge la richiesta: Eh, dunque, nel 2019 era gia' intervenuto.")
    assert any("ASR punctuation" in e for e in errs)
    errs = validate_source_text("La registrazione del 2020 cambia la lettura …")
    assert any("truncated ASR window" in e for e in errs)
    assert dedupe_topic(
        "procuratore aggiunto di catania",
        "procuratore aggiunto di Catania, mio carissimo amico, ha risposto nel 2022.",
    ).startswith("Mio carissimo")


def test_qs04_epilogue_contract_requires_facts_not_morals():
    sentence = "Nel 1992 e nel 1993 le stragi restano aperte. Nel 2022 tre atti sono stati desecretati. Il 15 giugno 2024 e' arrivata una risposta."
    good = [" ".join([sentence] * 20)]
    assert validate_epilogue(good) == []
    bad = ["Non smettere mai di cercare le fonti originali, senza slogan e con mente aperta."]
    errs = validate_epilogue(bad)
    assert any("350-500" in e for e in errs)
    assert any("verifiable numbers" in e for e in errs)
    assert any("generic moral" in e for e in errs)


def test_qs05_overlay_is_derived_from_evidence():
    none = overlay_for_beat("Nessun dato disponibile", "")
    assert all(v == "disabled" for v in none.values())
    enabled = overlay_for_beat("Nel 2022 il tribunale ha deciso.", "«Parola»", "Roberto Scarpinato")
    assert enabled["numbers"] == "enabled"
    assert enabled["quotes"] == "enabled"
    assert enabled["titles"] == "enabled"
    assert enabled["maps"] == "disabled"


def test_qs03_beats_never_inherit_the_default_fallback():
    # clean_asr_beat keeps its historical default for external callers.
    assert clean_asr_beat("Eh, dunque, ascoltate bene.") == "il punto decisivo"
    # A story beat must drop the sentence instead: seven identical fallbacks
    # in Malanga ep01 were the residual repeated 4-gram after QS-03.
    assert clean_asr_sentence("Eh, dunque, ascoltate bene.") == ""
    beat = act_beat(
        "Il tribunale ha respinto la richiesta. Eh, dunque, ascoltate bene.",
        "",
        "",
        "",
    )
    assert "punto decisivo" not in beat
    assert beat.startswith("Il tribunale")


def test_clip_matches_beat_requires_shared_token():
    beat_text = "Il 22 ottobre 2026 la casa di DeKalb County viene perquisita."
    assert b.clip_matches_beat({"title": "DeKalb County perquisizione"}, beat_text)
    assert not b.clip_matches_beat({"title": "Notizie di sport"}, beat_text)
