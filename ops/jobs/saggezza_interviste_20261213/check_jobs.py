#!/usr/bin/env python3
"""Stato e conteggi dei job delle interviste (delivery + indice)."""
import json
import os
import sys
import urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]

JOBS = {
    "gerry": "job_1797180803091207546_bfeb9751",
    "fedez": "job_1797180809367335377_e4ace3c9",
    "briatore": "job_1797180812397503831_0cfae8a2",
    "bonolis": "job_1797180815419798437_a8738b7f",
    "costanzo": "job_1797180818456701328_c8a17bd5",
    "berlusconi": "job_1797180822268371746_8022e282",
    "gerry-2": "job_1797182330104978468_4f69baf7",
    "fedez-2": "job_1797182333134603308_289aa835",
    "briatore-2": "job_1797182336164034174_8f56f20a",
    "bonolis-2": "job_1797182339213646110_c06a33e0",
    "costanzo-2": "job_1797182342240867435_a82612a4",
    "berlusconi-2": "job_1797182345264630431_07450d2d",
    "gerry-3": "job_1797187222794864898_b4d9a5b3",
    "fedez-3": "job_1797187225822095401_7caf9fee",
    "briatore-3": "job_1797187228849733927_99e4b3ba",
    "bonolis-3": "job_1797187231905198570_a644d445",
    "costanzo-3": "job_1797187234936012299_e7f03ec1",
    "berlusconi-3": "job_1797187237972576156_602bce9c",
    "gerry-4": "job_1797189467108336205_c165b182",
    "fedez-4": "job_1797189467152706717_93aa3a9b",
    "briatore-4": "job_1797189467187831245_ba3fdd2d",
    "bonolis-4": "job_1797189467228369371_a4a1b5f3",
    "costanzo-4": "job_1797189467257724455_49a49176",
    "berlusconi-4": "job_1797189467299044113_8a12c2b8",
    "albano-1": "job_1797190769526142862_d45a2c27",
    "belen-1": "job_1797192071833763787_194da1f9",
    "gigi-1": "job_1797190769602643696_adfae1c8",
    "vieri-1": "job_1797192071875485531_6bea2607",
    "bova-1": "job_1797190769689948533_70493992",
    "totti-1": "job_1797190769734185970_7de74992",
}


def get(path):
    req = urllib.request.Request(BASE + path, headers={"X-Velox-Admin-Token": TOKEN})
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.loads(r.read().decode())


def main():
    only = sys.argv[1:]
    for name, jid in JOBS.items():
        if only and name not in only:
            continue
        j = get(f"/api/jobs/{jid}/full")
        res = j.get("result") or {}
        deliv = res.get("delivery") or {}
        drive = deliv.get("drive") or {}
        index = deliv.get("index") or {}
        print(
            f"{name:11s} {j.get('status'):9s} "
            f"drive={drive.get('uploaded')} fail={drive.get('failed')} "
            f"idx={index.get('indexed')} fail={index.get('failed')} "
            f"terminal={deliv.get('terminal')} folder={res.get('drive_folder_id')} "
            f"err={str(j.get('error') or '')[:80]}"
        )
    return 0


if __name__ == "__main__":
    sys.exit(main())
