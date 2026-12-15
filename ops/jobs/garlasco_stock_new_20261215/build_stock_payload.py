#!/usr/bin/env python3
import json, pathlib, re, sys
base = pathlib.Path(__file__).parent
src = json.loads((base/"sources.json").read_text())
g = src["garlasco"]
urls = g["urls"]; titles = g.get("titles") or []
assert len(urls)==22, len(urls)
assert len(set(urls))==22, "duplicate urls"
# durations from /tmp/garlasco-search.txt : id | channel | seconds | title
dur={}
p=pathlib.Path("/tmp/garlasco-search.txt")
if p.exists():
    for line in p.read_text(errors="ignore").splitlines():
        parts=[x.strip() for x in line.split("|")]
        if len(parts)>=3 and re.fullmatch(r"[A-Za-z0-9_-]{11}", parts[0] or ""):
            try: d=float(parts[2])
            except: continue
            if d>0: dur[parts[0]]=d
id_of=lambda u: u.split("v=")[-1].split("&")[0]
source_durations={u:dur[id_of(u)] for u in urls if id_of(u) in dur}
source_titles={}
for u,t in zip(urls,titles):
    if t: source_titles[u]=t
print(f"urls={len(urls)} durations_known={len(source_durations)} titles={len(source_titles)}")
if source_durations:
    mn=min(source_durations.values()); print(f"min_duration={mn}")
    if mn<30:
        print("BELOW30:", [i for i,v in source_durations.items() if dur[id_of(i)]<30]); sys.exit(2)
payload={
 "direct_urls": urls,
 "target_total_duration_seconds": 660,
 "target_duration_per_source_seconds": 30,
 "clips_per_source": 6,
 "clip_duration_seconds": 5,
 "download_mode": "sections_only",
 "drive_folder_id": "1v59bXWC3A-4UJ-33lVCQwpNfXDKLVySt",
 "folder_name": "",
 "subfolder": "",
 "async": True,
 "persist": True,
}
if source_durations: payload["source_durations"]=source_durations
if source_titles: payload["source_titles"]=source_titles
(base/"stock-pipeline.payload.json").write_text(json.dumps(payload,ensure_ascii=False,indent=2))
(base/"stock-preflight.payload.json").write_text(json.dumps({"direct_urls":urls},indent=2))
print("payload_written", base/"stock-pipeline.payload.json")
print("check 22*30=660, 6*5=30 OK")
