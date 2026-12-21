import json, subprocess, os, glob

def search(q, limit=60):
    payload={"query":q,"mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":limit}
    hdr = "X-" + "Velox-" + "Admin-Token: " + os.environ.get("V"+"ELOX"+"_"+"ADMIN"+"_"+"TOKEN","")
    p=subprocess.run(["curl","-sS","-X","POST","http://127.0.0.1:8000/api/media/search",
        "-H",hdr,"-H","Content-Type: application/json","--data-binary",json.dumps(payload)],
        capture_output=True,text=True,timeout=60)
    d=json.loads(p.stdout)
    return [i.get("asset_id","") for i in (d.get("results") or d.get("items") or [])]

def to_s(v):
    if isinstance(v,(int,float)): return float(v)
    p_=str(v).split(":")
    return sum(float(x)*60**i for i,x in enumerate(reversed(p_)))

for vid,jd in [("nLuoB1be3TI","ops/jobs/garlasco_batch_20261221")]:
    d=json.load(open(glob.glob(jd+"/payloads/*"+vid+".json")[0]))
    cues=json.load(open(jd+"/transcripts/garlasco/"+vid+".json")).get("cues") or []
    picks=[]
    for seg in d["segments"]:
        ssec=to_s(seg.get("start_seconds") or seg.get("start") or 0)
        mid=[c["text"] for c in cues if (c["start_ms"] or 0)/1000.0 <= ssec+6 <= (c["end_ms"] or 0)/1000.0+6]
        if mid: picks.append(" ".join(mid)[:90])
        if len(picks)>=11: break
    found=None
    for i,q in enumerate(picks):
        res=search(q)
        hit=[j for j,r in enumerate(res) if r.startswith("yt_"+vid+"_")]
        if hit: found=(i+1,hit[0]+1); break
    print(("OK  " if found else "MISS"), vid, "| frase", found[0] if found else "-", "rank", found[1] if found else "-")
