#!/usr/bin/env python3
"""Generate the editorial-composition motion capability catalog.

ChrononTemplate owns what its motions can do: both catalog emitters publish a
``motion_capabilities`` section for every motion/recipe they emit. This script
projects those declarations onto PipelineGen's ``animation_registry.v1.json``
(the authority for which ids exist and which of them are active and renderer
supported) and writes the contract corpus plus the embedded copy.

The projection is fail-closed:

* every active, renderer-supported registry motion with a composition target
  gets a row;
* a ChrononTemplate declaration wins when the registry certifies its target;
* an active text motion without a declaration aborts the generation, so the
  runtime selector never needs an id-prefix fallback;
* a registry-only non-text motion gets the conservative policy (no persistent
  hold, maps never chain);
* unknown targets and chain-without-shared-canvas abort the generation.

Usage:
    python3 scripts/generate-motion-capabilities.py
    python3 scripts/generate-motion-capabilities.py --check
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[1]
WORKSPACE_ROOT = REPO_ROOT.parent
REGISTRY_PATH = REPO_ROOT / "internal/capabilities/animreg/animation_registry.v1.json"
TEMPLATE_CATALOG = WORKSPACE_ROOT / "ChrononTemplate/catalog/chronontemplate_catalog.v1.json"
TEMPLATE_SHORT_CATALOG = WORKSPACE_ROOT / "ChrononTemplate/catalog/short_phrase_motion.v1.json"
CONTRACT_PATH = WORKSPACE_ROOT / "contracts/editorial-composition-v1/capabilities/motion_capabilities.json"
EMBEDDED_PATH = REPO_ROOT / "internal/kernel/overlayplan/motion_capabilities.v1.json"
VENDORED_PATH = REPO_ROOT / "contracts/editorial-composition-v1/capabilities/motion_capabilities.json"

SCHEMA_VERSION = "motion_capabilities.v1"
CATALOG_REVISION = "chronontemplate-2026-11-29"
DESCRIPTION = (
    "Declared motion capabilities for linked editorial compositions, generated "
    "from ChrononTemplate's emitted motion_capabilities and projected onto "
    "animation_registry.v1. Every active renderer-supported phrase motion is "
    "declared; chain, shared-canvas and persistent-hold participation is read "
    "from this catalog, never inferred from an id prefix."
)

# A contract target certifies only the registry targets listed here. A
# ChrononTemplate row that disagrees is ignored and the registry target is
# derived instead, so a specialized card cannot be projected onto a generic
# text lane by accident.
CONTRACT_TARGETS: dict[str, set[str]] = {
    "phrase": {"phrase", "short_phrase", "important_phrase", "long_phrase", "text", "bullet", "caption"},
    "image": {"image", "image_group", "web", "shape", "entity"},
    "date": {"date", "text"},
    "metric": {"metric", "text"},
    "caption": {"caption", "text"},
    "map": {"map_view"},
    "map_callout": {"image", "map_view"},
    "chart": {"data"},
}


def load_json(path: Path) -> dict[str, Any]:
    with path.open(encoding="utf-8") as source:
        return json.load(source)


def template_capabilities() -> tuple[dict[str, dict[str, Any]], dict[str, str]]:
    """Returns id -> declared row and id -> source artifact."""
    rows: dict[str, dict[str, Any]] = {}
    sources: dict[str, str] = {}
    for path in (TEMPLATE_CATALOG, TEMPLATE_SHORT_CATALOG):
        document = load_json(path)
        section = document.get("motion_capabilities")
        if not isinstance(section, dict):
            raise SystemExit(f"{path}: missing motion_capabilities section")
        if section.get("schema_version") != SCHEMA_VERSION:
            raise SystemExit(f"{path}: unexpected capability schema {section.get('schema_version')!r}")
        emitted = section.get("motions")
        if not isinstance(emitted, list) or not emitted:
            raise SystemExit(f"{path}: motion_capabilities.motions must be a non-empty array")
        for row in emitted:
            motion_id = str(row.get("motion_id", "")).strip()
            if not motion_id:
                raise SystemExit(f"{path}: capability row without motion_id")
            normalized = {
                "target": str(row.get("target", "")).strip(),
                "supports_chain": bool(row.get("supports_chain", False)),
                "supports_shared_canvas": bool(row.get("supports_shared_canvas", False)),
                "supports_persistent_hold": bool(row.get("supports_persistent_hold", False)),
                "max_hold_us": int(row.get("max_hold_us", 0) or 0),
            }
            if motion_id in rows:
                if rows[motion_id] != normalized:
                    raise SystemExit(
                        f"{motion_id}: ChrononTemplate artifacts disagree: "
                        f"{sources[motion_id]} vs {path}"
                    )
                continue
            rows[motion_id] = normalized
            sources[motion_id] = str(path.relative_to(WORKSPACE_ROOT))
    return rows, sources


def entry_targets(entry: dict[str, Any]) -> set[str]:
    return {str(target) for target in entry.get("targets", [])}


def derive_target(entry: dict[str, Any]) -> str:
    targets = entry_targets(entry)
    families = {str(family) for family in entry.get("families", [])}
    if not targets:
        if any(family.startswith("map.") for family in families):
            return "map"
        if families & {"preset.image", "preset.text", "entity.sequence_camera"}:
            return "image"
    if "data" in targets:
        return "chart"
    if "date" in targets:
        return "date"
    if "metric" in targets:
        return "metric"
    if targets & {"short_phrase", "phrase", "important_phrase", "long_phrase"}:
        return "phrase"
    if "map_view" in targets and not targets & {"image", "image_group"}:
        return "map"
    if targets & {"image", "image_group", "web", "shape", "entity"}:
        return "image"
    if "caption" in targets:
        return "caption"
    if "text" in targets:
        return "phrase"
    raise SystemExit(f"{entry.get('id')}: registry entry has no contract target (targets={sorted(targets)})")


def compatible_target(entry: dict[str, Any], declared: str | None) -> str:
    targets = entry_targets(entry)
    if declared and declared in CONTRACT_TARGETS and targets & CONTRACT_TARGETS[declared]:
        return declared
    return derive_target(entry)


def family_for(entry: dict[str, Any], target: str) -> str:
    if target == "phrase" and entry.get("phrase_family"):
        return str(entry["phrase_family"])
    if target == "phrase" and entry.get("chronontemplate_family"):
        return str(entry["chronontemplate_family"])
    return target


def capability_for(entry: dict[str, Any], declared: dict[str, Any] | None) -> dict[str, Any]:
    target = compatible_target(entry, declared["target"] if declared else None)
    if declared and compatible_target(entry, declared["target"]) == declared["target"]:
        chain = declared["supports_chain"]
        shared = declared["supports_shared_canvas"]
        hold = declared["supports_persistent_hold"]
        max_hold = declared["max_hold_us"]
    else:
        # Every active text motion must be declared by ChrononTemplate. A
        # registry-only text row would make the planner fail closed on a motion
        # the picker can still choose, so generation stops instead of inventing
        # a policy from the id.
        if target == "phrase":
            raise SystemExit(
                f"{entry['id']}: active text motion has no ChrononTemplate capability declaration"
            )
        chain = target != "map"
        shared = target != "map"
        hold = False
        max_hold = 0
    if chain and not shared:
        raise SystemExit(f"{entry['id']}: declared chain without shared canvas")
    if hold and max_hold <= 0:
        raise SystemExit(f"{entry['id']}: declared persistent hold without max_hold_us")
    row: dict[str, Any] = {
        "motion_id": entry["id"],
        "family": family_for(entry, target),
        "target": target,
        "supports_chain": chain,
        "supports_shared_canvas": shared,
        "supports_persistent_hold": hold,
    }
    if max_hold > 0:
        row["max_hold_us"] = max_hold
    return row


def generate() -> bytes:
    registry = load_json(REGISTRY_PATH)
    entries = registry.get("entries")
    if not isinstance(entries, list) or not entries:
        raise SystemExit(f"{REGISTRY_PATH}: entries must be a non-empty array")
    declared, sources = template_capabilities()
    rows: list[dict[str, Any]] = []
    for entry in entries:
        if entry.get("status") != "active" or not entry.get("renderer_supported"):
            continue
        # A capability row names a composition role. Registry entries with no
        # target are internal map/camera animations, not members the editorial
        # contract can place; they stay out of the role catalog entirely.
        if not entry_targets(entry):
            continue
        declared_row = declared.get(entry["id"])
        rows.append(capability_for(entry, declared_row))
    rows.sort(key=lambda row: row["motion_id"])
    document = {
        "schema_version": SCHEMA_VERSION,
        "catalog_revision": CATALOG_REVISION,
        "description": DESCRIPTION,
        "motions": rows,
    }
    encoded = json.dumps(document, indent=2, ensure_ascii=False) + "\n"
    print(
        f"generate-motion-capabilities: {len(rows)} rows from {len(declared)} "
        f"ChrononTemplate declarations ({len(sources)} source rows)",
        file=sys.stderr,
    )
    return encoded.encode("utf-8")


def write_or_check(encoded: bytes, check: bool) -> int:
    targets = (CONTRACT_PATH, EMBEDDED_PATH, VENDORED_PATH)
    if check:
        stale = [path for path in targets if not path.exists() or path.read_bytes() != encoded]
        for path in stale:
            print(f"stale: {path}", file=sys.stderr)
        return 1 if stale else 0
    for path in targets:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(encoded)
        print(f"wrote: {path}", file=sys.stderr)
    return 0


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true", help="fail when a generated copy is stale")
    args = parser.parse_args()
    return write_or_check(generate(), args.check)


if __name__ == "__main__":
    raise SystemExit(main())
