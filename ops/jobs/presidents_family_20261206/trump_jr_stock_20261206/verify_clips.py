#!/usr/bin/env python3
"""Verify the generated clips against the canonical stock profile."""
import glob
import json
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
EXPECT_DURATION = 5.0


def probe(path):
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
    return head.find(b"moov") != -1 and head.find(b"mdat") == -1 or head.find(b"moov") < head.find(b"mdat")


def differs(path):
    tmp = os.path.join("/tmp", "velox_frame_%d.png")
    for ts, name in ((0.0, tmp % 0), (4.95, tmp % 1)):
        subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-ss", str(ts), "-i", path,
                        "-frames:v", "1", name], check=True)
    out = subprocess.run(["ffmpeg", "-hide_banner", "-i", tmp % 0, "-i", tmp % 1,
                          "-lavfi", "psnr", "-f", "null", "-"], text=True,
                         stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    m = re.search(r"average:([0-9.]+|inf)", out.stdout)
    return bool(m) and m.group(1) != "inf"


def main():
    clips = sorted(glob.glob(os.path.join(HERE, "clips", "*.mp4")))
    results, failures = [], []
    for path in clips:
        data = probe(path)
        v = next(s for s in data["streams"] if s["codec_type"] == "video")
        a = next((s for s in data["streams"] if s["codec_type"] == "audio"), None)
        checks = {
            "codec": v.get("codec_name") == "h264",
            "profile": v.get("profile") == "High",
            "level": v.get("level") == 40,
            "size": (v.get("width"), v.get("height")) == (1920, 1080),
            "pix_fmt": v.get("pix_fmt") == "yuv420p",
            "fps": v.get("r_frame_rate") == "24/1" and v.get("avg_frame_rate") == "24/1",
            "frames": int(v.get("nb_frames", 0)) == 120,
            "duration": abs(float(data["format"]["duration"]) - EXPECT_DURATION) < 0.05,
            "bframes": v.get("has_b_frames") == 0,
            "timescale": v.get("time_base") == "1/90000",
            "color": (v.get("color_space"), v.get("color_primaries"), v.get("color_transfer"), v.get("color_range")) == ("bt709", "bt709", "bt709", "tv"),
            "audio": a is not None and a.get("codec_name") == "aac" and int(a.get("sample_rate")) == 48000 and a.get("channels") == 2,
            "gop": keyframes(path) == 3,
            "faststart": faststart(path),
            "motion": differs(path),
        }
        ok = all(checks.values())
        row = {"file": os.path.basename(path), "ok": ok,
               "bytes": os.path.getsize(path),
               "duration": round(float(data["format"]["duration"]), 3),
               "failed": [k for k, val in checks.items() if not val]}
        results.append(row)
        if not ok:
            failures.append(row)
        print(f"{'OK  ' if ok else 'FAIL'} {row['file']:<28} {row['duration']}s {row['bytes']/1e6:.1f}MB"
              + ("" if ok else f"  failed={row['failed']}"))
    with open(os.path.join(HERE, "verification.json"), "w") as fh:
        json.dump({"clips": results, "failed": len(failures)}, fh, indent=2)
    print(f"\n{len(results) - len(failures)}/{len(results)} clips conform to the canonical stock profile")
    if failures:
        sys.exit(1)


if __name__ == "__main__":
    main()
