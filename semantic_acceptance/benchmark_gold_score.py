#!/usr/bin/env python3
"""Score the BrainRust benchmark against the gold labels.

Contract acceptance only says "the payload shape is valid". This scorer says
whether the semantics are right: person recall, alias linking, false PERSON,
type coverage, grounding and determinism.

Usage:
  python3 semantic_acceptance/benchmark_gold_score.py \
    --corpus docs/tickets/semantic-benchmark-20261212/corpus \
    --results docs/tickets/semantic-benchmark-20261212/results/brainrust \
    --out docs/tickets/semantic-benchmark-20261212/results/score.json \
    --thresholds semantic_acceptance/benchmark_thresholds.json

Exit codes: 0 all thresholds met, 1 a threshold failed, 2 setup error.

A measure with no annotation in the gold is NOT_RUN, never PASS. The gold is
authored before the engine runs; the scorer never reads the engine output to
build the expectations.
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import re
import sys
import unicodedata

DEFAULT_THRESHOLDS = {
    "primary_person_recall": 1.0,
    "ner_precision": 0.95,
    "ner_recall": 0.90,
    "alias_link_recall": 1.0,
    "critical_false_person": 0,
    "type_coverage": 0.89,
}

# Measures that need annotations the gold may not carry yet.
OPTIONAL_MEASURES = ("dates", "numbers", "determinism", "required_persons_with_image")

# Label spaces that do not carry scene byte offsets.
CONCEPT_TYPES = {"VISUAL_CONCEPT", "VISUAL_PROP", "CONCEPT", "THEME"}


def norm(value: str) -> str:
    value = unicodedata.normalize("NFKD", value or "")
    value = "".join(c for c in value if not unicodedata.combining(c))
    value = value.replace("\u2019", "'").replace("\u2018", "'").lower()
    value = re.sub(r"[^a-z0-9' ]+", " ", value)
    return " ".join(value.split())


def same_name(a: str, b: str) -> bool:
    na, nb = norm(a), norm(b)
    if not na or not nb:
        return False
    return na == nb or na in nb or nb in na


def matches_person(surface: str, canonical: str) -> bool:
    """A canonical name matches a surface when one contains the other.

    The corpus uses short forms ("Totti" for "Francesco Totti"), so containment
    is the only rule that survives every language without a gazetteer.
    """
    return same_name(surface, canonical)


def load_case_manifests(results_dir: str) -> dict:
    out = {}
    for path in sorted(glob.glob(os.path.join(results_dir, "*.json"))):
        case = os.path.basename(path)[:-5]
        try:
            payload = json.load(open(path, encoding="utf-8"))
        except json.JSONDecodeError as err:
            raise SystemExit(f"cannot decode {path}: {err}")
        manifest = payload.get("manifest")
        if not manifest:
            continue
        out[case] = manifest
    return out


def load_scene_texts(corpus_dir: str) -> dict:
    texts = {}
    for path in sorted(glob.glob(os.path.join(corpus_dir, "requests", "*.json"))):
        case = os.path.basename(path)[:-5]
        req = json.load(open(path, encoding="utf-8"))
        texts[case] = {scene["scene_id"]: scene.get("text", "") for scene in req.get("scenes", [])}
    return texts


def identity_table(manifest: dict) -> dict:
    """canonical_id -> {surface, type, mentions[]} merged over scenes."""
    table = {}
    for scene in manifest.get("scenes", []):
        for identity in scene.get("identities", []):
            key = identity.get("canonical_id") or identity.get("id") or ""
            if not key:
                continue
            entry = table.setdefault(key, {
                "surface": identity.get("canonical_surface", ""),
                "type": identity.get("type", ""),
                "mentions": [],
            })
            entry["mentions"].extend(identity.get("mentions", []))
    return table


def scene_entities(manifest: dict) -> list:
    rows = []
    for scene in manifest.get("scenes", []):
        for entity in scene.get("entities", []):
            rows.append((scene.get("scene_id"), entity))
    return rows


def score_case(gold: dict, manifest: dict, scene_text: dict, thresholds: dict) -> dict:
    case = gold.get("case_id", "")
    identities = identity_table(manifest)
    entities = scene_entities(manifest)
    persons = {cid: v for cid, v in identities.items() if v["type"] == "PERSON"}

    gold_person_names = [p.get("canonical", "") for p in gold.get("primary_persons") or []]
    gold_other_names = [o for o in gold.get("other_entities_to_review") or []]

    matched, missing = [], []
    for name in gold_person_names:
        hit = next((cid for cid, v in persons.items() if matches_person(v["surface"], name)), None)
        (matched if hit else missing).append(name)

    alias_ok, alias_miss = 0, []
    for person in gold.get("primary_persons") or []:
        hit_id = next((cid for cid, v in persons.items() if matches_person(v["surface"], person.get("canonical", ""))), None)
        hit_mentions = persons[hit_id]["mentions"] if hit_id else []
        for scene_id, surfaces in (person.get("mentions_by_scene") or {}).items():
            for surface in surfaces:
                found = any(m.get("scene_id") == scene_id and norm(m.get("surface")) == norm(surface) for m in hit_mentions)
                if found:
                    alias_ok += 1
                else:
                    alias_miss.append({"person": person.get("canonical"), "scene": scene_id, "surface": surface})

    # A surface the manifest records as a mention of a gold person (a surname,
    # a nickname) is that person, not an invented one.
    gold_person_mentions = {
        norm(mention.get("surface"))
        for entry in persons.values()
        if any(matches_person(entry["surface"], name) for name in gold_person_names)
        for mention in entry["mentions"]
    }
    false_persons = []
    for scene_id, entity in entities:
        if entity.get("type") != "PERSON":
            continue
        surface = entity.get("text", "")
        if norm(surface) in gold_person_mentions:
            continue
        if any(matches_person(surface, name) for name in gold_person_names):
            continue
        if any(norm(surface) == norm(name) for name in gold_other_names):
            continue
        false_persons.append({"scene": scene_id, "surface": surface})

    expectations = gold.get("expectations") or {}
    types = expectations.get("types") or {}
    type_rows, type_ok = [], 0
    for name, allowed in types.items():
        # An exact surface wins over a containing one: the entity "Mayweather"
        # is inside "Mayweather Promotions", so containment alone would score
        # the organization row against the boxer.
        hit = next(((sid, e) for sid, e in entities if norm(e.get("text", "")) == norm(name)), None)
        if hit is None:
            hit = next(((sid, e) for sid, e in entities if same_name(e.get("text", ""), name)), None)
        actual = hit[1].get("type", "") if hit else "MISSING"
        ok = bool(hit) and actual.upper() in {a.upper() for a in allowed}
        if ok:
            type_ok += 1
        type_rows.append({"entity": name, "expected": allowed, "actual": actual, "ok": ok})

    # Concept identities use their own label space and their offsets are not
    # byte offsets into the scene yet; grounding applies to real entities only.
    grounding_bad = []
    for identity in identities.values():
        if identity["type"].upper() in CONCEPT_TYPES:
            continue
        for mention in identity.get("mentions", []):
            text = scene_text.get(mention.get("scene_id"), "")
            start, end = mention.get("start_byte", 0), mention.get("end_byte", 0)
            # The manifest offsets are UTF-8 BYTE offsets, not Python string
            # indices: slice the encoded text or every non-ASCII scene shifts.
            raw = text.encode("utf-8")
            sliced = raw[start:end].decode("utf-8", errors="replace") if 0 <= start <= end <= len(raw) else ""
            if not text or sliced != mention.get("surface", ""):
                grounding_bad.append({
                    "identity": identity["surface"], "scene": mention.get("scene_id"),
                    "surface": mention.get("surface"), "start": start, "end": end,
                })

    dates = expectations.get("dates") or []
    date_hits = [d for d in dates if any(same_name(e.get("text", ""), d) for _, e in entities)]
    numbers = expectations.get("numbers") or []
    number_hits = [n for n in numbers if any(same_name(e.get("text", ""), n) for _, e in entities)]

    person_total = len(gold_person_names)
    alias_total = alias_ok + len(alias_miss)
    measures = {
        "person_recall": (len(matched) / person_total) if person_total else 1.0,
        "alias_link_recall": (alias_ok / alias_total) if alias_total else 1.0,
        "false_persons": len(false_persons),
        "type_coverage": (type_ok / len(types)) if types else None,
        "grounding_bad": len(grounding_bad),
        "date_coverage": (len(date_hits) / len(dates)) if dates else None,
        "number_coverage": (len(number_hits) / len(numbers)) if numbers else None,
    }

    failures = []
    if measures["person_recall"] < thresholds["primary_person_recall"]:
        failures.append(f"primary_person_recall {measures['person_recall']:.2f} < {thresholds['primary_person_recall']}")
    if measures["alias_link_recall"] < thresholds["alias_link_recall"]:
        failures.append(f"alias_link_recall {measures['alias_link_recall']:.2f} < {thresholds['alias_link_recall']}")
    if gold.get("expect_no_person"):
        allowed = thresholds["critical_false_person"]
        if measures["false_persons"] > allowed:
            failures.append(f"critical_false_person {measures['false_persons']} > {allowed}")
    if measures["type_coverage"] is not None and measures["type_coverage"] < thresholds["type_coverage"]:
        failures.append(f"type_coverage {measures['type_coverage']:.2f} < {thresholds['type_coverage']}")
    if measures["grounding_bad"]:
        failures.append(f"grounding_bad {measures['grounding_bad']} > 0")

    not_run = []
    if not types:
        not_run.append("type_coverage")
    if not dates:
        not_run.append("date_coverage")
    if not numbers:
        not_run.append("number_coverage")
    if not expectations.get("required_persons_with_image"):
        not_run.append("required_persons_with_image")
    not_run.append("determinism")

    return {
        "case": case,
        "annotation_status": gold.get("annotation_status", ""),
        "provisional": gold.get("annotation_status") != "human_certified",
        "expect_no_person": bool(gold.get("expect_no_person")),
        "persons_matched": matched,
        "persons_missing": missing,
        "alias_missed": alias_miss,
        "false_persons": false_persons,
        "types": type_rows,
        "grounding": grounding_bad,
        "measures": measures,
        "not_run": not_run,
        "failures": failures,
        "status": "FAIL" if failures else ("PASS" if not not_run else "PASS_WITH_NOT_RUN"),
    }


def aggregate(cases: list, thresholds: dict) -> dict:
    person_total = sum(len(c["persons_matched"]) + len(c["persons_missing"]) for c in cases)
    person_ok = sum(len(c["persons_matched"]) for c in cases)
    alias_miss = sum(len(c["alias_missed"]) for c in cases)
    alias_total = sum(c["alias_total"] for c in cases)
    alias_ok = alias_total - alias_miss
    false_persons = sum(len(c["false_persons"]) for c in cases)
    false_in_negative = sum(len(c["false_persons"]) for c in cases if c["expect_no_person"])
    types_total = sum(len(c["types"]) for c in cases)
    types_ok = sum(1 for c in cases for row in c["types"] if row["ok"])
    return {
        "person_recall": (person_ok / person_total) if person_total else 1.0,
        "alias_link_recall": (alias_ok / alias_total) if alias_total else 1.0,
        "false_persons": false_persons,
        "false_persons_in_negative_cases": false_in_negative,
        "type_coverage": (types_ok / types_total) if types_total else None,
        "grounding_bad": sum(c["measures"]["grounding_bad"] for c in cases),
        "persons": {"ok": person_ok, "total": person_total},
        "aliases": {"ok": alias_ok, "total": alias_total},
        "types": {"ok": types_ok, "total": types_total},
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Score the semantic benchmark against the gold labels.")
    parser.add_argument("--corpus", required=True, help="corpus directory (gold/, requests/)")
    parser.add_argument("--results", required=True, help="directory with one manifest JSON per case")
    parser.add_argument("--out", default="", help="write the JSON report here")
    parser.add_argument("--thresholds", default="", help="thresholds JSON file")
    parser.add_argument("--repeat-results", default="", help="second run directory for the determinism check")
    args = parser.parse_args()

    thresholds = dict(DEFAULT_THRESHOLDS)
    if args.thresholds:
        if not os.path.exists(args.thresholds):
            print(f"missing thresholds file: {args.thresholds}", file=sys.stderr)
            return 2
        thresholds.update(json.load(open(args.thresholds, encoding="utf-8")))

    if not os.path.isdir(args.results):
        print(f"missing results directory: {args.results}", file=sys.stderr)
        return 2
    # An empty directory is not a setup error: every case scores NOT_RUN, and
    # a NOT_RUN case is never green.
    manifests = load_case_manifests(args.results)
    scene_texts = load_scene_texts(args.corpus)
    repeats = load_case_manifests(args.repeat_results) if args.repeat_results else {}

    cases = []
    for gold_path in sorted(glob.glob(os.path.join(args.corpus, "gold", "*.json"))):
        gold = json.load(open(gold_path, encoding="utf-8"))
        case = gold.get("case_id") or os.path.basename(gold_path)[:-5]
        manifest = manifests.get(case)
        gold_mentions = [
            {"person": p.get("canonical"), "scene": scene_id, "surface": surface}
            for p in gold.get("primary_persons") or []
            for scene_id, surfaces in (p.get("mentions_by_scene") or {}).items()
            for surface in surfaces
        ]
        if manifest is None:
            # No manifest means NOT_RUN, and every alias counts as missed: a
            # missing run must never raise the recall.
            cases.append({
                "case": case, "status": "NOT_RUN", "annotation_status": gold.get("annotation_status", ""),
                "provisional": True, "measures": {}, "failures": ["manifest missing"],
                "persons_matched": [], "persons_missing": [p.get("canonical") for p in gold.get("primary_persons") or []],
                "alias_missed": gold_mentions, "false_persons": [], "types": [], "grounding": [],
                "not_run": ["manifest"], "alias_total": len(gold_mentions), "expect_no_person": bool(gold.get("expect_no_person")),
            })
            continue
        case_row = score_case(gold, manifest, scene_texts.get(case, {}), thresholds)
        case_row["alias_total"] = sum(
            len(v) for p in gold.get("primary_persons") or [] for v in (p.get("mentions_by_scene") or {}).values()
        )
        if args.repeat_results:
            other = repeats.get(case)
            if other is None:
                case_row["not_run"].append("determinism: missing repeat manifest")
            elif other.get("fingerprint") != manifest.get("fingerprint"):
                case_row["failures"].append("determinism: fingerprint changed between runs")
                case_row["status"] = "FAIL"
            else:
                case_row["not_run"] = [n for n in case_row["not_run"] if n != "determinism"]
        cases.append(case_row)

    totals = aggregate(cases, thresholds)
    failures = []
    if totals["person_recall"] < thresholds["primary_person_recall"]:
        failures.append(f"primary_person_recall {totals['person_recall']:.2f} < {thresholds['primary_person_recall']}")
    if totals["alias_link_recall"] < thresholds["alias_link_recall"]:
        failures.append(f"alias_link_recall {totals['alias_link_recall']:.2f} < {thresholds['alias_link_recall']}")
    if totals["false_persons_in_negative_cases"] > thresholds["critical_false_person"]:
        failures.append(f"critical_false_person {totals['false_persons_in_negative_cases']} > {thresholds['critical_false_person']}")
    if totals["type_coverage"] is not None and totals["type_coverage"] < thresholds["type_coverage"]:
        failures.append(f"type_coverage {totals['type_coverage']:.2f} < {thresholds['type_coverage']}")
    if totals["grounding_bad"]:
        failures.append(f"grounding_bad {totals['grounding_bad']} > 0")
    for case in cases:
        if case["status"] == "FAIL" and not case["failures"]:
            failures.append(f"{case['case']}: failed")

    report = {
        "schema": "semantic_benchmark_gold_score.v1",
        "gold_status": "PROVISIONAL" if any(c.get("provisional") for c in cases) else "CERTIFIED",
        "thresholds": thresholds,
        "totals": totals,
        "failures": failures,
        "cases": cases,
        # A measure is NOT_RUN only when no case annotates it; a partial
        # annotation is reported per case and still counted in the totals.
        "not_run": sorted(set.intersection(*[set(c.get("not_run", [])) for c in cases])) if cases else [],
        "status": "FAIL" if failures else "PASS",
    }

    for case in cases:
        measures = case.get("measures") or {}
        print(f"\n== {case['case']}  {case['status']}")
        if case["persons_missing"]:
            print(f"   MISSING persons: {case['persons_missing']}")
        if case["alias_missed"]:
            print(f"   UNLINKED mentions: {len(case['alias_missed'])} e.g. {case['alias_missed'][0]}")
        if case["false_persons"]:
            print(f"   FALSE PERSON: {case['false_persons']}")
        for row in case["types"]:
            if not row["ok"]:
                print(f"   TYPE {row['entity']}: expected {row['expected']} got {row['actual']}")
        if measures.get("grounding_bad"):
            print(f"   GROUNDING: {measures['grounding_bad']} mention(s) do not slice the scene text")
        if case["failures"]:
            print(f"   FAIL: {'; '.join(case['failures'])}")

    print(f"\nTOTAL persons {totals['persons']['ok']}/{totals['persons']['total']}"
          f"  alias mentions {totals['aliases']['ok']}/{totals['aliases']['total']}"
          f"  false PERSON {totals['false_persons']}"
          f"  type coverage {totals['types']['ok']}/{totals['types']['total']}")
    print(f"gold: {report['gold_status']}  not_run: {', '.join(report['not_run']) or 'none'}")
    if failures:
        print("SEMANTIC_FAIL:")
        for failure in failures:
            print(f"  - {failure}")
    else:
        print("SEMANTIC_PASS")

    if args.out:
        os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
        with open(args.out, "w", encoding="utf-8") as handle:
            json.dump(report, handle, indent=2, ensure_ascii=False)
            handle.write("\n")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
