#!/usr/bin/env python3
"""Crea digests/<group>-<vid>.txt con blocchi da 45s e iscrive transcripts-index.json."""
import json, pathlib
HERE = pathlib.Path(__file__).resolve().parent
BLOCK = 45
def mmss(s): return f"{int(s)//60:02d}:{int(s)%60:02d}"
def digest(group, vid):
    d = json.load(open(HERE/"transcripts"/group/f"{vid}.json"))
    cues = d.get("cues") or []
    blocks=[]; cur=None
    for c in cues:
        s=(c.get("start_ms") or 0)/1000.0; e=(c.get("end_ms") or c.get("start_ms") or 0)/1000.0
        txt=(c.get("text") or "").strip()
        if not txt: continue
        if cur is None or s >= cur[0]+BLOCK:
            if cur: blocks.append(cur)
            cur=[s,e,[]]
        cur[1]=e; cur[2].append(txt)
    if cur: blocks.append(cur)
    lines=[f"[{mmss(s)}-{mmss(e)}] {' '.join(t)}" for s,e,t in blocks]
    (HERE/"digests"/f"{group}-{vid}.txt").write_text("\n".join(lines)+"\n")
    return len(cues), len(d.get("text") or ""), (e if cues else 0)
def main():
    idx=[]
    for group in sorted(p.name for p in (HERE/"transcripts").iterdir() if p.is_dir()):
        for f in sorted((HERE/"transcripts"/group).glob("*.json")):
            vid=f.stem; d=json.load(open(f))
            n,chars,dur=digest(group,vid)
            idx.append({"group":group,"video_id":vid,"ok":True,"language":d.get("language"),"cues":n,"chars":chars,"duration_s":round(dur)})
            print(f"{group}-{vid}: cues={n} chars={chars} dur={mmss(dur)}")
    (HERE/"transcripts-index.json").write_text(json.dumps(idx,indent=1)+"\n")
main()
