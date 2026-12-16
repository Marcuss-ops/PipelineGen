#!/usr/bin/env python3
import json, sys, pathlib
HERE=pathlib.Path(__file__).resolve().parent
def show(group, vid, ranges):
    d=json.load(open(HERE/"transcripts"/group/f"{vid}.json"))
    cues=d["cues"]
    print(f"=== {group}/{vid} cues={len(cues)}")
    for rng in ranges:
        a,b=[float(x) for x in rng.split("-")]
        print(f"-- {rng}")
        for i,c in enumerate(cues):
            s=(c.get("start_ms") or 0)/1000.0; e=(c.get("end_ms") or s)/1000.0
            if e>=a and s<=b:
                print(f"{i:4d} {s:7.2f}-{e:7.2f} {c.get('text','').strip()}")
if __name__=="__main__":
    group,vid=sys.argv[1],sys.argv[2]
    show(group,vid,sys.argv[3:])
