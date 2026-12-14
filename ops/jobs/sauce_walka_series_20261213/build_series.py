#!/usr/bin/env python3
"""Build the four Sauce Walka longform payloads (2026-12-13).

Shape per episode: 5 intro micro-clips + 5 comments, 18 narrated chapters +
18 full clips with original audio, 18 closing passages (145 words) whose
visual comes from the SauceWalka stock folder, and no silent outro.

The epilogue is stock-backed on purpose: `output.stock_bindings` names one
indexed 5 s clip of the stock folder per closing passage, exactly like the
Saviano/Contorno cut, so the same footage is reused as stock instead of a
second localized render. `media_mode: mixed` keeps the clip binding and the
stock binding on the same item.

Run: scripts/with-velox-auth python3 ops/jobs/sauce_walka_series_20261213/build_series.py
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
POOL = json.loads((ROOT / "clips_pool.json").read_text())
FACTS = json.loads((ROOT / "clips_en.json").read_text())
SERIES = json.loads((ROOT / "series.json").read_text())

STOCK_CATALOG = json.loads(Path("/tmp/sw_stock_catalog.json").read_text())
STOCK_FOLDER_ID = "1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb"
STOCK_FOLDER_LINK = f"https://drive.google.com/drive/folders/{STOCK_FOLDER_ID}"

MODEL = "gemma4:e4b"
VOICEOVER_FOLDER_ID = "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A"
RENDER_FOLDER_ID = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"

EPILOGUE_WORDS = 175
COMMENT_WORDS = 45
CHAPTER_WORDS = 160

NAME_RULES = (
    "Name rules: write 'Sauce Walka' exactly (never 'Sauce Walker'), "
    "'Sauce Lean' (never 'Saul Sleen'), 'The Sauce Factory' (never "
    "'Saul's Factory'), 'Albert Walker Mondane' the first time and then "
    "'the rapper', 'The Sauce Factory' or 'TSF', and 'sex trafficking' "
    "(never 'S-trafficking')."
)

DISABLED_OVERLAYS = {
    key: "disabled"
    for key in (
        "phrases", "images", "numbers", "quotes", "brand_text", "maps",
        "charts", "recaps", "titles", "bullets", "entities",
    )
}

WINDOW_RE = re.compile(r"^yt_([A-Za-z0-9_-]{11})_(\d+)_(\d+)_v1$")


def fact(clip_id: str) -> dict:
    try:
        return FACTS[clip_id]
    except KeyError:
        raise SystemExit(f"{clip_id}: missing from clips_en.json") from None


def verify_clip(clip_id: str) -> dict:
    row = POOL.get(clip_id)
    if row is None:
        raise SystemExit(f"{clip_id}: missing from clips_pool.json")
    for key, wanted in (
        ("assembly_ready", True),
        ("index_state", "INDEXED"),
        ("has_drive_file", True),
    ):
        if row.get(key) != wanted:
            raise SystemExit(f"{clip_id}: {key}={row.get(key)!r}, want {wanted!r}")
    declared = int(fact(clip_id)["duration_ms"])
    if abs(int(row["duration_ms"]) - declared) > 250:
        raise SystemExit(f"{clip_id}: pool {row['duration_ms']} != declared {declared}")
    return row


def check_windows(clip_ids: list[str]) -> None:
    spans: dict[str, list[tuple[int, int, str]]] = {}
    for clip_id in clip_ids:
        match = WINDOW_RE.match(clip_id)
        if match is None:
            raise SystemExit(f"unparseable clip id {clip_id}")
        source, start, end = match.group(1), int(match.group(2)), int(match.group(3))
        if end <= start:
            raise SystemExit(f"non-positive window in {clip_id}")
        spans.setdefault(source, []).append((start, end, clip_id))
    for source, items in spans.items():
        items.sort()
        for (a_start, a_end, a_id), (b_start, _b_end, b_id) in zip(items, items[1:]):
            if b_start < a_end:
                raise SystemExit(
                    f"overlapping windows in {source}: {a_id} and {b_id}"
                )


def stock_clips(count: int) -> list[dict]:
    items = [
        item
        for item in STOCK_CATALOG["items"]
        if item.get("assembly_ready") is True
        and int(item.get("duration_ms") or 0) > 0
    ]
    items.sort(key=lambda item: item["asset_id"])
    if len(items) < count:
        raise SystemExit(f"stock folder has {len(items)} usable clips, need {count}")
    # Spread the picks over the folder instead of taking the alphabetical head.
    step = len(items) / count
    picked = [items[int(index * step)] for index in range(count)]
    return picked


def source_title(clip_id: str) -> str:
    return POOL[clip_id].get("source_title") or "Sauce Walka case coverage"


def build_segments(episode: dict) -> tuple[list[dict], int]:
    segments: list[dict] = []
    total_words = 0

    for number, entry in enumerate(episode["intro"], start=1):
        clip_id = entry["id"]
        row = verify_clip(clip_id)
        summary = fact(clip_id)["summary"]
        segments.append(
            {
                "id": f"intro-clip-{number:02d}",
                "kind": "clip",
                "topic": entry["topic"],
                "clip_ids": [clip_id],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(row["duration_ms"]),
                "overlay_categories": dict(DISABLED_OVERLAYS),
            }
        )
        segments.append(
            {
                "id": f"intro-comment-{number:02d}",
                "kind": "narration",
                "topic": entry["topic"],
                "source_text": (
                    f"Write a {COMMENT_WORDS}-word English comment on the clip "
                    f"just shown. What the clip shows: {summary} Describe only "
                    f"what is seen and heard; no added accusations, no verdict. "
                    f"{NAME_RULES}"
                ),
                "target_words": COMMENT_WORDS,
                "clip_ids": [clip_id],
            }
        )
        total_words += COMMENT_WORDS

    for number, entry in enumerate(episode["body"], start=1):
        clip_id = entry["id"]
        row = verify_clip(clip_id)
        summary = fact(clip_id)["summary"]
        title = source_title(clip_id)
        segments.append(
            {
                "id": f"chapter-{number:02d}",
                "kind": "narration",
                "topic": entry["topic"],
                "source_text": (
                    f"Write a {CHAPTER_WORDS}-word English chapter about "
                    f"{entry['topic']}. The clip's catalog summary says: "
                    f"{summary} Attribute every claim to the reporting or the "
                    f"commentator who says it; do not present allegations as "
                    f"proven. Do not invent dates, names or details. The clip "
                    f"that follows comes from the coverage titled "
                    f"'{title}'. {NAME_RULES}"
                ),
                "target_words": CHAPTER_WORDS,
                "clip_ids": [clip_id],
            }
        )
        segments.append(
            {
                "id": f"chapter-clip-{number:02d}",
                "kind": "clip",
                "topic": entry["topic"],
                "clip_ids": [clip_id],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(row["duration_ms"]),
                "overlay_categories": dict(DISABLED_OVERLAYS),
            }
        )
        total_words += CHAPTER_WORDS

    stock = stock_clips(len(episode["body"]))
    bindings: list[dict] = []
    for number, entry in enumerate(episode["body"], start=1):
        segment_id = f"epilogue-{number:02d}"
        segments.append(
            {
                "id": segment_id,
                "kind": "narration",
                "topic": entry["epilogue_topic"],
                "source_text": (
                    f"Write a {EPILOGUE_WORDS}-word English closing note on "
                    f"{entry['epilogue_topic']}. Refer to the subject only as "
                    f"'the rapper' where possible; no new facts; calm, no "
                    f"verdict; do not repeat the chapter's facts verbatim. "
                    f"Develop two concrete points: what the clip showed and "
                    f"what is still unproven. Three short paragraphs. "
                    f"{NAME_RULES}"
                ),
                "target_words": EPILOGUE_WORDS,
            }
        )
        total_words += EPILOGUE_WORDS
        picked = stock[number - 1]
        bindings.append(
            {
                "scene_id": segment_id,
                "segment_id": segment_id,
                "asset_id": picked["asset_id"],
                "name": picked.get("name") or "",
                "source": "drive",
                "start_ms": 0,
                "end_ms": int(picked["duration_ms"]),
                "fallback": False,
            }
        )

    return segments, total_words, bindings


def build_payload(episode: dict) -> dict:
    clip_ids = [entry["id"] for entry in episode["intro"] + episode["body"]]
    check_windows(clip_ids)
    segments, target_words, bindings = build_segments(episode)
    target_words += 0
    if len(segments) > 100:
        raise SystemExit(f"{episode['key']}: {len(segments)} segments over cap 100")
    return {
        "version": 3,
        "preset": "custom",
        "correlation_id": episode["correlation_id"],
        "force_refresh": True,
        "final_job": True,
        "items": [
            {
                "id": episode["correlation_id"],
                "project": episode["project"],
                "title": episode["title"],
                "language": "en",
                "model": MODEL,
                "tone": "Calm, factual, direct; no verdict.",
                "style": episode["style"],
                "media_mode": "mixed",
                "source": {
                    "type": "clips",
                    "topic": episode["source_topic"],
                    "source_text": episode["source_text"],
                    "clip_ids": clip_ids,
                    "num_clips": len(clip_ids),
                    "ordering_strategy": "input_order",
                    "grounding_policy": "clips_primary",
                    "fallback_policy": "strict",
                },
                "script_params": {
                    "target_words": target_words,
                    "min_words": int(target_words * 0.8),
                    "segment_words": CHAPTER_WORDS,
                    "concurrency": 3,
                    "segments": segments,
                },
                "overlay_background": {"kind": "color", "color": [0.02, 0.02, 0.04, 1]},
                "audio": {
                    "mode": "COMBINED_TIMELINE",
                    "voiceover_languages": ["en"],
                    "timing": {"mode": "required", "boundary": "word", "formats": ["json", "srt", "vtt"]},
                    "mix_policy": "voiceover_with_ducked_clip",
                    "random_sfx_on_clip_start": True,
                    "background_music": [
                        {
                            "asset_id": "bgm4",
                            "end": "video_end",
                            "loop": True,
                            "gain_db": -26,
                            "fade_in_ms": 1200,
                            "fade_out_ms": 2000,
                            "duck_under_voiceover": True,
                            "duck_gain_db": -30,
                            "duck_attack_ms": 150,
                            "duck_release_ms": 600,
                        }
                    ],
                },
                "output": {
                    "languages": ["en"],
                    "tts_rate": "0%",
                    "save_to_db": True,
                    "generate_timeline": True,
                    "generate_metadata": True,
                    "extract_entities": "disabled",
                    "voiceover_enabled": "enabled",
                    "voiceover_group": "Velox Max",
                    "voiceover_folder_id": VOICEOVER_FOLDER_ID,
                    "stock_enabled": "enabled",
                    "stock_bindings": bindings,
                    "render": {
                        "enabled": True,
                        "drive_folder_id": RENDER_FOLDER_ID,
                        "drive_subfolder_name": episode["correlation_id"],
                        "render_concurrency": 2,
                        "background": {"mode": "blur_source", "blur_px": 30, "zoom": 1.1},
                        "subtitles": {
                            "enabled": True,
                            "mode": "burn",
                            "style": {
                                "font": "inter_bold",
                                "color": "#FFFFFF",
                                "position": "bottom_center",
                                "stroke": {"color": "#5B2BD9", "width": 3},
                                "shadow": {
                                    "color": "#000000",
                                    "opacity": 0.8,
                                    "blur_px": 6,
                                    "offset_x": 0,
                                    "offset_y": 3,
                                },
                            },
                        },
                        "foreground_scale_percent": 72,
                        "grid": {
                            "scope": "foreground",
                            "style": "lines",
                            "color": "#9B8CD8",
                            "spacing_px": 96,
                            "line_width_px": 1,
                            "opacity": 0.07,
                        },
                        "effects": episode["effects"],
                    },
                    "publish_final_video_to_drive": True,
                    "delivery": {"drive": "required"},
                },
                "media_plan": {
                    "mode": "hybrid",
                    "provider_policy": {
                        "youtube": "disabled",
                        "internet_images": "disabled",
                        "image_generation": "disabled",
                        "artlist": "disabled",
                    },
                    "cache": {"read": True, "write": True},
                    "materialization": {"mode": "selected", "upload_to_drive": True, "wait_for_ready": True},
                    "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
                    "include_trace": True,
                },
                "overlay_categories": dict(DISABLED_OVERLAYS),
            }
        ],
    }


def main() -> None:
    suffix = ""
    if len(sys.argv) > 1 and sys.argv[1].startswith("--suffix="):
        suffix = sys.argv[1].split("=", 1)[1].strip()
    out_dir = ROOT / "payloads"
    out_dir.mkdir(exist_ok=True)
    manifest = {"episodes": []}
    for episode in SERIES["episodes"]:
        if suffix:
            episode = dict(episode)
            episode["correlation_id"] = f"{episode['correlation_id']}-{suffix}"
            episode["project"] = f"{episode['project']}_{suffix}"
        payload = build_payload(episode)
        path = out_dir / f"{episode['correlation_id']}.generate.json"
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        params = payload["items"][0]["script_params"]
        clips_ms = sum(
            int(POOL[entry["id"]]["duration_ms"])
            for entry in episode["intro"] + episode["body"]
        )
        estimate_minutes = round(clips_ms / 60000 + params["target_words"] / 3.134 / 60, 1)
        manifest["episodes"].append(
            {
                "key": episode["key"],
                "title": episode["title"],
                "payload": str(path.relative_to(ROOT)),
                "correlation_id": episode["correlation_id"],
                "segments": len(params["segments"]),
                "clips": len(episode["intro"]) + len(episode["body"]),
                "intro_clips": len(episode["intro"]),
                "epilogue_parts": len(episode["body"]),
                "stock_bindings": len(payload["items"][0]["output"]["stock_bindings"]),
                "target_words": params["target_words"],
                "estimate_minutes": estimate_minutes,
            }
        )
        print(
            f"{episode['key']}: {len(params['segments'])} segments, "
            f"{len(episode['intro'])}+{len(episode['body'])} clips, "
            f"{params['target_words']} words, ~{estimate_minutes} min"
        )
    (ROOT / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n"
    )
    print(f"wrote {len(manifest['episodes'])} payloads in {out_dir}")


if __name__ == "__main__":
    main()
