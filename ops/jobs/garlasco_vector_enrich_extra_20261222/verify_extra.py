#!/usr/bin/env python3
"""Verify the leftover Garlasco enrichment against the canonical catalog.

Run with ./scripts/with-velox-media-env; uses dbsql.go as the read-only
PostgreSQL helper, exactly like the other verification scripts in this repo.
"""
from __future__ import annotations

import json
import os
import pathlib
import re
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
DBSQL = HERE.parent / "malanga_vector_enrich_20261222" / "dbsql.go"
WORD = re.compile(r"[A-Za-zÀ-ÿ0-9']+")


def words(text: str) -> int:
    return len(WORD.findall(text or ""))


def main() -> None:
    ids: list[str] = []
    for name in ("copy-manifest.json", "enrichment-manifest.json"):
        ids += [r["asset_id"] for r in json.loads((HERE / name).read_text())["rows"]]
    ids = sorted(set(ids))
    arr = ", ".join("'" + i.replace("'", "''") + "'" for i in ids)
    sql = f"""
        SELECT id, COALESCE(index_state,'') AS state, COALESCE(metadata_json,'') AS meta,
               COALESCE(search_text,'') AS stext, COALESCE(tags,'') AS tags,
               COALESCE(metadata_json::jsonb->>'indexed_content_hash','') AS ihash,
               COALESCE(NULLIF(content_sha256,''), NULLIF(binary_sha256,''),'') AS chash,
               COALESCE(metadata_json::jsonb->>'embedding_model','') AS model
        FROM media_assets WHERE id IN ({arr}) ORDER BY id
    """
    proc = subprocess.run(
        ["go", "run", str(DBSQL), sql], capture_output=True, text=True,
        check=True, cwd=HERE.parent.parent.parent,
    )
    rows = json.loads(proc.stdout)
    counts = {"total": len(ids), "found": len(rows)}
    desc_words, search_words = [], []
    for r in rows:
        try:
            meta = json.loads(r["meta"])
        except Exception:
            meta = {}
        vd = str(meta.get("vector_description") or "")
        counts["index_state:" + r["state"]] = counts.get("index_state:" + r["state"], 0) + 1
        if vd:
            counts["has_description"] = counts.get("has_description", 0) + 1
        if words(vd) >= 30:
            counts["description_min_30_words"] = counts.get("description_min_30_words", 0) + 1
        if "YouTube" in vd or ".youtube.com" in vd:
            counts["has_source_attribution"] = counts.get("has_source_attribution", 0) + 1
        if "Nel segmento si dice" in vd:
            counts["has_in_clip_quote"] = counts.get("has_in_clip_quote", 0) + 1
        if meta.get("source_channel"):
            counts["has_channel"] = counts.get("has_channel", 0) + 1
        if meta.get("topics"):
            counts["has_topics"] = counts.get("has_topics", 0) + 1
        if r["tags"] not in ("", "[]", "null"):
            counts["has_tags"] = counts.get("has_tags", 0) + 1
        if r["chash"] and r["ihash"] == r["chash"]:
            counts["index_fresh"] = counts.get("index_fresh", 0) + 1
        else:
            counts["index_stale"] = counts.get("index_stale", 0) + 1
        if r["model"]:
            counts["embedding_model_stamped"] = counts.get("embedding_model_stamped", 0) + 1
        desc_words.append(words(vd))
        search_words.append(words(r["stext"]))
    report = {
        "counts": counts,
        "description_words": {"min": min(desc_words, default=0), "max": max(desc_words, default=0),
                              "avg": round(sum(desc_words) / max(1, len(desc_words)), 1)},
        "search_text_words": {"min": min(search_words, default=0),
                              "avg": round(sum(search_words) / max(1, len(search_words)), 1)},
        "rows": rows,
    }
    (HERE / "verify-extra.json").write_text(json.dumps(report, ensure_ascii=False, indent=1) + "\n")
    for k in sorted(counts):
        print(f"{k}: {counts[k]}")
    print("description_words", report["description_words"])
    print("search_text_words", report["search_text_words"])


if __name__ == "__main__":
    main()
