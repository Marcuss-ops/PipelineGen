#!/usr/bin/env python3
"""Compare the BrainRust manifest with the Go adapter projection, case by case.

The Rust engine and the Go adapter (`cmd/semantic-extract --request`) must not
disagree on what a mention is. The contract checks (`CONTRACT_PASS`) say
nothing about that, so this script compares the projections directly:

  * mentions  : (scene_id, surface) -> entity type, from `scenes[].entities`
  * identities: canonical_name / type / link_status / mention count

Usage:
  python3 compare-adapters.py --kit . \
      --rust results/brainrust-v2-cert-20261214 \
      --go results/go-adapter-v2-cert-20261214 \
      --out results/go-adapter-v2-cert-20261214/comparison.json

Exit codes: 0 when every case agrees on mentions and types, 1 otherwise.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path


def load_rust(path: Path):
    payload = json.loads(path.read_text(encoding="utf-8"))
    return payload.get("manifest") or {}


def load_go(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def mention_map(manifest: dict, *, go: bool = False) -> dict[tuple[str, str], str]:
    """Mention-level type per (scene, surface).

    The Rust manifest carries the resolved mention type in `scenes[].entities[].type`.
    The Go adapter carries the raw NER kind in `kind` and the canonical identity
    type in `type`, so the mention comparison must use `kind` on the Go side.
    """
    out: dict[tuple[str, str], str] = {}
    for scene in manifest.get("scenes") or []:
        sid = scene.get("scene_id", "")
        for entity in scene.get("entities") or []:
            surface = entity.get("text") or entity.get("surface") or ""
            if go:
                etype = entity.get("kind") or ""
            else:
                etype = entity.get("type") or ""
            out[(sid, surface)] = str(etype).upper()
    return out


def identity_map(entities) -> dict[str, dict]:
    out: dict[str, dict] = {}
    for item in entities or []:
        key = item.get("canonical_surface") or item.get("canonical_name") or item.get("id") or ""
        out[str(key)] = {
            "type": str(item.get("type") or item.get("entity_type") or "").upper(),
            "canonical_name": item.get("canonical_name") or "",
            "link_status": item.get("link_status") or "",
            "mentions": len(item.get("mentions") or []),
        }
    return out


def compare_case(case_id: str, rust_dir: Path, go_dir: Path) -> dict:
    rust_path, go_path = rust_dir / f"{case_id}.json", go_dir / f"{case_id}.json"
    result: dict = {"case": case_id}
    if not rust_path.is_file() or not go_path.is_file():
        result["status"] = "NOT_RUN"
        result["reason"] = "missing rust or go output"
        return result

    rust_manifest = load_rust(rust_path)
    go_manifest = load_go(go_path)

    rust_mentions = mention_map(rust_manifest)
    go_mentions = mention_map(go_manifest, go=True)

    shared = rust_mentions.keys() & go_mentions.keys()
    type_mismatch = [
        {"scene": scene, "surface": surface, "rust": rust_mentions[(scene, surface)], "go": go_mentions[(scene, surface)]}
        for scene, surface in sorted(shared)
        if rust_mentions[(scene, surface)] != go_mentions[(scene, surface)]
    ]
    only_rust = [{"scene": s, "surface": t, "type": v} for (s, t), v in sorted(rust_mentions.items()) if (s, t) not in go_mentions]
    only_go = [{"scene": s, "surface": t, "type": v} for (s, t), v in sorted(go_mentions.items()) if (s, t) not in rust_mentions]

    rust_ids = identity_map(rust_manifest.get("entities"))
    go_ids = identity_map(go_manifest.get("identities"))
    id_shared = rust_ids.keys() & go_ids.keys()
    id_type_mismatch = [
        {"surface": key, "rust": rust_ids[key]["type"], "go": go_ids[key]["type"]}
        for key in sorted(id_shared)
        if rust_ids[key]["type"] != go_ids[key]["type"]
    ]
    mention_count_drift = [
        {"surface": key, "rust": rust_ids[key]["mentions"], "go": go_ids[key]["mentions"]}
        for key in sorted(id_shared)
        if rust_ids[key]["mentions"] != go_ids[key]["mentions"]
    ]

    result.update(
        {
            "status": "PASS" if not (type_mismatch or only_rust or only_go or id_type_mismatch) else "FAIL",
            "rust_mentions": len(rust_mentions),
            "go_mentions": len(go_mentions),
            "shared_mentions": len(shared),
            "type_mismatches": type_mismatch,
            "only_in_rust": only_rust,
            "only_in_go": only_go,
            "rust_identities": len(rust_ids),
            "go_identities": len(go_ids),
            "identity_type_mismatches": id_type_mismatch,
            "mention_count_drift": mention_count_drift,
        }
    )
    return result


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--kit", required=True)
    parser.add_argument("--rust", required=True)
    parser.add_argument("--go", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    kit = Path(args.kit)
    rust_dir = kit / args.rust if not Path(args.rust).is_absolute() else Path(args.rust)
    go_dir = kit / args.go if not Path(args.go).is_absolute() else Path(args.go)
    out_path = kit / args.out if not Path(args.out).is_absolute() else Path(args.out)

    case_ids = sorted(p.stem for p in (kit / "requests").glob("*.json"))
    cases = [compare_case(case_id, rust_dir, go_dir) for case_id in case_ids]

    failing = [c["case"] for c in cases if c.get("status") == "FAIL"]
    not_run = [c["case"] for c in cases if c.get("status") == "NOT_RUN"]
    summary = {
        "schema": "semantic_adapter_comparison.v1",
        "cases": len(cases),
        "pass": len(cases) - len(failing) - len(not_run),
        "fail": len(failing),
        "not_run": not_run,
        "failing_cases": failing,
        "details": cases,
    }
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"adapter comparison: {summary['pass']}/{summary['cases']} pass, {summary['fail']} fail, {len(not_run)} not run")
    for case in failing:
        print(f"  FAIL {case}")
    return 0 if not failing and not not_run else 1


if __name__ == "__main__":
    raise SystemExit(main())
