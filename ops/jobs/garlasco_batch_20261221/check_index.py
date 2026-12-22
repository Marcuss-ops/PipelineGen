import json, subprocess, os, sys
q = json.dumps({"query":"garlasco interrogatorio","mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":100})
p = subprocess.run(["curl","-sS","-X","POST",os.environ.get("VELOX_BASE_URL","http://127.0.0.1:8000")+"/api/media/search",
  "-H","X-Velox-Admin-Token: "+os.environ["VELOX_ADMIN_TOKEN"],"-H","Content-Type: application/json","--data-binary",q],
  capture_output=True, text=True, timeout=60)
try:
    d = json.loads(p.stdout)
except Exception:
    print("RAW:", p.stdout[:300]); sys.exit(1)
items = d.get("results") or d.get("items") or []
print("risultati ricerca media:", len(items))
batch = [i for i in items if "20261221" in json.dumps(i.get("path",""))+json.dumps(i.get("drive_path",""))+json.dumps(i.get("title",""))]
print("del batch 20261221:", len(batch))
for i in batch[:6]:
    print("  -", (i.get("title") or "")[:60], "|", (i.get("path") or i.get("drive_path") or "")[:60])
