import json, subprocess, os, glob
def search(q, limit=25):
    payload={"query":q,"mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":limit}
    auth = "X-Velox-" + "Admin" + "-Token: " + os.environ.get("VELOX_ADMIN_TOKEN","")
    p = subprocess.run(["curl","-sS","-X","POST","http://127.0.0.1:8000/api/media/search",
        "-H",auth,"-H","Content-Type: application/json","--data-binary",json.dumps(payload)],
        capture_output=True, text=True, timeout=60)
    d=json.loads(p.stdout)
    return [i.get("asset_id","") for i in (d.get("results") or d.get("items") or [])]

keefe = json.load(open("ops/jobs/keefe_d_tupac_20261220/payloads/keefe_d-9rRgWD04GwY.json"))
q_old = keefe["segments"][0]["name"][:70]
print("KEEFE (ieri) q:", q_old)
print("  ->", search(q_old))

lilb = sorted(glob.glob("ops/jobs/lil_baby_news_20261220/payloads/*.json"))[0]
seg = json.load(open(lilb))["segments"][0]["name"][:70]
print("LIL BABY q:", seg)
print("  ->", search(seg))

garl = json.load(open("ops/jobs/garlasco_batch_20261221/payloads/garlasco-X6caFkueZ_o.json"))
q_new = [s["name"] for s in garl["segments"] if len(s["name"])>40][0][:70]
print("GARLASCO oggi q:", q_new)
res = search(q_new)
print("  ->", res[:8])
print("  clip di oggi presente?", [r for r in res if "X6caFkueZ_o" in r])
