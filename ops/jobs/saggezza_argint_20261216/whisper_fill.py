#!/usr/bin/env python3
"""Trascrive con Whisper (italiano) i video senza sottotitoli italiani validi."""
import json
import pathlib
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_fetch_transcripts import whisper_transcript  # noqa: E402

GROUP = "argint"
# ME-Re5MmGYg ha una tracciaYouTube fatta solo di [musica]: va rifatta con Whisper.
FORCE = {"ME-Re5MmGYg"}


def main():
    sources = json.loads((HERE / "sources.json").read_text())[GROUP]
    urls = sources["urls"]
    index_path = HERE / "transcripts-index.json"
    index = json.loads(index_path.read_text())
    by_vid = {r["video_id"]: r for r in index}
    targets = []
    for url in urls:
        vid = url.split("v=")[-1].split("&")[0]
        rec = by_vid.get(vid)
        if vid in FORCE or not rec or not rec.get("ok"):
            targets.append((vid, url))
    print("targets:", targets, flush=True)
    for vid, url in targets:
        print(f"Whisper {vid} ...", flush=True)
        with tempfile.TemporaryDirectory(prefix=f"velox-asr-{vid}-") as td:
            doc = whisper_transcript(url, vid, language="it", work_dir=pathlib.Path(td))
        cues = doc.get("cues") or []
        text = doc.get("text") or ""
        print(f"  got cues={len(cues)} text={len(text)} lang={doc.get('language')}", flush=True)
        if not cues or not text.strip():
            raise SystemExit(f"whisper vuoto per {vid}")
        saved = {
            "ok": True, "video_id": vid,
            "language": "it", "source_language": "it",
            "source_type": "whisper_asr", "is_original": True,
            "translated": False, "provider": doc.get("provider") or "whisper-daemon",
            "text": text, "cues": cues, "cue_count": len(cues),
            "window": {"start_sec": 0, "end_sec": 0},
        }
        out = HERE / "transcripts" / GROUP / f"{vid}.json"
        out.write_text(json.dumps(saved, indent=1, ensure_ascii=False) + "\n")
        rec = {
            "group": GROUP, "url": url, "title": sources["titles"][urls.index(url)],
            "video_id": vid, "ok": True, "language": "it", "source_language": "it",
            "source_type": "whisper_asr", "cues": len(cues), "chars": len(text),
            "translated": False,
        }
        if vid in by_vid:
            index[index.index(by_vid[vid])] = rec
        else:
            index.append(rec)
        by_vid[vid] = rec
        index_path.write_text(json.dumps(index, indent=1, ensure_ascii=False) + "\n")
    failed = [r["video_id"] for r in index if not r.get("ok")]
    print(f"index: {len(index)} ok={len(index)-len(failed)} failed={failed}")


if __name__ == "__main__":
    main()
