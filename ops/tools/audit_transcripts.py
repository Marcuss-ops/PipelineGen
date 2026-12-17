#!/usr/bin/env python3
"""Audit transcript provenance for a clip job (ticket 09).

Prints per video: group, video_id, language, source_language, is_original,
translated and flags any transcript that came from a translation.

Usage:
  python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/<job> [--json]
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys


def _norm_lang(v):
    return str(v or "").strip().lower().replace("_", "-")


def _lang_matches(expected: str, actual: str) -> bool:
    expected, actual = _norm_lang(expected), _norm_lang(actual)
    if not expected or not actual:
        return False
    if expected == actual:
        return True
    eb, _, er = expected.partition("-")
    ab, _, ar = actual.partition("-")
    if eb != ab:
        return False
    if not er or not ar:
        return True
    return er == ar


def _expected_languages(job_dir: pathlib.Path) -> dict:
    path = job_dir / "sources.json"
    if not path.exists():
        return {}
    try:
        src = json.loads(path.read_text())
    except Exception:
        return {}
    out = {}
    for group, value in src.items():
        if isinstance(value, dict) and value.get("expected_language"):
            out[group] = _norm_lang(value["expected_language"])
    return out


def audit(job_dir: pathlib.Path) -> dict:
    root = job_dir / "transcripts"
    expected_langs = _expected_languages(job_dir)
    rows = []
    for path in sorted(root.glob("*/*.json")):
        if path.name.endswith((".incompatible.json", ".translated.json")):
            continue
        try:
            doc = json.loads(path.read_text())
        except Exception as exc:
            rows.append({"group": path.parent.name, "video_id": path.stem,
                         "file": str(path), "error": str(exc), "is_original": None})
            continue
        language = doc.get("language") or ""
        source_language = doc.get("source_language") or ""
        is_original = doc.get("is_original")
        translated = doc.get("translated")
        if translated is None:
            translated = bool(is_original is False or
                              (source_language and language and language != source_language))
        expected = expected_langs.get(path.parent.name, "")
        incompatible = bool(expected and not _lang_matches(expected, language))
        translated = bool(translated) or incompatible
        rows.append({
            "group": path.parent.name,
            "video_id": path.stem,
            "file": path.name,
            "ok": bool(doc.get("ok")),
            "language": language,
            "source_language": source_language,
            "is_original": is_original,
            "translated": bool(translated),
            "expected_language": expected or None,
            "incompatible_language": incompatible,
            "source_type": doc.get("source_type"),
            "provider": doc.get("provider"),
            "cues": len(doc.get("cues") or []),
        })
    flagged = [r for r in rows if r.get("translated") or r.get("is_original") is False]
    by_group: dict = {}
    for r in rows:
        g = by_group.setdefault(r["group"], {"total": 0, "translated": 0})
        g["total"] += 1
        if r.get("translated") or r.get("is_original") is False:
            g["translated"] += 1
    return {
        "job_dir": str(job_dir),
        "total": len(rows),
        "translated": len(flagged),
        "by_group": by_group,
        "flagged": flagged,
        "rows": rows,
    }


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Audit transcript provenance")
    parser.add_argument("--job-dir", default=".")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    if not (job_dir / "transcripts").is_dir():
        print(f"transcripts/ non trovata in {job_dir}", file=sys.stderr)
        return 2
    report = audit(job_dir)
    if args.json:
        print(json.dumps(report, indent=1, ensure_ascii=False))
    else:
        for r in report["rows"]:
            flag = "TRANSLATED" if (r.get("translated") or r.get("is_original") is False) else "ORIGINAL"
            print(f"{flag:10s} {r['group']:12s} {r['video_id']:12s} "
                  f"lang={r.get('language')} src={r.get('source_language')} "
                  f"orig={r.get('is_original')} translated={r.get('translated')} "
                  f"cues={r.get('cues')} ({r.get('source_type')})")
        for group, counts in sorted(report["by_group"].items()):
            print(f"GROUP {group:12s} total={counts['total']} translated={counts['translated']}")
        print(f"TOTAL {report['total']} | translated/original-missing {report['translated']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
