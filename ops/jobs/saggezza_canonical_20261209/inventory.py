#!/usr/bin/env python3
"""Inventario Saggezza v2 — risolve l'identità dell'asset dal nome file.

Regola:
  - `yt_<videoId>_<start>_<end>_v1_<slug>.mp4` -> asset_id = `yt_<videoId>_<start>_<end>_v1`
    (clip YouTube: il Drive file è una location, non l'identità)
  - altrimenti -> asset_id = drive_file_id (libreria stock/clip)

Se l'asset risolto non esiste, ricade sul drive id. Scrive
/tmp/saggezza_status_v2.jsonl.
"""
import concurrent.futures as cf
import json
import os
import re
import urllib.error
import urllib.request

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ["VELOX_ADMIN_TOKEN"]
CANON_AVCC = "7201ce80"
YT_RE = re.compile(r"^(yt_[A-Za-z0-9_-]{11}_\d+_\d+_v\d+)")
FOLDER_RE = re.compile(r"^([A-Za-z0-9_-]{11})/(?:clip|hook)_\d+\.mp4$")


def truthy(v):
    return str(v).strip().lower() in ("true", "1")


def fetch(asset_id):
    req = urllib.request.Request(
        f"{BASE}/api/assets/operator/assets/{asset_id}",
        headers={"X-Velox-Admin-Token": TOKEN},
    )
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            return resp.status, json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, None
    except Exception as e:  # noqa: BLE001
        return 0, {"_error": str(e)}


def resolve(drive_id, name):
    m = YT_RE.match(name)
    if m:
        http, d = fetch(m.group(1))
        if http == 200:
            return m.group(1), d, "yt-id"
    http, d = fetch(drive_id)
    return drive_id, (d if http == 200 else None), ("drive-id" if http == 200 else "none")


def classify(drive_id, path, size):
    name = path.rsplit("/", 1)[-1]
    asset_id, d, how = resolve(drive_id, name)
    row = {"drive_id": drive_id, "asset_id": asset_id, "path": path, "size": size, "resolved_by": how}
    if not d:
        row["status"] = "missing"
        row["reasons"] = ["not in catalog"]
        return row
    md = d.get("metadata") or {}
    reasons = []
    if d.get("index_state") != "INDEXED":
        reasons.append(f"index_state={d.get('index_state')}")
    if str(md.get("video_has_b_frames")) not in ("0", "false"):
        reasons.append(f"b_frames={md.get('video_has_b_frames')}")
    if md.get("video_level") != "4.0":
        reasons.append(f"level={md.get('video_level')}")
    if not str(md.get("video_extradata_sha256", "")).startswith(CANON_AVCC):
        reasons.append("avcC")
    if str(md.get("video_gop_frames")) != "48":
        reasons.append(f"gop={md.get('video_gop_frames')}")
    if not truthy(md.get("video_gop_aligned")):
        reasons.append("gop_unaligned")
    if not truthy(md.get("video_closed_gop")):
        reasons.append("gop_open")
    if not truthy(md.get("video_first_frame_keyframe")):
        reasons.append("first_frame_not_idr")
    if str(md.get("video_sar")) not in ("1:1", "1/1", "1"):
        reasons.append(f"sar={md.get('video_sar')}")
    row["status"] = "ok" if not reasons else "noncanonical"
    row["reasons"] = reasons
    row["source"] = d.get("source")
    return row


def main():
    rows = []
    with open("/tmp/saggezza_ids.tsv") as fh:
        for line in fh:
            parts = line.rstrip("\n").split("\t")
            if len(parts) < 3:
                continue
            rows.append((parts[0], parts[1], int(parts[2])))
    out = open("/tmp/saggezza_status_v2.jsonl", "w")
    done = 0
    with cf.ThreadPoolExecutor(max_workers=12) as ex:
        futures = [ex.submit(classify, *r) for r in rows]
        for fut in cf.as_completed(futures):
            out.write(json.dumps(fut.result(), ensure_ascii=False) + "\n")
            out.flush()
            done += 1
            if done % 250 == 0:
                print(f"{done}/{len(rows)}", flush=True)
    out.close()
    print(f"done {done}/{len(rows)}")


if __name__ == "__main__":
    main()
