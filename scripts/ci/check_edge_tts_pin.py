#!/usr/bin/env python3
"""Fail a release gate when the pinned Edge TTS package trails PyPI."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path
from urllib.error import URLError
from urllib.request import urlopen


ROOT = Path(__file__).resolve().parents[2]
REQUIREMENTS = ROOT / "scripts" / "requirements-tts.txt"
PYPI_JSON = "https://pypi.org/pypi/edge-tts/json"
PIN_RE = re.compile(r"^edge-tts==([0-9]+(?:\.[0-9]+){1,3})$")


def version_tuple(raw: str) -> tuple[int, ...]:
    if not re.fullmatch(r"[0-9]+(?:\.[0-9]+){1,3}", raw):
        raise ValueError(f"unsupported Edge TTS version format: {raw!r}")
    return tuple(int(part) for part in raw.split("."))


def main() -> int:
    lines = REQUIREMENTS.read_text(encoding="utf-8").splitlines()
    matches = [PIN_RE.fullmatch(line.strip()) for line in lines]
    pins = [match.group(1) for match in matches if match]
    if len(pins) != 1:
        print(f"[edge-tts] expected one exact pin in {REQUIREMENTS}", file=sys.stderr)
        return 2

    pinned = pins[0]
    try:
        with urlopen(PYPI_JSON, timeout=15) as response:
            latest = json.load(response)["info"]["version"]
        pinned_tuple = version_tuple(pinned)
        latest_tuple = version_tuple(latest)
    except (OSError, URLError, KeyError, ValueError, json.JSONDecodeError) as exc:
        print(f"[edge-tts] cannot verify the PyPI release: {exc}", file=sys.stderr)
        return 2

    if pinned_tuple < latest_tuple:
        print(
            f"[edge-tts] stale pin: requirements-tts.txt has {pinned}; PyPI has {latest}. "
            "Update the pin and rebuild the TTS runtime before release.",
            file=sys.stderr,
        )
        return 1
    if pinned_tuple > latest_tuple:
        print(
            f"[edge-tts] pin {pinned} is newer than PyPI latest {latest}; verify the release source.",
            file=sys.stderr,
        )
        return 1

    print(f"[edge-tts] pin is current: {pinned}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
