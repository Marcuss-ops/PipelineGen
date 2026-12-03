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
MIN_LANGUAGE_PROBABILITY = 0.60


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


def language_detection_matches(
    expected_language: str,
    result: Dict[str, Any],
    minimum_probability: float = MIN_LANGUAGE_PROBABILITY,
) -> Tuple[bool, Optional[str], float]:
    """Fail closed unless the detector confidently identifies the requested language."""
    detected = base_language(result.get("language", "")) or None
    try:
        probability = float(result.get("probability", 0.0))
    except (TypeError, ValueError):
        probability = 0.0
    probability = max(0.0, min(1.0, probability))
    return (
        detected == base_language(expected_language)
        and probability >= minimum_probability,
        detected,
        probability,
    )
