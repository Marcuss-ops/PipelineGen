#!/usr/bin/env python3
"""Build payloads for all artists of the cantanti batch.

Each artist directory is its own canonical clips job dir (sources.json,
transcripts/<slug>/, editorial/, payloads/, output/). Thin wrapper over
ops/tools/clips_payload_builder.py, one editorial per invocation so one
failing video does not block the others.
"""
import pathlib
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[2]
TOOL = REPO / "ops/tools/clips_payload_builder.py"
LOG = HERE / "build.log"
OVERRIDE_REASON = "durata 15-20 min: il video copre solo 2 bucket da 10 min"


def run_builder(job_dir, ed, extra=()):
    return subprocess.run(
        [sys.executable, str(TOOL), "--job-dir", str(job_dir), str(ed), *extra],
        capture_output=True, text=True, cwd=str(REPO),
    )


def main():
    only = set(sys.argv[1:])
    slugs = sorted(
        p.name for p in HERE.iterdir()
        if p.is_dir() and (p / "editorial").is_dir() and any((p / "editorial").glob("*.json"))
    )
    if only:
        slugs = [s for s in slugs if s in only]
    lines = []
    rc_all = 0
    total = 0
    for slug in slugs:
        jd = HERE / slug
        for ed in sorted((jd / "editorial").glob("*.json")):
            r = run_builder(jd, ed)
            out = ((r.stdout or "") + (r.stderr or "")).strip()
            if r.returncode != 0 and "COVERAGE_INSUFFICIENT" in out and "buckets 2 < 3" in out and "max_gap" not in out and "duplicate" not in out:
                r = run_builder(jd, ed, ["--allow-low-coverage", "--override-reason", OVERRIDE_REASON])
                out = ((r.stdout or "") + (r.stderr or "")).strip()
                if r.returncode == 0:
                    lines.append(f"OK-OVERRIDE {slug}/{ed.stem}: {out.splitlines()[-1]}")
            if r.returncode == 0:
                total += 1
                if not lines or not lines[-1].startswith(f"OK-OVERRIDE {slug}/{ed.stem}"):
                    lines.append(f"OK {slug}/{ed.stem}: {out.splitlines()[-1] if out else ''}")
            else:
                rc_all = 1
                lines.append(f"ERR {slug}/{ed.stem} rc={r.returncode}: {out[-800:]}")
            print(lines[-1], flush=True)
    LOG.write_text("\n".join(lines) + "\n")
    print(f"build {total} editoriali su {len(slugs)} artisti, rc={rc_all}", flush=True)
    return rc_all


if __name__ == "__main__":
    sys.exit(main())
