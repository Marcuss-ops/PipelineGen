#!/usr/bin/env python3
"""Trascrizione Whisper a chunk per bdcsvKwgsqs (46 min, ASR oltre il budget 300s).

Scarica l'audio, lo divide in chunk da 8 minuti e interroga il daemon Whisper
per ciascun chunk, poi ricompone cues e testo con offset temporale.
"""
import json
import pathlib
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_fetch_transcripts import whisper_daemon_transcribe  # noqa: E402

GROUP = "de_gennaro"
VID = "bdcsvKwgsqs"
URL = f"https://www.youtube.com/watch?v={VID}"
CHUNK_S = 480


def main():
    work = HERE / ".whisper-audio"
    work.mkdir(exist_ok=True)
    tpl = str(work / f"{VID}.%(ext)s")
    subprocess.run(["yt-dlp", "--no-warnings", "-f", "bestaudio/best",
                    "-o", tpl, URL], check=True, timeout=600)
    files = sorted(p for p in work.iterdir() if p.name.startswith(VID + "."))
    if not files:
        raise SystemExit("audio non scaricato")
    audio = files[0]
    wav = work / f"{VID}.wav"
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(audio),
                    "-ar", "16000", "-ac", "1", str(wav)], check=True, timeout=600)
    chunks_dir = work / "chunks"
    chunks_dir.mkdir(exist_ok=True)
    for p in chunks_dir.glob("*"):
        p.unlink()
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(wav),
                    "-f", "segment", "-segment_time", str(CHUNK_S),
                    "-c", "copy", str(chunks_dir / "chunk_%03d.wav")],
                   check=True, timeout=600)
    chunks = sorted(chunks_dir.glob("chunk_*.wav"))
    cues = []
    texts = []
    for idx, ch in enumerate(chunks):
        offset_ms = idx * CHUNK_S * 1000
        print(f"CHUNK {idx + 1}/{len(chunks)} {ch.name}", flush=True)
        reply = whisper_daemon_transcribe(str(ch), language="it", timeout=900)
        if reply.get("error"):
            raise SystemExit(f"whisper chunk {idx}: {reply['error']}")
        for c in reply.get("cues") or []:
            cues.append({
                "start_ms": int(c.get("start_ms", 0)) + offset_ms,
                "end_ms": int(c.get("end_ms", 0)) + offset_ms,
                "text": c.get("text", ""),
            })
        txt = (reply.get("text") or "").strip()
        if txt:
            texts.append(txt)
    doc = {
        "ok": True,
        "video_id": VID,
        "language": "it",
        "source_language": "it",
        "source_type": "whisper_asr",
        "is_original": True,
        "translated": False,
        "provider": "whisper-daemon",
        "text": " ".join(texts).strip(),
        "cues": cues,
        "provenance": "whisper_asr",
    }
    out = HERE / "transcripts" / GROUP / f"{VID}.json"
    out.write_text(json.dumps(doc, ensure_ascii=False) + "\n")
    idx_path = HERE / "transcripts-index.json"
    index = json.loads(idx_path.read_text())
    for r in index:
        if r.get("video_id") == VID:
            r.update({
                "ok": True,
                "language": "it",
                "source_language": "it",
                "source_type": "whisper_asr",
                "is_original": True,
                "translated": False,
                "provider": "whisper-daemon",
                "fallback": "audio",
                "fallback_reason": "chunked whisper (46 min > 300s budget)",
                "fallback_error": "",
                "error_class": "",
                "error": "",
                "detail": "",
                "cues": len(cues),
            })
    idx_path.write_text(json.dumps(index, indent=1, ensure_ascii=False) + "\n")
    for p in work.glob("*"):
        if p.is_file():
            p.unlink()
    for p in chunks_dir.glob("*"):
        p.unlink()
    print("WROTE", out, "cues:", len(cues), flush=True)


if __name__ == "__main__":
    main()
