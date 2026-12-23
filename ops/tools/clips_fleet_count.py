#!/usr/bin/env python3
"""Fleet "how many clips per subject" counter for the whole Clips tree.

One pass over three sources, aggregated per subject folder (the folder right
below the top category, e.g. "Saggezza/Roberto Scarpinato"):

  1. catalog  - POST /api/media/search, folder_id=<clips root>, recursive, paged
  2. indexed  - GET /api/assets/operator/assets?source=youtube&index_state=INDEXED
  3. drive    - `bin/admin drive-ls -folder <clips root> -recursive -files-only`
                output already saved to a file (--drive-ls-file), or produced here

Why a fleet pass instead of one call per subject: per-subject counting spawns a
recursive Drive listing per subject (minutes each). Here Drive is walked once and
the catalog comes from the same recursive index the search uses.

Exit codes: 0 every subject reconciles, 1 mismatches found, 2 API/IO error.
"""
from __future__ import annotations

import argparse
import collections
import json
import os
import pathlib
import re
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone

CLIPS_ROOT_DEFAULT = "1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD"
VID_RE = re.compile(r"^yt_([A-Za-z0-9_-]{11})_")
DRIVE_TEXT_RE = re.compile(r"📄 (.*?)\s{2,}\d+ B\s+")
DRIVE_JSON_FILE = "drive-ls.json"


class APIError(RuntimeError):
    pass


class Client:
    def __init__(self, base: str, token: str, timeout: int = 120):
        self.base = base.rstrip("/")
        self.token = token
        self.timeout = timeout

    def req(self, path: str, *, method: str = "GET", body: dict | None = None):
        headers = {"X-Velox-Admin-Token": self.token}
        data = None
        if body is not None:
            data = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
            method = "POST"
        r = urllib.request.Request(self.base + path, data=data, method=method, headers=headers)
        try:
            with urllib.request.urlopen(r, timeout=self.timeout) as resp:
                return json.loads(resp.read().decode())
        except urllib.error.HTTPError as exc:
            detail = exc.read().decode(errors="replace")[:300]
            raise APIError(f"HTTP {exc.code} {path}: {detail}") from exc
        except Exception as exc:  # noqa: BLE001
            raise APIError(f"{type(exc).__name__} {path}: {exc}") from exc

    def catalog(self, folder_id: str) -> list[dict]:
        items: list[dict] = []
        cursor = None
        seen = set()
        calls = 0
        while True:
            body = {"query": "", "filters": {"folder_id": folder_id, "recursive": True}, "limit": 500}
            if cursor:
                body["cursor"] = cursor
            res = self.req("/api/media/search", body=body)
            calls += 1
            got = res.get("items") or []
            items.extend(got)
            cursor = res.get("next_cursor") or None
            if not cursor or not got or cursor in seen or calls > 500:
                break
            seen.add(cursor)
        return items

    def asset(self, asset_id: str) -> dict:
        return self.req("/api/assets/operator/assets/" + urllib.parse.quote(asset_id))

    def indexed(self) -> list[dict]:
        items: list[dict] = []
        cursor = None
        seen = set()
        calls = 0
        while True:
            q = {"source": "youtube", "index_state": "INDEXED", "limit": 500}
            if cursor:
                q["cursor"] = cursor
            res = self.req("/api/assets/operator/assets?" + urllib.parse.urlencode(q))
            calls += 1
            got = res.get("items") or []
            items.extend(got)
            cursor = res.get("next_cursor") or None
            if not cursor or not got or cursor in seen or calls > 500:
                break
            seen.add(cursor)
        return items


def subject_of(path: str) -> str:
    parts = [p for p in (path or "").split("/") if p]
    # Drive paths carry the file name as the last component (a file sitting
    # directly in a category folder would otherwise become its own subject).
    if parts and parts[-1].lower().endswith((".mp4", ".mov", ".mkv", ".webm")):
        parts = parts[:-1]
    if len(parts) >= 2:
        return "/".join(parts[:2])
    return parts[0] if parts else "(senza cartella)"


def vid_of(asset_id: str) -> str:
    m = VID_RE.match(asset_id or "")
    return m.group(1) if m else "?"


def drive_listing(folder_id: str, out_path: pathlib.Path, repo_root: pathlib.Path) -> dict:
    """Run drive-ls --json once and cache it; parse text fallback if only that exists."""
    admin = repo_root / "bin" / "admin"
    proc = subprocess.run(
        [str(admin), "drive-ls", "-folder", folder_id, "-recursive", "-files-only", "--json"],
        capture_output=True, text=True, timeout=7200,
    )
    if proc.returncode != 0 and not proc.stdout.strip():
        raise APIError(f"drive-ls failed: {proc.stderr[-300:]}")
    start = proc.stdout.find("{")
    report = json.loads(proc.stdout[start:])
    out_path.write_text(json.dumps(report))
    return report


def parse_drive_text(text: str) -> list[dict]:
    entries = []
    for line in text.splitlines():
        m = DRIVE_TEXT_RE.search(line)
        if m:
            entries.append({"path": m.group(1).strip(), "type": "file"})
    return entries


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--clips-root", default=os.environ.get("VELOX_CLIPS_ROOT", CLIPS_ROOT_DEFAULT))
    ap.add_argument("--drive-ls-file", type=pathlib.Path, default=None,
                    help="existing drive-ls text or json listing of the Clips root")
    ap.add_argument("--indexed-file", type=pathlib.Path, default=None,
                    help="cached operator indexed inventory (JSON list)")
    ap.add_argument("--json-out", type=pathlib.Path, default=None)
    ap.add_argument("--markdown-out", type=pathlib.Path, default=None)
    ap.add_argument("--min-clips", type=int, default=1)
    ap.add_argument("--skip-index", action="store_true",
                    help="skip the indexed inventory (fast, catalog vs Drive only)")
    args = ap.parse_args()

    base = (os.environ.get("VELOX_BASE_URL") or "http://127.0.0.1:8000").rstrip("/")
    token = os.environ.get("VELOX_ADMIN_TOKEN")
    if not token:
        print("VELOX_ADMIN_TOKEN mancante: usa ./scripts/with-velox-auth", file=sys.stderr)
        return 2
    repo_root = pathlib.Path(__file__).resolve().parents[2]

    client = Client(base, token)
    try:
        catalog = client.catalog(args.clips_root)
        if args.skip_index:
            indexed = []
        elif args.indexed_file and args.indexed_file.exists():
            indexed = json.loads(args.indexed_file.read_text())
        else:
            indexed = client.indexed()
            if args.indexed_file:
                args.indexed_file.write_text(json.dumps(indexed))
        if args.drive_ls_file and args.drive_ls_file.exists():
            raw = args.drive_ls_file.read_text()
            entries = json.loads(raw).get("entries", []) if raw.lstrip().startswith("{") else parse_drive_text(raw)
        else:
            cache = pathlib.Path("/tmp") / DRIVE_JSON_FILE
            report = drive_listing(args.clips_root, cache, repo_root)
            entries = report.get("entries", [])
    except APIError as exc:
        print(f"errore: {exc}", file=sys.stderr)
        return 2

    indexed_ids = {it.get("id") for it in indexed if it.get("id")}
    # The Clips tree also holds renders and Drive ingests (clip.render,
    # clip_drive, script.localized_render). The paged inventory above is
    # source=youtube only, so check the leftovers one by one: they are indexed
    # assets, just not YouTube ones.
    catalog_ids = {it.get("asset_id") or it.get("id") for it in catalog}
    leftovers = sorted(a for a in catalog_ids - indexed_ids if a)
    if leftovers and not args.skip_index:
        if len(leftovers) > 2000:
            print(f"nota: {len(leftovers)} asset fuori dall'inventario youtube, salto il controllo", file=sys.stderr)
        else:
            for aid in leftovers:
                try:
                    detail = client.asset(aid)
                except APIError:
                    continue
                if detail.get("index_state") == "INDEXED":
                    indexed_ids.add(aid)
    for it in indexed:
        if it.get("id") and it.get("index_state") == "INDEXED":
            indexed_ids.add(it["id"])
    by_video = collections.Counter(vid_of(aid) for aid in indexed_ids if vid_of(aid) != "?")

    subjects: dict[str, dict] = collections.defaultdict(
        lambda: {"clips_catalog": 0, "clips_indexed": 0, "ready": 0, "folders": set(),
                 "videos": set(), "drive_files": 0, "drive_manual": 0, "other_assets": 0,
                 "assets": [], "unindexed": []})
    for it in catalog:
        aid = it.get("asset_id") or it.get("id") or ""
        s = subjects[subject_of(it.get("folder_path") or "")]
        if not aid.startswith("yt_"):
            # renders, Drive ingests and QA stubs that live in the tree: not clips
            s["other_assets"] += 1
            continue
        s["clips_catalog"] += 1
        s["assets"].append(aid)
        s["clips_indexed"] += 1 if aid in indexed_ids else 0
        if aid not in indexed_ids:
            s["unindexed"].append(aid)
        s["ready"] += 1 if it.get("assembly_ready") else 0
        if it.get("folder_id"):
            s["folders"].add(it["folder_id"])
        s["videos"].add(vid_of(aid))

    for e in entries:
        path = e.get("path") or ""
        if not path.lower().endswith(".mp4"):
            continue
        base = path.rsplit("/", 1)[-1]
        if base.startswith("yt_"):
            subjects[subject_of(path)]["drive_files"] += 1
        else:
            # legacy/manual material (clip_001.mp4 …): editorial, never part
            # of the clip pipeline, so it is counted but not compared.
            subjects[subject_of(path)]["drive_manual"] += 1

    drive_ids = {e.get("id") for e in entries if e.get("id")}

    rows = []
    issues = []
    for name, s in subjects.items():
        vids = s["videos"]
        total = sum(by_video.get(v, 0) for v in vids)
        row = {
            "subject": name,
            "folders": len(s["folders"]),
            "videos": len(vids),
            "clips_total": total,
            "clips_catalog": s["clips_catalog"],
            "clips_indexed": s["clips_indexed"],
            "clips_ready": s["ready"],
            "clips_drive": s["drive_files"],
            "drive_manual": s["drive_manual"],
            "other_assets": s["other_assets"],
            "drive_extra": s["drive_files"] - s["clips_catalog"],
            "renamed_on_drive": 0,
            "byvid_delta": total - s["clips_catalog"],
            "unindexed": sorted(s["unindexed"]),
        }
        rows.append(row)
    # Negative deltas: some subjects keep the same clips under a human name
    # (`<video> - <titolo>.mp4`) instead of the canonical yt_*.mp4 filename.
    # Verify those by Drive file id (rename-proof) before calling them missing.
    for row in rows:
        if row["drive_extra"] >= 0 or args.skip_index:
            continue
        s = subjects[row["subject"]]
        by_id = 0
        for aid in s["assets"]:
            try:
                detail = client.asset(aid)
            except APIError:
                continue
            for loc in detail.get("locations") or []:
                if loc.get("location_kind") == "drive" and loc.get("external_id") in drive_ids:
                    by_id += 1
                    break
        # by_id is authoritative (rename-proof); the by-name count may include
        # the renamed siblings, so replace instead of adding.
        row["renamed_on_drive"] = by_id
        row["clips_drive"] = by_id
        row["drive_extra"] = by_id - row["clips_catalog"]
    for row in rows:
        # The verdict is about the two things that mean a clip is missing from a
        # surface an agent looks at: not on Drive, or not indexed. `clips_total`
        # is per video id and can legitimately exceed the subject (a source video
        # shared with another subject, canonical replacements, voiceovers).
        if not (row["clips_catalog"] == row["clips_indexed"] == row["clips_drive"]):
            issues.append(row)
    rows.sort(key=lambda r: (-r["clips_catalog"], r["subject"]))

    totals = {k: sum(r[k] for r in rows) for k in
              ("folders", "videos", "clips_total", "clips_catalog", "clips_indexed", "clips_ready",
               "clips_drive", "drive_manual", "other_assets")}
    report = {
        "generated_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "clips_root": args.clips_root,
        "subjects": len(rows),
        "totals": totals,
        "mismatches": len(issues),
        "rows": rows,
        "mismatch_rows": issues,
    }

    if args.json_out:
        args.json_out.write_text(json.dumps(report, indent=2, ensure_ascii=False))

    lines = []
    lines.append(f"# Conteggio clip per soggetto — albero Clips ({report['generated_at'][:10]})")
    lines.append("")
    lines.append(f"- soggetti: **{len(rows)}**")
    lines.append(f"- CLIP in catalogo: **{totals['clips_catalog']}** in {totals['videos']} video sorgente, "
                 f"{totals['folders']} cartelle foglia")
    lines.append(f"- indicizzate: **{totals['clips_indexed']}**  ·  clip `.mp4` su Drive: **{totals['clips_drive']}**")
    lines.append(f"- materiale manuale/legacy su Drive (fuori pipeline, non conteggiato): "
                 f"**{totals['drive_manual']}** file  ·  altri asset nel catalogo (render, ingest, QA): "
                 f"**{totals['other_assets']}**")
    lines.append(f"- soggetti allineati (catalogo = indicizzate = Drive): "
                 f"**{len(rows) - len(issues)}/{len(rows)}**")
    lines.append("")
    lines.append("| soggetto | clip | video | cartelle | indicizzate | su Drive | Δdrive | assembly_ready | esito |")
    lines.append("|---|---:|---:|---:|---:|---:|---:|---:|---|")
    for r in rows:
        if r["clips_catalog"] < args.min_clips:
            continue
        ok = r["clips_catalog"] == r["clips_indexed"] == r["clips_drive"]
        lines.append(f"| {r['subject']} | {r['clips_catalog']} | {r['videos']} | {r['folders']} | "
                     f"{r['clips_indexed']} | {r['clips_drive']} | {r['drive_extra']:+d} | {r['clips_ready']} | "
                     f"{'OK' if ok else 'DISALLINEATO'} |")
    extra = sorted([r for r in rows if r["drive_extra"] > 0], key=lambda r: -r["drive_extra"])
    if extra:
        lines.append("")
        lines.append(f"## Clip `.mp4` su Drive non in catalogo ({sum(r['drive_extra'] for r in extra)} file, "
                     f"{len(extra)} soggetti)")
        lines.append("")
        lines.append("Clip depositate su Drive da pipeline precedenti e mai entrate in catalogo: "
                     "non sono ricercabili né indicizzate.")
        lines.append("")
        lines.append("| soggetto | clip in catalogo | file su Drive | in più |")
        lines.append("|---|---:|---:|---:|")
        for r in extra:
            lines.append(f"| {r['subject']} | {r['clips_catalog']} | {r['clips_drive']} | +{r['drive_extra']} |")
    missing = sorted([r for r in rows if r["clips_indexed"] < r["clips_catalog"]],
                     key=lambda r: -(r["clips_catalog"] - r["clips_indexed"]))
    if missing:
        lines.append("")
        lines.append(f"## Clip in catalogo non indicizzate "
                     f"({sum(r['clips_catalog'] - r['clips_indexed'] for r in missing)} clip)")
        lines.append("")
        for r in missing:
            n = r["clips_catalog"] - r["clips_indexed"]
            lines.append(f"- **{r['subject']}**: {n} su {r['clips_catalog']} non indicizzate")
            for aid in r["unindexed"][:5]:
                lines.append(f"  - `{aid}`")
            if len(r["unindexed"]) > 5:
                lines.append(f"  - … e altre {len(r['unindexed']) - 5}")
    odd = [r for r in rows if r["byvid_delta"] > 0]
    if odd:
        lines.append("")
        lines.append("## Note: clip indicizzate per video id oltre il soggetto")
        lines.append("")
        lines.append("Non è un errore: lo stesso video sorgente ha clip in altri soggetti "
                     "(canonical replacement, voiceover, hook) o la cartella non è nel formato "
                     "`Categoria/Soggetto/...`.")
        lines.append("")
        for r in sorted(odd, key=lambda r: -r["byvid_delta"])[:10]:
            lines.append(f"- **{r['subject']}**: catalogo={r['clips_catalog']} "
                         f"per_video_id={r['clips_total']} (+{r['byvid_delta']})")
    md = "\n".join(lines) + "\n"
    if args.markdown_out:
        args.markdown_out.write_text(md)
    print(md)
    return 1 if issues else 0


if __name__ == "__main__":
    sys.exit(main())
