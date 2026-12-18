#!/usr/bin/env python3
"""Ricerca YouTube parallela per gli artisti del batch cantanti 2026-12-18.

Riusa le funzioni canoniche di ops/tools/youtube_search_videos.py (ricerca,
esclusione noti/catalogo, validazione record e sources.json), parallelizzando
solo il fetch dei metadati per video.
"""
import concurrent.futures as cf
import json, os, pathlib, sys, threading, time

HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
import youtube_search_videos as ysv  # noqa: E402
import latest_channel_videos as lcv  # noqa: E402

MANIFEST_ROOT = HERE.parents[1] / "jobs"
CANDIDATE_LIMIT = int(os.environ.get("SEARCH_CANDIDATES", "40"))
MAX_PICK = int(os.environ.get("SEARCH_MAX_PICK", "5"))
EARLY_VALID = int(os.environ.get("SEARCH_EARLY_VALID", "10"))
META_WORKERS = int(os.environ.get("SEARCH_WORKERS", "3"))

print_lock = threading.Lock()
def log(msg):
    with print_lock:
        print(msg, flush=True)

def pick_best(metas):
    def score(m):
        t = (m.get("title") or "").lower()
        d = int(m.get("duration") or 0)
        s = 0.0
        if "intervist" in t: s += 4
        if "a ruota libera" in t: s += 3
        if "incontro" in t or "speciale" in t: s += 2
        if "concerto" in t or "live" in t or "tour" in t: s -= 6
        if "shorts" in t: s -= 3
        if 120 <= d <= 2400: s += 2
        if d < 60: s -= 6
        if d > 5400: s -= 4
        return (-s, m.get("rank", 999))
    valid = [m for m in metas if int(m.get("duration") or 0) >= 45 and m.get("id")]
    valid.sort(key=score)
    seen_ids = set(); seen_titles = set(); out = []
    for m in valid:
        tid = m["id"]
        tt = (m.get("title") or "").strip().lower()
        if tid in seen_ids or tt in seen_titles:
            continue
        seen_ids.add(tid); seen_titles.add(tt)
        out.append(m)
        if len(out) >= MAX_PICK:
            break
    return out

def fetch_one(args):
    vid, rank, lang, api_fallback = args
    try:
        meta = lcv.fetch_video_metadata(vid, yt_dlp="yt-dlp", runner=lcv.run_command,
                                        api_fallback=api_fallback, lang=lang)
    except Exception as exc:
        return {"_id": vid, "_reject": f"metadata: {exc}", "rank": rank}
    if meta.get("id") != vid:
        return {"_id": vid, "_reject": f"id mismatch: {meta.get('id')!r}", "rank": rank}
    errs = lcv.validate_record(meta, vid)
    if errs:
        return {"_id": vid, "_reject": "; ".join(errs), "rank": rank}
    return {**meta, "rank": rank}

def search_artist(slug, artist, folder_id):
    out = HERE / slug / "sources.json"
    if out.exists():
        return f"SKIP {slug}"
    q = f"{artist} intervista"
    try:
        ids, list_stats = ysv.list_search_ids(q, "relevance", yt_dlp="yt-dlp")
    except Exception as exc:
        return f"ERR {slug}: search {exc}"
    candidates = ids[:CANDIDATE_LIMIT]
    catalog = ysv.CatalogClient()
    known_ids = ysv.collect_manifest_known(MANIFEST_ROOT)
    todo = []
    stats = {"known_manifest": 0, "known_catalog": 0, "catalog_errors": 0, "rejected": []}
    def check_known(item):
        rank, vid = item
        try:
            return rank, vid, ("catalog" if catalog.is_known(vid) else "todo"), ""
        except Exception as exc:
            return rank, vid, "error", str(exc)
    to_check = []
    for rank, vid in enumerate(candidates):
        if vid in known_ids:
            stats["known_manifest"] += 1; continue
        to_check.append((rank, vid))
    with cf.ThreadPoolExecutor(max_workers=8) as ex:
        for rank, vid, state, err in ex.map(check_known, to_check):
            if state == "catalog":
                stats["known_catalog"] += 1
            elif state == "error":
                stats["catalog_errors"] += 1
                stats["rejected"].append({"id": vid, "reason": f"catalog_error: {err}"})
            else:
                todo.append((vid, rank, "it", True))
    todo.sort(key=lambda t: t[1])
    metas = []
    with cf.ThreadPoolExecutor(max_workers=META_WORKERS) as ex:
        for start in range(0, len(todo), META_WORKERS * 2):
            batch = todo[start:start + META_WORKERS * 2]
            for r in ex.map(fetch_one, batch):
                if r.get("_reject"):
                    stats["rejected"].append({"id": r["_id"], "reason": r["_reject"]})
                else:
                    metas.append(r)
            if len(metas) >= EARLY_VALID:
                break
    chosen = pick_best(metas)
    if len(chosen) < MAX_PICK:
        alt = pick_best([m for m in metas if m not in chosen])
        chosen.extend(alt[:MAX_PICK - len(chosen)])
    if len(chosen) < MAX_PICK:
        return f"POCHI {slug}: {len(chosen)} validi su {len(candidates)} candidati"
    record = {
        "query": q, "sort": "relevance", "lang": "it",
        "celebrity": artist,
        "channel": chosen[0]["channel"],
        "channels": [m["channel"] for m in chosen],
        "folder_id": folder_id,
        "path": "",
        "urls": [f"https://www.youtube.com/watch?v={m['id']}" for m in chosen],
        "titles": [m["title"] for m in chosen],
        "durations": [m["duration"] for m in chosen],
        "upload_dates": [m["upload_date"] for m in chosen],
    }
    doc = {slug: record}
    errs = lcv.validate_sources(doc, expected_limit=None, require_folder=True, require_date_order=False)
    if errs:
        return f"INVALID {slug}: {'; '.join(errs)}"
    out.parent.mkdir(parents=True, exist_ok=True)
    tmp = out.with_name(out.name + ".tmp")
    tmp.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
    tmp.replace(out)
    (HERE / slug / "search-stats.json").write_text(json.dumps({**stats, "candidates": len(candidates), "returned": len(chosen)}, indent=1, ensure_ascii=False) + "\n")
    return f"OK {slug}: {len(chosen)} interviste (candidati={len(candidates)}, scartati={len(stats['rejected'])})"

def main():
    from manifest import ARTISTS
    folders = json.loads((HERE / "folders.json").read_text())
    only = set(sys.argv[1:])
    jobs = []
    for slug, artist, _ in ARTISTS:
        if only and slug not in only:
            continue
        f = folders.get(slug)
        if not f:
            log(f"NOFOLDER {slug}"); continue
        jobs.append((slug, artist, f["folder_id"]))
    log(f"artisti da cercare: {len(jobs)}")
    with cf.ThreadPoolExecutor(max_workers=int(os.environ.get('SEARCH_OUTER', '2'))) as ex:
        futs = {ex.submit(search_artist, *j): j for j in jobs}
        for fut in cf.as_completed(futs):
            try:
                log(fut.result())
            except Exception as exc:
                log(f"FAIL {futs[fut]}: {exc}")

if __name__ == "__main__":
    main()
