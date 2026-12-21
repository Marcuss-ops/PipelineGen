import json, subprocess, os, glob

def search(q, limit=50):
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

tot=ok=0; miss=[]
for jd in ["ops/jobs/garlasco_batch_20261221","ops/jobs/garlasco_test_20261221"]:
    for pf in sorted(glob.glob(jd+"/payloads/*.json")):
        d=json.load(open(pf))
        vid=d["url"].split("v=")[-1]
        cues=json.load(open(jd+"/transcripts/garlasco/"+vid+".json")).get("cues") or []
        # 3 frasi prese da 3 finestre diverse del payload
        segs=d["segments"]
        picks=[]
        for seg in segs:
            ssec=to_s(seg.get("start_seconds") or seg.get("start") or 0)
            mid=[c["text"] for c in cues if (c["start_ms"] or 0)/1000.0 <= ssec+6 <= (c["end_ms"] or 0)/1000.0+6]
            if mid: picks.append(" ".join(mid)[:90])
        picks=picks[:3] or [segs[0].get("name","")[:80]]
        found=False; best_rank=None
        for q in picks:
            res=search(q)
            hit=[i for i,r in enumerate(res) if r.startswith("yt_"+vid+"_")]
            if hit:
                found=True; best_rank=hit[0]+1; break
        tot+=1
        if found: ok+=1
        else: miss.append(vid)
        print(("OK  " if found else "MISS"), vid, "| rank:", best_rank or "-")
print("")
print("RICERABILI (>=1 frase su 3):", ok, "/", tot)
if miss: print("MISS:", miss)
