#!/usr/bin/env python3
"""Merge the per-shard review documents into review.json."""
import glob
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "review.json")

merged = {"schema": "entity_image_review.v1", "entities": {}}
for path in sorted(glob.glob(os.path.join(HERE, "review.shard*.json"))):
    with open(path, encoding="utf-8") as handle:
        doc = json.load(handle)
    for name, entry in doc.get("entities", {}).items():
        if name in merged["entities"]:
            raise SystemExit(f"duplicate entity {name!r} in {path}")
        merged["entities"][name] = entry
with open(OUT + ".tmp", "w", encoding="utf-8") as handle:
    json.dump(merged, handle, ensure_ascii=False, indent=2)
    handle.write("\n")
os.replace(OUT + ".tmp", OUT)
total = sum(len(e.get("candidates", [])) for e in merged["entities"].values())
print(f"merged {len(merged['entities'])} entities, {total} candidates -> {OUT}")
