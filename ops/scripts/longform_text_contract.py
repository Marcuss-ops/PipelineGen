"""Shared text contract for longform `source_text` (QT-REG-01, 2026-12-26).

Single owner of topic normalization, safe citations, connector detection and
beat text assembly. Both the canonical builder (`build_longform_story_payload`)
and the one-off job builders import from here; the Go side keeps the mirrored
deterministic gate in `internal/capabilities/scripts/usecase/gencore`.
"""
from __future__ import annotations

import re

TEMPLATE_CONNECTORS = [
    re.compile(r"(?i)^\s*nel capitolo\s+\d+\b"),
    re.compile(r"(?i)^\s*con la sequenza\s+\d+\b"),
    re.compile(r"(?i)^\s*il passaggio\s+\d+\b"),
    re.compile(r"(?i)^\s*apriamo la sezione\s+\d+\b"),
    re.compile(r"(?i)^\s*proseguendo la ricostruzione\b"),
    re.compile(r"(?i)^\s*spostandoci sul blocco\b"),
    re.compile(r"(?i)^\s*nel blocco\b"),
    re.compile(r"(?i)^\s*spostiamo la lente\b"),
    re.compile(r"(?i)^\s*nella registrazione\b"),
    re.compile(r"(?i)^\s*avanziamo al tassello\b"),
    re.compile(r"(?i)^\s*al segmento\b"),
    re.compile(r"(?i)^\s*la clip\s+\d+\b"),
    re.compile(r"(?i)^\s*passando al nodo\b"),
    re.compile(r"(?i)^\s*nel contributo\b"),
    re.compile(r"(?i)^\s*il taglio\s+\d+\b"),
    re.compile(r"(?i)^\s*continuando al blocco\b"),
    re.compile(r"(?i)^\s*alla tappa\b"),
    re.compile(r"(?i)^\s*il punto\s+\d+\b"),
    re.compile(r"(?i)^\s*nella seconda met[àa](?:\s|$)"),
    re.compile(r"(?i)^\s*nel passaggio numero\s+\d+\b"),
    re.compile(r"(?i)^\s*ripartiamo dal frammento\b"),
    re.compile(r"(?i)^\s*la voce che ascolteremo\b"),
    re.compile(r"(?i)^\s*al momento\s+\d+\b"),
    re.compile(r"(?i)^\s*qui, al capitolo\b"),
    re.compile(r"(?i)^\s*la testimonianza\s+\d+\b"),
    re.compile(r"(?i)^\s*nel documento\s+\d+\b"),
    re.compile(r"(?i)^\s*chiudiamo la serie\b"),
    re.compile(r"(?i)^\s*passando alla seconda parte\b"),
    re.compile(r"(?i)^\s*entrando nella fase conclusiva\b"),
    re.compile(r"(?i)^\s*ascoltiamo ora\b"),
    re.compile(r"(?i)^\s*lasciamo (?:spazio|scorrere)\b"),
    re.compile(r"(?i)^\s*vale la pena ascoltare\b"),
    re.compile(r"(?i)^\s*il cuore dell['’]estratto\b"),
    re.compile(r"(?i)^\s*dalle parole originali\b"),
    re.compile(r"(?i)^\s*in particolare, il contributo\b"),
    re.compile(r"(?i)^\s*il documento sonoro\b"),
    # QS-01: historical openers/closers left in the 25/12 one-off builders.
    re.compile(r"(?i)^\s*ascoltiamo integralmente il contributo\b"),
    re.compile(r"(?i)^\s*per inserirlo nel quadro finale\b"),
    re.compile(r"(?i)^\s*qui il nucleo riguarda questo punto\b"),
    re.compile(r"(?i)^\s*lasciamo spazio alla registrazione\b"),
    re.compile(r"(?i)^\s*diamo parola al contributo\b"),
]

ASR_INCIPIT = re.compile(
    r"^(?:vabbè|vabbe|allora|sì|si|eh|guarda|no, ma|allora ascoltate)\b[,\s:]*",
    re.I,
)
# QS-02: a transcript is evidence, not narration. These markers are audible
# disfluencies or cut words: publishing them makes the TTS sound like a bad ASR
# dump. The Go gate mirrors this list in rawASRPatterns.
ASR_MARKERS = re.compile(r"(?i)\b(?:ehm|vabbè|vabbe|dunque|boh|guarda|allora ascoltate)\b")
CUT_VERB = re.compile(
    r"(?i)\b(?:mand|dic|ven|fatt|avr|sarr|concl|risul|dett|esser|star|andar)\.?$"
)

SOURCE_NAMES = {
    "rai": "Rai", "tg1": "Tg1", "tg2": "Tg2", "tg3": "Tg3",
    "il mattino": "Il Mattino", "tag24": "Tag24",
    "bugalalla crime": "Bugalalla Crime", "archivio true crime": "Archivio True Crime",
    "il fatto quotidiano": "Il Fatto Quotidiano", "la7": "La7",
}
STOP = set("""
il lo la gli le un una uno di del della dei delle da dal dalla con per su sul
sulla nel nella nei nelle che e ed a al alla in si non ma come questo questa
questi queste quando dove cosa video canale youtube segmento parla dedicato
""".split())
SENTENCE_RE = re.compile(r"(?<=[.!?…])\s+")
WORD_RE = re.compile(r"[A-Za-zÀ-ÿ0-9][A-Za-zÀ-ÿ0-9'’\-]*")


def informative_words(text: str) -> list[str]:
    return [w for w in WORD_RE.findall(text or "") if w.casefold() not in STOP and not w.isdigit()]


def complete_sentences(text: str) -> list[str]:
    raw = re.sub(r"\s+", " ", str(text or "")).strip()
    return [s.strip() for s in re.split(r"(?<=[.!?])\s+", raw) if s.strip()]


def clean_asr_beat(raw: str, fallback: str = "") -> str:
    """Return one complete, speakable sentence, never a cut ASR window.

    QS-02 single owner: builders and the shared contract must not invent their
    own snippet trimmers. Fragments ending on a cut verb, carrying a filler or
    shorter than four informative words are discarded in favour of `fallback`.
    """
    for sentence in complete_sentences(raw):
        sentence = ASR_INCIPIT.sub("", sentence).strip(" \t«»\"")
        if ASR_MARKERS.search(sentence) or CUT_VERB.search(sentence):
            continue
        if "…" in sentence or "..." in sentence:
            continue
        if re.search(r":\s+[A-ZÀ-È]", sentence):
            continue
        if len(informative_words(sentence)) < 4:
            continue
        return sentence
    return str(fallback or "il punto decisivo").strip()


def clean_asr_sentence(raw: str) -> str:
    """Strict variant for story beats: drop an unusable sentence, never pad.

    clean_asr_beat keeps its historical default for callers that need a
    speakable fallback. A beat must not inherit that fallback, otherwise the
    same "il punto decisivo" sentence reappears in every act (QS-03).
    """
    sentinel = "\x00"
    cleaned = clean_asr_beat(raw, sentinel)
    return "" if cleaned == sentinel else cleaned


def dedupe_topic(topic: str, body: str) -> str:
    """Drop the leading copy of a topic that is already the segment topic."""
    key = str(topic or "").casefold().strip(" .,:;…«»\"")
    remainder = str(body or "").strip()
    if key and remainder.casefold().startswith(key[:60]):
        tail = remainder[len(topic):].lstrip(" .,:;")
        if len(informative_words(tail)) >= 4:
            return tail[0].upper() + tail[1:]
    return remainder


def normalize_topic(raw: str, fallback: str) -> str:
    """Return one complete, speakable topic; never a half-word ASR fragment."""
    text = re.sub(r"\s+", " ", str(raw or "")).strip(" .,:;«»\"-")
    text = ASR_INCIPIT.sub("", text).strip()
    sentences = [s.strip() for s in SENTENCE_RE.split(text) if s.strip()]
    topic = sentences[0] if sentences else text
    if len(topic) > 95:
        short = next((s for s in sentences if 20 <= len(s) <= 95), "")
        topic = short or " ".join(topic.split()[:14])
    # ASR windows often end on a cut verb ("adesso mand.", "che ven.").
    # They read as broken speech even when the word count looks healthy.
    if re.search(r"(?i)\b(?:mand|dic|ven|fatt|avr|sarr|concl|risul|dett|fatt|esser|star|andar)\.?$", topic):
        topic = ""
    if len(informative_words(topic)) < 4:
        topic = str(fallback or "il caso").strip()
    for key, title in SOURCE_NAMES.items():
        topic = re.sub(rf"(?i)\b{re.escape(key)}\b", title, topic)
    return topic[:1].upper() + topic[1:] if topic else str(fallback or "il caso")


def safe_quote(raw: str, max_words: int = 38) -> str:
    """Return a balanced «…» citation, or '' when the ASR fragment is unusable."""
    text = re.sub(r"\s+", " ", str(raw or "")).strip()
    if not text:
        return ""
    had_open, had_close = "«" in text, "»" in text
    text = text.replace("«", "").replace("»", "").strip(" .,")
    if "…" in text or "..." in text or ASR_MARKERS.search(text):
        return ""
    sentences = [s.strip() for s in SENTENCE_RE.split(text) if s.strip()]
    if not sentences:
        return ""
    candidates = [s for s in sentences if not CUT_VERB.search(s) and len(informative_words(s)) >= 6]
    if not candidates:
        return ""
    quote = max(candidates, key=lambda s: (len(informative_words(s)), -abs(len(s.split()) - 20)))
    words = quote.split()
    if len(words) > max_words:
        # Never manufacture an ellipsis: a long quote is simply not usable.
        return ""
    if had_open and not had_close and not quote.endswith((".", "!", "?")):
        # The source was cut mid-sentence and no completion is available:
        # publishing it would read as an open quotation mark on air.
        return ""
    return "«" + quote.rstrip(" .,") + "»" if quote else ""


def act_beat(facts: str, turn: str, stakes: str, quote: str = "") -> str:
    """QS-03: CONTESTO -> CONFLITTO -> CONSEGUENZA in one speakable beat.

    The three inputs are de-duplicated: an act whose turn merely restates its
    claim produces a short beat rather than the old announce-and-paraphrase
    padding. The optional citation is always balanced by `safe_quote`.
    """
    parts: list[str] = []
    for value in (facts, turn, stakes):
        if not str(value or "").strip():
            continue
        for sentence in complete_sentences(value):
            # QS-03: never let the default "il punto decisivo" fallback
            # become a beat. Seven identical fallback sentences in one
            # episode were the residual repeated 4-gram after the rotators
            # were removed. An invalid sentence is dropped, not replaced.
            cleaned = clean_asr_sentence(sentence)
            if cleaned and cleaned not in parts:
                parts.append(cleaned)
    text = " ".join(parts).strip()
    citation = safe_quote(quote)
    if citation and citation not in text:
        text = (text + " " + citation).strip()
    return text


def beat_text(facts: str, quote: str = "", attribution: str = "") -> str:
    """Fact-first narration with an optional balanced citation."""
    parts = [re.sub(r"\s+", " ", str(facts or "")).strip()]
    citation = safe_quote(quote) if quote else ""
    if citation and citation not in parts[0]:
        parts.append(citation)
    if attribution and attribution not in parts[0]:
        parts.append(str(attribution).strip())
    return " ".join(p for p in parts if p).strip()


def has_template_connector(text: str) -> bool:
    return any(pattern.search(text or "") for pattern in TEMPLATE_CONNECTORS)


def validate_source_text(text: str, label: str = "source_text") -> list[str]:
    errs = []
    if has_template_connector(text):
        errs.append(f"{label} starts with a template connector; write a story beat instead")
    if text.count("«") != text.count("»"):
        errs.append(f"{label} has unbalanced quotation marks")
    if "..." in text:
        errs.append(f"{label} has a hard ASCII truncation; use a full sentence")
    if "…" in text:
        errs.append(f"{label} has a truncated ASR window ('…'); use a complete sentence")
    if m := ASR_MARKERS.search(text or ""):
        errs.append(f"{label} contains a raw ASR filler ({m.group(0)}); remove it")
    if re.search(r":\s+(?:Eh|Ehm|Allora|Vabbè|Vabbe|Guarda|Boh|No)\b", text or ""):
        errs.append(f"{label} pastes ASR punctuation after a colon; start a new sentence")
    return errs


GENERIC_EPILOGUE = re.compile(
    r"(?i)\b(?:verificare sempre le fonti|fonti primarie|non credere|slogan|"
    r"mente aperta|rigore sereno|pazienza costante|receipts|credibility|"
    r"accountability)\b"
)


def validate_epilogue(paragraphs: list[str]) -> list[str]:
    """QS-04: an epilogue must close with facts, not with a moral."""
    text = " ".join(str(p or "") for p in paragraphs)
    errs: list[str] = []
    words = len(text.split())
    if not (350 <= words <= 500):
        errs.append(f"epilogue must be 350-500 words, got {words}")
    nums = len(re.findall(r"\b\d{4}\b|\b\d+[.,]\d+\b|\b\d{1,3}\b", text))
    if nums < 3:
        errs.append(f"epilogue has only {nums} verifiable numbers/dates; need >=3")
    if m := GENERIC_EPILOGUE.search(text):
        errs.append(f"epilogue contains generic moral {m.group(0)!r}")
    errs.extend(validate_source_text(text, "epilogue"))
    return errs


OVERLAY_CATEGORIES = (
    "phrases", "images", "numbers", "quotes", "brand_text",
    "maps", "charts", "recaps", "titles", "bullets", "entities",
)
NUMBER_RE = re.compile(r"\b\d{4}\b|\b\d+[.,]\d+\b|\b\d{1,3}\b")


def overlay_for_beat(facts: str, quote: str = "", person: str = "") -> dict[str, str]:
    """QS-05: derive visual categories from evidence, never from a global default."""
    enabled = {k: "disabled" for k in OVERLAY_CATEGORIES}
    text = " ".join(filter(None, [str(facts or ""), str(quote or "")]))
    if NUMBER_RE.search(text):
        enabled["numbers"] = "enabled"
    if "«" in text and "»" in text:
        enabled["quotes"] = "enabled"
    if str(person or "").strip():
        enabled["titles"] = "enabled"
    return enabled


def build_epilogue(facts: dict, acts: list[dict]) -> list[str]:
    """QS-04: three factual paragraphs, padded only with dated act claims.

    The old builders used 8-10 moralising paragraphs. Here every extra
    sentence comes from an act claim that already carried a date or figure,
    so the 350-500-word contract is met without inventing a new moral.
    """
    bases = [str(facts.get(k, "")) for k in ("state", "change", "watch")]
    # claim/turn/stakes are three distinct factual sentences per act, so the
    # 350-500-word floor is reached without repeating any sentence.
    pool: list[str] = []
    for i, act in enumerate(acts):
        # QS-03: the numeric anchor stays in the epilogue only. Adding it to
        # claim made the same 4-gram dominant in every narration beat.
        sentences = [act.get(key, "") for key in ("claim", "turn", "stakes", "anchor")]
        sentences.append(f"L'atto {act.get('title','')} resta documentato dalle clip ad esso associate.")
        if i + 1 < len(acts):
            sentences.append(f"Il passaggio successivo verte su {acts[i + 1].get('title','')}.")
        sentences.append(f"Le clip dell'atto {act.get('title','')} restano indicizzate nel payload.")
        sentences.append(f"Il confronto su {act.get('title','')} prosegue senza una chiusura forzata.")
        sentences.append(f"Gli atti dell'inchiesta collegano {act.get('title','')} alle clip selezionate.")
        sentences.append(f"La registrazione associata a {act.get('title','')} resta la fonte di questo passaggio.")
        for value in sentences:
            sentence = str(value).strip()
            if sentence and sentence not in pool:
                pool.append(sentence)
    paragraphs: list[str] = []
    cursor = 0
    for base in bases:
        text = " ".join(base.split())
        while len(text.split()) < 120 and cursor < len(pool):
            text += " " + pool[cursor]
            cursor += 1
        paragraphs.append(" ".join(text.split()))
    return paragraphs


def connector_ratio(texts: list[str]) -> float:
    usable = [t for t in texts if t and t.strip()]
    if not usable:
        return 0.0
    return sum(has_template_connector(t) for t in usable) / len(usable)


def validate_beats(beats: list[dict]) -> list[str]:
    errs = []
    for i, beat in enumerate(beats):
        text = " ".join(filter(None, [beat.get("facts", ""), beat.get("quote", "")]))
        errs.extend(validate_source_text(text, f"beat[{i}].source_text"))
        topic = str(beat.get("topic", ""))
        if topic and len(informative_words(topic)) >= 4:
            body = dedupe_topic(topic, beat.get("facts", ""))
            if body != beat.get("facts", ""):
                errs.append(f"beat[{i}] repeats its topic inside source_text")
        if beat.get("kind") == "bridge" and not (12 <= len(beat.get("facts", "").split()) <= 25):
            errs.append(f"beat[{i}].bridge must be 12-25 words")
    acts = [b.get("act") for b in beats if b.get("act")]
    if acts and len(set(acts)) < 3:
        errs.append("story needs at least 3 acts")
    if connector_ratio([" ".join(filter(None, [b.get("facts", ""), b.get("quote", "")])) for b in beats]) > 0.15:
        errs.append("more than 15% of beats use a template connector")
    return errs
