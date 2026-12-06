"""Small compatibility fixes for the Microsoft Edge TTS service migration.

Keep the service endpoint and Italian SSML language fixes at the bridge
boundary, so both the persistent sidecar and legacy CLI use the same settings
without editing site-packages.
"""

from datetime import timezone
from email.utils import parsedate_to_datetime
from importlib import import_module
from typing import Optional

from edge_tts.constants import TRUSTED_CLIENT_TOKEN
from edge_tts.drm import DRM


def _mkssml_with_requested_language(communicate_module):
    """Set the SSML root locale from the request for Remy's Italian output."""
    original = getattr(communicate_module, "_velox_original_mkssml", None)
    if original is None:
        original = communicate_module.mkssml
        communicate_module._velox_original_mkssml = original

    def build(config, escaped_text):
        ssml = original(config, escaped_text)
        locale = getattr(config, "_velox_xml_language", "")
        if locale:
            return ssml.replace("xml:lang='en-US'", f"xml:lang='{locale}'", 1)
        return ssml

    communicate_module.mkssml = build


def _parse_http_date(value: str) -> Optional[float]:
    """Parse an HTTP Date header independently of the process locale."""
    try:
        parsed = parsedate_to_datetime(value)
    except (TypeError, ValueError, IndexError):
        return None
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=timezone.utc)
    return parsed.timestamp()


def apply_edge_tts_compat() -> None:
    """Route synthesis to the current Microsoft host and fix SSML locale."""
    communicate_module = import_module("edge_tts.communicate")
    communicate_module.WSS_URL = (
        "wss://api.msedgeservices.com/tts/cognitiveservices/websocket/v1"
        f"?Ocp-Apim-Subscription-Key={TRUSTED_CLIENT_TOKEN}"
    )
    DRM.parse_rfc2616_date = staticmethod(_parse_http_date)
    _mkssml_with_requested_language(communicate_module)


def set_request_language(communicate, language: str) -> None:
    """Tell the multilingual Remy voice to synthesize Italian as Italian."""
    if str(language or "").strip().lower().split("-", 1)[0] != "it":
        return
    config = getattr(communicate, "tts_config", None)
    if config is not None:
        config._velox_xml_language = "it-IT"
