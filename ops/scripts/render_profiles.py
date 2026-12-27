#!/usr/bin/env python3
"""Shared render effect profiles for longform payload builders.

One canonical JSON owns the visual effect stack so builders cannot silently
diverge from the payload that was actually rendered. The kernel still enforces
the same profile with ValidateVideoClipEffectProfile.
"""
from __future__ import annotations

import copy
import json
from pathlib import Path

_CANONICAL = Path(__file__).resolve().parents[1] / "jobs" / "canonical" / "render_profiles.json"


def load_render_profile(name: str) -> dict:
    data = json.loads(_CANONICAL.read_text(encoding="utf-8"))
    if name not in data:
        raise ValueError(f"unknown render profile {name!r}; available: {sorted(data)}")
    return copy.deepcopy(data[name])
