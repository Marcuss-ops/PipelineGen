import json, os, sys, urllib.request, pathlib
base=os.environ.get("VELOX_BASE_URL","http://127.0.0.1:8000")
tok=os.environ["VELOX_ADMIN_TOKEN"]
jd=pathlib.Path(sys.argv[1])
jobs=json.loads((jd/'jobs.json').read_text())
for k,jid in jobs.items():
    req=urllib.request.Request(f"{base}/api/jobs/{jid}", headers={"X-Velox-Admin-Token":tok})
    j=json.load(urllib.request.urlopen(req)).get("job",{})
    print(k, jid, j.get("status"), j.get("progress"), str(j.get("error",""))[:120])
