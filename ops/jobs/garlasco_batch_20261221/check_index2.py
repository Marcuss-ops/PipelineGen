import json, subprocess, os
def search(payload):
    p = subprocess.run(["curl","-sS","-X","POST","http://127.0.0.1:8000/api/media/search",
        "-H","X-Velox-Admin-Token: " + os.environ["VELOX_ADMIN_TOKEN"],"Content-Type: application/json","--data-binary",json.dumps(payload)],
        capture_output=True, text=True, timeout=60)
    return json.loads(p.stdout)
# 1) item raw per vedere i campi
d = search({"query":"garlasco interrogatorio","mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":3})
items = d.get("results") or d.get("items") or []
if items: print("campi item:", sorted(items[0].keys()))
# 2) query con frase distintiva di un clip di oggi
d2 = search({"query":"il profilo Facebook di Andrea Sempio risulta iscritto","mode":"ann","limit":5})
it2 = d2.get("results") or d2.get("items") or []
print("frase distintiva -> risultati:", len(it2))
for i in it2[:3]:
    print("  -", json.dumps(i, ensure_ascii=False)[:180])
