"""Language validation for cross-locale Edge multilingual voices."""

from typing import Any, Dict, Optional, Tuple


# A long narration can contain dozens of independently synthesized chunks.
# Twelve bounded attempts keep the per-chunk false-failure probability low
# across the complete episode while still failing closed if Edge stays wrong.
MAX_SYNTHESIS_ATTEMPTS = 12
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
