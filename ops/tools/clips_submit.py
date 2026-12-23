#!/usr/bin/env python3
"""Single idempotent submitter for clip batches (CP-08 + CP-13).

Dry-run is the default. `--apply` posts each validated payload to
/api/clips/process with a deterministic idempotency key derived from
batch.json, source identity and revision. Existing jobs.json entries are
reused, never resubmitted.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import pathlib
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request


class SubmitError(Exception):
    pass


def canonical_json(value) -> str:
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def idempotency_key(cfg: dict, source_id: str, revision: int | None = None) -> str:
    revision = int(revision if revision is not None else cfg.get("revision", 1))
    body = canonical_json({
        "batch": cfg.get("batch_id", ""),
        "source": source_id,
        "revision": revision,
    })
    digest = hashlib.sha256(body.encode()).hexdigest()[:16]
    return f"{cfg.get('batch_id', 'batch')}-r{revision}-{source_id}-{digest}"


def source_id_from_payload(payload: dict) -> str:
    url = str(payload.get("video_url") or payload.get("url") or "")
    if "v=" in url:
        return urllib.parse.parse_qs(urllib.parse.urlparse(url).query).get("v", ["unknown"])[0]
    return url.rsplit("/", 1)[-1] or "unknown"


def load_cfg(job_dir: pathlib.Path) -> dict:
    path = job_dir / "batch.json"
    if not path.exists():
        raise SubmitError(f"missing batch.json in {job_dir}")
    return json.loads(path.read_text())


def load_existing_jobs(job_dir: pathlib.Path) -> dict[str, dict]:
    path = job_dir / "jobs.json"
    if not path.exists():
        return {}
    payload = json.loads(path.read_text())
    if isinstance(payload, list):
        return {str(item.get("name", item.get("video_id", i))): item for i, item in enumerate(payload) if isinstance(item, dict)}
    return {str(key): value for key, value in payload.items() if isinstance(value, dict)}


def validate_payloads(job_dir: pathlib.Path) -> None:
    builder = pathlib.Path(__file__).with_name("clips_payload_builder.py")
    proc = subprocess.run(
        [sys.executable, str(builder), "--job-dir", str(job_dir), "--validate-job"],
        check=False, capture_output=True, text=True,
    )
    if proc.returncode != 0:
        raise SubmitError("payload validation failed: " + (proc.stdout + proc.stderr).strip()[:800])


def post_payload(base: str, token: str, payload: dict) -> dict:
    url = base.rstrip("/") + "/api/clips/process"
    data = json.dumps(payload).encode()
    req = urllib.request.Request(url, data=data, method="POST", headers={
        "X-Velox-Admin-Token": token,
        "Content-Type": "application/json",
    })
    try:
        with urllib.request.urlopen(req, timeout=120) as response:
            return json.loads(response.read().decode())
    except urllib.error.HTTPError as exc:
        raise SubmitError(f"HTTP {exc.code}: {exc.read().decode(errors='replace')[:300]}") from exc
    except Exception as exc:  # noqa: BLE001 - network/timeout
        raise SubmitError(f"{type(exc).__name__}: {exc}") from exc


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Submit a validated clip batch")
    parser.add_argument("--job-dir", required=True)
    parser.add_argument("--apply", action="store_true", help="perform HTTP submission")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    try:
        cfg = load_cfg(job_dir)
        validate_payloads(job_dir)
    except SubmitError as exc:
        print(f"ERRORE: {exc}", file=sys.stderr)
        return 2

    payloads = sorted((job_dir / "payloads").glob("*.json"))
    if not payloads:
        print(f"no payloads in {job_dir / 'payloads'}", file=sys.stderr)
        return 2
    existing = load_existing_jobs(job_dir)
    token = "" if args.apply else "dry-run"
    if args.apply:
        token = os.environ.get("VELOX_ADMIN_TOKEN", "")
        if not token:
            print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
            return 2
    base = "http://127.0.0.1:8000"

    jobs: dict[str, dict] = {}
    for path in payloads:
        payload = json.loads(path.read_text())
        source = source_id_from_payload(payload)
        key = idempotency_key(cfg, source)
        name = path.stem
        previous = existing.get(name) or next(
            (entry for entry in existing.values() if entry.get("idempotency_key") == key), None)
        if previous and previous.get("job_id"):
            jobs[name] = previous
            print(f"REUSE {name}: {previous['job_id']}")
            continue
        if not args.apply:
            jobs[name] = {"name": name, "idempotency_key": key, "job_id": "", "payload_sha256": hashlib.sha256(path.read_bytes()).hexdigest()}
            print(f"DRY-RUN {name}: {key}")
            continue
        response = post_payload(base, token, payload)
        job_id = str(response.get("job_id") or response.get("id") or "")
        if not job_id:
            raise SubmitError(f"no job_id in response for {name}: {response}")
        jobs[name] = {
            "name": name,
            "job_id": job_id,
            "idempotency_key": key,
            "payload_sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
        }
        print(f"SUBMITTED {name}: {job_id}")

    if args.apply:
        (job_dir / "jobs.json").write_text(json.dumps(jobs, indent=2, sort_keys=True) + "\n")
        print(f"jobs.json written: {len(jobs)} jobs")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
