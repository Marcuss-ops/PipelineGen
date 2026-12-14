#!/usr/bin/env python3
import socket, json, os, sys, time, subprocess
SOCK="/run/velox-whisper/whisper.sock"
BASE="/tmp/malanga_asr"
def call_daemon(path, lang="it", timeout=290):
    s=socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.settimeout(timeout)
    s.connect(SOCK)
    req=json.dumps({"op":"transcribe","path":path,"language":lang}).encode()+b"\n"
    s.sendall(req)
    data=b""
    f=s.makefile("rb")
    line=f.readline()
    s.close()
    return json.loads(line.decode())
def ensure_chunks(vid):
    cdir=os.path.join(BASE,"chunks",vid)
    os.makedirs(cdir,exist_ok=True)
    existing=sorted([f for f in os.listdir(cdir) if f.endswith(".wav")])
    if existing and len(existing)>=10:
        return cdir, existing
    src=os.path.join(BASE,f"{vid}.webm")
    # segment 240s wav 16k mono
    subprocess.run(["ffmpeg","-y","-v","error","-i",src,"-ar","16000","-ac","1","-f","segment","-segment_time","240","-reset_timestamps","1",os.path.join(cdir,"chunk_%03d.wav")],check=True)
    existing=sorted([f for f in os.listdir(cdir) if f.endswith(".wav")])
    return cdir, existing
def process(vid, limit=None):
    cdir, files = ensure_chunks(vid)
    print(f"{vid}: {len(files)} chunks", flush=True)
    done=0; missing=[]
    todo = files[:limit] if limit else files
    for fn in todo:
        outfn=os.path.join(cdir, fn.replace(".wav",".json"))
        if os.path.exists(outfn):
            try:
                d=json.load(open(outfn))
                if d.get("cues"):
                    print(f"skip {fn} cues={len(d['cues'])}", flush=True); done+=1; continue
            except Exception: pass
        path=os.path.join(cdir,fn)
        t0=time.time()
        try:
            r=call_daemon(path)
        except Exception as e:
            print(f"ERR {fn} {e}", flush=True); missing.append(fn); continue
        el=time.time()-t0
        if r.get("error"):
            print(f"ERR {fn} {r['error']} elapsed={el:.1f}s", flush=True); missing.append(fn); continue
        cues=r.get("cues") or []
        if not cues:
            print(f"EMPTY {fn} elapsed={el:.1f}s", flush=True); missing.append(fn); continue
        json.dump(r, open(outfn,"w"), ensure_ascii=False)
        idx=int(fn.split("_")[1].split(".")[0])
        # store offset separately in meta file
        print(f"ok {fn} cues={len(cues)} elapsed={el:.1f}s lang={r.get('language')}", flush=True)
        done+=1
    print(f"{vid} done={done}/{len(todo)} missing={missing}", flush=True)
    return missing
def merge(vid, outpath):
    cdir, files = ensure_chunks(vid)
    allcues=[]; texts=[]; missing=[]
    for i,fn in enumerate(files):
        jf=os.path.join(cdir, fn.replace(".wav",".json"))
        if not os.path.exists(jf):
            missing.append(fn); continue
        d=json.load(open(jf))
        offset=i*240000
        for c in d.get("cues") or []:
            allcues.append({"start_ms":int(c["start_ms"])+offset,"end_ms":int(c["end_ms"])+offset,"text":c["text"].strip()})
        if d.get("text"): texts.append(d["text"].strip())
    if missing:
        print(f"MERGE FAIL {vid} missing {missing}", flush=True); return False
    allcues.sort(key=lambda x:x["start_ms"])
    merged={"ok":True,"language":"it","text":" ".join(texts),"cues":allcues,"source_type":"whisper-large-v3-turbo-daemon-chunk240"}
    os.makedirs(os.path.dirname(outpath),exist_ok=True)
    json.dump(merged, open(outpath,"w"), ensure_ascii=False)
    print(f"merged {vid} cues={len(allcues)} last_end_ms={allcues[-1]['end_ms'] if allcues else 0} -> {outpath}", flush=True)
    return True

if __name__=="__main__":
    cmd=sys.argv[1] if len(sys.argv)>1 else "process"
    if cmd=="sample":
        # sample60 already created outside
        t0=time.time(); r=call_daemon("/tmp/malanga_asr/sample60.wav"); el=time.time()-t0
        print(f"sample elapsed={el:.1f}s error={r.get('error')} cues={len(r.get('cues') or [])} lang={r.get('language')} dur={r.get('duration_ms')}")
        for c in (r.get("cues") or [])[:3]: print(c)
    elif cmd=="process":
        vid=sys.argv[2]; limit=int(sys.argv[3]) if len(sys.argv)>3 else None
        process(vid, limit)
    elif cmd=="merge":
        vid=sys.argv[2]; out=sys.argv[3]; merge(vid,out)
