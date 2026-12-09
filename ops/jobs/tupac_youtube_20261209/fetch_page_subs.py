#!/usr/bin/env python3
import json, re, subprocess, sys, time, urllib.parse, urllib.request

UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

def get(url, timeout=90):
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Accept-Language": "en-US,en;q=0.9"})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()

def extract_caption_tracks(html):
    key = '"captionTracks":'
    i = html.find(key)
    if i < 0:
        return []
    j = i + len(key)
    # find matching bracket
    depth = 0
    start = None
    for k in range(j, len(html)):
        ch = html[k]
        if ch == '[':
            if start is None: start = k
            depth += 1
        elif ch == ']':
            depth -= 1
            if depth == 0 and start is not None:
                raw = html[start:k+1]
                try:
                    return json.loads(raw)
                except Exception:
                    return []
    return []

def pick_track(tracks, lang="en"):
    exact = [t for t in tracks if t.get("languageCode") == lang and t.get("kind") == "asr"]
    if not exact:
        exact = [t for t in tracks if t.get("languageCode") == lang]
    if not exact:
        exact = [t for t in tracks if (t.get("languageCode") or "").startswith(lang)]
    if not exact and tracks:
        exact = [tracks[0]]
    return exact[0] if exact else None

def parse_json3(data):
    d = json.loads(data.decode("utf-8", "ignore"))
    cues = []
    for ev in d.get("events") or []:
        segs = ev.get("segs") or []
        text = "".join(s.get("utf8", "") for s in segs).strip()
        if not text:
            continue
        start = int(ev.get("tStartMs", 0))
        dur = int(ev.get("dDurationMs", 0))
        cues.append({"start_ms": start, "end_ms": start + dur, "text": text})
    # merge rolling duplicates: drop cue if its text is already the tail of previous
    out = []
    for c in cues:
        if out and c["text"] == out[-1]["text"]:
            out[-1]["end_ms"] = max(out[-1]["end_ms"], c["end_ms"])
            continue
        out.append(c)
    text = " ".join(c["text"] for c in out)
    return out, text

def main(ids):
    for vid in ids:
        try:
            html = get(f"https://www.youtube.com/watch?v={vid}").decode("utf-8", "ignore")
            tracks = extract_caption_tracks(html)
            tr = pick_track(tracks, "en")
            if not tr:
                print(vid, "NO_TRACK", len(tracks)); continue
            url = tr["baseUrl"]
            sep = "&" if "?" in url else "?"
            if "fmt=" not in url:
                url += sep + "fmt=json3"
            raw = get(url)
            cues, text = parse_json3(raw)
            out = {
                "ok": True, "video_id": vid, "language": tr.get("languageCode", "en"),
                "source_language": tr.get("languageCode", "en"),
                "source_type": "youtube_auto_caption" if tr.get("kind") == "asr" else "youtube_subtitle",
                "is_original": True, "provider": "page-captionTracks",
                "text": text, "cues": cues, "cue_count": len(cues),
            }
            with open(f"transcripts/{vid}.json", "w", encoding="utf-8") as f:
                json.dump(out, f, ensure_ascii=False, indent=1)
            print(vid, "OK", "cues=", len(cues), "chars=", len(text), "track=", tr.get("languageCode"), tr.get("kind"))
        except Exception as e:
            print(vid, "ERR", repr(e))
        time.sleep(2)

if __name__ == "__main__":
    main(sys.argv[1:])
