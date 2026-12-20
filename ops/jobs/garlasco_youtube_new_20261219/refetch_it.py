#!/usr/bin/env python3
"""Riscrive in italiano originale (Whisper sul tracciato audio) le trascrizioni
che il server ha restituito in inglese.

Usa la funzione canonica whisper_transcript di ops/tools/clips_fetch_transcripts.py.
"""
import importlib.util
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_fetch_transcripts import whisper_transcript  # noqa: E402

GROUP = "garlasco"


def main():
    sources = json.loads((HERE / "sources.json").read_text())[GROUP]
    urls = sources["urls"]
    titles = sources.get("titles") or [""] * len(urls)
    index_path = HERE / "transcripts-index.json"
    old = json.loads(index_path.read_text()) if index_path.exists() else []
    by_key = {(r.get("group"), r.get("video_id")): r for r in old}
    work = HERE / ".whisper-audio"
    work.mkdir(exist_ok=True)
    for url, title in zip(urls, titles):
        vid = url.split("v=")[-1].split("&")[0]
        out = HERE / "transcripts" / GROUP / f"{vid}.json"
        doc = json.loads(out.read_text()) if out.exists() else {}
        if doc.get("ok") and str(doc.get("language", "")).lower().startswith("it"):
            print("SKIP already it", vid, flush=True)
            continue
        print("WHISPER", vid, "was", doc.get("language"), flush=True)
        asr = whisper_transcript(url, vid, language="it", work_dir=work)
        asr["video_id"] = vid
        out.write_text(json.dumps(asr, ensure_ascii=False) + "\n")
        by_key[(GROUP, vid)] = {
            "group": GROUP, "url": url, "title": title, "video_id": vid,
            "ok": True, "language": asr.get("language"),
            "source_language": asr.get("source_language"),
            "source_type": asr.get("source_type"),
            "is_original": True, "translated": False,
            "provider": asr.get("provider"),
            "fallback": "audio",
            "cues": len(asr.get("cues") or []),
        }
        index_path.write_text(json.dumps(list(by_key.values()), indent=1,
                                        ensure_ascii=False) + "\n")
        print(" OK", vid, asr.get("language"), len(asr.get("cues") or []), "cues", flush=True)
    for p in work.glob("*"):
        p.unlink()
    try:
        work.rmdir()
    except OSError:
        pass


if __name__ == "__main__":
    main()
