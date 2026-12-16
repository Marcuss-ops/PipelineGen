#!/usr/bin/env python3
"""Scarica in cache i sottotitoli italiani originali (it / it-orig) via yt-dlp."""
import json
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[2]
SUBS = REPO / "data" / "media" / "subtitles"
GROUP = "argint"


def main():
    src = json.loads((HERE / "sources.json").read_text())[GROUP]
    have, missing = [], []
    for url in src["urls"]:
        vid = url.split("v=")[-1].split("&")[0]
        existing = [p for p in (SUBS / f"{vid}.it.vtt", SUBS / f"{vid}.it-orig.vtt") if p.exists()]
        if existing:
            have.append((vid, [p.name for p in existing]))
            continue
        cmd = ["yt-dlp", "--no-warnings", "--skip-download", "--write-auto-subs",
               "--write-subs", "--sub-langs", "it,it-orig", "--sub-format", "vtt",
               "--convert-subs", "vtt", "-o", str(SUBS / "%(id)s.%(ext)s"), url]
        out = subprocess.run(cmd, capture_output=True, text=True, timeout=180)
        got = [p.name for p in (SUBS / f"{vid}.it.vtt", SUBS / f"{vid}.it-orig.vtt") if p.exists()]
        if got:
            have.append((vid, got))
            print("OK  ", vid, got, flush=True)
        else:
            missing.append(vid)
            print("MISS", vid, (out.stderr or out.stdout).strip().splitlines()[-1][:120] if (out.stderr or out.stdout).strip() else "", flush=True)
    print(f"have={len(have)} missing={len(missing)}: {missing}")
    (HERE / "subs-prefetch.json").write_text(json.dumps({"have": have, "missing": missing}, indent=1) + "\n")


if __name__ == "__main__":
    main()
