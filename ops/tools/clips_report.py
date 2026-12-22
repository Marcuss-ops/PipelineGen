#!/usr/bin/env python3
"""Generate REPORT.md from verified batch artifacts (CP-12)."""
from __future__ import annotations

import argparse
import json
import pathlib


def load(path: pathlib.Path) -> dict:
    if not path.exists():
        return {}
    return json.loads(path.read_text())


def count_by_status(sources: dict) -> dict:
    counts: dict[str, int] = {}
    for value in sources.values() if isinstance(sources, dict) else sources:
        if isinstance(value, dict):
            status = str(value.get("status") or "UNKNOWN")
            counts[status] = counts.get(status, 0) + 1
    return counts


def generate(job_dir: pathlib.Path) -> str:
    batch = load(job_dir / "batch.json")
    sources = load(job_dir / "sources.json")
    plan = load(job_dir / "editorial" / "plan.json")
    jobs = load(job_dir / "jobs.json")
    finalize = load(job_dir / "finalize-result.json")
    verify = load(job_dir / "verify-result.json")
    state = load(job_dir / "batch-state.json")
    status_counts = count_by_status(sources)
    lines = [
        f"# {batch.get('batch_id', job_dir.name)} — REPORT generato",
        "",
        "## Scope",
        "",
        f"- batch_id: `{batch.get('batch_id', '')}`",
        f"- revisione: `{batch.get('revision', 1)}`",
        f"- sorgenti utilizzabili: `{status_counts.get('USABLE_ORIGINAL', 0) + status_counts.get('USABLE_TRANSLATED', 0)}`",
        f"- candidati esclusi: `{sum(v for k, v in status_counts.items() if k not in ('USABLE_ORIGINAL', 'USABLE_TRANSLATED'))}`",
        "",
        "## Esecuzione",
        "",
        f"- job registrati: `{len(jobs)}`",
        f"- segmenti pianificati: `{len(plan.get('items') or [])}` sorgenti",
        f"- fasi completate: `{sum(1 for e in (state.get('phases') or {}).values() if e.get('status') == 'done')}`",
        "",
        "## Certificazione e verifica",
        "",
        f"- finalizzazione: changed=`{finalize.get('changed', 'n/d')}`, anomalies=`{len(finalize.get('anomalies') or [])}`",
        f"- verifica: ok=`{verify.get('ok', 'n/d')}`, issues=`{len(verify.get('issues') or [])}`",
        f"- scope: `{verify.get('inventory_state', {}).get('scope', 'n/d')}`",
        "",
        "Questo report è generato dai JSON della job dir; nessun conteggio è manuale.",
    ]
    return "\n".join(lines) + "\n"


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Generate REPORT.md from verified artifacts")
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--output", default="")
    args = parser.parse_args(argv)
    job_dir = pathlib.Path(args.job_dir).resolve()
    target = pathlib.Path(args.output) if args.output else job_dir / "REPORT.generated.md"
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(generate(job_dir))
    print(f"report written: {target}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
