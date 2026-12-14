#!/usr/bin/env python3
"""Stato compatto dei job del batch: status, delivery.terminal, drive_pending."""
import json
import subprocess
import sys

JOBS = {
    "he5WCMd21SY": "job_1797236765679048681_5dddea7d",
    "xLjTBNoJFeM": "job_1797236765716227949_487932b2",
    "vRHFfpKgPtg": "job_1797236765749869989_c7946b9e",
    "96f2X79xp-g": "job_1797236770088756339_14e75d67",
    "Pv--19bZJpQ": "job_1797236770129914847_75203509",
    "R8V0tTB57tw": "job_1797236770166803144_3a505f97",
}


def get(job: str) -> dict:
    cmd = (
        'curl -sS -m 60 "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/'
        + job
        + '/full" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"'
    )
    out = subprocess.run(
        ["scripts/with-velox-auth", "bash", "-c", cmd],
        capture_output=True, text=True,
    )
    try:
        return json.loads(out.stdout)
    except Exception:
        return {"raw": out.stdout[:200], "err": out.stderr[:200]}


for vid, job in JOBS.items():
    d = get(job)
    jobd = d.get("job", d)
    status = jobd.get("status") or jobd.get("state")
    res = jobd.get("result") or {}
    if isinstance(res, str):
        try:
            res = json.loads(res)
        except Exception:
            res = {}
    delivery = res.get("delivery") or {}
    segs = res.get("segments") or res.get("items") or []
    print(f"{vid:14s} {job} {status:10s} delivery={delivery.get('terminal')} "
          f"pending={delivery.get('drive_pending')} items={len(segs)}")
