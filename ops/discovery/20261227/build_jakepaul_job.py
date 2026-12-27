#!/usr/bin/env python3
"""Build the clips_youtube_jakepaul_20261227 job from the structured clip JSON."""
from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
SRC = ROOT / "ops" / "discovery" / "20261227" / "jake_paul_clips_structured.json"
JOB = ROOT / "ops" / "jobs" / "clips_youtube_jakepaul_20261227"
VIDEO_ID = "5X_nSK-fIBA"
FOLDER_ID = "1SpiUVgxCehEq1KrFtflZ0oAUp2okGA8w"  # Clips/Boxe/Jake Paul vs KSI

BATCH = {
    "schema_version": 1,
    "batch_id": "clips_youtube_jakepaul_20261227",
    "editorial": {
        "subject": "Jake Paul — retrocessione promessa ritiro, KO Doumbe, confronto KSI e ricostruzione (Finn Boxing News)",
        "fallback_prefix": "JakePaul",
        "language": "en",
        "people": ["Jake Paul", "Cedric Doumbe", "KSI", "Anthony Joshua", "Teddy Roosevelt"],
        "keywords": ["Jake Paul retirement", "Doumbe knockout", "left hook", "KSI challenge",
                     "Coca-Cola Arena Dubai", "broken jaw", "post-fight interview", "copyright yes"],
    },
    "discovery": {"exclude_known": True, "require_original_transcript": True},
    "limits": {
        "max_segments_per_video": 40,
        "clip_max_s": 40,
        "hook_max_s": 15,
        "micro_max_s": 15,
        "subfolder_prefix": "20261227-clips-",
    },
    "copyright": {"zoom_percent": 5, "mirror": True, "old_tv_audio": True},
    "verification": {
        "inventory_scope": "batch_subset",
        "require_drive": True,
        "require_index": True,
        "allow_missing_receipt": False,
    },
    "revision": 1,
}

SOURCES = {
    "jakepaul": {
        "celebrity": "Jake Paul",
        "channel": "Finn - Boxing News",
        "channels": ["Finn - Boxing News"],
        "folder_id": FOLDER_ID,
        "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en",
        "keywords": BATCH["editorial"]["keywords"],
        "video_ids": [VIDEO_ID],
        "urls": [f"https://www.youtube.com/watch?v={VIDEO_ID}"],
        "titles": ["JAKE PAUL BREAKS SILENCE AFTER BRUTAL DOUMBE KO! Vows to Fight On & Eyes KSI!"],
        "durations": [474],
        "upload_dates": ["20261226"],
    }
}


def main() -> None:
    data = json.loads(SRC.read_text(encoding="utf-8"))
    clips, hooks, micro = [], [], []
    for c in data["clips"]:
        row = {k: c[k] for k in ("start", "end", "topic", "vector_description", "summary")}
        if c["topic"].startswith("Hook"):
            row["hook_id"] = len(hooks) + 1
            hooks.append(row)
        elif c["topic"].startswith("Microclip"):
            row["micro_id"] = len(micro) + 1
            micro.append(row)
        else:
            row["clip_id"] = len(clips) + 1
            clips.append(row)

    title = data["title"].split(" — ")[0]
    editorial = {
        "group": "jakepaul",
        "celebrity": "Jake Paul",
        "channel": "Finn - Boxing News",
        "source_channel": "Finn - Boxing News",
        "title": title,
        "source_title": title,
        "video_url": data["video_url"],
        "folder_id": FOLDER_ID,
        "subfolder_name": f"20261227-clips-{VIDEO_ID} - {title}".replace("/", "-"),
        "max_clip": 40,
        "mentioned_people": BATCH["editorial"]["people"],
        "speakers": [],
        "editorial_topics": ["jake paul", "doumbe", "ksi", "retirement promise", "knockout",
                             "coca-cola arena dubai", "left hook", "anthony Joshua",
                             "teddy Roosevelt", "copyright yes"],
        "clips": clips,
        "hooks": hooks,
        "micro": micro,
        "duration_s": 474,
    }

    (JOB / "editorial").mkdir(parents=True, exist_ok=True)
    (JOB / "batch.json").write_text(json.dumps(BATCH, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    (JOB / "sources.json").write_text(json.dumps(SOURCES, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    (JOB / "editorial" / f"jakepaul-{VIDEO_ID}.json").write_text(
        json.dumps(editorial, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"job={JOB} clips={len(clips)} hooks={len(hooks)} micro={len(micro)}")


if __name__ == "__main__":
    main()
