#!/usr/bin/env python3
"""Canonical wait monitor for clip jobs (ticket 06).

- Dynamic default timeout: max(600, 2 * (300 + total_segments * 15)) seconds.
- Polls GET /api/jobs/<id>/full, tolerating transient network errors.
- Exit codes: 0 all SUCCEEDED, 1 args/network-persistent or job FAILED/CANCELLED,
  2 timeout with pending jobs (use `--resume`, never resubmit).
- Writes `wait-result.json` and supports `--resume` to keep monitoring only
  the pending jobs.

Usage (inside scripts/with-velox-auth):
  python3 ops/tools/clips_wait.py \
    --jobs-json ops/jobs/<job>/jobs.json \
    --payload-dir ops/jobs/<job>/payloads \
    --json-out wait-result.json [--timeout-s 1800] [--poll-s 15] [--resume]
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import pathlib
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone

TERMINAL_STATUSES = {"SUCCEEDED", "FAILED", "CANCELLED"}
NON_TERMINAL_STATUSES = {"RUNNING", "QUEUED", "PENDING", "WAITING", "STARTED", "DEFERRED"}
FAILED_STATUSES = {"FAILED", "CANCELLED"}


def flushed_print(*args, **kwargs):
    """Print with immediate flush so redirected logs show live progress."""
    kwargs.setdefault("flush", True)
    print(*args, **kwargs)


def _outcome(done_list: list[dict], pending_list: list[dict], *,
             timed_out: bool = False) -> tuple[str, int, list[dict]]:
    """Single cumulative outcome rule shared by polling end and resume."""
    failed = [d for d in done_list if d.get("status") in FAILED_STATUSES]
    if timed_out or pending_list:
        return "TIMEOUT", 2, failed
    if failed:
        return "FAILED", 1, failed
    return "OK", 0, failed


def _validate_checkpoint(prev) -> tuple[list[dict], list[dict], str, int]:
    """Validate a saved wait-result report; returns (done, pending, status, code)."""
    if not isinstance(prev, dict):
        raise ValueError("report non oggetto JSON")
    done = prev.get("done")
    pending = prev.get("pending")
    if not isinstance(done, list) or not isinstance(pending, list):
        raise ValueError("done/pending devono essere liste")
    if len(done) + len(pending) == 0:
        raise ValueError("report senza job")
    names: set[str] = set()
    ids: set[str] = set()
    for label, rows, terminal in (("done", done, True), ("pending", pending, False)):
        for i, row in enumerate(rows):
            if not isinstance(row, dict):
                raise ValueError(f"{label}[{i}] non è un oggetto")
            name = row.get("name")
            jid = row.get("job_id")
            if not isinstance(name, str) or not name.strip():
                raise ValueError(f"{label}[{i}]: name mancante o vuoto")
            if not isinstance(jid, str) or not jid.strip():
                raise ValueError(f"{label}[{i}]: job_id mancante o vuoto")
            if name in names:
                raise ValueError(f"identità duplicata: name={name!r}")
            if jid in ids:
                raise ValueError(f"identità duplicata: job_id={jid!r}")
            names.add(name)
            ids.add(jid)
            status = row.get("status")
            if not isinstance(status, str) or not status:
                raise ValueError(f"{label}[{i}] ({name}): status mancante")
            if terminal and status not in TERMINAL_STATUSES:
                raise ValueError(f"done[{i}] ({name}): status terminale atteso, trovato {status!r}")
            if not terminal and (
                status in TERMINAL_STATUSES
                or (status not in NON_TERMINAL_STATUSES and row.get("terminal") is False)
            ):
                raise ValueError(
                    f"pending[{i}] ({name}): status non terminale atteso, trovato {status!r}")
    status, code, _ = _outcome(list(done), list(pending))
    saved_status = prev.get("status")
    saved_code = prev.get("exit_code")
    if saved_status is not None and saved_status != status:
        raise ValueError(
            f"status salvato incoerente: {saved_status!r} != {status!r} calcolato")
    if saved_code is not None and saved_code != code:
        raise ValueError(
            f"exit_code salvato incoerente: {saved_code!r} != {code!r} calcolato")
    return done, pending, status, code


def default_timeout_for(payload_dir: pathlib.Path, names: list[str]) -> int:
    total = 0
    for name in names:
        p = payload_dir / f"{name}.json"
        if p.exists():
            try:
                total += len(json.loads(p.read_text()).get("segments") or [])
            except Exception:
                pass
    return int(max(600, 2 * (300 + total * 15)))


class VeloxJobClient:
    def __init__(self, base: str, token: str, timeout: int = 60):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout

    def job_full(self, job_id: str) -> dict:
        req = urllib.request.Request(
            f"{self.base}/api/jobs/{job_id}/full",
            headers={"X-Velox-Admin-Token": self.token},
        )
        with urllib.request.urlopen(req, timeout=self.timeout) as r:
            return json.loads(r.read().decode())

    def job_status(self, job_id: str, wait_s: int = 0,
                   since_revision: int | None = None) -> dict:
        """Lightweight status poll (ticket 05): one indexed row, no payload."""
        path = f"/api/jobs/{job_id}/status"
        if wait_s and wait_s > 0:
            path += f"?wait={int(wait_s)}s"
            if since_revision is not None:
                path += f"&since_revision={int(since_revision)}"
        req = urllib.request.Request(
            f"{self.base}{path}",
            headers={"X-Velox-Admin-Token": self.token},
        )
        with urllib.request.urlopen(req, timeout=self.timeout + wait_s) as r:
            return json.loads(r.read().decode())


def _job_state(data: dict) -> dict:
    res = data.get("result") or {}
    dl = res.get("delivery") or {}
    status = data.get("status") or "UNKNOWN"
    terminal = status in TERMINAL_STATUSES or bool(dl.get("terminal"))
    return {
        "status": status,
        "terminal": terminal,
        "drive": dl.get("drive") or {},
        "index": dl.get("index") or {},
        "error": data.get("error"),
    }


def wait_jobs(job_specs: list[dict], client, *, timeout_s: float, poll_s: float,
              json_out: pathlib.Path | None = None,
              done_initial: list[dict] | None = None,
              sleep_fn=time.sleep, clock_fn=time.monotonic,
              print_fn=flushed_print) -> tuple[int, dict]:
    """Monitor `job_specs` [{name, job_id}] until terminal or timeout.

    Returns (exit_code, result_dict).
    """
    t0 = clock_fn()
    pending = {s["name"]: s for s in job_specs}
    states = {s["name"]: {"name": s["name"], "job_id": s["job_id"], "status": "PENDING"}
              for s in job_specs}
    done = {d["name"]: d for d in (done_initial or [])}
    last_key = {}
    timed_out = False
    poll_errors = {}
    last_heartbeat = 0.0

    while True:
        for name in list(pending.keys()):
            spec = pending[name]
            try:
                # ticket 05 (2026-12-16): cheap /status poll while running;
                # fetch /full only when the job reaches a terminal status
                # (delivery fields live there). Legacy fake clients with no
                # job_status keep the /full path.
                if hasattr(client, "job_status"):
                    status_view = client.job_status(spec["job_id"])
                    poll_errors[name] = 0
                    fast_status = status_view.get("status") or "UNKNOWN"
                    if fast_status in TERMINAL_STATUSES:
                        data = client.job_full(spec["job_id"])
                    else:
                        data = {"status": fast_status, "result": {}}
                else:
                    data = client.job_full(spec["job_id"])
                    poll_errors[name] = 0
            except Exception as exc:  # noqa: BLE001 - keep polling on transient errors
                poll_errors[name] = poll_errors.get(name, 0) + 1
                if poll_errors[name] == 1:
                    print_fn(f"poll error {name} ({spec['job_id']}): "
                             f"{type(exc).__name__}: {exc}")
                continue
            st = _job_state(data)
            entry = {
                "name": name, "job_id": spec["job_id"], "status": st["status"],
                "terminal": st["terminal"], "drive": st["drive"],
                "index": st["index"], "error": st["error"],
            }
            states[name] = entry
            key = (st["status"], json.dumps(st["drive"], sort_keys=True),
                   json.dumps(st["index"], sort_keys=True), st["terminal"])
            if last_key.get(name) != key:
                elapsed = int(clock_fn() - t0)
                print_fn(f"t={elapsed}s {name} status={st['status']} "
                         f"drive={st['drive']} index={st['index']} "
                         f"terminal={st['terminal']} err={st['error']}")
                last_key[name] = key
            if st["terminal"]:
                done[name] = entry
                del pending[name]

        if not pending:
            break
        elapsed = clock_fn() - t0
        if elapsed - last_heartbeat >= 60:
            print_fn(
                f"t={int(elapsed)}s heartbeat jobs={len(states)} "
                f"done={len(done)} running={len(pending)}"
            )
            last_heartbeat = elapsed
        if elapsed >= timeout_s:
            timed_out = True
            break
        sleep_for = min(poll_s, max(0.01, timeout_s - elapsed))
        sleep_fn(sleep_for)

    elapsed = round(clock_fn() - t0, 1)
    done_list = list(done.values())
    pending_list = [states[n] for n in pending]
    status, code, failed = _outcome(done_list, pending_list, timed_out=timed_out)
    if status == "TIMEOUT":
        print_fn(f"TIMEOUT after {elapsed}s; pending: "
                 f"{[(p['name'], p.get('status')) for p in pending_list]}; "
                 f"done: {[d['name'] for d in done_list]}")
    elif status == "FAILED":
        print_fn(f"FAILED jobs: {[(f['name'], f['status'], f.get('error')) for f in failed]}")
    else:
        print_fn(f"ALL DONE elapsed {elapsed}s; jobs={len(done_list)}")

    deferred_count = sum(
        1 for entry in states.values()
        if "defer" in str(entry.get("status", "")).lower()
        or "defer" in str(entry.get("error", "")).lower()
    )
    result = {
        "status": status,
        "elapsed_s": elapsed,
        "exit_code": code,
        "deferred_count": deferred_count,
        "done": done_list,
        "pending": pending_list,
        "jobs": {**states, **done},
    }
    if json_out is not None:
        json_out.parent.mkdir(parents=True, exist_ok=True)
        json_out.write_text(json.dumps(result, indent=1, ensure_ascii=False) + "\n")
    return code, result


def _load_jobs(jobs_json: pathlib.Path, job_ids: list[str]) -> list[dict]:
    if job_ids:
        return [{"name": jid, "job_id": jid} for jid in job_ids]
    if not jobs_json.exists():
        raise FileNotFoundError(f"jobs.json non trovato: {jobs_json}")
    data = json.loads(jobs_json.read_text())
    if not isinstance(data, dict):
        raise ValueError("jobs.json deve essere un oggetto nome -> job_id")
    return [{"name": name, "job_id": jid} for name, jid in data.items()]


def _append_attempt_manifest(job_dir: pathlib.Path, payload_dir: pathlib.Path,
                             result: dict, *, mode: str) -> None:
    """Append one immutable poll/resume outcome with job and payload identity."""
    jobs = []
    for row in result.get("done", []) + result.get("pending", []):
        name = str(row.get("name") or "")
        payload_path = (payload_dir / f"{name}.json"
                        if pathlib.Path(name).name == name else None)
        payload_sha256 = ""
        segment_count = None
        if payload_path is not None and payload_path.is_file():
            raw = payload_path.read_bytes()
            payload_sha256 = hashlib.sha256(raw).hexdigest()
            try:
                payload = json.loads(raw)
                segments = payload.get("segments") or []
                if isinstance(segments, list):
                    segment_count = len(segments)
            except (AttributeError, TypeError, UnicodeDecodeError, json.JSONDecodeError):
                pass
        jobs.append({
            "name": name,
            "job_id": row.get("job_id"),
            "status": row.get("status"),
            "terminal": row.get("terminal"),
            "error": row.get("error"),
            "drive": row.get("drive") or {},
            "index": row.get("index") or {},
            "payload_sha256": payload_sha256,
            "segment_count": segment_count,
        })
    record = {
        "schema": "clips-attempt-manifest.v1",
        "observed_at": datetime.now(timezone.utc).isoformat(),
        "mode": mode,
        "status": result.get("status"),
        "exit_code": result.get("exit_code"),
        "jobs": jobs,
    }
    manifest = job_dir / "attempts.jsonl"
    job_dir.mkdir(parents=True, exist_ok=True)
    fd = os.open(manifest, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
    try:
        data = (json.dumps(record, sort_keys=True, ensure_ascii=False) + "\n").encode()
        written = os.write(fd, data)
        if written != len(data):
            raise OSError(f"append incompleto a {manifest}: {written}/{len(data)} byte")
        os.fsync(fd)
    finally:
        os.close(fd)


def main(argv=None, default_job_dir=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clip jobs wait monitor")
    parser.add_argument("--job-dir", default=str(default_job_dir or ""))
    parser.add_argument("--jobs-json", default="")
    parser.add_argument("--payload-dir", default="")
    parser.add_argument("--job-id", action="append", default=[])
    parser.add_argument("--timeout-s", type=float, default=0)
    parser.add_argument("--poll-s", type=float, default=15)
    parser.add_argument("--json-out", default="wait-result.json")
    parser.add_argument("--resume", nargs="?", const="", default=None,
                        help="riprende solo i job pending dal file risultato")
    parser.add_argument("--base", default=os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000"))
    parser.add_argument("--token", default=os.environ.get("VELOX_ADMIN_TOKEN", ""))
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir) if args.job_dir else pathlib.Path(".")
    jobs_json = pathlib.Path(args.jobs_json) if args.jobs_json else job_dir / "jobs.json"
    payload_dir = pathlib.Path(args.payload_dir) if args.payload_dir else job_dir / "payloads"
    json_out = pathlib.Path(args.json_out) if args.json_out else None

    done_initial = []
    job_specs = []
    if args.resume is not None:
        # Load and validate the checkpoint BEFORE jobs.json and before any
        # HTTP client: a complete report needs neither.
        resume_path = pathlib.Path(args.resume) if args.resume else (
            json_out or pathlib.Path("wait-result.json"))
        if not resume_path.exists():
            print(f"ERRORE resume: file non trovato {resume_path}", file=sys.stderr)
            return 1
        try:
            prev = json.loads(resume_path.read_text())
            done_prev, pending, prev_status, prev_code = _validate_checkpoint(prev)
        except Exception as exc:
            print(f"ERRORE resume: checkpoint non valido {resume_path}: {exc}",
                  file=sys.stderr)
            return 1
        done_initial = list(done_prev)
        # Reconcilia il checkpoint con jobs.json: un name con job_id diverso in
        # jobs.json è stato risottomesso (resubmit r2/r3...) -> l'entry del
        # checkpoint è superseded: va rimossa da done/pending e il job re-pollato
        # col nuovo id. Senza questo, un FAILED di un round vecchio avvelena
        # l'exit code del round corrente (falsi FAILED) e il wait polla job morti.
        try:
            latest_map = {}
            if jobs_json.exists():
                _data = json.loads(jobs_json.read_text())
                if isinstance(_data, dict):
                    latest_map = {k: v for k, v in _data.items()
                                  if isinstance(v, str) and v.strip()}
        except (OSError, json.JSONDecodeError):
            latest_map = {}
        if latest_map:
            def _drop_superseded(rows):
                kept = []
                for r in rows:
                    cur = latest_map.get(r.get("name", ""))
                    if cur and cur != r.get("job_id"):
                        continue
                    kept.append(r)
                return kept
            done_initial = _drop_superseded(done_initial)
            pending = _drop_superseded(pending)
            tracked = ({r.get("name") for r in done_initial}
                       | {p["name"] for p in pending})
            extra_specs = [{"name": name, "job_id": jid}
                           for name, jid in sorted(latest_map.items())
                           if name not in tracked]
            if extra_specs:
                flushed_print(f"resume: reconciliati {len(extra_specs)} job da "
                              f"jobs.json (checkpoint superseded o nuovi)")
                pending = pending + extra_specs
        if not pending:
            if prev_status == "FAILED":
                failed = [d for d in done_initial if d.get("status") in FAILED_STATUSES]
                flushed_print(
                    f"FAILED jobs: {[(f['name'], f['status'], f.get('error')) for f in failed]}")
            else:
                flushed_print(f"ALL DONE jobs={len(done_initial)}")
            flushed_print(f"resume: checkpoint completo status={prev_status} exit={prev_code}")
            try:
                _append_attempt_manifest(job_dir, payload_dir, prev, mode="resume-complete")
            except OSError as exc:
                print(f"ERRORE manifest append-only: {exc}", file=sys.stderr)
                return 1
            return prev_code
        job_specs = [{"name": p["name"], "job_id": p["job_id"]} for p in pending]
    else:
        try:
            job_specs = _load_jobs(jobs_json, args.job_id)
        except (FileNotFoundError, ValueError, json.JSONDecodeError) as exc:
            print(f"ERRORE argomenti: {exc}", file=sys.stderr)
            return 1

    if not args.token:
        print("VELOX_ADMIN_TOKEN mancante (usa scripts/with-velox-auth)", file=sys.stderr)
        return 1

    timeout_s = args.timeout_s
    if timeout_s <= 0:
        timeout_s = default_timeout_for(payload_dir, [s["name"] for s in job_specs])

    client = VeloxJobClient(args.base, args.token)
    code, result = wait_jobs(
        job_specs, client, timeout_s=timeout_s, poll_s=args.poll_s,
        json_out=json_out, done_initial=done_initial, print_fn=flushed_print,
    )
    try:
        _append_attempt_manifest(job_dir, payload_dir, result,
                                 mode="resume" if args.resume is not None else "wait")
    except OSError as exc:
        print(f"ERRORE manifest append-only: {exc}", file=sys.stderr)
        return 1
    return code


if __name__ == "__main__":
    sys.exit(main())
