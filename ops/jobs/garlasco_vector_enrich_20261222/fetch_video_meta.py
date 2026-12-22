#!/usr/bin/env python3
"""Fetch exact YouTube title + channel for every Garlasco source video via
YouTube oEmbed (no cookies needed), merging payload metadata as fallback.

Writes video_meta.json: {video_id: {source_title, source_channel, clips, oembed}}.
"""
from __future__ import annotations

import concurrent.futures
import json
import pathlib
import urllib.parse
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent


def fetch(vid: str) -> dict:
    url = "https://www.youtube.com/oembed?" + urllib.parse.urlencode(
        {"url": f"https://www.youtube.com/watch?v={vid}", "format": "json"}
    )
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=20) as resp:
        d = json.loads(resp.read().decode())
    return {"title": d.get("title", ""), "channel": d.get("author_name", "")}


def main() -> None:
    vids = [v["id"] for v in json.loads((HERE / "garlasco_videos.json").read_text())["videos"]]
    payload_meta = json.loads((HERE / "video_meta_payload.json").read_text())
    out = {}
    errors = {}
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
        futs = {pool.submit(fetch, vid): vid for vid in vids}
        for fut in concurrent.futures.as_completed(futs):
            vid = futs[fut]
            pm = payload_meta.get(vid) or {}
            try:
                d = fut.result()
                out[vid] = {
                    "source_title": d["title"] or pm.get("source_title", ""),
                    "source_channel": d["channel"] or pm.get("source_channel", ""),
                    "clips": pm.get("clips", 0),
                    "oembed": True,
                }
            except Exception as exc:  # noqa: BLE001
                errors[vid] = f"{type(exc).__name__}: {exc}"
                out[vid] = {
                    "source_title": pm.get("source_title", ""),
                    "source_channel": pm.get("source_channel", ""),
                    "clips": pm.get("clips", 0),
                    "oembed": False,
                }
    (HERE / "video_meta.json").write_text(json.dumps(out, ensure_ascii=False, indent=1) + "\n")
    no_channel = [v for v, d in out.items() if not d["source_channel"]]
    no_title = [v for v, d in out.items() if not d["source_title"]]
    print(f"videos={len(out)} oembed_ok={len(vids)-len(errors)} errors={len(errors)} "
          f"no_channel={len(no_channel)} no_title={len(no_title)}")
    if errors:
        (HERE / "video_meta_errors.json").write_text(json.dumps(errors, ensure_ascii=False, indent=1))
        for k, v in list(errors.items())[:20]:
            print("ERR", k, v)


if __name__ == "__main__":
    main()
