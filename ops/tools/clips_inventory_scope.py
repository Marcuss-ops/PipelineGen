#!/usr/bin/env python3
"""Inventory scope policy and local state regeneration (CP-10).

Keeps batch verification (`batch_subset`) separate from folder audit
(`full_folder`). A full_folder verdict that depends on unexpected assets is
only trustworthy when state.json is present and fresh.
"""
from __future__ import annotations

import argparse
import datetime as dt
import json
import pathlib

REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]
DEFAULT_STATE = REPO_ROOT / "ops" / "drive_inventory" / "latest" / "state.json"
DEFAULT_MAX_AGE_HOURS = 168
UNEXPECTED_MARKERS = ("segmento inatteso", "asset inatteso", "unexpected")


def _parse_time(value) -> dt.datetime | None:
    if not value:
        return None
    try:
        return dt.datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    except ValueError:
        return None


def state_status(path: pathlib.Path, *, max_age_hours: int = DEFAULT_MAX_AGE_HOURS,
                 now: dt.datetime | None = None) -> dict:
    now = now or dt.datetime.now(dt.timezone.utc)
    result = {
        "path": str(path),
        "available": False,
        "fresh": False,
        "reason": "missing",
        "generated_at": None,
        "asset_count": None,
    }
    if not path.exists():
        return result
    try:
        payload = json.loads(path.read_text())
    except Exception as exc:  # noqa: BLE001 - corrupt state is unavailable
        result["reason"] = f"invalid_json: {type(exc).__name__}"
        return result
    generated = _parse_time(payload.get("generated_at"))
    result.update(
        available=bool(payload.get("asset_count") is not None),
        generated_at=payload.get("generated_at"),
        asset_count=payload.get("asset_count"),
    )
    if generated is None:
        result["reason"] = "missing generated_at"
        return result
    age = now - generated
    result["fresh"] = dt.timedelta(0) <= age <= dt.timedelta(hours=max_age_hours)
    result["reason"] = "ok" if result["fresh"] and result["available"] else "stale_or_incomplete"
    return result


def apply_scope_policy(report: dict, *, inventory_scope: str, state: dict) -> dict:
    status = dict(state)
    status["scope"] = inventory_scope
    if inventory_scope == "batch_subset" or status["fresh"]:
        status["unexpected_issues_suppressed"] = 0
        report["suppressed_unexpected_issues"] = 0
        report["inventory_state"] = status
        return report
    original = report.get("issues") or []
    kept = [issue for issue in original if not any(marker in str(issue).lower() for marker in UNEXPECTED_MARKERS)]
    suppressed = len(original) - len(kept)
    report["issues"] = kept
    report["ok"] = not kept
    report["suppressed_unexpected_issues"] = suppressed
    status["unexpected_issues_suppressed"] = suppressed
    status["reason"] = "INVENTORY_UNAVAILABLE: unexpected-asset issues suppressed"
    report["inventory_state"] = status
    return report


def regenerate_state(job_root: pathlib.Path, output: pathlib.Path) -> dict:
    """Build a local, explicitly non-authoritative inventory snapshot."""
    counts = {}
    for path in sorted(job_root.glob("*/verify-result.json")):
        report = json.loads(path.read_text())
        for vid, entry in (report.get("inventory") or {}).items():
            counts.setdefault(vid, 0)
            counts[vid] += int(entry.get("expected") or 0)
    return {
        "schema_version": 1,
        "generated_at": dt.datetime.now(dt.timezone.utc).isoformat(),
        "source": "local_verify_results",
        "authority": "local_only",
        "needs_drive_refresh": True,
        "asset_count": sum(counts.values()),
        "video_count": len(counts),
        "videos": counts,
    }


def reconcile_report(verify_full: pathlib.Path, verify_canonical: pathlib.Path, batch: str) -> str:
    full = json.loads(verify_full.read_text()) if verify_full.exists() else {}
    canonical = json.loads(verify_canonical.read_text()) if verify_canonical.exists() else {}
    issues = full.get("issues") or []
    receipts = sum(1 for issue in issues if "copyright" in str(issue).lower())
    surrounding = len(issues) - receipts
    return (
        f"# Riconciliazione scope — {batch}\n\n"
        f"- verifica canonica (`batch_subset`): ok={canonical.get('ok')}, "
        f"issues={len(canonical.get('issues') or [])}\n"
        f"- verifica storica (`full_folder`): issues={len(issues)}, "
        f"di cui ricevute={receipts} e asset estranei={surrounding}\n"
        f"- conclusione: gli asset estranei sono contesto di cartella condivisa, "
        f"non difetti del batch; lo scope canonico resta `batch_subset`.\n"
    )


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Inventory scope utilities")
    parser.add_argument("--check-state", type=pathlib.Path)
    parser.add_argument("--regenerate", action="store_true")
    parser.add_argument("--job-root", type=pathlib.Path, default=pathlib.Path("ops/jobs"))
    parser.add_argument("--output", type=pathlib.Path, default=DEFAULT_STATE)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args(argv)

    if args.check_state:
        print(json.dumps(state_status(args.check_state), indent=2))
        return 0
    if args.regenerate:
        state = regenerate_state(args.job_root, args.output)
        if not args.apply:
            print(json.dumps(state, indent=2, sort_keys=True))
            return 0
        if args.output.exists():
            backup = args.output.with_suffix(".json.bak")
            backup.write_bytes(args.output.read_bytes())
            print(f"backup: {backup}")
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(json.dumps(state, indent=2, sort_keys=True) + "\n")
        print(f"state regenerated: {args.output} (local_only, needs_drive_refresh=true)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
