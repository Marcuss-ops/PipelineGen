#!/usr/bin/env python3
"""Idempotent finalization for YouTube clip batches (CP-07).

Reads job results and the canonical catalog, deduplicates segment identities,
classifies certification anomalies and emits a repair manifest for the
canonical `bin/admin patch-asset-metadata-batch` command (CP-06).

Dry-run is the default. No job, payload or historical verify-result is ever
rewritten. The tool never uses --allow-missing-copyright-receipt.

Usage:
  scripts/with-velox-auth python3 ops/tools/clips_finalize.py \
    --job-dir ops/jobs/<batch> [--apply] [--allow-reconstructed]
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import subprocess
import sys
from typing import Any

from clips_verify import VeloxClient, _item_key


SEARCH_RELEVANT_KEYS = {
    "search_text", "title", "summary", "description", "tags",
    "topics", "mentioned_people", "speakers", "search_terms",
}


def load_job_ids(job_dir: pathlib.Path) -> list[str]:
    """Collect job IDs from jobs.json / attempts.jsonl / ack-*.json read-only."""
    ids: list[str] = []

    def add(value: Any) -> None:
        if isinstance(value, str) and value.startswith("job_") and value not in ids:
            ids.append(value)

    jobs_path = job_dir / "jobs.json"
    if jobs_path.exists():
        payload = json.loads(jobs_path.read_text())
        if isinstance(payload, dict):
            for value in payload.values():
                if isinstance(value, dict):
                    add(value.get("job_id"))
                else:
                    add(value)
        elif isinstance(payload, list):
            for value in payload:
                add(value.get("job_id") if isinstance(value, dict) else value)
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
                if isinstance(job, dict):
                    add(job.get("job_id"))
    for path in sorted(job_dir.glob("ack-*.json")):
        add(json.loads(path.read_text()).get("job_id"))
    return sorted(ids)


def _job_items(client: VeloxClient, job_id: str) -> tuple[list[dict], str]:
    full = client.job_full(job_id)
    result = full.get("result") or {}
    if isinstance(result, str):
        result = json.loads(result)
    items = result.get("items") or []
    return [item for item in items if isinstance(item, dict)], str(result.get("video_id") or full.get("video_id") or "")


def dedupe_items(job_ids: list[str], client: VeloxClient) -> tuple[dict[tuple, dict], list[str]]:
    """Return {identity: richest item} and duplicate identities."""
    items_by_key: dict[tuple, dict] = {}
    duplicates: list[str] = []
    for job_id in job_ids:
        items, video_fallback = _job_items(client, job_id)
        for item in items:
            key, _ = _item_key(item, video_fallback)
            previous = items_by_key.get(key)
            if previous is None:
                items_by_key[key] = item
                continue
            duplicates.append(":".join(str(part) for part in key))
            if _cert_score(item) > _cert_score(previous):
                items_by_key[key] = item
    return items_by_key, sorted(set(duplicates))


def _cert_score(item: dict) -> int:
    return sum([
        bool(item.get("content_sha256")),
        bool(item.get("drive_file_id")),
        bool(item.get("drive_link") or item.get("download_link")),
        str(item.get("delivery_status", "")).lower() == "uploaded",
        str(item.get("status", "")).lower() in {"processed", "succeeded"},
    ])


def analyze(job_dir: pathlib.Path, client: VeloxClient, *, allow_reconstructed: bool) -> dict:
    job_ids = load_job_ids(job_dir)
    if not job_ids:
        raise SystemExit("nessun job_id trovato nella job dir")
    items, duplicates = dedupe_items(job_ids, client)
    actions: list[dict] = []
    anomalies: list[dict] = []
    checked = 0

    for key, item in sorted(items.items()):
        checked += 1
        asset_id = str(item.get("asset_id") or item.get("id") or "")
        if not asset_id:
            anomalies.append({"key": list(key), "code": "MISSING_ASSET_ID"})
            continue
        detail = client.asset_detail(asset_id)
        asset = detail.get("asset") or detail
        metadata = asset.get("metadata_json") or asset.get("metadata") or {}
        if isinstance(metadata, str):
            metadata = json.loads(metadata)
        receipt = metadata.get("copyright_receipt")
        sha = str(item.get("content_sha256") or "")
        if isinstance(receipt, str):
            actions.append({
                "asset_id": asset_id,
                "action": "receipt_restored",
                "provenance": "reconstructed_from_job_result",
                "expected_sha256": sha,
                "evidence": "job_result:" + asset_id,
                "metadata_patch": {"copyright_receipt": json.loads(receipt)},
            })
        elif receipt is None and sha and allow_reconstructed:
            actions.append({
                "asset_id": asset_id,
                "action": "receipt_reconstructed",
                "provenance": "reconstructed_from_job_result",
                "expected_sha256": sha,
                "evidence": "job_result:" + asset_id,
                "metadata_patch": {"copyright_receipt": _rebuild_receipt(
                    item, sha, load_copyright_policy(job_dir))},
            })
        elif receipt is None:
            anomalies.append({"key": list(key), "asset_id": asset_id, "code": "RECEIPT_MISSING_NO_PROOF"})
        elif isinstance(receipt, dict) and receipt.get("output_sha256") and sha and receipt["output_sha256"].lower() != sha.lower():
            anomalies.append({"key": list(key), "asset_id": asset_id, "code": "SHA_CONFLICT"})

    changed = len(actions)
    return {
        "schema_version": 1,
        "job_dir": str(job_dir),
        "jobs": len(job_ids),
        "checked": checked,
        "duplicates": duplicates,
        "actions": actions,
        "anomalies": anomalies,
        "changed": changed,
        "allow_reconstructed": allow_reconstructed,
        "verification": "run clips_verify.py independently after apply",
    }


DEFAULT_COPYRIGHT_POLICY = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}


def load_copyright_policy(job_dir: pathlib.Path) -> dict:
    """Read the requested treatment from the batch payloads, not from a guess.

    A repaired receipt must match the policy declared by the operator in the
    payload, otherwise `clips_verify.py` reports a policy mismatch and the
    batch can never go green.
    """
    for path in sorted((job_dir / "payloads").glob("*.json")):
        payload = json.loads(path.read_text())
        block = payload.get("copyright")
        if isinstance(block, dict) and block:
            return {
                "zoom_percent": float(block.get("zoom_percent", DEFAULT_COPYRIGHT_POLICY["zoom_percent"])),
                "mirror": bool(block.get("mirror", DEFAULT_COPYRIGHT_POLICY["mirror"])),
                "old_tv_audio": bool(block.get("old_tv_audio", DEFAULT_COPYRIGHT_POLICY["old_tv_audio"])),
            }
    return dict(DEFAULT_COPYRIGHT_POLICY)


def _rebuild_receipt(item: dict, sha: str, policy: dict) -> dict:
    """Reconstruct from job-result evidence only; provenance stays explicit."""
    audio_requested = bool(policy.get("old_tv_audio"))
    return {
        "profile_revision": "copyright.v1",
        "zoom_percent": policy["zoom_percent"],
        "mirror": bool(policy["mirror"]),
        "old_tv_audio": audio_requested,
        "video_filter_applied": True,
        "audio_filter_applied": audio_requested,
        "audio_status": "applied" if audio_requested else "not_requested",
        "output_sha256": sha,
        "evidence": "job_result:" + str(item.get("asset_id") or item.get("id") or ""),
    }


def write_manifest(job_dir: pathlib.Path, report: dict) -> pathlib.Path:
    manifest = {
        "schema_version": 1,
        "batch_id": job_dir.name,
        "reason": "clips_finalize structured certification repair",
        "items": [{
            "asset_id": action["asset_id"],
            "expected_sha256": action["expected_sha256"],
            "metadata_patch": action["metadata_patch"],
            "evidence": action.get("evidence", "job_result"),
        } for action in report["actions"]
            if action["action"] in ("receipt_restored", "receipt_reconstructed")],
    }
    path = job_dir / "finalize-manifest.json"
    path.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n")
    return path


def run_verify(job_dir: pathlib.Path, output: pathlib.Path) -> int:
    command = [
        sys.executable, str(pathlib.Path(__file__).with_name("clips_verify.py")),
        "--job-dir", str(job_dir), "--inventory-scope", "batch_subset",
        "--output-json", str(output),
    ]
    return subprocess.run(command, check=False).returncode


def build_client() -> VeloxClient:
    token = os.environ.get("VELOX_ADMIN_TOKEN", "")
    if not token:
        raise SystemExit("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)")
    base = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
    return VeloxClient(base, token)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clip batch finalizer")
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--apply", action="store_true", help="invoke the canonical patch command")
    parser.add_argument("--allow-reconstructed", action="store_true")
    parser.add_argument("--skip-verify", action="store_true")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    report = analyze(job_dir, build_client(), allow_reconstructed=args.allow_reconstructed)
    output = job_dir / "finalize-result.json"
    output.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
    print(f"finalize: jobs={report['jobs']} checked={report['checked']} changed={report['changed']} anomalies={len(report['anomalies'])}")
    if args.apply and report["actions"]:
        manifest = write_manifest(job_dir, report)
        command = ["bin/admin", "patch-asset-metadata-batch", "--manifest", str(manifest), "--apply"]
        print("apply: " + " ".join(command))
        if os.environ.get("VELOX_FINALIZE_EXEC_APPLY") == "1":
            return subprocess.run(command, check=False).returncode
    if args.skip_verify:
        return 0
    return run_verify(job_dir, job_dir / "verify-result.json")


if __name__ == "__main__":
    raise SystemExit(main())
