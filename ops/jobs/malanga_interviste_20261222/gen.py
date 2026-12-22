#!/usr/bin/env python3
"""Genera gli editoriali classici (clips/hooks/micro) delle interviste a Corrado Malanga.

Regole del batch:
- clip fino a 40 s (classico non-Rai), hook <= 15 s, micro <= 10 s;
- solo trascrizioni originali (it/en), mai traduzioni;
- finestre ancorate alle cue reali del trascritto e coppie start/end distinte;
- canali tematici/autorevoli selezionati il 2026-12-22, nessun gossip/clickbait.
"""
import html
import json
import os
import pathlib
import re
from collections import Counter

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv"
SUBFOLDER_PREFIX = "20261222-malanga-clips-"
MAX_CLIP = 40

STOP = set("""
a ad al alla alle allo anche avere aveva avevano che chi ci con come cosa
da dal dalla dalle dallo dei del della delle dello di dove essere era erano
gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello
no noi non o od ogni per perche piu quale quali quando quello questa questo
se sei si sia siamo siete sono su sul sulla sulle suo sua loro tra fra tu un una
uno vi voi e ed ai al alle allo ma pero quindi allora ecco direi dice detto
fatto fare fa essere stato stata stati state viene vengono hanno cioe beh
quindi perche perche' dell' della' nell' all' sull'
""".split())

PEOPLE = [
    "Corrado Malanga", "Emanuela Fancelli", "Antonietta Gatti",
    "Eugenio Miccoli", "Red Ronnie", "Nicole Ciccolo",
    "Ottavio Bosco", "Michele Guandalini", "Massimo Mazzucco",
]

SALIENT = {
    "malanga": 3.0, "corrado": 2.0, "coscienza": 3.0, "anima": 2.5,
    "anime": 2.0, "spirito": 2.0, "spirituale": 2.0, "ipnosi": 3.0,
    "regressiva": 2.5, "tct": 2.5, "triade": 2.5, "color test": 2.5,
    "alieni": 2.5, "alieno": 2.0, "ufo": 2.0, "abduction": 2.5,
    "rapimento": 2.0, "piramidi": 2.5, "piramide": 2.0, "egitto": 2.0,
    "dio": 2.0, "religione": 2.0, "bibbia": 2.0, "gesu": 2.0,
    "matrice": 2.5, "dualismo": 2.5, "sogni": 2.0, "sogno": 1.5,
    "morte": 2.0, "vita": 1.5, "eterni": 2.0, "immortali": 2.0,
    "intelligenza artificiale": 3.0, "disclosure": 2.0, "governi": 1.5,
    "verita": 2.0, "verità": 2.0, "scienza": 2.0, "ricerca": 1.5,
    "corpo": 1.5, "mente": 1.5, "essere": 1.0, "amore": 1.5,
}
FALLBACK_KEYWORDS = {"intervista", "interview", "professore", "dottore",
                     "conferenza", "podcast", "domande", "risposte",
                     "fenomeni", "paranormale", "consapevolezza"}

IMPACT_EXTRA = ("?", "!", "non si può", "non si puo", "non sanno",
                "la verità", "la verita", "svolta", "clamorosa",
                "incredibile", "davvero", "mai")


def mmss(sec):
    total = int(round(sec))
    return f"{total // 60:02d}:{total % 60:02d}"


def clean_text(text):
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = text.replace("&gt;", " ").replace("&lt;", " ")
    text = text.replace(">>", " ").replace("»", " ")
    text = re.sub(r"\[(?:musica|applausi|risate|musica di sottofondo)\]", " ", text, flags=re.I)
    text = re.sub(r"(?i)\b(\w+)(?:\s+\1\b)+", r"\1", text)
    text = re.sub(r"\s+", " ", text).strip(" -–—,;")
    return text


def split_sentences(text):
    return [s.strip() for s in re.split(r"(?<=[.!?])\s+", text) if s.strip()]


def key(s):
    return re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()


def normalize_low(text):
    return text.lower().replace("à", "a").replace("è", "e").replace("é", "e").replace("ì", "i").replace("ò", "o").replace("ù", "u")


def keywords(text, n=12):
    words = re.findall(r"[A-Za-zÀ-ÿ0-9]{3,}", text)
    counts = Counter()
    for w in words:
        lw = normalize_low(w)
        if lw in STOP or lw.isdigit():
            continue
        counts[w.lower()] += 1
    return [w for w, _ in counts.most_common(n)]


def find_people(text):
    low = text.lower()
    return [p for p in PEOPLE if p.lower() in low]


def salience(text, *, hook=False, micro=False):
    low = normalize_low(text)
    score = 0.0
    for kw, w in SALIENT.items():
        if kw in low:
            score += w
    for kw in FALLBACK_KEYWORDS:
        if kw in low:
            score += 1.0
    people = find_people(text)
    score += 2.0 * min(3, len(people))
    score += 0.4 * len(re.findall(r"\b(?:19|20)\d{2}\b", low))
    words = re.findall(r"[a-z0-9]+", low)
    if len(words) < 5:
        score -= 1.5
    if len(words) > 8:
        score += 1.0
    if hook:
        for marker in IMPACT_EXTRA:
            if marker in low:
                score += 2.5
        if "?" in text:
            score += 1.5
    if micro:
        n_sent = len(split_sentences(text))
        if 1 <= n_sent <= 5:
            score += 1.5
        if 2 <= len(words) <= 30:
            score += 0.8
    return score


def text_for_range(cues, start_s, end_s):
    parts = []
    for c in cues:
        if c["e"] <= start_s or c["s"] >= end_s:
            continue
        parts.append(c["text"])
    return clean_text(" ".join(parts))


def make_topic(text, used, start_s, fallback_prefix="Malanga"):
    candidates = []
    for s in split_sentences(text):
        s = re.sub(r"^(?:>>|»|—|-)\s*", "", s).strip()
        s = re.sub(r"^(?:e|ed|ma|però|allora|quindi|beh|mhm)\s+", "", s, flags=re.I).strip()
        if s:
            candidates.append(s)
    topic = ""
    # prefer first reasonably long complete sentence; else the most salient one
    scored = [(salience(s), len(s), s) for s in candidates]
    for _, ln, s in scored:
        if 18 <= ln <= 95:
            topic = s
            break
    if not topic and scored:
        topic = max(scored, key=lambda x: (x[0], x[1]))[2]
    if not topic:
        topic = text
    topic = topic.strip(" .,:;")
    if len(topic) > 88:
        topic = topic[:88].rsplit(" ", 1)[0].rstrip(" ,;:")
    topic = topic[0].upper() + topic[1:] if topic else f"{fallback_prefix} {mmss(start_s)}"
    base = topic
    k = 2
    while key(topic) in used:
        topic = f"{base} ({k})"
        k += 1
    used.add(key(topic))
    return topic


def make_summary(text, max_chars=280, max_sentences=2):
    sentences = split_sentences(text)
    if not sentences:
        return text[:max_chars]
    out = []
    total = 0
    for s in sentences[:max_sentences]:
        add = len(s) + (1 if out else 0)
        if out and total + add > max_chars:
            break
        out.append(s)
        total += add
    summary = " ".join(out).strip()
    if len(summary) > max_chars:
        summary = summary[:max_chars].rsplit(" ", 1)[0] + "…"
    elif len(" ".join(sentences)) > len(summary):
        summary = summary.rstrip(" .") + "…"
    return summary


def make_vec(text, extra):
    people = find_people(text)
    kws = keywords(text, 12)
    parts = []
    seen = set()
    for w in kws + [p.lower() for p in people] + list(extra):
        k = normalize_low(w).strip()
        if not k or k in STOP or k in seen:
            continue
        seen.add(k)
        parts.append(w)
    return " ".join(parts)


def candidate_pairs(cues, dur_i, min_len, max_len):
    """Yield cue-aligned integer (start, end, text) windows."""
    starts = sorted({int(round(c["s"])) for c in cues if 0 <= c["s"] < dur_i})
    ends = sorted({int(round(c["e"])) for c in cues if 0 < c["e"] <= dur_i})
    seen = set()
    for s in starts:
        for e in ends:
            if e <= s:
                continue
            d = e - s
            if d < min_len:
                continue
            if d > max_len:
                break
            if (s, e) in seen:
                continue
            seen.add((s, e))
            txt = text_for_range(cues, s, e)
            if len(txt) < 12:
                continue
            yield s, e, txt


def pick_clip_windows(cues, n_clips, dur_i):
    pairs = list(candidate_pairs(cues, dur_i, 8, MAX_CLIP))
    if not pairs:
        pairs = list(candidate_pairs(cues, dur_i, 4, MAX_CLIP))
    chosen = []
    last_end = 0
    for i in range(n_clips):
        slot_start = dur_i * i / n_clips
        slot_end = dur_i * (i + 1) / n_clips
        pool = [p for p in pairs
                if slot_start - 2 <= p[0] < slot_end
                and p[0] >= last_end
                and all(not (min(p[1], c[1]) - max(p[0], c[0]) > 2) for c in chosen)]
        if not pool:
            pool = [p for p in pairs
                    if p[0] >= last_end
                    and all(not (min(p[1], c[1]) - max(p[0], c[0]) > 2) for c in chosen)]
        if not pool:
            pool = [p for p in pairs if p not in chosen]
        if not pool:
            continue
        # prefer salient, target 11-14 s, start inside slot
        def score(p):
            s, e, txt = p
            mid = (s + e) / 2
            in_slot = 1.0 if slot_start <= mid <= slot_end else -2.0
            return salience(txt) + in_slot + 0.15 * min(14, e - s)
        best = max(pool, key=score)
        chosen.append(best)
        last_end = best[1] + 1  # slight separation between clip windows
    chosen.sort(key=lambda x: x[0])
    # if fewer than n_clips, add best remaining distinct non-overlapping
    if len(chosen) < n_clips:
        for p in sorted(pairs, key=lambda p: -salience(p[2])):
            if p in chosen:
                continue
            if all(not (min(p[1], c[1]) - max(p[0], c[0]) > 2) for c in chosen):
                chosen.append(p)
            if len(chosen) >= n_clips:
                break
    return sorted(chosen, key=lambda x: x[0])[:n_clips]


def pick_short(cues, dur_i, used_pairs, min_len, max_len, target, *, hook=False, micro=False, avoid=()):
    pool = list(candidate_pairs(cues, dur_i, min_len, max_len))
    def score(p):
        s, e, txt = p
        sc = salience(txt, hook=hook, micro=micro)
        sc -= 0.4 * abs((e - s) - target)
        # avoid heavy overlap with already selected same-kind segments
        for a in avoid:
            ov = min(e, a[1]) - max(s, a[0])
            if ov > 2:
                sc -= 2.0
        return sc
    pool = [p for p in pool
            if (p[0], p[1]) not in used_pairs
            and all(min(p[1], a[1]) - max(p[0], a[0]) <= 2 for a in avoid)]
    if not pool:
        return None
    best = max(pool, key=score)
    return best


def main():
    sources = json.loads((HERE / "sources.json").read_text())["malanga"]
    urls = sources["urls"]
    titles = sources["titles"]
    channels = sources.get("channels") or [""] * len(urls)
    durations = sources.get("durations") or [0] * len(urls)
    labels = sources.get("requested_for") or [""] * len(urls)

    review_path = HERE / "speaker-review-map.json"
    review_map = json.loads(review_path.read_text()).get("videos") or {} if review_path.exists() else {}

    def reviewed_speakers(vid, start, end):
        entry = review_map.get(vid) or {}
        for seg in entry.get("segments") or []:
            if seg.get("start") == start and seg.get("end") == end:
                speakers = seg.get("speakers")
                if isinstance(speakers, list) and all(isinstance(x, str) for x in speakers):
                    return list(speakers)
        return []

    tags = {}
    for url, title, label, channel in zip(urls, titles, labels, channels):
        vid = url.split("v=")[-1].split("&")[0]
        subject = label.split(" / ")[0] if label else "Malanga"
        info = (review_map.get(vid) or {}).get("topics") or {}
        topic = info.get("editorial_topic") or (label.split(" / ", 1)[1] if " / " in label else "")
        tags[vid] = (subject, topic or title)

    only = os.environ.get("ONLY", "").strip()
    for url, title, channel, duration_src, label in zip(urls, titles, channels, durations, labels):
        vid = url.split("v=")[-1].split("&")[0]
        if only and vid != only:
            continue
        tpath = HERE / "transcripts" / "malanga" / f"{vid}.json"
        if not tpath.exists():
            print("SKIP", vid, "no transcript")
            continue
        doc = json.loads(tpath.read_text())
        cues = []
        for c in doc.get("cues") or []:
            txt = clean_text(c.get("text") or "")
            if not txt:
                continue
            s = (c.get("start_ms") or 0) / 1000.0
            e = (c.get("end_ms") or c.get("start_ms") or s * 1000) / 1000.0
            if e < s:
                e = s
            cues.append({"s": s, "e": e, "text": txt})
        if not cues:
            print("SKIP", vid, "empty transcript")
            continue
        duration = float(duration_src) if duration_src else cues[-1]["e"]
        dur_i = int(round(duration))
        minutes = duration / 60.0
        if minutes <= 6:
            n_clips, n_hooks, n_micro = 6, 2, 2
        elif minutes <= 20:
            n_clips, n_hooks, n_micro = 10, 3, 3
        elif minutes <= 60:
            n_clips, n_hooks, n_micro = 20, 4, 4
        else:
            n_clips, n_hooks, n_micro = 30, 5, 5

        subject, editorial_topic = tags[vid]
        extra = [subject, editorial_topic, "Corrado Malanga", "coscienza", "ipnosi"]
        extra = [x for x in extra if x]

        windows = pick_clip_windows(cues, n_clips, dur_i)
        used_pairs = {(w[0], w[1]) for w in windows}
        used_topics = set()

        clips = []
        for i, (s, e, text) in enumerate(windows, 1):
            topic = make_topic(text, used_topics, s)
            clips.append({
                "clip_id": i,
                "start": mmss(s),
                "end": mmss(e),
                "topic": topic,
                "vector_description": make_vec(text, extra),
                "summary": make_summary(text, 270, 2),
                "speakers": reviewed_speakers(vid, mmss(s), mmss(e)),
            })

        hooks = []
        hook_ranges = []
        for i in range(n_hooks):
            got = pick_short(cues, dur_i, used_pairs, 5, 15, 10,
                             hook=True, avoid=list(used_pairs) + hook_ranges)
            if not got:
                break
            s, e, htext = got
            used_pairs.add((s, e))
            hook_ranges.append((s, e))
            hooks.append({
                "hook_id": i + 1,
                "start": mmss(s),
                "end": mmss(e),
                "topic": make_topic(htext, used_topics, s),
                "vector_description": make_vec(htext, extra + ["hook"]),
                "summary": make_summary(htext, 240, 2),
                "speakers": reviewed_speakers(vid, mmss(s), mmss(e)),
            })

        micro = []
        micro_ranges = []
        for i in range(n_micro):
            got = pick_short(cues, dur_i, used_pairs, 4, 10, 7,
                             micro=True, avoid=list(used_pairs) + hook_ranges + micro_ranges)
            if not got:
                break
            s, e, mtext = got
            used_pairs.add((s, e))
            micro_ranges.append((s, e))
            micro.append({
                "micro_id": i + 1,
                "start": mmss(s),
                "end": mmss(e),
                "topic": make_topic(mtext, used_topics, s),
                "vector_description": make_vec(mtext, extra + ["micro"]),
                "summary": make_summary(mtext, 220, 5),
                "speakers": reviewed_speakers(vid, mmss(s), mmss(e)),
            })

        all_text = " ".join(c["text"] for c in cues)
        mentioned = find_people(all_text)
        for extra_person in ("Corrado Malanga", "Eugenio Miccoli"):
            if extra_person not in mentioned:
                mentioned.append(extra_person)
        ed = {
            "group": "malanga",
            "video_url": url,
            "title": title,
            "channel": channel,
            "celebrity": subject,
            "editorial_topics": [editorial_topic] if editorial_topic else [],
            "speakers": [],
            "mentioned_people": mentioned[:16],
            "folder_id": FOLDER,
            "subfolder_name": f"{SUBFOLDER_PREFIX}{vid}",
            "max_clip": MAX_CLIP,
            "clips": clips,
            "hooks": hooks,
            "micro": micro,
        }
        (HERE / "editorial" / f"malanga-{vid}.json").write_text(
            json.dumps(ed, indent=1, ensure_ascii=False) + "\n"
        )
        print(f"wrote {vid}: {len(clips)} clips {len(hooks)} hooks {len(micro)} micro ({mmss(duration)})")
        for c in clips:
            print(f"   C{c['clip_id']} {c['start']}-{c['end']} [{c['topic'][:70]}]")
        for h in hooks:
            print(f"   H{h['hook_id']} {h['start']}-{h['end']} [{h['topic'][:70]}]")
        for m in micro:
            print(f"   M{m['micro_id']} {m['start']}-{m['end']} [{m['topic'][:70]}]")


if __name__ == "__main__":
    main()
