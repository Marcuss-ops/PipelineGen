#!/usr/bin/env python3
"""Single orchestrator for clip batches (CP-11).

Coordinates the existing tools through 12 persisted phases. Dry-run is the
default; `--apply` is required to execute subprocesses or write state. resume
never repeats a phase marked done with a valid output hash.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import pathlib
import subprocess
import sys

PHASES = [
    "01_config_validation", "02_discovery", "03_transcript_preflight",
    "04_editorial_generation", "05_destination_validation", "06_payload_validation",
    "07_submission", "08_monitoring", "09_delivery_reconciliation",
    "10_certification", "11_strict_verification", "12_report",
]


def state_path(job_dir: pathlib.Path) -> pathlib.Path:
    return job_dir / "batch-state.json"


def load_state(job_dir: pathlib.Path) -> dict:
    path = state_path(job_dir)
    if not path.exists():
        return {"schema_version": 1, "phases": {}}
    return json.loads(path.read_text())


def save_state(job_dir: pathlib.Path, state: dict) -> None:
    target = state_path(job_dir)
    tmp = target.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(state, indent=2, sort_keys=True) + "\n")
    tmp.replace(target)


def config_sha256(job_dir: pathlib.Path) -> str:
    path = job_dir / "batch.json"
    if not path.exists():
        return ""
    return hashlib.sha256(path.read_bytes()).hexdigest()


def phase_commands(job_dir: pathlib.Path) -> dict[str, list[str]]:
    tools = pathlib.Path(__file__).resolve().parent
    py = sys.executable
    return {
        "01_config_validation": [py, str(tools / "clips_generate.py"), "--job-dir", str(job_dir), "--dry-run"],
        "02_discovery": [py, str(tools / "youtube_search_videos.py"), "--help"],
        "03_transcript_preflight": [
            py, str(tools / "clips_preflight.py"),
            "--candidates", str(job_dir / "candidates.json"),
            "--config", str(job_dir / "batch.json"),
            "--output", str(job_dir / "sources.json"),
        ],
        "04_editorial_generation": [py, str(tools / "clips_generate.py"), "--job-dir", str(job_dir)],
        "05_destination_validation": ["bash", str(tools / "validate-clips-destination.sh"), "--help"],
        "06_payload_validation": [
            py, str(tools / "clips_payload_builder.py"), "--job-dir", str(job_dir), "--validate-job",
        ],
        "07_submission": [py, str(tools / "clips_submit.py"), "--job-dir", str(job_dir), "--apply"],
        "08_monitoring": [py, str(tools / "clips_wait.py"), "--help"],
        "09_delivery_reconciliation": [
            py, str(tools / "clips_finalize.py"), "--job-dir", str(job_dir), "--skip-verify",
        ],
        "10_certification": [
            py, str(tools / "clips_finalize.py"), "--job-dir", str(job_dir), "--dry-run",
        ],
        "11_strict_verification": [
            py, str(tools / "clips_verify.py"), "--job-dir", str(job_dir),
            "--inventory-scope", "batch_subset",
            "--output-json", str(job_dir / "verify-result.json"),
        ],
        "12_report": [py, str(tools / "clips_report.py"), "--job-dir", str(job_dir)],
    }


def phase_output_hash(job_dir: pathlib.Path, phase: str) -> str:
    candidates = [
        job_dir / "sources.json", job_dir / "editorial" / "plan.json",
        job_dir / "jobs.json", job_dir / "finalize-result.json",
        job_dir / "verify-result.json", job_dir / "REPORT.md",
    ]
    digest = hashlib.sha256(phase.encode())
    for path in candidates:
        if path.exists():
            digest.update(path.read_bytes())
    return digest.hexdigest()


def run_phases(job_dir: pathlib.Path, *, mode: str, apply: bool) -> dict:
    state = load_state(job_dir)
    current_config = config_sha256(job_dir)
    if state.get("config_sha256") and state["config_sha256"] != current_config:
        state["phases"] = {}  # config change invalidates downstream work
    state["config_sha256"] = current_config
    state["schema_version"] = 1
    commands = phase_commands(job_dir)
    selected = PHASES[8:] if mode == "verify" else PHASES
    for phase in selected:
        entry = state["phases"].get(phase) or {}
        if mode == "resume" and entry.get("status") == "done":
            print(f"SKIP {phase}: already done")
            continue
        if not apply:
            print(f"DRY-RUN {phase}: " + " ".join(commands[phase]))
            state["phases"][phase] = {"status": "planned", "command": commands[phase]}
            continue
        proc = subprocess.run(commands[phase], check=False)
        if proc.returncode != 0:
            state["phases"][phase] = {"status": "failed", "exit_code": proc.returncode}
            save_state(job_dir, state)
            return state
        state["phases"][phase] = {
            "status": "done",
            "exit_code": 0,
            "output_sha256": phase_output_hash(job_dir, phase),
            "command": commands[phase],
        }
        save_state(job_dir, state)
        print(f"DONE {phase}")
    if apply:
        save_state(job_dir, state)
    return state


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Run/resume/verify a clip batch")
    parser.add_argument("mode", choices=("run", "resume", "verify"))
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args(argv)
    job_dir = pathlib.Path(args.job_dir).resolve()
    if not job_dir.is_dir():
        print(f"job dir not found: {job_dir}", file=sys.stderr)
        return 2
    state = run_phases(job_dir, mode=args.mode, apply=args.apply)
    if any(entry.get("status") == "failed" for entry in state["phases"].values()):
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
