#!/usr/bin/env python3
"""Render 5 s stock clips from images already collected, then upload to Drive.

Independent from run_subject.py's collection path (no OpenCV import), so it is
not affected by the face-detector churn. Uses the same canonical encode profile
and the 7680x4320 supersampled zoom that removes zoompan jitter.

Usage: python3 render_only.py <subject-key> [--purge]
"""
import json
import os
import re
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
_ROOTS = [
    os.environ.get("VELOX_REFACTORED", ""),
    os.path.abspath(os.path.join(HERE, "..", "..", "..")),
    "/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored",
]
REFACTORED = next((r for r in _ROOTS if r and os.path.exists(os.path.join(r, "bin", "admin"))), _ROOTS[1])
ADMIN = os.path.join(REFACTORED, "bin", "admin")

TARGET = 20
MIN_IMAGES = int(os.environ.get("MIN_IMAGES", "3"))
FRAMES = 120
ZOOM = 0.05
FPS = 24
CANVAS = "7680:4320"  # 4x supersample: kills zoompan integer-stepping jitter

ENCODER_ARGV = [
    "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-refs", "1",
    "-profile:v", "high", "-level:v", "4.0", "-pix_fmt", "yuv420p",
    "-g", "48", "-keyint_min", "48", "-sc_threshold", "0", "-bf", "0",
    "-flags", "+cgop",
    "-x264-params", "scenecut=0:open-gop=0:keyint=48:min-keyint=48",
    "-colorspace", "bt709", "-color_primaries", "bt709",
    "-color_trc", "bt709", "-color_range", "tv",
    "-video_track_timescale", "90000",
]


def log(msg):
    print(f"[{time.strftime('%H:%M:%S')}] {msg}", flush=True)


def ffprobe(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-print_format", "json",
        "-show_format", "-show_streams", path,
    ], text=True)
    return json.loads(out)


def keyframes(path):
    out = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0",
        "-show_entries", "packet=flags", "-of", "csv=p=0", path,
    ], text=True)
    return sum(1 for line in out.splitlines() if "K" in line)


def faststart(path):
    with open(path, "rb") as fh:
        head = fh.read(1 << 16)
    moov, mdat = head.find(b"moov"), head.find(b"mdat")
    return moov != -1 and (mdat == -1 or moov < mdat)


def verify(path):
    data = ffprobe(path)
    v = next(s for s in data["streams"] if s["codec_type"] == "video")
    a = next((s for s in data["streams"] if s["codec_type"] == "audio"), None)
    checks = [
        v.get("codec_name") == "h264",
        v.get("profile") == "High",
        v.get("level") == 40,
        (v.get("width"), v.get("height")) == (1920, 1080),
        v.get("pix_fmt") == "yuv420p",
        v.get("r_frame_rate") == "24/1" and v.get("avg_frame_rate") == "24/1",
        int(v.get("nb_frames", 0)) == FRAMES,
        abs(float(data["format"]["duration"]) - 5.0) < 0.05,
        v.get("has_b_frames") == 0,
        v.get("time_base") == "1/90000",
        (v.get("color_space"), v.get("color_primaries"), v.get("color_transfer"),
         v.get("color_range")) == ("bt709", "bt709", "bt709", "tv"),
        a is not None and a.get("codec_name") == "aac"
        and int(a.get("sample_rate")) == 48000 and a.get("channels") == 2,
        keyframes(path) == 3,
        faststart(path),
    ]
    return all(checks)


def render(images, clips_dir, prefix, only_missing=True):
    os.makedirs(clips_dir, exist_ok=True)
    rendered = []
    for i, img in enumerate(images, 1):
        out = os.path.join(clips_dir, f"{prefix}_{i:02d}.mp4")
        if only_missing and os.path.exists(out) and os.path.getsize(out) > 1024:
            if verify(out):
                rendered.append(out)
                continue
        cmd = [
            "ffmpeg", "-y", "-loglevel", "error", "-i", img,
            "-f", "lavfi", "-t", "5", "-i",
            "anullsrc=channel_layout=stereo:sample_rate=48000",
            "-vf", (f"scale={CANVAS}:force_original_aspect_ratio=increase:flags=lanczos,"
                    f"crop={CANVAS},"
                    f"zoompan=z='1+{ZOOM}*(0.5-0.5*cos(PI*on/({FRAMES}-1)))':"
                    f"x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':"
                    f"d={FRAMES}:s=1920x1080:fps={FPS},format=yuv420p,setsar=1"),
            "-frames:v", str(FRAMES), *ENCODER_ARGV,
            "-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-ac", "2",
            "-t", "5", "-movflags", "+faststart", out,
        ]
        subprocess.run(cmd, check=True)
        rendered.append(out)
    return rendered


def purge_folder(folder_id):
    proc = subprocess.run([ADMIN, "drive-ls", "-folder", folder_id, "-json", "-files-only"],
                          cwd=REFACTORED, text=True, capture_output=True)
    if proc.returncode != 0:
        raise RuntimeError(f"drive-ls failed: {(proc.stderr or '')[-200:]}")
    start = proc.stdout.find("{")
    if start < 0:
        raise RuntimeError("drive-ls returned no JSON")
    entries = json.loads(proc.stdout[start:]).get("entries", [])
    ids = [e["id"] for e in entries if e.get("type") == "file"]
    for i in range(0, len(ids), 50):
        subprocess.run([ADMIN, "trash-drive-files", *ids[i:i + 50]],
                       cwd=REFACTORED, text=True, capture_output=True, check=True)
    if ids:
        log(f"purged {len(ids)} existing files in {folder_id}")
    return len(ids)


def upload(paths, folder_id, out_dir):
    rows = []
    for path in paths:
        name = os.path.basename(path)
        last = ""
        for attempt in range(4):
            proc = subprocess.run(
                [ADMIN, "upload-drive-file", "--input", path,
                 "--folder-id", folder_id, "--filename", name],
                cwd=REFACTORED, text=True, capture_output=True)
            if proc.returncode == 0:
                m = re.search(r"id=(\S+) link=(\S+)", proc.stdout)
                if m:
                    rows.append((name, m.group(1), m.group(2)))
                    break
            last = (proc.stderr or proc.stdout).strip().splitlines()[-1:] or ["failed"]
            time.sleep(4 * (attempt + 1))
        else:
            raise RuntimeError(f"upload failed for {name}: {last}")
    with open(os.path.join(out_dir, "uploaded_files.tsv"), "w") as fh:
        fh.write("file\tdrive_file_id\tdrive_link\n")
        for row in rows:
            fh.write("\t".join(row) + "\n")
    return rows


def main():
    if len(sys.argv) < 2:
        sys.exit("usage: render_only.py <subject-key> [--purge] [--force]")
    key = sys.argv[1]
    purge = "--purge" in sys.argv[2:]
    force = "--force" in sys.argv[2:]
    subjects = json.load(open(os.path.join(HERE, "subjects.json")))
    subject = next((s for s in subjects if s["key"] == key), None)
    if subject is None:
        sys.exit(f"unknown subject {key}")

    out_dir = os.path.join(HERE, key)
    state_path = os.path.join(out_dir, "state.json")
    if os.path.exists(state_path) and not force:
        state = json.load(open(state_path))
        if state.get("uploaded") and not purge:
            log(f"{key}: already uploaded, skip")
            return

    sources_path = os.path.join(out_dir, "sources.json")
    if not os.path.exists(sources_path):
        log(f"{key}: no sources.json (not collected), skip")
        return
    sources = json.load(open(sources_path))
    images = [os.path.join(out_dir, s["file"]) for s in sources]
    images = [p for p in images if os.path.exists(p)]
    if len(images) < MIN_IMAGES:
        log(f"{key}: only {len(images)} images on disk, skip")
        return

    prefix = re.sub(r"^.*__", "", key)
    clips = render(images, os.path.join(out_dir, "clips"), prefix)
    bad = [os.path.basename(c) for c in clips if not verify(c)]
    if bad:
        json.dump({"key": key, "status": "verify_failed", "bad": bad},
                  open(state_path, "w"), indent=2)
        sys.exit(f"{key}: non-conformant clips: {bad}")
    log(f"{key}: {len(clips)} clip conformi")

    purge_folder(subject["folder_id"])
    rows = upload(clips, subject["folder_id"], out_dir)
    json.dump({
        "key": key, "name": subject["name"], "folder_id": subject["folder_id"],
        "status": "uploaded", "uploaded": True,
        "images": len(images), "clips": len(clips), "drives": len(rows),
        "shortfall": max(0, TARGET - len(images)),
        "canvas": CANVAS, "zoom": ZOOM,
        "updated": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
    }, open(state_path, "w"), indent=2, ensure_ascii=False)
    log(f"{key}: done ({len(clips)} clips)")


if __name__ == "__main__":
    main()
