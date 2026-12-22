#!/usr/bin/env python3
"""CP-14 regression harness for the six 21–22 December clip batches.

Read-only by default. It inventories the six job dirs, recomputes the expected
counts from local artifacts and emits the commands for an isolated replay.
`--apply` is refused unless VELOX_REGRESSION_ENV=isolated is set; even then the
tool only prints the replay plan — it never submits jobs or touches assets.
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import sys

BATCHES = {
    "malanga_interviste_20261222": {"jobs": 11, "clips": 428, "receipts": 428, "deferred": 22},
    "garlasco_new_20261221_late": {"jobs": 20, "clips": 158, "receipts": 157, "deferred": 55},
    "garlasco_new_20261221_wave2": {"jobs": 20, "clips": 706, "receipts": 706, "deferred": 105},
    "ballando_stelle_20261221": {"jobs": 15, "clips": 122, "receipts": 122, "deferred": 25},
    "sibaldi_saggezza_20261221": {"jobs": 10, "clips": 137, "receipts": 137, "deferred": 10},
    "rapina_villa_milano_20261221": {"jobs": 4, "clips": 63, "receipts": 63, "deferred": 8},
}
TOTALS = {"jobs": 80, "clips": 1614, "receipts": 1613, "deferred": 225, "duplicates": 241}


def load_json(path: pathlib.Path, default=None):
    if not path.exists():
        return default
    return json.loads(path.read_text())


def collect_job_ids(job_dir: pathlib.Path) -> list[str]:
    ids = []
    jobs = load_json(job_dir / "jobs.json", {})
    values = jobs.values() if isinstance(jobs, dict) else jobs
    for value in values or []:
        job_id = value.get("job_id") if isinstance(value, dict) else value
        if isinstance(job_id, str) and job_id.startswith("job_") and job_id not in ids:
            ids.append(job_id)
    return sorted(ids)


def collect_unique_items(job_dir: pathlib.Path) -> tuple[int, int]:
    seen = set()
    total = 0
    attempts = job_dir / "attempts.jsonl"
    if attempts.exists():
        for line in attempts.read_text().splitlines():
            if not line.strip():
                continue
            try:
                record = json.loads(line)
            except json.JSONDecodeError:
                continue
            for job in record.get("jobs") or []:
                for item in job.get("items") or []:
                    if not isinstance(item, dict):
                        continue
                    total += 1
                    key = (item.get("asset_id") or item.get("id") or
                           (item.get("start"), item.get("end")))
                    seen.add(str(key))
    return len(seen), max(0, total - len(seen))


def inventory(job_root: pathlib.Path) -> dict:
    batches = {}
    for name, expected in BATCHES.items():
        job_dir = job_root / name
        unique, duplicates = collect_unique_items(job_dir)
        batches[name] = {
            "exists": job_dir.exists(),
            "job_ids": len(collect_job_ids(job_dir)),
            "expected": expected,
            "observed_unique_items": unique,
            "observed_duplicates": duplicates,
        }
    return {
        "schema_version": 1,
        "batches": batches,
        "totals": TOTALS,
        "read_only": True,
    }


def regression_commands(repo_root: pathlib.Path) -> list[str]:
    tools = repo_root / "ops" / "tools"
    return [
        "go test ./internal/platform/postgres/media -run 'Certification' -count=1",
        "go test ./internal/capabilities/youtube/jobs -run 'Resume|ResultDedupe|CertificationBarrier' -count=1",
        "go test ./internal/capabilities/youtube/usecase -run 'CertificationVerifier' -count=1",
        "make verify-main",
        f"python3 -m pytest {tools}/tests -q -k 'clips_finalize or clips_generate or clips_preflight or clips_inventory_scope or clips_batch'",
    ]


def canary_gate(finalize: dict, verify: dict) -> dict:
    issues = verify.get("issues") or []
    checks = {
        "finalize_changed_zero": int(finalize.get("changed", -1)) == 0,
        "verify_ok": bool(verify.get("ok")),
        "verify_no_issues": len(issues) == 0,
        "scope_batch_subset": (verify.get("inventory_state") or {}).get("scope") == "batch_subset",
        "no_permissive_flag": not finalize.get("allow_missing_copyright_receipt", False),
    }
    return {"checks": checks, "passed": all(checks.values())}


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="CP-14 read-only regression harness")
    parser.add_argument("--job-root", default="ops/jobs")
    parser.add_argument("--output", default="")
    parser.add_argument("--apply", action="store_true", help="print isolated replay plan")
    args = parser.parse_args(argv)

    job_root = pathlib.Path(args.job_root).resolve()
    report = inventory(job_root)
    repo_root = pathlib.Path(__file__).resolve().parents[3]
    report["commands"] = regression_commands(repo_root)

    if args.apply and os.environ.get("VELOX_REGRESSION_ENV", "") != "isolated":
        print("refusing --apply: VELOX_REGRESSION_ENV must be 'isolated'", file=sys.stderr)
        return 2
    if args.output:
        target = pathlib.Path(args.output)
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
        print(f"regression report: {target}")
    else:
        print(json.dumps(report["totals"], indent=2, sort_keys=True))
    if args.apply:
        print("isolated replay plan (no jobs submitted):")
        for command in report["commands"]:
            print("  " + command)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
