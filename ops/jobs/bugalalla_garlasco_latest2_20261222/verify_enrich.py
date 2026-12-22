#!/usr/bin/env python3
"""Verify the dense vector enrichment of the 40 new Bugalalla clips."""
from __future__ import annotations

import json
import pathlib
import re
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
DBSQL = HERE.parent / "malanga_vector_enrich_20261222" / "dbsql.go"
WORD = re.compile(r"[A-Za-zÀ-ÿ0-9']+")


def main() -> None:
    ids = [r["asset_id"] for r in json.loads((HERE / "enrich" / "enrichment-manifest.json").read_text())["rows"]]
    arr = ", ".join("'" + i.replace("'", "''") + "'" for i in ids)
    sql = f"""
        SELECT id, COALESCE(index_state,'') AS state, COALESCE(metadata_json,'') AS meta,
               COALESCE(search_text,'') AS stext,
               COALESCE(metadata_json::jsonb->>'indexed_content_hash','') AS ihash,
               COALESCE(NULLIF(content_sha256,''), NULLIF(binary_sha256,''),'') AS chash,
               COALESCE(metadata_json::jsonb->>'embedding_model','') AS model
        FROM media_assets WHERE id IN ({arr}) ORDER BY id
    """
    proc = subprocess.run(["go", "run", str(DBSQL), sql], capture_output=True, text=True,
                          check=True, cwd=HERE.parent.parent.parent)
    rows = json.loads(proc.stdout)
    counts = {"total": len(ids), "found": len(rows)}
    desc_words, search_words = [], []
    for r in rows:
        meta = json.loads(r["meta"])
        vd = str(meta.get("vector_description") or "")
        counts["index_state:" + r["state"]] = counts.get("index_state:" + r["state"], 0) + 1
        for key, ok in (
            ("has_description", vd),
            ("description_min_30_words", len(WORD.findall(vd)) >= 30),
            ("has_source_attribution", "canale YouTube" in vd),
            ("has_in_clip_quote", "Nel segmento si dice" in vd),
            ("has_channel", meta.get("source_channel")),
            ("has_topics", meta.get("topics")),
            ("has_copyright_receipt", meta.get("copyright_receipt")),
            ("index_fresh", bool(r["chash"]) and r["ihash"] == r["chash"]),
        ):
            if ok:
                counts[key] = counts.get(key, 0) + 1
        if r["model"]:
            counts["embedding_model_stamped"] = counts.get("embedding_model_stamped", 0) + 1
        desc_words.append(len(WORD.findall(vd)))
        search_words.append(len(WORD.findall(r["stext"])))
    report = {
        "counts": counts,
        "description_words": {"min": min(desc_words, default=0), "max": max(desc_words, default=0),
                              "avg": round(sum(desc_words) / max(1, len(desc_words)), 1)},
        "search_text_words": {"min": min(search_words, default=0),
                              "avg": round(sum(search_words) / max(1, len(search_words)), 1)},
        "rows": rows,
    }
    (HERE / "enrich" / "verify-enrich.json").write_text(json.dumps(report, ensure_ascii=False, indent=1) + "\n")
    for k in sorted(counts):
        print(f"{k}: {counts[k]}")
    print("description_words", report["description_words"])
    print("search_text_words", report["search_text_words"])


if __name__ == "__main__":
    main()
