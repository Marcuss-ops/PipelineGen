#!/usr/bin/env python3
"""Sequential Python queue runner for the 22-video batch (Boosie/Fredo 3, Sauce Walka 4,
Argint 5, Villa Milano 5, Subway Attack 5).

- Waits for any currently 'running' job (e.g. boosie-fredo-01-final-r2) to finish first.
- Submits and polls remaining 'pending' payloads ONE AT A TIME via submit-and-poll.sh.
- Persists live status, job_id, drive_link, and errors to queue_state.json.
- Reconciles retries through a stable idempotency key; ambiguous submissions are held.
"""
import json
import hashlib
import fcntl
import os
import shutil
import subprocess
import time
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing")
MANIFEST = ROOT / "refactored/ops/jobs/batch_20261219/queue_manifest.json"
STATE = ROOT / "refactored/ops/jobs/batch_20261219/queue_state.json"
SUBMIT_SCRIPT = ROOT / "refactored/scripts/submit-and-poll.sh"

def now() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def log(msg: str) -> None:
    print(f"[{now()}] {msg}", flush=True)


def get_auth_token() -> str:
    return subprocess.check_output(
        [str(ROOT / "refactored/scripts/with-velox-auth"), "bash", "-c", 'printf %s "$VELOX_ADMIN_TOKEN"'],
        cwd=str(ROOT),
    ).decode().strip()


def poll_existing(job_id: str, tok: str, timeout_s: int = 7200) -> dict:
    start = time.time()
    url = f"http://127.0.0.1:8000/api/jobs/{job_id}"
    while time.time() - start < timeout_s:
        try:
            req = urllib.request.Request(url, headers={"X-Velox-Admin-Token": tok})
            with urllib.request.urlopen(req, timeout=30) as r:
                d = json.loads(r.read().decode())
            st = (d.get("status") or "").upper()
            if st in ("SUCCEEDED", "FAILED", "CANCELLED", "CANCELED"):
                return d
            log(f"  existing {job_id}: {st} progress={d.get('progress')} stage={d.get('current_stage')}")
        except Exception as e:
            log(f"  existing {job_id} poll error: {e}")
        time.sleep(60)
    return {"status": "TIMEOUT", "error": f"poll timeout after {timeout_s}s"}


def wait_for_disk(min_free_gb: float = 18.0) -> None:
    while True:
        total, used, free = shutil.disk_usage("/")
        free_gb = free / 1e9
        used_pct = (total - free) / total * 100
        if free_gb >= min_free_gb and used_pct <= 88.5:
            return
        log(f"  disk guard: free={free_gb:.1f}GB used={used_pct:.1f}% — waiting 60s before next submit")
        time.sleep(60)


def save_state(items: list) -> None:
    tmp = STATE.with_name(f"{STATE.name}.tmp.{os.getpid()}")
    with tmp.open("w", encoding="utf-8") as f:
        json.dump({"updated_at": now(), "items": items}, f, indent=2, ensure_ascii=False)
        f.write("\n")
        f.flush()
        os.fsync(f.fileno())
    os.replace(tmp, STATE)


def load_items() -> list:
    if STATE.exists():
        return json.loads(STATE.read_text())["items"]
    return json.loads(MANIFEST.read_text())


def submission_identity(item: dict) -> tuple[str, str, str]:
    """Bind project and key to one exact payload revision."""
    payload_bytes = Path(item["payload"]).read_bytes()
    payload = json.loads(payload_bytes)
    projects = {str(row.get("project", "")).strip() for row in payload.get("items", []) if isinstance(row, dict)}
    projects.discard("")
    if len(projects) != 1:
        raise ValueError(f"payload must contain exactly one project, found {sorted(projects)}")
    payload_sha = hashlib.sha256(payload_bytes).hexdigest()
    key = f"{item['slug']}-v3-{payload_sha[:24]}"
    return next(iter(projects)), payload_sha, key


def run_submit_and_poll(payload_path: str, slug: str) -> tuple[int, dict]:
    project, payload_sha, key = submission_identity({"slug": slug, "payload": payload_path})
    log(f"SUBMIT {key} ({payload_path})")
    manifest = STATE.parent / "manifests" / f"{slug}.json"
    manifest.parent.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["VELOX_MANIFEST"] = str(manifest)
    proc = subprocess.run(
        [str(SUBMIT_SCRIPT), payload_path, project, key, "7200"],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        env=env,
    )
    out = proc.stdout or ""
    info = {"exit_code": proc.returncode, "job_id": None, "status": "UNKNOWN", "drive_link": None, "error": None}
    for line in out.splitlines():
        ls = line.strip()
        try:
            row = json.loads(ls)
        except json.JSONDecodeError:
            row = None
        if isinstance(row, dict):
            for field in ("job_id", "status", "drive_link", "error"):
                if row.get(field) is not None:
                    info[field] = row[field]
            continue
        if ls.startswith('"job_id":'):
            info["job_id"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"status":'):
            info["status"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"drive_link":'):
            info["drive_link"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"error":'):
            info["error"] = ls.split(":", 1)[1].strip().strip('",')[:300]
    info.update({"project": project, "payload_sha256": payload_sha, "idempotency_key": key})
    if proc.stderr and not info["error"]:
        info["error"] = proc.stderr.strip()[-300:]
    if proc.returncode == 0 and info["status"] == "SUCCEEDED":
        return 0, info
    return proc.returncode or 1, info


def main():
    lock_path = STATE.with_suffix(STATE.suffix + ".lock")
    lock_path.parent.mkdir(parents=True, exist_ok=True)
    lock = lock_path.open("a+")
    fcntl.flock(lock.fileno(), fcntl.LOCK_EX)
    items = load_items()
    tok = get_auth_token()
    log(f"Queue runner started with {len(items)} jobs.")

    # Resume an active job only when its durable remote id is known. An
    # id-less running row is ambiguous and must not be assigned a new key.
    for it in items:
        if it.get("status") == "running" and not it.get("job_id"):
            log(f"HOLD {it['slug']}: running without job_id; reconcile before retry")
            continue
        if it.get("status") == "running" and it.get("job_id"):
            log(f"Waiting for running job {it['slug']} ({it['job_id']}) ...")
            d = poll_existing(it["job_id"], tok)
            st = (d.get("status") or "").upper()
            if st == "SUCCEEDED":
                it["status"] = "done"
                it["drive_file_id"] = d.get("drive_file_id")
                it["drive_link"] = f"https://drive.google.com/file/d/{d['drive_file_id']}/view?usp=drivesdk" if d.get("drive_file_id") else None
                log(f"DONE {it['slug']} -> {it.get('drive_link')}")
            else:
                it["status"] = "failed"
                it["error"] = (d.get("error") or st)[:300]
                log(f"FAILED {it['slug']} -> {it['error']}")
            save_state(items)

    # Only explicit pending rows may create a first submission. Failed and
    # cancelled rows require manual reconciliation; transient retries happen
    # inside submit-and-poll with the same persisted idempotency key.
    for it in items:
        if it.get("status") != "pending":
            continue
        wait_for_disk()
        slug = it["slug"]
        payload = it["payload"]
        project, payload_sha, key = submission_identity(it)
        it.update({"status": "running", "started_at": now(), "retries": 1,
                   "project": project, "payload_sha256": payload_sha,
                   "idempotency_key": key})
        save_state(items)
        rc, info = run_submit_and_poll(payload, slug)
        it["job_id"] = info.get("job_id")
        if rc == 0 and info.get("status") == "SUCCEEDED":
            it["status"] = "done"
            it["drive_link"] = info.get("drive_link")
            it["error"] = None
            it["finished_at"] = now()
            save_state(items)
            log(f"DONE {slug} -> {it.get('drive_link')}")
            continue
        it["error"] = info.get("error") or f"exit={rc} status={info.get('status')}"
        # Keep the known job attached for polling. If the response was lost,
        # make the ambiguity explicit; only same-key reconciliation may resume.
        it["status"] = "running" if it.get("job_id") else "uncertain"
        save_state(items)
        log(f"HOLD {slug}: {it['error']} (key={key}, job_id={it.get('job_id') or 'unknown'})")

    done = sum(1 for x in items if x.get("status") == "done")
    failed = sum(1 for x in items if x.get("status") == "failed")
    log(f"QUEUE FINISHED: {done} done, {failed} failed, {len(items)} total.")
    lock.close()


if __name__ == "__main__":
    main()
