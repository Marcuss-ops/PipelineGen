#!/usr/bin/env python3
"""Sequential Python queue runner for the 22-video batch (Boosie/Fredo 3, Sauce Walka 4,
Argint 5, Villa Milano 5, Subway Attack 5).

- Waits for any currently 'running' job (e.g. boosie-fredo-01-final-r2) to finish first.
- Submits and polls remaining 'pending' payloads ONE AT A TIME via submit-and-poll.sh.
- Persists live status, job_id, drive_link, and errors to queue_state.json.
- Automatically retries transient errors once (stalled / 57P03 / timeout / ipc dial).
"""
import json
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

TRANSIENT_HINTS = ("stalled", "57p03", "recovery mode", "ipc dial", "no such file or directory", "provider_timeout", "connection refused")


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
    STATE.write_text(json.dumps({"updated_at": now(), "items": items}, indent=2, ensure_ascii=False))


def load_items() -> list:
    if STATE.exists():
        return json.loads(STATE.read_text())["items"]
    return json.loads(MANIFEST.read_text())


def run_submit_and_poll(payload_path: str, slug: str, attempt: int) -> tuple[int, dict]:
    key = f"{slug}-v3-r{attempt}"
    log(f"SUBMIT {key} ({payload_path})")
    proc = subprocess.run(
        [str(SUBMIT_SCRIPT), payload_path, key, key, "7200"],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
    )
    out = (proc.stdout or "") + "\n" + (proc.stderr or "")
    info = {"exit_code": proc.returncode, "job_id": None, "status": "UNKNOWN", "drive_link": None, "error": None}
    for line in out.splitlines():
        ls = line.strip()
        if ls.startswith('"job_id":'):
            info["job_id"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"status":'):
            info["status"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"drive_link":'):
            info["drive_link"] = ls.split(":", 1)[1].strip().strip('",')
        elif ls.startswith('"error":'):
            info["error"] = ls.split(":", 1)[1].strip().strip('",')[:300]
    if proc.returncode == 0 and info["status"] == "SUCCEEDED":
        return 0, info
    return proc.returncode or 1, info


def main():
    items = load_items()
    tok = get_auth_token()
    log(f"Queue runner started with {len(items)} jobs.")

    # Step 1: Finish any already-running job first
    for it in items:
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

    # Step 2: Process pending queue sequentially
    for it in items:
        if it.get("status") == "done":
            continue
        if it.get("status") == "failed" and it.get("retries", 0) >= 1:
            continue
        wait_for_disk()
        slug = it["slug"]
        payload = it["payload"]
        attempt = it.get("retries", 0) + 1
        while attempt <= 2:
            it["status"] = "running"
            it["started_at"] = now()
            it["retries"] = attempt
            save_state(items)
            rc, info = run_submit_and_poll(payload, slug, attempt)
            it["job_id"] = info.get("job_id")
            it["finished_at"] = now()
            if rc == 0 and info.get("status") == "SUCCEEDED":
                it["status"] = "done"
                it["drive_link"] = info.get("drive_link")
                it["error"] = None
                save_state(items)
                log(f"DONE {slug} -> {it.get('drive_link')}")
                break
            err = (info.get("error") or "").lower()
            it["error"] = info.get("error") or f"exit={rc} status={info.get('status')}"
            it["status"] = "failed"
            save_state(items)
            log(f"FAILED {slug} (attempt {attempt}): {it['error']}")
            if attempt < 2 and any(h in err for h in TRANSIENT_HINTS):
                log(f"  transient error detected — retrying {slug} in 30s")
                time.sleep(30)
                attempt += 1
                continue
            break

    done = sum(1 for x in items if x.get("status") == "done")
    failed = sum(1 for x in items if x.get("status") == "failed")
    log(f"QUEUE FINISHED: {done} done, {failed} failed, {len(items)} total.")


if __name__ == "__main__":
    main()
