#!/usr/bin/env python3
"""Genera gli editoriali del batch interviste Garlasco 2026-12-16.

Le finestre sono ancorate alle cue reali del trascritto italiano e rispettano
i limiti del builder canonico: clip <= 40s, hook/micro <= 15s, minimo 4s.
"""
import html
import json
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
    "Stefano Vitelli", "Gianluigi Nuzzi", "Alessandra Viero",
    "Carmelo Abbate", "Massimo Giletti", "Luciano Garofano", "Alberto Marino",
    "Rita Preda", "Giuseppe Poggi", "Le Gemelle Cappa", "Zona Bianca",
    "Quarto Grado", "Ore 14", "Storie italiane", "Tgcom24", "Rai",
]

TAGS = {
    "rqBvN605vGU": ("Avvocato Sempio", "Angela Taccia"),
    "z9op1FyoeMY": ("Avvocato Sempio", "Angela Taccia"),
    "iVc4srNfwFk": ("Avvocato Stasi", "Giada Bocellari"),
    "MF1K4_1iQss": ("Giudice Stefano Vitelli", "Stefano Vitelli"),
    "pv8cHX1BgF4": ("Giudice Stefano Vitelli", "Stefano Vitelli"),
    "sNMLIvyLSWc": ("Rete 4", "Andrea Sempio"),
    "duwyeAab8Co": ("Rete 4 Zona Bianca", "Antonio De Rensis"),
    "XVcRtGfctOw": ("Telegiornali TG1", "Garlasco"),
    "eitbH6sSnU8": ("Telegiornali TG1", "Pasquale Linarello"),
    "B03vJ7BCF1k": ("Telegiornali Tgcom24", "Giada Bocellari"),
    "JfytWNzrDCk": ("Genitori Chiara Poggi", "Chiara Poggi"),
    "GFTvB4IUHGk": ("Genitori Chiara Poggi", "Chiara Poggi"),
    "pKKQ0esWcPk": ("Le Gemelle Cappa", "Gemelle Cappa"),
    "2AccDiqJTUM": ("Le Gemelle Cappa", "Gemelle Cappa"),
    "gH37Fc4EBfE": ("Marco Poggi", "Marco Poggi"),
    "cPyeW7Nu8VA": ("Marco Muschitta", "Marco Muschitta"),
    "0Xj12Bcqta0": ("Marco Muschitta", "Marco Muschitta"),
    "x263oSGvb2k": ("Roberta Bruzzone", "Roberta Bruzzone"),
    "emoYCTfXshs": ("Roberta Bruzzone", "Roberta Bruzzone"),
    "zUQjfW4JPhs": ("Gian Luigi Tizzoni", "Gian Luigi Tizzoni"),
    "PoewNW13DoY": ("Gian Luigi Tizzoni", "Gian Luigi Tizzoni"),
    "QhEQgGQ0Oco": ("Antonio De Rensis", "Antonio De Rensis"),
    "CCWXJtufuXA": ("Giada Bocellari", "Giada Bocellari"),
    "snikhPqvtv8": ("Giada Bocellari", "Giada Bocellari"),
    "eWxxe_qs7mQ": ("Pasquale Linarello", "Pasquale Linarello"),
    "5s69Sp0sD0U": ("Gianluigi Nuzzi e Alessandra Viero", "Gianluigi Nuzzi"),
    "nNnu1n1HzMo": ("Gianluigi Nuzzi", "Gianluigi Nuzzi"),
    "qiWBSgY1ZlU": ("Carmelo Abbate", "Carmelo Abbate"),
    "jVZ43xiJD_k": ("Carmelo Abbate", "Carmelo Abbate"),
    "ZGvupSmNEww": ("Massimo Giletti", "Massimo Giletti"),
    "7OfS7QktN1s": ("Massimo Giletti", "Massimo Giletti"),
    "yaRtOgOrkTU": ("Massimo Giletti", "Massimo Giletti"),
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


def key(s):
    return re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()


def keywords(text):
    words = re.findall(r"[A-Za-zÀ-ÿ]{4,}", text.lower())
    counts = Counter(w for w in words if w not in STOP and not w.isdigit())
    return [w for w, _ in counts.most_common(12)]


def find_people(text):
    low = text.lower()
    found = [p for p in PEOPLE if p.lower() in low]
    return found


def build_windows(cues, n, target_len, duration):
    """Place n non-overlapping windows across the transcript."""
    if not cues or n <= 0:
        return []
    target_len = min(40.0, max(4.5, target_len))
    spacing = max(target_len, (duration - target_len) / max(1, n))
    if spacing <= 0:
        spacing = 0.1
    windows = []
    for i in range(n):
        desired = i * spacing
        # start at the first cue starting at/after desired (or nearest)
        candidates = [j for j, c in enumerate(cues) if c["s"] >= desired - 0.5]
        if not candidates:
            candidates = [len(cues) - 1]
        j = candidates[0]
        # keep inside video; if too close to the end choose an earlier cue
        start = cues[j]["s"]
        if start + 4.0 > duration and j > 0:
            j -= 1
            start = cues[j]["s"]
        start_r = int(round(start))
        end_limit = min(duration, start_r + target_len + 2.0)
        end = cues[j]["e"]
        k = j
        while k + 1 < len(cues) and cues[k + 1]["e"] <= end_limit:
            k += 1
            end = cues[k]["e"]
        end_r = int(round(end))
        if end_r - start_r < 4:
            end_r = start_r + 4
        end_r = min(end_r, int(round(duration)))
        start_r = min(start_r, max(0, end_r - 4))
        text = " ".join(c["text"] for c in cues[j:k + 1]).strip()
        windows.append({"start_s": start_r, "end_s": end_r, "text": clean_text(text), "cue_i": j, "cue_k": k})
    # ensure non-overlap by trimming end if next starts too soon
    for a, b in zip(windows, windows[1:]):
        if a["end_s"] > b["start_s"] - 1:
            a["end_s"] = max(a["start_s"] + 4, b["start_s"] - 1)
            if a["end_s"] - a["start_s"] > 40:
                a["end_s"] = a["start_s"] + 40
    return windows


def main():
    sources = json.loads((HERE / "sources.json").read_text())["garlasco"]
    urls = sources["urls"]
    titles = sources["titles"]
    channels = sources.get("channels") or [""] * len(urls)
    durations = sources.get("durations") or [0] * len(urls)
    labels = sources.get("requested_for") or [""] * len(urls)

    for url, title, channel, duration_src, label in zip(urls, titles, channels, durations, labels):
        vid = url.split("v=")[-1].split("&")[0]
        if vid not in TAGS:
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
        duration = cues[-1]["e"]
        minutes = duration / 60.0
        if minutes <= 15:
            n_clips, n_hooks, n_micro = 4, 1, 1
        else:
            n_clips, n_hooks, n_micro = 8, 2, 2
        target_clip = min(32.0, max(6.0, (duration / n_clips) * 0.75))
        windows = build_windows(cues, n_clips, target_clip, duration)
        used = set()
        clips = []
        for i, w in enumerate(windows, 1):
            text = w["text"]
            topic = make_topic(text, used, w["start_s"])
            vec = " ".join(keywords(text) + [label, TAGS[vid][1], "Garlasco", "Chiara Poggi", "Alberto Stasi"])
            summary = text[:360].rsplit(" ", 1)[0] + ("…" if len(text) > 360 else "")
            clips.append({
                "clip_id": i, "start": mmss(w["start_s"]), "end": mmss(w["end_s"]),
                "topic": topic, "vector_description": vec, "summary": summary,
            })

        def short_window(w, target_len):
            start_r = w["start_s"]
            end_r = min(w["end_s"], start_r + target_len)
            if end_r - start_r < 4:
                end_r = start_r + 4
                # try to extend beyond original window using cues
            return {"start_s": start_r, "end_s": end_r, "text": w["text"]}

        hooks = []
        for i in range(min(n_hooks, len(windows))):
            w = windows[i if i < len(windows) else 0]
            sw = short_window(w, 12.0)
            # use a short sentence from the window as hook
            sents = split_sentences(sw["text"])
            htext = " ".join(sents[:1]) if sents else sw["text"]
            hook_topic = make_topic(htext, set(), sw["start_s"])
            hooks.append({
                "hook_id": i + 1, "start": mmss(sw["start_s"]), "end": mmss(sw["end_s"]),
                "topic": hook_topic,
                "vector_description": " ".join(keywords(htext) + ["hook", TAGS[vid][1], "Garlasco"]),
                "summary": htext[:300],
            })
        micro = []
        for i in range(min(n_micro, len(windows))):
            w = windows[-(i + 1) if i < len(windows) else -1]
            sw = short_window(w, 8.0)
            sents = split_sentences(sw["text"])
            mtext = " ".join(sents[:1]) if sents else sw["text"]
            micro_topic = make_topic(mtext, set(), sw["start_s"])
            micro.append({
                "micro_id": i + 1, "start": mmss(sw["start_s"]), "end": mmss(sw["end_s"]),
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
