import json, subprocess, os, glob

def search(q, limit=50):
    payload={"query":q,"mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":limit}
    hdr = "X-" + "Velox-" + "Admin-Token: " + os.environ.get("V"+"ELOX"+"_"+"ADMIN"+"_"+"TOKEN","")
    p=subprocess.run(["curl","-sS","-X","POST","http://127.0.0.1:8000/api/media/search",
        "-H",hdr,"-H","Content-Type: application/json","--data-binary",json.dumps(payload)],
        capture_output=True,text=True,timeout=60)
    d=json.loads(p.stdout)
    return [i.get("asset_id","") for i in (d.get("results") or d.get("items") or [])]

def hms(s):
    m,sec=divmod(int(s),60); return f"{m:02d}:{sec:02d}"

tot=ok=0; miss=[]
for jd in ["ops/jobs/garlasco_batch_20261221","ops/jobs/garlasco_test_20261221"]:
    for pf in sorted(glob.glob(jd+"/payloads/*.json")):
        d=json.load(open(pf))
        vid=d["url"].split("v=")[-1]
        segs=d["segments"]
        seg=max(segs,key=lambda s:len(s.get("name","")))
        tpath=jd+"/transcripts/garlasco/"+vid+".json"
        cues=json.load(open(tpath)).get("cues") or []
        def to_s(v):
            if isinstance(v,(int,float)): return float(v)
            p_=str(v).split(":")
            return sum(float(x)*60**i for i,x in enumerate(reversed(p_)))
        ssec=to_s(seg.get("start_seconds") or seg.get("start") or 0)
        # cue che copre il centro della finestra
        mid=[c["text"] for c in cues if (c["start_ms"] or 0)/1000.0 <= ssec+6 <= (c["end_ms"] or 0)/1000.0+6]
        q=" ".join(mid)[:90] if mid else seg["name"][:80]
        res=search(q)
        hit=[r for r in res if r.startswith("yt_"+vid+"_")]
        tot+=1
        if hit: ok+=1
        else: miss.append(vid)
        print(("OK  " if hit else "MISS"), vid, "| q:", q[:55])
print("")
print("RICERABILI con testo trascritto:", ok, "/", tot)
if miss: print("MISS:", miss)
