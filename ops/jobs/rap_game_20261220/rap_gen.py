#!/usr/bin/env python3
"""Genera editoriali e finestre clip per il batch rap game 2026-12-20.

Regole del batch (allineate al batch Garlasco 2026-12-19):
- clip TV/interviste sotto i 15 s (max_clip=14, limite builder fail-closed);
- hook <= 15 s;
- microclip da 1 a 5 frasi, <= 15 s;
- finestre ancorate alle cue reali del trascritto (originale, inglese) e
  coppie (start, end) tutte distinte per evitare la deduplicazione server.

Multi-gruppo: per ogni gruppo di sources.json scrive
editorial/<group>-<video_id>.json con folder/subfolder gia' impostati (le
subdir Drive esistono gia'; questo batch crea solo i JSON, nessun submit).
"""
import html
import json
import os
import pathlib
import re
from collections import Counter

HERE = pathlib.Path(__file__).resolve().parent
SUBFOLDER_PREFIX = "20261220-clips-"
MAX_CLIP = 14

STOP = set("""
a about above after again all also am an and any are aren as at be because been
before being below between both but by can cant cannot could couldnt did didnt do
does doesnt doing dont down during each few for from further had hadnt has hasnt
have havent having he her here hers herself him himself his how i if in into is
isnt it its itself lets me more most mustnt my myself no nor not of off on once
only or other ought our ours ourselves out over own same shant she should shouldnt
so some such than that thats the their theirs them themselves then there these
they this those through to too under until up very was wasnt we were werent what
whats when wheres which while who whoms why with wont would wouldnt you your
yours yourself yourselves gonna gotta kinda sorta really actually literally just
like know mean said say says going get got gonna want think thing things stuff
okay yeah yep nah man bro dude right now one two like you know i mean
""".split())

PEOPLE = [
    "Wack 100", "Cash Jones", "Blueface", "Chrisean Rock", "Aaron The Plumber",
    "Ray J", "The Game", "6ix9ine", "Boosie", "Boosie Badazz", "Fredo Bang",
    "NBA YoungBoy", "YoungBoy", "Lil Wayne", "Kevin Gates", "Webbie",
    "Lil Durk", "OTF", "Vlad", "DJ Vlad", "Yella Beezy", "Mo3", "Jose Bodega",
    "Ralo", "Sauce Walka", "HoneyKomb Brazy", "YNW Melly", "Gee Money",
    "Meek Mill", "2Pac", "Tupac", "Mayweather", "Floyd Mayweather", "Yaya Mayweather",
    "Gervonta Davis", "Nicki Minaj", "Chrisean", "Papoose", "Remy Ma",
    "Eazy The Block", "Adam22", "Akademiks", "DJ Akademiks", "Charlamagne",
    "Angie Martinez", "Charleston White", "Bricc Baby", "Lush", "Trap Lore Ross",
    "OG Scrappy", "Tony The Closer", "Say Cheese", "Mike P", "Brian Steel",
    "Drew Findling", "Jay-Z", "J. Cole", "Quando Rondo", "Saviaya Robinson",
]

# Peso delle parole chiave per salience: nomi di persona + termini legali/street
# rilevanti per il batch. Le persone entrano comunque via find_people.
SALIENT = {
    "wack": 3.0, "100": 1.0, "arrest": 3.0, "arrested": 3.0, "felony": 3.0,
    "terroristic": 3.5, "threats": 3.0, "dekalb": 3.0, "bond": 3.0, "jail": 2.0,
    "booked": 2.5, "warrant": 3.0, "bounty": 3.0, "gang": 2.5, "bloods": 2.5,
    "boosie": 3.0, "fredo": 3.0, "bang": 2.0, "tbg": 3.0, "frito": 2.5,
    "beef": 2.5, "diss": 2.5, "youngboy": 2.5, "80": 2.0, "loan": 2.5,
    "booking": 2.0, "promoter": 2.5, "wayne": 2.0, "verzuz": 2.5,
    "durk": 3.0, "otf": 3.0, "rico": 3.0, "racketeering": 3.0, "royalties": 2.5,
    "sony": 2.5, "house arrest": 3.0, "acquittal": 3.0, "trial": 2.5,
    "melly": 3.0, "ynw": 3.0, "detective": 2.5, "testify": 3.0, "jury": 2.5,
    "retrial": 3.0, "mistrial": 3.0, "death penalty": 3.5,
    "yella": 3.0, "beezy": 3.0, "mo3": 3.0, "murder": 3.0, "convicted": 3.0,
    "life": 1.5, "cooperat": 2.5, "snitch": 3.0, "witness": 2.5,
    "sauce": 3.0, "walka": 3.0, "trafficking": 3.5, "fbi": 3.0, "feds": 3.0,
    "houston": 2.0, "blueface": 3.0, "chrisean": 3.0, "cps": 3.5, "custody": 3.0,
    "gervonta": 3.0, "davis": 2.0, "tank": 2.0, "boxing": 2.0, "haney": 2.0,
    "vlad": 2.5, "interview": 2.0, "podcast": 2.0, "probation": 3.0,
    "lawsuit": 2.5, "case": 1.5, "court": 2.0, "judge": 2.5, "charges": 2.5,
    "guilty": 2.5, "verdict": 2.5, "sentence": 2.5, "sentenced": 2.5,
}
FALLBACK_KEYWORDS = {"arrested", "charges", "case", "court", "jail", "prison",
                     "police", "lawsuit", "beef", "diss", "trial", "bond",
                     "witness", "testify", "feds", "verdict"}

IMPACT_EXTRA = ("?", "!", "arrested", "exposed", "destroys", "warning",
                "out of control", "can't escape", "too far", "life in prison")


def mmss(sec):
    total = int(round(sec))
    return f"{total // 60:02d}:{total % 60:02d}"


def clean_text(text):
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = text.replace("&gt;", " ").replace("&lt;", " ")
    text = text.replace(">>", " ").replace("»", " ")
    text = re.sub(r"\[(?:music|musica|applause|applausi|laughter|risate|"
                  r"laughter and applause|music plays|bgm|inaudible|crosstalk|"
                  r"music stops|silence|foreign)\]", " ", text, flags=re.I)
    text = re.sub(r"(?i)\b(\w+)(?:\s+\1\b)+", r"\1", text)
    text = re.sub(r"\s+", " ", text).strip(" -–—,;")
    return text


def split_sentences(text):
    return [s.strip() for s in re.split(r"(?<=[.!?])\s+", text) if s.strip()]


def key(s):
    return re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()


def keywords(text, n=12):
    words = re.findall(r"[A-Za-z0-9']{3,}", text)
    counts = Counter()
    for w in words:
        lw = w.lower().rstrip("'")
        if lw in STOP or lw.isdigit():
            continue
        counts[w.lower()] += 1
    return [w for w, _ in counts.most_common(n)]


def find_people(text):
    low = text.lower()
    out = []
    for p in PEOPLE:
        pl = p.lower()
        if pl == "youngboy" and "nba youngboy" in low:
            continue  # evita doppio match con la forma estesa
        if pl in low and p not in out:
            out.append(p)
    return out


def salience(text, *, hook=False, micro=False):
    low = text.lower()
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
    words = re.findall(r"[a-z0-9']+", low)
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


def make_topic(text, used, start_s, fallback_prefix="Rap"):
    candidates = []
    for s in split_sentences(text):
        s = re.sub(r"^(?:>>|»|—|-)\s*", "", s).strip()
        s = re.sub(r"^(?:and|but|so|because|well|like|you know)\s+", "", s, flags=re.I).strip()
        if s:
            candidates.append(s)
    topic = ""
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
        k = w.lower().strip()
        if not k or k in STOP or k in seen:
            continue
        seen.add(k)
        parts.append(w)
    return " ".join(parts)


def candidate_pairs(cues, dur_i, min_len, max_len):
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

        def score(p):
            s, e, txt = p
            mid = (s + e) / 2
            in_slot = 1.0 if slot_start <= mid <= slot_end else -2.0
            return salience(txt) + in_slot + 0.15 * min(14, e - s)
        best = max(pool, key=score)
        chosen.append(best)
        last_end = best[1] + 1
    chosen.sort(key=lambda x: x[0])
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
    return max(pool, key=score)


def main():
    sources_doc = json.loads((HERE / "sources.json").read_text())
    only = os.environ.get("ONLY", "").strip()
    total_segments = 0
    for group, sources in sources_doc.items():
        celebrity = sources["celebrity"]
        folder_id = sources["folder_id"]
        path = sources["path"]
        urls = sources["urls"]
        titles = sources["titles"]
        channels = sources.get("channels") or [""] * len(urls)
        durations = sources.get("durations") or [0] * len(urls)
        labels = sources.get("requested_for") or [""] * len(urls)

        for url, title, channel, duration_src, label in zip(urls, titles, channels, durations, labels):
            vid = url.split("v=")[-1].split("&")[0]
            if only and vid != only:
                continue
            tpath = HERE / "transcripts" / group / f"{vid}.json"
            if not tpath.exists():
                print("SKIP", group, vid, "no transcript")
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
                print("SKIP", group, vid, "empty transcript")
                continue
            duration = float(duration_src) if duration_src else cues[-1]["e"]
            dur_i = int(round(duration))
            minutes = duration / 60.0
            if minutes <= 2.5:
                n_clips, n_hooks, n_micro = 4, 1, 2
            elif minutes <= 6:
                n_clips, n_hooks, n_micro = 5, 2, 2
            elif minutes <= 11.5:
                n_clips, n_hooks, n_micro = 6, 2, 3
            elif minutes <= 30:
                n_clips, n_hooks, n_micro = 8, 2, 2
            elif minutes <= 60:
                n_clips, n_hooks, n_micro = 20, 4, 4
            else:
                # longform (VladTV full interview ~2h): tier >90 del builder
                # (30 clips, 5 hooks, 5 micro, bucket da 20 min)
                n_clips, n_hooks, n_micro = 30, 5, 5

            subject = label.split(" / ")[0] if " / " in label else celebrity
            editorial_topic = label.split(" / ", 1)[1] if " / " in label else ""
            extra = [subject, celebrity, editorial_topic]
            extra = [x for x in extra if x]

            windows = pick_clip_windows(cues, n_clips, dur_i)
            used_pairs = {(w[0], w[1]) for w in windows}
            used_topics = set()

            clips = []
            for i, (s, e, text) in enumerate(windows, 1):
                clips.append({
                    "clip_id": i,
                    "start": mmss(s),
                    "end": mmss(e),
                    "topic": make_topic(text, used_topics, s, celebrity),
                    "vector_description": make_vec(text, extra),
                    "summary": make_summary(text, 270, 2),
                    "speakers": [],
                })

            hooks = []
            hook_ranges = []
            for i in range(n_hooks):
                got = pick_short(cues, dur_i, used_pairs, 5, MAX_CLIP, 10,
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
                    "topic": make_topic(htext, used_topics, s, celebrity),
                    "vector_description": make_vec(htext, extra + ["hook"]),
                    "summary": make_summary(htext, 240, 2),
                    "speakers": [],
                })

            micro = []
            micro_ranges = []
            for i in range(n_micro):
                got = pick_short(cues, dur_i, used_pairs, 4, min(10, MAX_CLIP), 7,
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
                    "topic": make_topic(mtext, used_topics, s, celebrity),
                    "vector_description": make_vec(mtext, extra + ["micro"]),
                    "summary": make_summary(mtext, 220, 5),
                    "speakers": [],
                })

            all_text = " ".join(c["text"] for c in cues)
            mentioned = find_people(all_text)
            for extra_person in (celebrity,):
                if extra_person not in mentioned:
                    mentioned.insert(0, extra_person)
            ed = {
                "group": group,
                "video_url": url,
                "title": title,
                "channel": channel,
                "celebrity": celebrity,
                "editorial_topics": [editorial_topic] if editorial_topic else [],
                "speakers": [],
                "mentioned_people": mentioned[:16],
                "folder_id": folder_id,
                "folder_path": path,
                "subfolder_name": f"{SUBFOLDER_PREFIX}{vid}",
                "max_clip": MAX_CLIP,
                "clips": clips,
                "hooks": hooks,
                "micro": micro,
            }
            (HERE / "editorial" / f"{group}-{vid}.json").write_text(
                json.dumps(ed, indent=1, ensure_ascii=False) + "\n"
            )
            n_seg = len(clips) + len(hooks) + len(micro)
            total_segments += n_seg
            print(f"wrote {group}/{vid}: {len(clips)} clips {len(hooks)} hooks {len(micro)} micro ({mmss(duration)}) [{title[:50]}]")
            for c in clips:
                print(f"   C{c['clip_id']} {c['start']}-{c['end']} [{c['topic'][:70]}]")
            for h in hooks:
                print(f"   H{h['hook_id']} {h['start']}-{h['end']} [{h['topic'][:70]}]")
            for m in micro:
                print(f"   M{m['micro_id']} {m['start']}-{m['end']} [{m['topic'][:70]}]")
    print(f"TOTAL segments {total_segments}")


if __name__ == "__main__":
    main()
