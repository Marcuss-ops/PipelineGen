#!/usr/bin/env python3
import json, os, pathlib, time, urllib.request, urllib.error
base=pathlib.Path(__file__).parent
ack=json.loads((base/"stock-pipeline.ack.json").read_text())
job_id=ack.get("job_id") or ack.get("run_id")
api=(os.environ.get("VELOX_BASE_URL") or "http://127.0.0.1:8000").rstrip("/")
token=os.environ.get("VELOX_ADMIN_TOKEN","")
log=base/"stock-pipeline.poll.log"
def out(m):
    line=f"{time.strftime('%H:%M:%S')} {m}"
    print(line, flush=True)
    with log.open("a") as f: f.write(line+"\n")
out(f"[PROGRESS] poll start job={job_id}")
terminal={"SUCCEEDED","INDEX_PENDING","COMPLETED","FAILED","CANCELLED","DEAD_LETTER"}
deadline=time.time()+5400
last=None
while time.time()<deadline:
    try:
        req=urllib.request.Request(f"{api}/api/jobs/{job_id}/full", headers={"X-Velox-Admin-Token":token})
        with urllib.request.urlopen(req, timeout=60) as r:
            d=json.loads(r.read().decode())
    except Exception as e:
        out(f"[PROGRESS] poll_error {type(e).__name__}: {e}")
        time.sleep(30); continue
    job=d.get("job") if isinstance(d.get("job"),dict) else d
    status=str(job.get("status") or d.get("status") or "?").upper()
    prog=d.get("progress")
    if prog is None: prog=job.get("progress")
    msg=""
    try: msg=str(job.get("message") or job.get("error") or "")[:200]
    except: pass
    key=(status,str(prog))
    if key!=last or status in terminal:
        out(f"[PROGRESS] status={status} progress={prog} {msg}")
        last=key
    (base/"stock-pipeline.poll-final.json").write_text(json.dumps(d,ensure_ascii=False)[:200000])
    if status in terminal:
        out(f"[PROGRESS] terminal status={status} progress={prog}")
        break
    time.sleep(30)
else:
    out("[PROGRESS] poll timeout 90min senza terminale")
