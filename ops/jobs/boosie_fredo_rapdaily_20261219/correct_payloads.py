#!/usr/bin/env python3
"""Create corrected Boosie payload copies with topic-scoped clips and clip stock."""
import copy
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "payloads-corrected-20261220"
OUT.mkdir(exist_ok=True)

# These already processed Drive subfolders contain clips from the two relevant
# Vlad interviews. Episode 03 also has four exact Gee Money/Fredo clip assets.
ALLOW = {
    "boosie-fredo-01-family-ban-tbg-chain.generate.json": {
        "sources": {"vcFKZVzgXv4", "B0Y2v2zL8Xk"},
        "stock_folder": "13WTrQ08LtF4du7LjjOTnU8PAHMTVF4Gb",  # Fredo/Boosie interview clips
        "suffix": "v2",
    },
    "boosie-fredo-02-80k-loan-vladtv-war.generate.json": {
        "sources": {"vcFKZVzgXv4", "B0Y2v2zL8Xk"},
        "stock_folder": "1jphdXyn4y2TURd6LvW_fd3kc6_E3kkuB",  # Vlad's Boosie/Fredo clips
        "suffix": "v2",
    },
    "boosie-fredo-03-gee-money-baton-rouge-legacy.generate.json": {
        "sources": {"guH", "vcFKZVzgXv4", "B0Y2v2zL8Xk"},
        "stock_folder": "1CtqQVGHcHljhLIDeaD6Zk3Ivxf1OSTia",  # existing processed Fredo Bang clips subfolder
        "suffix": "v4",
    },
}

for filename, cfg in ALLOW.items():
    payload = json.loads((ROOT / "payloads" / filename).read_text())
    item = payload["items"][0]
    src = item["source"]
    allowed_sources = cfg["sources"]
    keep = lambda aid: aid.split("_")[1] in allowed_sources
    src["clip_ids"] = [aid for aid in src["clip_ids"] if keep(aid)]
    segs = []
    for seg in item["script_params"]["segments"]:
        ids = [aid for aid in seg.get("clip_ids", []) if keep(aid)]
        if seg.get("kind") == "clip":
            continue
        seg.pop("clip_ids", None)
        seg.pop("no_voiceover", None)
        segs.append(seg)
    item["script_params"]["segments"] = segs
    # Stock-only makes the already processed, topic-matched clips the visual
    # source. It also removes unrelated original clip audio from the timeline.
    item["media_mode"] = "stock_only"
    item["source"] = {
        "type": "text",
        "topic": src["topic"],
        "source_text": src["source_text"],
    }
    segment_words = sum(int(seg.get("target_words", 0) or 0) for seg in segs)
    item["script_params"]["target_words"] = segment_words
    item["script_params"]["min_total_words"] = max(1000, segment_words - 100)
    item["script_params"]["max_total_words"] = segment_words + 250
    item["output"]["stock_enabled"] = "enabled"
    target_segments = ["epilogo-finale"] + [
        seg["id"] for seg in segs
        if seg.get("kind") == "narration" and seg.get("id", "").startswith("cap-")
    ]
    item["output"]["stock_bindings"] = []
    for index, segment_id in enumerate(target_segments):
        binding = {
            "scene_id": segment_id,
            "segment_id": segment_id,
            "source": "drive",
            "start_ms": 0,
            "end_ms": 5000,
            "fallback": False,
        }
        if cfg.get("stock_folder"):
            folder_id = cfg["stock_folder"]
            binding["folder_id"] = folder_id
            binding["folder_link"] = "https://drive.google.com/drive/folders/" + folder_id
        else:
            asset_id = cfg["stock_assets"][index % len(cfg["stock_assets"])]
            binding.update(asset_id=asset_id, source="youtube", score=1.0)
        item["output"]["stock_bindings"].append(binding)
    # Stock-only has narration instead of source-audio cutaways. Keep the
    # generated final around the 7 minute length supported by this script.
    item["script_params"]["min_duration_ms"] = 360000
    item["script_params"]["max_duration_ms"] = 900000
    item["output"]["render"]["drive_subfolder_name"] += "-corretto-{}-20261220".format(cfg["suffix"])
    outpath = OUT / filename.replace(".generate.json", ".corrected.generate.json")
    outpath.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    print(outpath, "source_clip_candidates", len(src["clip_ids"]), "segments", len(segs),
          "stock_folder", cfg.get("stock_folder", ""), "stock_assets", len(cfg.get("stock_assets", [])))
