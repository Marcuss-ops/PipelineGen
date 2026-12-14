#!/usr/bin/env python3
"""Audit Malanga: per ogni clip su Drive verifica trascrizione italiana e hit ANN esatta.
Uso (dentro with-velox-auth, cwd refactored/):
  python3 ops/jobs/saggezza_malanga3_20261214/audit_ann.py [subset_vid ...]
Scrive audit.json e audit.csv nella stessa cartella dello script.
"""
import json, os, re, sys, urllib.parse, urllib.request, csv
HERE=os.path.dirname(os.path.abspath(__file__))
ROOT=os.path.abspath(os.path.join(HERE,"..","..",".."))
BASE=os.environ.get("VELOX_BASE_URL","http://127.0.0.1:8000")
TOKEN=os.environ["VELOX_ADMIN_TOKEN"]
DRIVE_JSON="/tmp/malanga_ls4.json"
def sec(ts):
    p=[int(x) for x in ts.split(":")]
    return p[0]*60+p[1] if len(p)==2 else p[0]*3600+p[1]*60+p[2]
# queries da output dei due batch: (vid,start,end) -> vector_description
queries={}
for batch in ("saggezza_malanga_20261214","saggezza_malanga2_20261214","saggezza_malanga3_20261214"):
    outdir=os.path.join(ROOT,"ops/jobs",batch,"output")
    for fn in sorted(os.listdir(outdir)):
        d=json.load(open(os.path.join(outdir,fn)))
        vid=d["video_url"].split("v=")[-1]
        for k in ("clips","hook_clips","micro_clips"):
            for it in d.get(k) or []:
                queries[(vid,sec(it["start"]),sec(it["end"]))]=it.get("vector_description") or it.get("summary") or it.get("topic")
# asset da Drive
raw=open(DRIVE_JSON).read(); d=json.loads(raw[raw.find("{"):raw.rfind("}")+1])
pat=re.compile(r"^yt_(.+)_(\d+)_(\d+)_v1_(.*)\.mp4$")
assets=[]
for e in d.get("entries") or []:
    if e.get("type")!="file": continue
    m=pat.match(e.get("name",""))
    if not m: print("UNPARSED",e.get("name")); continue
    vid,start,end,slug=m.group(1),int(m.group(2)),int(m.group(3)),m.group(4)
    aid=f"yt_{vid}_{start}_{end}_v1"
    q=queries.get((vid,start,end)) or slug.replace("-"," ")
    assets.append({"asset_id":aid,"vid":vid,"start":start,"end":end,"query":q,"query_from_output":(vid,start,end) in queries})
assets.sort(key=lambda a:a["asset_id"])
subset=sys.argv[1:]
if subset: assets=[a for a in assets if a["vid"] in subset]
print(f"assets {len(assets)}")
def req(method,path,body=None,timeout=120):
    data=json.dumps(body).encode() if body is not None else None
    r=urllib.request.Request(BASE+path,data=data,method=method,headers={"X-Velox-Admin-Token":TOKEN,"Content-Type":"application/json"})
    with urllib.request.urlopen(r,timeout=timeout) as resp: return json.loads(resp.read().decode())
cache_dir=os.path.join(HERE,"audit_cache"); os.makedirs(cache_dir,exist_ok=True)
def cached(key,fn):
    p=os.path.join(cache_dir,key+".json")
    if os.path.exists(p):
        try: return json.load(open(p))
        except Exception: pass
    v=fn(); json.dump(v,open(p,"w"),ensure_ascii=False); return v
rows=[]
for i,a in enumerate(assets,1):
    aid=a["asset_id"]
    def get_tx(aid=aid):
        try:
            r=req("GET",f"/api/clips/transcript?{urllib.parse.urlencode({'asset_id':aid,'language':'it'})}",timeout=180)
            return {"ok":bool(r.get("ok")),"language":r.get("language"),"source_type":r.get("source_type"),"cues":len(r.get("cues") or []),"text_len":len(r.get("text") or ""),"error":r.get("error")}
        except Exception as e: return {"ok":False,"error":f"{type(e).__name__}: {e}"}
    def get_ann(aid=aid,q=a["query"]):
        try:
            r=req("POST","/api/media/search",{"query":q,"mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":10},timeout=120)
            items=r.get("items") or r.get("results") or r.get("hits") or []
            ids=[it.get("id") or it.get("asset_id") for it in items]
            rank=ids.index(aid)+1 if aid in ids else 0
            return {"hit":rank>0,"rank":rank,"top":[x for x in ids[:3]]}
        except Exception as e: return {"hit":False,"rank":0,"error":f"{type(e).__name__}: {e}"}
    tx=cached(aid+"_tx",get_tx); ann=cached(aid+"_ann",get_ann)
    row={**a,"tx_ok":bool(tx.get("ok") and tx.get("text_len",0)>0),"tx_language":tx.get("language"),"tx_source":tx.get("source_type"),"tx_cues":tx.get("cues"),"tx_error":tx.get("error"),"ann_hit":bool(ann.get("hit")),"ann_rank":ann.get("rank")}
    rows.append(row)
    if i%10==0 or not(row["tx_ok"] and row["ann_hit"]): print(i,aid,"tx",row["tx_ok"],tx.get("language"),"ann",row["ann_hit"],ann.get("rank"),flush=True)
json.dump(rows,open(os.path.join(HERE,"audit.json"),"w"),indent=1,ensure_ascii=False)
with open(os.path.join(HERE,"audit.csv"),"w",newline="") as f:
    w=csv.writer(f); w.writerow(["asset_id","vid","tx_ok","tx_language","tx_source","tx_cues","ann_hit","ann_rank","query_from_output","query"])
    for r in rows: w.writerow([r["asset_id"],r["vid"],r["tx_ok"],r["tx_language"],r["tx_source"],r["tx_cues"],r["ann_hit"],r["ann_rank"],r["query_from_output"],r["query"]])
miss_tx=[r["asset_id"] for r in rows if not r["tx_ok"]]; miss_ann=[r["asset_id"] for r in rows if not r["ann_hit"]]
print(f"TOTAL {len(rows)} tx_ok {len(rows)-len(miss_tx)} ann_hit {len(rows)-len(miss_ann)}")
print("MISS_TX",miss_tx); print("MISS_ANN",miss_ann)
