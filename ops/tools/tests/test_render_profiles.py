"""Tests for the canonical render profiles and builder anti-drift wiring."""
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "scripts"))
from render_profiles import load_render_profile  # noqa: E402


def test_light_profile_is_clean_and_light():
    profile = load_render_profile("light")
    assert profile["profile"] == "light"
    assert profile["background"]["mode"] == "blur_source"
    assert profile["background"]["blur_px"] <= 10
    assert profile["effects"] == [
        {"type": "vignette", "amount": 0.10, "radius": 0.90, "softness": 0.70}
    ]


def test_builders_use_canonical_profile_not_episode_effects():
    root = pathlib.Path(__file__).resolve().parents[3] / "ops" / "jobs"
    for rel in (
        "mayweather_debt_trilogy_20261226/build_payloads.py",
        "jake_paul_retirement_trilogy_20261226/build_payloads.py",
    ):
        text = (root / rel).read_text(encoding="utf-8")
        assert 'load_render_profile("light")' in text
        assert '"effect_profile": render_profile["profile"]' in text
        assert '"effects": ep["effects"]' not in text
