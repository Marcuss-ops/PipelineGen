#!/usr/bin/env python3
"""Re-invia i job colpiti dal restart del servizio (13:06) con strategy=replace.

I 4 job avevano asset locali/Drive senza copyright_receipt o consegna
incompleta; strategy=replace forza il ricalcolo canonico di tutti i segmenti
degli stessi clip_id senza creare duplicati.
"""
import json
import os
import pathlib
import time
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
JOBS_PATH = HERE / "jobs.json"
HISTORY_PATH = HERE / "jobs-recovery.json"
KEY_PREFIX = "saggezza-ruscica-20261217"
TARGETS = ["GaUyLEBhufQ", "IDAAdbHJ_KI", "KlpO-81xkYw", "LJetayjy8y4"]


def post(payload, key):
    data = json.dumps(payload).encode()
    req = urllib.request.Request(
        f"{BASE}/api/clips/process", data=data, method="POST",
        headers={"X-Velox-Admin-Token": TOKEN, "Content-Type": "application/json",
                 "Idempotency-Key": key},
    )
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.loads(r.read().decode())


def main():
    jobs = json.loads(JOBS_PATH.read_text()) if JOBS_PATH.exists() else {}
    history = json.loads(HISTORY_PATH.read_text()) if HISTORY_PATH.exists() else {}
    for vid in TARGETS:
        stem = f"ruscica-{vid}"
        p = HERE / "payloads" / f"{stem}.json"
        payload = json.loads(p.read_text())
        payload["strategy"] = "replace"
        key = f"{KEY_PREFIX}-{vid}-recover1"
        body = post(payload, key)
        jid = body.get("job_id") if isinstance(body, dict) else ""
        (HERE / f"ack-{vid}-recover.json").write_text(
            json.dumps(body, ensure_ascii=False, indent=1) + "\n")
        print(f"RECOVER {stem} key={key} job_id={jid}", flush=True)
        if not jid:
            raise SystemExit(f"recover failed for {stem}: {body}")
        history[stem] = jobs.get(stem)
        jobs[stem] = jid
        JOBS_PATH.write_text(json.dumps(jobs, indent=1, ensure_ascii=False) + "\n")
        HISTORY_PATH.write_text(json.dumps(history, indent=1, ensure_ascii=False) + "\n")
        time.sleep(2)


if __name__ == "__main__":
    main()
