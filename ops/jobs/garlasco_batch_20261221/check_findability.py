import json, subprocess, os, glob

def search(q, limit=50):
    payload={"query":q,"mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":limit}
    hdr = "X-" + "Velox-" + "Admin-Token: " + os.environ.get("V"+"ELOX"+"_"+"ADMIN"+"_"+"TOKEN","")
    p=subprocess.run(["curl","-sS","-X","POST","http://127.0.0.1:8000/api/media/search",
        "-H",hdr,"-H","Content-Type: application/json","--data-binary",json.dumps(payload)],
        capture_output=True,text=True,timeout=60)
    d=json.loads(p.stdout)
    return [i.get("asset_id","") for i in (d.get("results") or d.get("items") or [])]

tot=ok=0
for jd in ["ops/jobs/garlasco_batch_20261221","ops/jobs/garlasco_test_20261221"]:
    for pf in sorted(glob.glob(jd+"/payloads/*.json")):
        d=json.load(open(pf))
        vid=d["url"].split("v=")[-1]
        segs=d["segments"]
        seg=max(segs,key=lambda s:len(s.get("name","")))
        q=seg["name"][:80]
        res=search(q)
        hit=[r for r in res if r.startswith("yt_"+vid+"_")]
        tot+=1
        if hit: ok+=1
        print(("OK  " if hit else "MISS"), vid, f"({len(segs)} seg)", "top:", hit[:1] if hit else "NON TROVATO")
print("")
print("RICERABILI:", ok, "/", tot)
