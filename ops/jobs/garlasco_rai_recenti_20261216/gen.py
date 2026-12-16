#!/usr/bin/env python3
"""Genera gli editoriali del batch Rai recenti Garlasco 2026-12-15/16.

Finestre ancorate alle cue reali del trascritto italiano; rispettano i limiti
del builder canonico: clip <= 40s, hook/micro <= 15s, minimo 4s. Garanzia che
clip, hook e micro abbiano tutti coppie (start, end) distinte per evitare la
deduplicazione lato server.
"""
import html
import json
import os
import pathlib
import re
from collections import Counter

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp"
SUBFOLDER_PREFIX = "20261216-clips-"

STOP = set("""
a ad al alla alle allo anche avere aveva avevano che chi ci con come cosa
da dal dalla dalle dallo dei del della delle dello di dove essere era erano
gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello
no noi non o od ogni per perche più piu quale quali quando quello questa questo
se sei si sia siamo siete sono su sul sulla sulle suo sua loro tra fra tu un una
uno vi voi e ed a ai al alla alle allo ma pero quindi allora ecco direi dice
detto fatto fare fa fatto essere stato stata stati state viene vengono hanno
""".split())

PEOPLE = [
    "Chiara Poggi", "Alberto Stasi", "Andrea Sempio", "Marco Poggi",
    "Marco Muschitta", "Roberta Bruzzone", "Angela Taccia", "Giada Bocellari",
    "Antonio De Rensis", "Gian Luigi Tizzoni", "Pasquale Linarello",
    "Francesco De Stefano", "Matteo Fabbri", "Luciano Garofano", "Alberto Marino",
    "Stefano Vitelli", "Gianluigi Nuzzi", "Alessandra Viero",
    "Carmelo Abbate", "Massimo Giletti", "Giuseppe Poggi", "Le Gemelle Cappa",
    "Zona Bianca", "Quarto Grado", "Ore 14", "Storie italiane", "Tgcom24", "Rai",
]

TAGS = {
    "lU7ixPfVoAw": ("I Genetisti / Francesco De Stefano", "Francesco De Stefano"),
    "yzN_iub7JGo": ("Garlasco / verbali 2007", "Luciano Garofano"),
    "WQg_v_4tzQM": ("I Genetisti / analisi DNA", "Matteo Fabbri"),
    "D2Arcq3sZKw": ("Garlasco / Luciano Garofano", "Luciano Garofano"),
    "3sd22hENcLE": ("Garlasco / nuove audizioni", "Chiara Poggi"),
}


def mmss(sec):
    total = int(round(sec))
    return f"{total // 60:02d}:{total % 60:02d}"


def clean_text(text):
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = text.replace("&gt;", " ").replace("&lt;", " ")
    text = text.replace(">>", " ").replace("»", " ")
    text = re.sub(r"\[(?:musica|applausi|risate)\]", " ", text, flags=re.I)
    text = re.sub(r"(?i)\b(\w+)(?:\s+\1\b)+", r"\1", text)
    text = re.sub(r"\s+", " ", text).strip(" -–—,;")
    return text


def split_sentences(text):
    return [s.strip() for s in re.split(r"(?<=[.!?])\s+", text) if s.strip()]


def key(s):
    return re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()


def make_topic(text, used, start_s):
    candidates = []
    for s in split_sentences(text):
        s = re.sub(r"^(?:>>|»|—|-)\s*", "", s).strip()
        s = re.sub(r"^(?:e|ed|ma|però|allora|quindi)\s+", "", s, flags=re.I)
        if s:
            candidates.append(s)
    topic = ""
    for s in candidates:
        if len(s) >= 18:
            topic = s
            break
    if not topic:
        joined = " ".join(candidates[:3]).strip()
        topic = joined if len(joined) >= 12 else (candidates[0] if candidates else text)
    topic = topic.strip(" .,:;")
    if len(topic) > 88:
        topic = topic[:88].rsplit(" ", 1)[0].rstrip(" ,;:")
    topic = topic[0].upper() + topic[1:] if topic else f"Garlasco {mmss(start_s)}"
    base = topic
    k = 2
    while key(topic) in used:
        topic = f"{base} ({k})"
        k += 1
    used.add(key(topic))
    return topic


def keywords(text):
    words = re.findall(r"[A-Za-zÀ-ÿ]{4,}", text.lower())
    counts = Counter(w for w in words if w not in STOP and not w.isdigit())
    return [w for w, _ in counts.most_common(12)]


def find_people(text):
    low = text.lower()
    return [p for p in PEOPLE if p.lower() in low]


def text_for_range(cues, start_s, end_s):
    parts = []
    for c in cues:
        if c["e"] <= start_s or c["s"] >= end_s:
            continue
        parts.append(c["text"])
    return clean_text(" ".join(parts))


def build_clip_windows(cues, n, target_len, duration):
    """Place n non-overlapping windows across the full transcript."""
    if not cues or n <= 0:
        return []
    target_len = min(40.0, max(4.5, target_len))
    span = max(0.0, duration - target_len)
    spacing = span / max(1, n - 1) if n > 1 else 0.1
    if spacing <= 0:
        spacing = 0.1
    windows = []
    for i in range(n):
        desired = i * spacing
        candidates = [j for j, c in enumerate(cues) if c["s"] >= desired - 0.5]
        if not candidates:
            candidates = [len(cues) - 1]
        j = candidates[0]
        start = cues[j]["s"]
        start_r = int(round(start))
        end_limit = min(duration, start_r + target_len + 2.0)
        end = cues[j]["e"]
        k = j
        while k + 1 < len(cues) and cues[k + 1]["e"] <= end_limit:
            k += 1
            end = cues[k]["e"]
        end_r = min(int(round(end)), int(round(duration)))
        start_r = max(0, min(start_r, max(0, end_r - 4)))
        windows.append([start_r, end_r])
    # Enforce min/max length and no overlap.
    dur_i = int(round(duration))
    for w in windows:
        if w[1] - w[0] < 4:
            w[1] = min(dur_i, w[0] + 4)
            if w[1] - w[0] < 4:
                w[0] = max(0, w[1] - 4)
        if w[1] - w[0] > 40:
            w[1] = w[0] + 40
    for a, b in zip(windows, windows[1:]):
        if a[1] >= b[0]:
            if b[0] + 1 + 4 <= dur_i:
                b[0] = a[1] + 1
                if b[1] - b[0] < 4:
                    b[1] = min(dur_i, b[0] + 4)
            else:
                a[1] = max(a[0] + 4, b[0] - 1)
    # Drop duplicates keeping order.
    seen = set()
    out = []
    for w in windows:
        pair = (w[0], w[1])
        if pair in seen:
            continue
        seen.add(pair)
        out.append(w)
    return out


def choose_short(cues, base_windows, used_pairs, target_len, duration):
    """Pick a short 4..15s window on cue boundaries, distinct from used pairs.

    The canonical builder snaps segment edges to cue starts/ends; choosing
    boundaries already aligned with cues keeps the pair distinct after snap.
    """
    dur_i = int(round(duration))
    starts = sorted({int(round(c["s"])) for c in cues})
    ends = sorted({int(round(c["e"])) for c in cues})
    starts = [s for s in starts if 0 <= s < dur_i]
    ends = [e for e in ends if 0 < e <= dur_i]

    def pick(s):
        opts = [e for e in ends if 4 <= e - s <= 15 and (s, e) not in used_pairs]
        if not opts:
            return None
        e = min(opts, key=lambda x: abs(x - (s + target_len)))
        return s, e

    for w in base_windows:
        s = w[0]
        if s in starts:
            got = pick(s)
            if got:
                return got
    for s in starts:
        got = pick(s)
        if got:
            return got
    raise SystemExit("no free short window")


def main():
    sources = json.loads((HERE / "sources.json").read_text())["garlasco"]
    urls = sources["urls"]
    titles = sources["titles"]
    channels = sources.get("channels") or [""] * len(urls)
    durations = sources.get("durations") or [0] * len(urls)
    labels = sources.get("requested_for") or [""] * len(urls)

    only = os.environ.get("ONLY", "").strip()
    for url, title, channel, duration_src, label in zip(urls, titles, channels, durations, labels):
        vid = url.split("v=")[-1].split("&")[0]
        if vid not in TAGS:
            continue
        if only and vid != only:
            continue
        tpath = HERE / "transcripts" / "garlasco" / f"{vid}.json"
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
        minutes = duration / 60.0
        if minutes <= 15:
            n_clips, n_hooks, n_micro = 4, 1, 1
        else:
            n_clips, n_hooks, n_micro = 8, 2, 2
        target_clip = min(32.0, max(6.0, (duration / n_clips) * 0.75))
        windows = build_clip_windows(cues, n_clips, target_clip, duration)
        used_pairs = {(w[0], w[1]) for w in windows}
        used_topics = set()

        clips = []
        for i, w in enumerate(windows, 1):
            text = text_for_range(cues, w[0], w[1])
            topic = make_topic(text, used_topics, w[0])
            vec = " ".join(keywords(text) + [label, TAGS[vid][1], "Garlasco", "Chiara Poggi", "Alberto Stasi"])
            summary = text[:360].rsplit(" ", 1)[0] + ("…" if len(text) > 360 else "")
            clips.append({
                "clip_id": i, "start": mmss(w[0]), "end": mmss(w[1]),
                "topic": topic, "vector_description": vec, "summary": summary,
            })

        hooks = []
        for i in range(n_hooks):
            base = [windows[i % len(windows)]]
            s, e = choose_short(cues, base, used_pairs, 12, duration)
            used_pairs.add((s, e))
            htext = text_for_range(cues, s, e)
            hook_topic = make_topic(htext, used_topics, s)
            hooks.append({
                "hook_id": i + 1, "start": mmss(s), "end": mmss(e),
                "topic": hook_topic,
                "vector_description": " ".join(keywords(htext) + ["hook", TAGS[vid][1], "Garlasco"]),
                "summary": htext[:300],
            })

        micro = []
        for i in range(n_micro):
            base = [windows[-1 - (i % len(windows))]]
            s, e = choose_short(cues, base, used_pairs, 8, duration)
            used_pairs.add((s, e))
            mtext = text_for_range(cues, s, e)
            micro_topic = make_topic(mtext, used_topics, s)
            micro.append({
                "micro_id": i + 1, "start": mmss(s), "end": mmss(e),
                "topic": micro_topic,
                "vector_description": " ".join(keywords(mtext) + ["micro", TAGS[vid][1], "Garlasco"]),
                "summary": mtext[:220],
            })

        all_text = " ".join(c["text"] for c in cues)
        mentioned = find_people(all_text)
        for extra in ("Chiara Poggi", "Alberto Stasi", "Andrea Sempio"):
            if extra not in mentioned:
                mentioned.append(extra)
        ed = {
            "group": "garlasco",
            "video_url": url,
            "title": title,
            "channel": channel,
            "celebrity": TAGS[vid][0],
            "speakers": [TAGS[vid][0], TAGS[vid][1]],
            "mentioned_people": mentioned[:14],
            "folder_id": FOLDER,
            "subfolder_name": f"{SUBFOLDER_PREFIX}{vid}",
            "clips": clips,
            "hooks": hooks,
            "micro": micro,
        }
        (HERE / "editorial" / f"garlasco-{vid}.json").write_text(
            json.dumps(ed, indent=1, ensure_ascii=False) + "\n"
        )
        print(f"wrote {vid}: {len(clips)} clips {len(hooks)} hooks {len(micro)} micro ({mmss(duration)})")


if __name__ == "__main__":
    main()
