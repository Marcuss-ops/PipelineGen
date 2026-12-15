import json,os,sys,time,urllib.request
BASE=os.environ.get("VELOX_BASE_URL","http://127.0.0.1:8000"); TOKEN=os.environ["VELOX_ADMIN_TOKEN"]
def get(jid):
    req=urllib.request.Request(f"{BASE}/api/jobs/{jid}/full",headers={"X-Velox-Admin-Token":TOKEN})
    with urllib.request.urlopen(req,timeout=120) as r: return json.loads(r.read().decode())
jobs=json.load(open(os.path.join(os.path.dirname(__file__),"jobs.json"))) if os.path.exists(os.path.join(os.path.dirname(__file__),"jobs.json")) else {}
for name,jid in jobs.items():
    t0=time.time()
    while True:
        try: d=get(jid)
        except Exception as e: print(name,"ERR",e,flush=True); time.sleep(20); continue
        st=d.get("status") or d.get("state"); pr=d.get("progress")
        dl=d.get("delivery") or {}
        print(f"{name} {st} prog={pr} term={dl.get('terminal')} drive={dl.get('drive')} idx={dl.get('indexed')} err={d.get('error') or ''}",flush=True)
        if st in ("SUCCEEDED","FAILED","CANCELLED") or dl.get("terminal"): break
        if time.time()-t0>2700: print(name,"TIMEOUT poll"); break
        time.sleep(20)
