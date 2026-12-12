#!/usr/bin/env python3
"""Build the per-case expect files from the gold labels and the payloads.

The expect file is the runtime contract of editorial_runtime_cert.sh: one file
per case, next to the payload, with no case name in the script. Run it again
only when the gold or a payload changes.

  python3 corpus/expect/generate_expect.py
"""
from __future__ import annotations

import glob
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
CORPUS = os.path.dirname(HERE)


def payload_window(case: str) -> tuple[int, int]:
    path = os.path.join(CORPUS, "payloads", case + ".generate.json")
    if not os.path.exists(path):
        return 0, 0
    payload = json.load(open(path, encoding="utf-8"))
    params = payload["items"][0]["script_params"]
    total_min = int(params.get("min_words") or 0)
    total_max = int(params.get("max_words") or 0) or 700
    return total_min, total_max


def main() -> None:
    os.makedirs(HERE, exist_ok=True)
    for path in sorted(glob.glob(os.path.join(CORPUS, "gold", "*.json"))):
        gold = json.load(open(path, encoding="utf-8"))
        case = gold["case_id"]
        expectations = gold.get("expectations") or {}
        persons = [p["canonical"] for p in gold.get("primary_persons") or []]
        aliases = {
            p["canonical"]: sorted({surface for surfaces in (p.get("mentions_by_scene") or {}).values() for surface in surfaces})
            for p in gold.get("primary_persons") or []
        }
        total_min, total_max = payload_window(case)
        out = {
            "case_id": case,
            "language": gold.get("language", "it"),
            "scene_count": None,
            "total_words": {"min": total_min, "max": total_max},
            "persons": persons,
            "aliases": aliases,
            "expect_no_person": bool(gold.get("expect_no_person")),
            "other_entities": expectations.get("types") or {},
            "dates": expectations.get("dates") or [],
            "numbers": expectations.get("numbers") or [],
            "images": {
                "drive_required": False,
                "required_persons_bound": expectations.get("required_persons_with_image") or [],
            },
        }
        payload_path = os.path.join(CORPUS, "payloads", case + ".generate.json")
        if os.path.exists(payload_path):
            payload = json.load(open(payload_path, encoding="utf-8"))
            out["scene_count"] = len(payload["items"][0]["script_params"]["segments"])
        target = os.path.join(HERE, case + ".expect.json")
        with open(target, "w", encoding="utf-8") as handle:
            json.dump(out, handle, indent=2, ensure_ascii=False)
            handle.write("\n")
        print(f"{case}: scenes={out['scene_count']} persons={len(persons)} no_person={out['expect_no_person']}")


if __name__ == "__main__":
    main()
