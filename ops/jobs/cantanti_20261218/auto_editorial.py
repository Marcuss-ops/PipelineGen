#!/usr/bin/env python3
"""Genera editoriali JSON automatici per gli artisti del batch cantanti.

Uso: python3 auto_editorial.py [slug ...]
Per ogni artista con sources.json + trascritti scrive editorial/<slug>-<vid>.json
finestre ancorate alle cue del trascritto, entro max_clip=14s, con copertura
conforme alle soglie di ops/tools/clips_payload_builder.audit_coverage.
"""
import html, json, pathlib, re, sys, unicodedata

HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
from clips_payload_builder import coverage_thresholds  # noqa: E402

PREFIX = "20261218-clips-"
MAX_CLIP = 14
MIN_S = 4

STOP = set("""a ad al alla alle allo anche avere aveva avevano che chi ci con come cosa da dal dalla dalle dallo dei del della delle dello di dove essere era erano gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello no noi non o od ogni per perche piu quale quali quando quello questa questo se sei si sia siamo siete sono su sul sulla sulle suo sua loro tra fra tu un una uno vi voi e ed ai pero quindi allora ecco direi dice detto fatto fare fa stato stata stati state viene vengono cioe beh sono tutto tutti tutte sempre ancora dopo prima senza essere nella negli delle sulla quello quella questo questa mio mia miei tuo tua suoi sue lui lei noi voi loro""".split())

SALIENT = {
 "intervista": 2.5, "verita": 2.5, "mai": 1.2, "sempre": 1.0, "vita": 1.5,
 "musica": 1.5, "canzone": 1.5, "palco": 1.8, "concerto": 1.8, "stadio": 2.0,
 "stadi": 2.0, "tour": 1.5, "successo": 1.8, "pubblico": 1.5, "famiglia": 1.8,
 "amore": 1.5, "paura": 2.0, "errori": 1.8, "segreti": 2.0, "soldi": 1.8,
 "primo": 1.2, "ultimo": 1.2, "importante": 1.2, "difficile": 1.5, "facile": 1.0,
 "sanremo": 2.0, "festival": 1.5, "album": 1.5, "disco": 1.3, "canzoni": 1.4,
 "figli": 1.5, "madre": 1.5, "padre": 1.5, "giovani": 1.2, "giovane": 1.2,
 "carriera": 1.6, "inizio": 1.2, "fine": 1.0, "momento": 1.0, "persona": 0.6,
 "cantare": 1.4, "voce": 1.2, "scrivere": 1.4, "testo": 1.2, "chitarra": 1.2,
 "rabbia": 1.8, "paura": 2.0, "vergogna": 1.6, "orgoglio": 1.5, "colpa": 1.5,
 "veramente": 0.8, "niente": 0.6, "nessuno": 1.0, "tutto": 0.4, "problema": 1.3,
 "latte": 0.3, "male": 0.8, "bene": 0.5, "perche": 0.4, "quando": 0.2,
}
IMPACT = ("?", "!", "non e", "non è", "mai", "verita", "verità", "paura", "segreti", "soldi", "amore")

def norm(s):
    s = unicodedata.normalize("NFKD", (s or "").lower())
    return "".join(c for c in s if not unicodedata.combining(c))

def mmss(sec):
    t = int(round(sec)); return f"{t//60:02d}:{t%60:02d}"

def clean(text):
    t = html.unescape(text or "")
    t = re.sub(r"<[^>]+>", " ", t)
    return re.sub(r"\s+", " ", t).strip()

def keywords(text, extra, n=12):
    out = []
    for w in re.findall(r"[A-Za-zÀ-ÿ0-9]{4,}", text):
        lw = norm(w)
        if lw in STOP or lw.isdigit() or lw in [norm(x) for x in out]:
            continue
        out.append(w.lower())
        if len(out) >= n: break
    return out + [x.lower() for x in extra]

def score_window(text, artist_tokens, *, hook=False):
    low = norm(text)
    words = re.findall(r"[a-z0-9]+", low)
    if len(words) < 4: return -10.0
    s = 0.0
    for kw, w in SALIENT.items():
        if kw in low: s += w
    for tok in artist_tokens:
        if tok and tok in low: s += 1.5
    for k in IMPACT:
        if k in low: s += 0.8
    if text.rstrip().endswith(("?", "!")): s += 1.2
    if text.rstrip().endswith("."): s += 0.4
    if hook and len(words) <= 22: s += 1.0
    # densita: penalizza testi troppo lunghi per pochi secondi
    return s

def build_video(slug, artist, folder, src, vid, cues):
    duration = max(c["end_ms"] for c in cues) / 1000.0
    thr = coverage_thresholds(duration)
    min_clips = thr["min_clips"]
    min_hooks = thr["min_hooks"]
    min_micro = thr["min_micro"]
    artist_tokens = [norm(t) for t in re.findall(r"[A-Za-zÀ-ÿ]{4,}", artist) if norm(t) not in STOP]
    extra_topics = src.get("editorial_topics") or [artist]
    n = len(cues)
    # candidate windows
    cands = []
    for i in range(n):
        for j in range(i, min(n, i + 10)):
            s_ms, e_ms = cues[i]["start_ms"], cues[j]["end_ms"]
            dur = (e_ms - s_ms) / 1000.0
            if dur < MIN_S: continue
            if dur > MAX_CLIP: break
            text = clean(" ".join(c["text"] for c in cues[i:j+1]))
            if len(text) < 20: continue
            # bonus se inizia a inizio frase
            starts_clean = (i == 0) or re.search(r"[.!?]$", clean(cues[i-1]["text"]) or "")
            sc = score_window(text, artist_tokens)
            if starts_clean: sc += 0.6
            sc += min(dur, 12) * 0.08
            cands.append({"i": i, "j": j, "s": s_ms/1000.0, "e": e_ms/1000.0,
                          "text": text, "score": sc})
    if not cands:
        return None, f"no candidates (dur={duration:.1f}s cues={n})"

    def overlap(a, b, tol=0.0):
        return a["s"] < b["e"] - tol and b["s"] < a["e"] - tol

    def pick(cands_list, count, chosen, min_gap_bucket=False):
        picked = []
        ordered = sorted(cands_list, key=lambda c: -c["score"])
        # copri i bucket 10min se richiesto
        if min_gap_bucket and thr["min_buckets"]:
            buckets = {}
            for c in ordered:
                b = int(c["s"] // 600)
                buckets.setdefault(b, c)
            for b in sorted(buckets):
                c = buckets[b]
                if len(picked) >= count: break
                if any(overlap(c, x, 0) for x in chosen + picked): continue
                picked.append(c)
        for c in ordered:
            if len(picked) >= count: break
            if any(overlap(c, x, 0) for x in chosen + picked): continue
            if any(x["text"] == c["text"] for x in picked): continue
            picked.append(c)
        return picked

    clips = pick(cands, min_clips + 1, [], min_gap_bucket=True)
    if len(clips) < min_clips:
        clips = pick(cands, min_clips, [], min_gap_bucket=False)
    hooks = [c for c in sorted([c for c in cands if (c["e"]-c["s"]) <= 10],
                               key=lambda c: -(c["score"] + (1.0 if c["text"].rstrip().endswith(("?","!")) else 0)))]
    chosen = list(clips)
    hooks_p = pick(hooks, min_hooks + 1, chosen)
    chosen += hooks_p
    micro_p = pick([c for c in cands if (c["e"]-c["s"]) <= 10], min_micro + 1, chosen)
    if len(clips) < min_clips or len(hooks_p) < min_hooks or len(micro_p) < min_micro:
        return None, f"selezione insufficiente: clips={len(clips)}/{min_clips} hooks={len(hooks_p)}/{min_hooks} micro={len(micro_p)}/{min_micro}"

    def make(kind, idkey, items):
        out = []
        seen_topics = set()
        for k, c in enumerate(sorted(items, key=lambda x: x["s"]), 1):
            txt = c["text"]
            first = re.split(r"(?<=[.!?])\s+", txt)[0]
            topic = (first or txt)[:110].strip()
            base_t = re.sub(r"[^a-z0-9]+", " ", norm(topic)).strip()
            if not base_t or base_t in seen_topics:
                topic = (topic + " (" + mmss(c["s"]) + ")").strip()
                base_t = re.sub(r"[^a-z0-9]+", " ", norm(topic)).strip()
            seen_topics.add(base_t)
            out.append({
                idkey: k,
                "start": mmss(c["s"]), "end": mmss(c["e"]),
                "topic": topic,
                "vector_description": " ".join(dict.fromkeys(keywords(txt, extra_topics))),
                "summary": txt[:600],
                "speakers": [],
            })
        return out

    idx = src["urls"].index(f"https://www.youtube.com/watch?v={vid}")
    ed = {
        "group": slug,
        "video_url": f"https://www.youtube.com/watch?v={vid}",
        "title": src["titles"][idx],
        "channel": src.get("channels", [""] * (idx+1))[idx] if src.get("channels") else "",
        "celebrity": artist,
        "editorial_topics": extra_topics,
        "speakers": [],
        "mentioned_people": [artist],
        "folder_id": folder,
        "subfolder_name": f"{PREFIX}{vid}",
        "max_clip": MAX_CLIP,
        "clips": make("clips", "clip_id", clips),
        "hooks": make("hooks", "hook_id", hooks_p),
        "micro": make("micro", "micro_id", micro_p),
    }
    return ed, "ok"

def main():
    only = set(sys.argv[1:])
    folders = json.loads((HERE / "folders.json").read_text())
    slugs = sorted(p.name for p in HERE.iterdir() if p.is_dir() and (p / "sources.json").exists())
    if only: slugs = [s for s in slugs if s in only]
    summary = []
    for slug in slugs:
        jd = HERE / slug
        src_doc = json.loads((jd / "sources.json").read_text())
        src = src_doc[slug]
        artist = folders[slug]["artist"]
        folder = folders[slug]["folder_id"]
        ed_dir = jd / "editorial"; ed_dir.mkdir(exist_ok=True)
        for url in src["urls"]:
            vid = url.split("v=")[-1].split("&")[0]
            ed_path = ed_dir / f"{slug}-{vid}.json"
            if ed_path.exists():
                summary.append(f"SKIP {slug}/{vid}"); continue
            tpath = jd / "transcripts" / slug / f"{vid}.json"
            if not tpath.exists():
                summary.append(f"NOTRANS {slug}/{vid}"); continue
            tdoc = json.loads(tpath.read_text())
            cues = [c for c in (tdoc.get("cues") or []) if c.get("end_ms", 0) > c.get("start_ms", 0)]
            if not cues:
                summary.append(f"NOCUES {slug}/{vid}"); continue
            ed, msg = build_video(slug, artist, folder, src, vid, cues)
            if ed is None:
                summary.append(f"FAIL {slug}/{vid}: {msg}"); continue
            ed_path.write_text(json.dumps(ed, ensure_ascii=False, indent=1) + "\n")
            summary.append(f"OK {slug}/{vid} clips={len(ed['clips'])} hooks={len(ed['hooks'])} micro={len(ed['micro'])}")
    (HERE / "editorial-summary.log").write_text("\n".join(summary) + "\n")
    for line in summary:
        print(line, flush=True)
    print("totale", len(summary), "FAIL", sum(1 for l in summary if l.startswith(("FAIL", "NOCUES", "NOTRANS"))))

if __name__ == "__main__":
    main()
