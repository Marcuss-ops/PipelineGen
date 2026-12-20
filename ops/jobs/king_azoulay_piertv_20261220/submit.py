#!/usr/bin/env python3
"""Invia i payload a POST /api/clips/process con chiave di idempotenza."""
import json, os, pathlib, time, urllib.error, urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
JOBS_PATH = HERE / "jobs.json"
KEY_PREFIX = "ka-piertv-20261220"


def post(payload_path, key):
    req = urllib.request.Request(
        f"{BASE}/api/clips/process", data=payload_path.read_bytes(), method="POST",
        headers={"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json", "Idempotency-Key": key})
    try:
        with urllib.request.urlopen(req, timeout=120) as r:
            return r.status, json.loads(r.read().decode())
    except urllib.error.HTTPError as exc:
        try: body = json.loads(exc.read().decode())
        except Exception: body = {}
        return exc.code, body


def main():
    jobs = json.loads(JOBS_PATH.read_text()) if JOBS_PATH.exists() else {}
    for p in sorted(HERE.glob("process_*.json")):
        vid = p.stem.replace("process_", "")
        key = f"{KEY_PREFIX}-{vid}"
        if jobs.get(vid):
            print("SKIP already submitted", vid, jobs[vid]); continue
        status, body = post(p, key)
        (HERE / f"ack-{vid}.json").write_text(json.dumps(body, ensure_ascii=False, indent=1) + "\n")
        jid = body.get("job_id") if isinstance(body, dict) else ""
        print(f"SUBMIT {vid} http={status} job_id={jid}", flush=True)
        if jid:
            jobs[vid] = jid
            JOBS_PATH.write_text(json.dumps(jobs, indent=1))
        else:
            print("  ACK:", str(body)[:300], flush=True)
        time.sleep(2)


if __name__ == "__main__":
    main()
