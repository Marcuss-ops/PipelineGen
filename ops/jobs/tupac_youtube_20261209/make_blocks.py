#!/usr/bin/env python3
import json, glob, os, re

def fmt(ms):
    s=ms//1000; h,s=divmod(s,3600); m,s=divmod(s,60)
    return f"{h:02d}:{m:02d}:{s:02d}"

def dedup_append(acc, words, max_overlap=90):
    n=min(len(words),len(acc),max_overlap)
    for L in range(n,0,-1):
        if acc[-L:]==words[:L]:
            acc.extend(words[L:]); return
    acc.extend(words)

def blocks(cues, chunk_ms=30000, gap_ms=2500):
    out=[]; acc=[]; cur_start=None; last_end=None
    for c in cues:
        st=c["start_ms"]; en=c["end_ms"]; words=c["text"].split()
        if cur_start is None:
            cur_start=st
        if st - cur_start >= chunk_ms or (last_end is not None and st-last_end>gap_ms):
            if acc:
                out.append((cur_start,last_end," ".join(acc)))
            acc=[]; cur_start=st
        dedup_append(acc, words)
        last_end=en
    if acc:
        out.append((cur_start,last_end," ".join(acc)))
    return out

for p in sorted(glob.glob("transcripts/*.json")):
    vid=os.path.basename(p).split(".")[0]
    d=json.load(open(p))
    if not d.get("ok"): continue
    cues=d.get("cues") or []
    bs=blocks(cues)
    with open(f"blocks/{vid}.txt","w",encoding="utf-8") as f:
        for st,en,t in bs:
            f.write(f"[{fmt(st)}-{fmt(en)}] {t}\n")
    print(vid,"blocks=",len(bs),"dur=",fmt(cues[-1]["end_ms"]) if cues else "0")
