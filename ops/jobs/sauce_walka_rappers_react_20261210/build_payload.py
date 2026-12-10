#!/usr/bin/env python3
"""Build the English Sauce Walka reaction longform payload.

The job mirrors the Totti/Ilary r11 structure: eight short intro clips with a
single 45-word comment each, twelve narrated chapters followed by the full
clip, and twelve closing passages that recap every story clip. All source
clips are certified catalog assets already present on Drive.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent
PAYLOAD_DIR = ROOT / "payloads"
CORRELATION_ID = "sauce-walka-rappers-react-20261210"
PROJECT = "sauce_walka_rappers_react_20261210"
TITLE = "Rappers React To Sauce Walka's Arrest"
TITLE_R5 = "Rappers React To Sauce Walka's Arrest (Extended)"
MODEL = "gemma4:e4b"
VOICEOVER_FOLDER_ID = "1wFhLmyyIH5rKSbtQuCuua9a2LKQymA8A"
RENDER_FOLDER_ID = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
RENDER_SUBFOLDER = CORRELATION_ID

DISABLED_OVERLAYS = {
    "phrases": "disabled",
    "images": "disabled",
    "numbers": "disabled",
    "quotes": "disabled",
    "brand_text": "disabled",
    "maps": "disabled",
    "charts": "disabled",
    "recaps": "disabled",
    "titles": "disabled",
    "bullets": "disabled",
    "entities": "disabled",
}

SOURCE_TOPIC = (
    "Rap podcast hosts and commentators react to Sauce Walka's federal arrest "
    "on human-trafficking charges, the allegations in the indictment, and what "
    "the case could mean for his career."
)

SOURCE_TEXT = (
    "Factual brief. Sauce Walka, born Albert Walker, is a Houston rapper and "
    "the founder of The Sauce Factory. In December 2026 federal prosecutors "
    "unsealed an indictment charging him with sex trafficking and related "
    "offenses; reporting says the charges carry a mandatory minimum of 15 "
    "years and a possible life sentence. The indictment alleges that he "
    "charged a woman a $10,000 choose-up fee, took nearly $1 million of her "
    "earnings over about three years, directed her to sell content on "
    "OnlyFans and dance at Houston strip clubs, and used violence and threats, "
    "including strangling her and threatening her with a knife. It also cites "
    "his own livestream statements, including a Kick clip in which he rejects "
    "the GTA excuse. Commentators including Joe Budden, DJ Akademiks, Adam22 "
    "and Poetik Flakko discuss the case; some clips also cover his history "
    "with Drake, the 2025 Memphis shooting, and the life sentence of Sauce "
    "Lean. Every allegation must be attributed to the indictment, prosecutors "
    "or the commentator who states it; nothing is proven in court. Do not "
    "invent dates, quotes or details."
)

STYLE = (
    "English longform, about 25-30 minutes, chill pace. Open with eight "
    "consecutive micro-clips without intro narration, each followed by a "
    "single short comment. The body alternates twelve short narrated chapters "
    "and twelve full clips with original audio, with no duplicate descriptions "
    "after the clip. Close with twelve short reflective passages, one for each "
    "story clip, without a verdict. The thread is the reaction: podcast hosts "
    "and rap commentators trying to make sense of the arrest. Attribute every "
    "accusation to the indictment, prosecutors or the commentator who says it; "
    "never present it as an established fact. No private details beyond the "
    "public record, no minors' names, no invented reconstruction."
)

TONE = "Light, chill, respectful; reaction roundup, no verdict."

STYLE_R5 = (
    "English longform, about 40-44 minutes, chill pace. Open with eight "
    "consecutive micro-clips without intro narration, each followed by a "
    "single short comment. The body alternates seventeen short narrated "
    "chapters and seventeen full clips with original audio, with no duplicate "
    "descriptions after the clip. Close with seventeen reflective passages, "
    "one for each story clip, at least ten minutes in total, without a "
    "verdict. The thread is the reaction: podcast hosts and rap commentators "
    "trying to make sense of the arrest. Attribute every accusation to the "
    "indictment, prosecutors or the commentator who says it; never present "
    "it as an established fact. No private details beyond the public record, "
    "no minors' names, no invented reconstruction."
)

NAME_RULES = (
    "Name rules: write 'Sauce Walka' exactly (never 'Sauce Walker'), "
    "'Sauce Lean' (never 'Saul Sleen' or 'Saul Swalker'), "
    "'The Sauce Factory' (never \"Saul's Factory\"), 'Albert Walker' "
    "(not 'Albert Mondane'), 'Peso Peso' (never 'Paiso Paiso'), and "
    "'sex trafficking' (never 'S-trafficking'). Keep these spellings in "
    "every sentence."
)

EPILOGUE_RULES = (
    "Write a fresh closing reflection, not a summary; do not repeat the "
    "chapter's facts verbatim."
)

# r4 uses 40-word closings. The extended cut raises this to 125 so the
# seventeen closing passages run at least ten minutes.
EPILOGUE_WORDS = 40


def clip_window(clip_id: str) -> tuple[str, int, int] | None:
    m = re.match(r"^yt_([A-Za-z0-9_-]{11})_(\d+)_(\d+)_v1$", clip_id)
    if not m:
        return None
    return m.group(1), int(m.group(2)), int(m.group(3))


def load_clips(
    path: Path | None = None, expected_body: int = 12
) -> tuple[list[dict], list[dict]]:
    clips = json.loads((path or ROOT / "clips.json").read_text())
    intro = [c for c in clips if c["role"] == "intro"]
    body = [c for c in clips if c["role"] == "body"]
    if len(intro) != 8:
        raise SystemExit(f"expected 8 intro clips, found {len(intro)}")
    if len(body) != expected_body:
        raise SystemExit(
            f"expected {expected_body} body clips, found {len(body)}"
        )
    ids = [c["id"] for c in clips]
    if len(ids) != len(set(ids)):
        raise SystemExit("duplicate clip ids in clips.json")
    windows: dict[str, list[tuple[int, int]]] = {}
    for c in clips:
        parsed = clip_window(c["id"])
        if parsed is None:
            raise SystemExit(f"unparseable clip id {c['id']}")
        source, start, end = parsed
        if end <= start:
            raise SystemExit(f"non-positive window in {c['id']}")
        if int(c["duration_ms"]) != (end - start) * 1000:
            raise SystemExit(
                f"{c['id']}: duration_ms {c['duration_ms']} != window {(end-start)*1000}"
            )
        windows.setdefault(source, []).append((start, end))
    for source, spans in windows.items():
        spans.sort()
        for (a_start, a_end), (b_start, b_end) in zip(spans, spans[1:]):
            if b_start < a_end:
                raise SystemExit(
                    f"overlapping windows in {source}: {a_start}-{a_end} and {b_start}-{b_end}"
                )
    return intro, body


def overlay_disabled() -> dict[str, str]:
    return dict(DISABLED_OVERLAYS)


def build_segments(intro: list[dict], body: list[dict]) -> tuple[list[dict], int]:
    segments: list[dict] = []
    total_words = 0

    for i, clip in enumerate(intro, start=1):
        segments.append(
            {
                "id": f"intro-clip-{i:02d}",
                "kind": "clip",
                "topic": clip["topic"],
                "clip_ids": [clip["id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(clip["duration_ms"]),
                "overlay_categories": overlay_disabled(),
            }
        )
        segments.append(
            {
                "id": f"intro-comment-{i:02d}",
                "kind": "narration",
                "topic": clip["topic"],
                "source_text": f"{clip['comment_source']} {NAME_RULES}",
                "target_words": 45,
                "clip_ids": [clip["id"]],
            }
        )
        total_words += 45

    for i, clip in enumerate(body, start=1):
        segments.append(
            {
                "id": f"chapter-{i:02d}",
                "kind": "narration",
                "topic": clip["topic"],
                "source_text": f"{clip['chapter_source']} {NAME_RULES}",
                "target_words": 100,
                "clip_ids": [clip["id"]],
            }
        )
        segments.append(
            {
                "id": f"chapter-clip-{i:02d}",
                "kind": "clip",
                "topic": clip["clip_topic"],
                "clip_ids": [clip["id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(clip["duration_ms"]),
                "overlay_categories": overlay_disabled(),
            }
        )
        total_words += 100

    for i, clip in enumerate(body, start=1):
        epilogue_source = clip["epilogue_source"].replace(
            "Write a 40-word", f"Write a {EPILOGUE_WORDS}-word"
        )
        segments.append(
            {
                "id": f"epilogue-{i:02d}",
                "kind": "narration",
                "topic": clip["epilogue_topic"],
                "source_text": (
                    f"{epilogue_source} {EPILOGUE_RULES} {NAME_RULES}"
                ),
                "target_words": EPILOGUE_WORDS,
                "clip_ids": [clip["id"]],
            }
        )
        total_words += EPILOGUE_WORDS

    return segments, total_words


def build_payload(intro: list[dict], body: list[dict]) -> dict:
    segments, target_words = build_segments(intro, body)
    if len(segments) > 100:
        raise SystemExit(f"{len(segments)} segments exceeds the deployed cap of 100")
    min_words = int(target_words * (0.8 if EPILOGUE_WORDS > 40 else 0.7))
    clip_ids = [c["id"] for c in intro] + [c["id"] for c in body]
    return {
        "version": 3,
        "preset": "custom",
        "correlation_id": CORRELATION_ID,
        "force_refresh": True,
        "final_job": True,
        "items": [
            {
                "id": CORRELATION_ID,
                "project": PROJECT,
                "title": TITLE,
                "language": "en",
                "model": MODEL,
                "tone": TONE,
                "style": STYLE,
                "source": {
                    "type": "clips",
                    "topic": SOURCE_TOPIC,
                    "source_text": SOURCE_TEXT,
                    "clip_ids": clip_ids,
                    "num_clips": len(clip_ids),
                    "ordering_strategy": "input_order",
                    "grounding_policy": "clips_primary",
                    "fallback_policy": "strict",
                },
                "script_params": {
                    "target_words": target_words,
                    "min_words": min_words,
                    "segment_words": 100,
                    "concurrency": 5,
                    "segments": segments,
                },
                "overlay_background": {
                    "kind": "color",
                    "color": [0.02, 0.02, 0.04, 1],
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
                    "render": {
                        "enabled": True,
                        "drive_folder_id": RENDER_FOLDER_ID,
                        "drive_subfolder_name": RENDER_SUBFOLDER,
                        "render_concurrency": 3,
                        "background": {
                            "mode": "blur_source",
                            "blur_px": 30,
                            "zoom": 1.1,
                        },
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
                        "effects": [
                            {"type": "glitch", "amount": 0.12, "seed": 7}
                        ],
                    },
                    "publish_final_video_to_drive": True,
                    "delivery": {"drive": "required"},
                },
                "audio": {
                    "mode": "COMBINED_TIMELINE",
                    "voiceover_languages": ["en"],
                    "timing": {
                        "mode": "required",
                        "boundary": "word",
                        "formats": ["json", "srt", "vtt"],
                    },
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
                "media_plan": {
                    "mode": "hybrid",
                    "provider_policy": {
                        "youtube": "disabled",
                        "internet_images": "disabled",
                        "image_generation": "disabled",
                        "artlist": "disabled",
                    },
                    "cache": {"read": True, "write": True},
                    "materialization": {
                        "mode": "selected",
                        "upload_to_drive": True,
                        "wait_for_ready": True,
                    },
                    "planner": {"candidate_limit": 16, "max_images_per_scene": 0},
                    "include_trace": True,
                },
                "overlay_categories": overlay_disabled(),
            }
        ],
    }


def verify_clips(clips: list[dict]) -> None:
    base = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
    token = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
    if not token:
        raise SystemExit("--verify requires VELOX_ADMIN_TOKEN (use scripts/with-velox-auth)")
    failures: list[str] = []
    for clip in clips:
        req = urllib.request.Request(
            f"{base}/api/assets/operator/assets/{clip['id']}",
            headers={"Authorization": f"Bearer {token}"},
        )
        try:
            with urllib.request.urlopen(req, timeout=30) as response:
                data = json.load(response)
        except urllib.error.HTTPError as exc:
            failures.append(f"{clip['id']}: HTTP {exc.code}")
            continue
        except urllib.error.URLError as exc:
            failures.append(f"{clip['id']}: {exc.reason}")
            continue
        duration = int(data.get("duration_ms") or 0)
        problems = []
        if not data.get("assembly_ready"):
            problems.append("assembly_ready=false")
        if data.get("index_state") != "INDEXED":
            problems.append(f"index_state={data.get('index_state')}")
        if not data.get("has_drive_file"):
            problems.append("has_drive_file=false")
        if abs(duration - int(clip["duration_ms"])) > 250:
            problems.append(
                f"duration {duration} != declared {clip['duration_ms']}"
            )
        if problems:
            failures.append(f"{clip['id']}: {', '.join(problems)}")
        else:
            print(
                f"OK  {clip['id']:42} {duration:6} ms  "
                f"{data.get('index_state'):9} drive=yes"
            )
    if failures:
        print("\nFAILED CLIP VERIFICATION:", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
        raise SystemExit(1)
    print(f"\nall {len(clips)} clips certified, indexed and present on Drive")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--verify", action="store_true")
    parser.add_argument(
        "--r2",
        action="store_true",
        help="build the corrected rerun with new correlation/project/subfolder",
    )
    parser.add_argument(
        "--r3",
        action="store_true",
        help="build the second corrected rerun with new identity",
    )
    parser.add_argument(
        "--r4",
        action="store_true",
        help="build the final epilogue-clean rerun with new identity",
    )
    parser.add_argument(
        "--r5",
        action="store_true",
        help="build the extended 25-clip cut with long epilogue",
    )
    parser.add_argument(
        "--r6",
        action="store_true",
        help="rebuild the extended cut after the r5 render-set failure",
    )
    parser.add_argument(
        "--r7",
        action="store_true",
        help="push the extended epilogue past ten minutes",
    )
    parser.add_argument(
        "--r7b",
        action="store_true",
        help="resubmit the r7 cut after the cancelled queue attempt",
    )
    parser.add_argument(
        "--clips",
        type=Path,
        default=None,
        help="clip manifest (defaults to clips.json)",
    )
    args = parser.parse_args()

    global CORRELATION_ID, PROJECT, RENDER_SUBFOLDER, TITLE, STYLE
    global EPILOGUE_WORDS
    if args.r2:
        CORRELATION_ID = f"{CORRELATION_ID}-r2"
        PROJECT = f"{PROJECT}_r2"
        RENDER_SUBFOLDER = CORRELATION_ID
    if args.r3:
        CORRELATION_ID = f"{CORRELATION_ID}-r3"
        PROJECT = f"{PROJECT}_r3"
        RENDER_SUBFOLDER = CORRELATION_ID
    if args.r4:
        CORRELATION_ID = f"{CORRELATION_ID}-r4"
        PROJECT = f"{PROJECT}_r4"
        RENDER_SUBFOLDER = CORRELATION_ID
    if args.r5:
        CORRELATION_ID = f"{CORRELATION_ID}-r5"
        PROJECT = f"{PROJECT}_r5"
        RENDER_SUBFOLDER = CORRELATION_ID
        TITLE = TITLE_R5
        STYLE = STYLE_R5
        EPILOGUE_WORDS = 125
    if args.r6:
        CORRELATION_ID = f"{CORRELATION_ID}-r6"
        PROJECT = f"{PROJECT}_r6"
        RENDER_SUBFOLDER = CORRELATION_ID
        TITLE = TITLE_R5
        STYLE = STYLE_R5
        EPILOGUE_WORDS = 145
    if args.r7:
        CORRELATION_ID = f"{CORRELATION_ID}-r7"
        PROJECT = f"{PROJECT}_r7"
        RENDER_SUBFOLDER = CORRELATION_ID
        TITLE = TITLE_R5
        STYLE = STYLE_R5
        EPILOGUE_WORDS = 155
    if args.r7b:
        CORRELATION_ID = f"{CORRELATION_ID}-r7b"
        PROJECT = f"{PROJECT}_r7b"
        RENDER_SUBFOLDER = CORRELATION_ID
        TITLE = TITLE_R5
        STYLE = STYLE_R5
        EPILOGUE_WORDS = 155

    extended = args.r5 or args.r6 or args.r7 or args.r7b
    expected_body = 17 if extended else 12
    clips_path = args.clips or ROOT / (
        "clips-r5.json" if extended else "clips.json"
    )
    intro, body = load_clips(clips_path, expected_body)
    clips = intro + body
    if args.verify:
        verify_clips(clips)

    payload = build_payload(intro, body)
    PAYLOAD_DIR.mkdir(exist_ok=True)
    out = PAYLOAD_DIR / f"{CORRELATION_ID}.generate.json"
    out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")

    item = payload["items"][0]
    params = item["script_params"]
    kinds: dict[str, int] = {}
    for segment in params["segments"]:
        kinds[segment["kind"]] = kinds.get(segment["kind"], 0) + 1
    print(f"wrote {out}")
    print(
        f"segments={len(params['segments'])} {kinds} "
        f"target_words={params['target_words']} min_words={params['min_words']}"
    )
    print(
        f"clips={item['source']['num_clips']} "
        f"intro={len(intro)} body={len(body)}"
    )


if __name__ == "__main__":
    main()
