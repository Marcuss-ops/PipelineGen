"""Language validation for cross-locale Edge multilingual voices."""

from typing import Any, Dict, Optional, Tuple


# Remy can return French for Italian text even when the request carries the
# explicit Italian SSML locale. Retries are useful for this nondeterministic
# provider response; the language gate still fails closed if all attempts are
# wrong. Keep the retry bound explicit so a bad provider response cannot be
# published as Italian.
MAX_SYNTHESIS_ATTEMPTS = 12


def base_language(value: str) -> str:
    """Return the normalized base language from a language or locale tag."""
    return str(value or "").strip().replace("_", "-").split("-", 1)[0].lower()


def requires_language_validation(language: str, voice: str) -> bool:
    """Gate multilingual voices when their primary locale differs from input."""
    voice = str(voice or "").strip()
    if "multilingualneural" not in voice.lower():
        return False
    voice_locale = "-".join(voice.split("-")[:2])
    requested = base_language(language)
    primary = base_language(voice_locale)
    return bool(requested and primary and requested != primary)


def synthesis_attempt_rate(base_rate: str, attempt: int) -> str:
    """Return the prosody rate for one retry attempt.

    The first attempt uses the caller's rate verbatim. Retries alternate a
    small speed offset around it, so a multilingual voice that fell back to
    its primary locale gets a genuinely different prosody instead of the same
    request repeated. The offset stays small: it is a retry perturbation, not
    an editorial speed change.
    """
    base_rate = str(base_rate or "").strip()
    if attempt <= 1:
        return base_rate
    base = 0
    if base_rate: 
        try:
            base = int(base_rate.rstrip("%"))
        except ValueError:
            base = 0
    offsets = (6, -6, 12, -12)
    offset = offsets[(attempt - 2) % len(offsets)]
    value = base + offset
    return f"{value:+d}%"


def language_detection_matches(
    expected_language: str,
    result: Dict[str, Any],
) -> Tuple[bool, Optional[str], float]:
    """Accept the requested language, reject a different one.

    The detector's *label* is the authoritative signal. Its absolute
    probability is not calibrated on short narration chunks: on 2026-12-03
    correct Italian was reported as ``detected it (0.43)``-``(0.46)`` and the
    old 0.60 floor rejected it, which cost a full synthesis+ASR retry loop for
    audio that was already right. A probability floor may therefore never veto
    the requested language; only a different detected language fails closed.
    The probability stays in the return value for observability.
    """
    detected = base_language(result.get("language", "")) or None
    try:
        probability = float(result.get("probability", 0.0))
    except (TypeError, ValueError):
        probability = 0.0
    probability = max(0.0, min(1.0, probability))
    return (
        detected == base_language(expected_language),
        detected,
        probability,
    )
