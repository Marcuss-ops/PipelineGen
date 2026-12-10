#!/usr/bin/env python3
"""Build the two companion Sauce Walka longform payloads.

Both episodes use the same 67-segment shape as the extended arrest cut:
8 intro clips + 8 comments, 17 narrated chapters + 17 full clips, and
17 closing passages at 125 words each. The shared builder in
sauce_walka_rappers_react_20261210 owns the render/audio contract, so the
three videos cannot drift visually.
"""
from __future__ import annotations

import argparse
import importlib.util
import json
import re
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parent
COMMON_PATH = (
    ROOT.parent / "sauce_walka_rappers_react_20261210" / "build_payload.py"
)
SPEC = importlib.util.spec_from_file_location("common_build", COMMON_PATH)
if SPEC is None or SPEC.loader is None:
    raise SystemExit(f"cannot load shared builder at {COMMON_PATH}")
common = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(common)

WINDOW_RE = re.compile(r"^yt_([A-Za-z0-9_-]{11})_(\d+)_(\d+)_v1$")
EPILOGUE_WORDS = 145


def check_windows(entries: list[dict]) -> None:
    """Reject overlapping source windows inside one episode."""
    windows: dict[str, list[tuple[int, int, str]]] = defaultdict(list)
    for entry in entries:
        match = WINDOW_RE.match(entry["id"])
        if match is None:
            raise SystemExit(f"unparseable clip id {entry['id']}")
        source, start, end = match.group(1), int(match.group(2)), int(match.group(3))
        if end <= start:
            raise SystemExit(f"non-positive window in {entry['id']}")
        windows[source].append((start, end, entry["id"]))
    for source, spans in windows.items():
        spans.sort()
        for (a_start, a_end, a_id), (b_start, _b_end, b_id) in zip(
            spans, spans[1:]
        ):
            if b_start < a_end:
                raise SystemExit(
                    f"overlapping windows in {source}: {a_id} and {b_id}"
                )


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--verify", action="store_true")
    args = parser.parse_args()

    data = json.loads((ROOT / "series.json").read_text())
    payload_dir = ROOT / "payloads"
    payload_dir.mkdir(exist_ok=True)

    for episode in data["episodes"]:
        key = episode["key"]
        intro, body = episode["intro"], episode["body"]
        if len(intro) != 8 or len(body) != 17:
            raise SystemExit(
                f"{key}: expected 8 intro + 17 body, got {len(intro)}+{len(body)}"
            )
        check_windows(intro + body)

        common.CORRELATION_ID = episode["correlation_id"]
        common.PROJECT = episode["project"]
        common.TITLE = episode["title"]
        common.STYLE = episode["style"]
        common.SOURCE_TOPIC = episode["source_topic"]
        common.SOURCE_TEXT = episode["source_text"]
        common.RENDER_SUBFOLDER = episode["correlation_id"]
        common.EPILOGUE_WORDS = EPILOGUE_WORDS

        if args.verify:
            print(f"verify {key}")
            common.verify_clips(intro + body)

        payload = common.build_payload(intro, body)
        out = payload_dir / f"{episode['correlation_id']}.generate.json"
        out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")

        params = payload["items"][0]["script_params"]
        clips_ms = sum(entry["duration_ms"] for entry in intro + body)
        estimated = clips_ms / 1000 + params["target_words"] / 3.134
        print(
            f"wrote {out}\n"
            f"  clips={len(intro) + len(body)} segments={len(params['segments'])} "
            f"clip_s={clips_ms / 1000:.0f} target_words={params['target_words']} "
            f"est_min={estimated / 60:.1f}"
        )


if __name__ == "__main__":
    main()
