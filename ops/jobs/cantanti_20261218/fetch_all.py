#!/usr/bin/env python3
"""Scarica i trascritti per tutti gli artisti con sources.json (parallelo)."""
import concurrent.futures as cf
import json, os, pathlib, subprocess, sys

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[2]
TOOL = REPO / "ops/tools/clips_fetch_transcripts.py"

def run(slug):
    jd = HERE / slug
    if not (jd / "sources.json").exists():
        return f"SKIP {slug}: no sources"
    idx = jd / "transcripts-index.json"
    src = json.loads((jd / "sources.json").read_text())[slug]
    if idx.exists():
        try:
            rows = json.loads(idx.read_text())
            ok = {r.get("video_id") for r in rows if r.get("ok")}
            need = {u.split("v=")[-1].split("&")[0] for u in src["urls"]}
            if need <= ok:
                return f"SKIP {slug}: transcripts ok"
        except Exception:
            pass
    log = jd / "fetch.log"
    env = os.environ.copy()
    env["PATH"] = str(HERE / "bin") + ":" + env.get("PATH", "")
    with open(log, "a") as f:
        r = subprocess.run([sys.executable, str(TOOL), "--job-dir", str(jd), "--fallback-audio"],
                           stdout=f, stderr=subprocess.STDOUT, cwd=str(REPO), env=env)
    tail = ""
    try:
        tail = log.read_text().strip().splitlines()[-1]
    except Exception:
        pass
    return f"{'OK' if r.returncode == 0 else 'ERR'} {slug} rc={r.returncode} {tail[:120]}"

def main():
    only = set(sys.argv[1:])
    slugs = sorted(p.name for p in HERE.iterdir() if p.is_dir() and (p / "sources.json").exists())
    if only:
        slugs = [s for s in slugs if s in only]
    print(f"artisti con sources: {len(slugs)}", flush=True)
    out = HERE / "folders.json"
    with cf.ThreadPoolExecutor(max_workers=int(os.environ.get("FETCH_OUTER", "4"))) as ex:
        for res in ex.map(run, slugs):
            print(res, flush=True)

if __name__ == "__main__":
    main()
