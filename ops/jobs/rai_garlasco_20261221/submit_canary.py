#!/usr/bin/env python3
import json, os, sys, urllib.request
payload_path, key = sys.argv[1], sys.argv[2]
req = urllib.request.Request(
    "http://127.0.0.1:8000/api/clips/process",
    data=open(payload_path, "rb").read(),
    method="POST",
    headers={"X-Velox-Admin-Token": os.environ["VELOX_ADMIN_TOKEN"],
             "Content-Type": "application/json", "Idempotency-Key": key},
)
print(urllib.request.urlopen(req, timeout=120).read().decode())
