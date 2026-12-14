#!/usr/bin/env python3
"""Legge le trascrizioni del batch: cerca frasi e mostra finestre.

Uso:
  python3 tx.py grep <gruppo> <video_id> <regex> [max]
  python3 tx.py range <gruppo> <video_id> <mm:ss> <mm:ss>
  python3 tx.py info <gruppo>
"""
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
TX = os.path.join(HERE, "transcripts")


def mmss(ms):
    s = int(ms // 1000)
    h, s = divmod(s, 3600)
    m, s = divmod(s, 60)
    return f"{h}:{m:02d}:{s:02d}" if h else f"{m:02d}:{s:02d}"


def sec(ts):
    p = [int(x) for x in ts.split(":")]
    return p[0] * 60 + p[1] if len(p) == 2 else p[0] * 3600 + p[1] * 60 + p[2]


def load(group, vid):
    return json.load(open(os.path.join(TX, group, f"{vid}.json")))


def rows(d):
    out = []
    for c in d["cues"]:
        s = (c.get("start_ms") or 0) / 1000.0
        e = (c.get("end_ms") or c.get("start_ms") or 0) / 1000.0
        out.append((s, e, (c.get("text") or "").strip()))
    return out


def cmd_info(group):
    for f in sorted(os.listdir(os.path.join(TX, group))):
        d = load(group, f[:-5])
        r = rows(d)
        print(f"{f[:-5]} | lingua {d.get('language')} | cue {len(r)} | fine {mmss(r[-1][1] * 1000)}")


def cmd_grep(group, vid, pattern, maxn=40):
    d = load(group, vid)
    rx = re.compile(pattern, re.I)
    n = 0
    for s, e, t in rows(d):
        if rx.search(t):
            print(f"{mmss(s * 1000)}-{mmss(e * 1000)} {t}")
            n += 1
            if n >= int(maxn):
                break


def cmd_range(group, vid, a, b):
    d = load(group, vid)
    lo, hi = sec(a), sec(b)
    for s, e, t in rows(d):
        if e >= lo and s <= hi:
            print(f"{mmss(s * 1000)}-{mmss(e * 1000)} {t}")


if __name__ == "__main__":
    c = sys.argv[1]
    if c == "info":
        cmd_info(sys.argv[2])
    elif c == "grep":
        cmd_grep(*sys.argv[2:])
    elif c == "range":
        cmd_range(*sys.argv[2:6])
