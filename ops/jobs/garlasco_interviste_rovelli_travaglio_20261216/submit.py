#!/usr/bin/env python3
"""Invia i payload a POST /api/clips/process con chiave di idempotenza."""
import json
import os
import pathlib
import time
import urllib.error
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
JOBS_PATH = HERE / "jobs.json"
KEY_PREFIX = "garlasco-interviste-rovelli-travaglio-20261216"


def post(payload_path, key):
    data = payload_path.read_bytes()
    req = urllib.request.Request(
        f"{BASE}/api/clips/process",
        data=data,
        method="POST",
        headers={
            "X-Velox-Admin-Token": TOKEN,
            "Content-Type": "application/json",
            "Idempotency-Key": key,
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=120) as r:
            return r.status, json.loads(r.read().decode())
    except urllib.error.HTTPError as exc:
        body = exc.read().decode(errors="replace")
        try:
            body = json.loads(body)
        except Exception:
            pass
        return exc.code, body


def main():
    jobs = json.loads(JOBS_PATH.read_text()) if JOBS_PATH.exists() else {}
    for p in sorted((HERE / "payloads").glob("*.json")):
        base = p.stem
        vid = base.replace("garlasco-", "")
        key = f"{KEY_PREFIX}-{vid}"
        if jobs.get(base):
            print("SKIP already submitted", base, jobs[base])
            continue
        status, body = post(p, key)
        ack_path = HERE / f"ack-{vid}.json"
        ack_path.write_text(json.dumps(body, ensure_ascii=False, indent=1) + "\n")
        jid = body.get("job_id") if isinstance(body, dict) else ""
        print(f"SUBMIT {base} key={key} http={status} job_id={jid}", flush=True)
        if jid:
            jobs[base] = jid
            JOBS_PATH.write_text(json.dumps(jobs, indent=1, ensure_ascii=False) + "\n")
        else:
            print("  ACK:", str(body)[:300], flush=True)
        time.sleep(2)
    print(f"submitted {len(jobs)} jobs", flush=True)


if __name__ == "__main__":
    main()
