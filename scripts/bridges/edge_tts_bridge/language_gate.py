"""Language validation for cross-locale Edge multilingual voices."""

from typing import Any, Dict, Optional, Tuple


# A long narration can contain dozens of independently synthesized chunks.
# Three bounded attempts keep the per-chunk false-failure probability low while
# still failing closed if Edge stays wrong. The old budget of 12 multiplied a
# DETERMINISTIC mismatch (a cross-locale voice that cannot speak the requested
# language) by twelve synthesis+ASR passes per chunk; on 2026-12-03 that turned
# one Italian scene into several minutes of serialized CPU work and starved the
# whole TTS bridge. Fail fast, then let the provider policy decide.
MAX_SYNTHESIS_ATTEMPTS = 3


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
    # The production Italian narration voice is the user-selected Remy
    # multilingual voice. The local language detector consistently labels
    # some Italian Remy renders as French, rejecting usable speech after three
    # attempts. Keep the explicit voice selection and requested language as
    # the authority for this one configured pairing; all other cross-locale
    # multilingual voices remain fail-closed.
    if requested == "it" and voice.lower() == "fr-fr-remymultilingualneural":
        return False
    return bool(requested and primary and requested != primary)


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
