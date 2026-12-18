#!/usr/bin/env python3
"""Genera gli editoriali del batch Roberto Scarpinato (interviste TV/YouTube, 2026).

Regole del batch:
- clip principali fino a 40 s (max_clip=40, limite builder fail-closed);
- hook clip <= 15 s;
- microclip da 1 a 5 frasi, <= 10 s;
- finestre ancorate alle cue reali del trascritto italiano e coppie
  (start, end) tutte distinte per evitare la deduplicazione lato server.
"""
import html
import json
import os
import pathlib
import re
from collections import Counter

HERE = pathlib.Path(__file__).resolve().parent
FOLDER = "1x42uafyiZvK2eC8eRNS8AkFoLJj6yMUQ"
SUBFOLDER_PREFIX = "20261217-clips-"
MAX_CLIP = 40
MAX_HOOK = 15
MAX_MICRO = 10
GROUP = "scarpinato"
# Video che iniziano su altri temi o derivano altrove: limita la finestra utile (secondi).
WINDOWS = {}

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
    "Roberto Scarpinato", "Scarpinato", "Giovanni Falcone", "Paolo Borsellino",
    "Falcone", "Borsellino", "Salvatore Riina", "Riina", "Bernardo Provenzano",
    "Provenzano", "Gioacchino Natoli", "Natoli", "Nino Di Matteo",
    "Chiara Colosimo", "Colosimo", "Carlo Delmastro", "Delmastro",
    "Maurizio Gasparri", "Gasparri", "Giorgia Meloni", "Meloni",
    "Cosa Nostra", "Commissione Antimafia", "Procura di Palermo", "Palermo",
    "Calderone", "Ciavardini",
]

SALIENT = {
    "scarpinato": 3.5, "roberto scarpinato": 3.5,
    "antimafia": 2.8, "mafia": 2.2, "cosa nostra": 2.5, "mafios": 2.0,
    "stragi": 2.8, "strage": 2.6, "1992": 2.0, "1993": 2.0,
    "falcone": 2.5, "borsellino": 2.5, "riina": 2.2, "provenzano": 2.2,
    "depistaggi": 2.8, "depistaggio": 2.6, "mandanti": 2.8, "servizi segreti": 2.6,
    "servizi": 1.8, "trattativa": 2.5, "buchi neri": 2.2,
    "procura": 2.2, "procuratore": 2.2, "palermo": 2.2,
    "commissione": 2.0, "commissione antimafia": 2.6, "parlamentare": 1.6,
    "potere": 2.2, "stato": 1.6, "sovranità": 1.8, "costituzione": 2.0,
    "magistratura": 2.2, "magistrat": 2.0, "giustizia": 1.8,
    "riforma": 1.8, "referendum": 1.8, "senatore": 1.5, "m5s": 1.5,
    "meloni": 2.0, "ciavardini": 2.4, "gasparri": 2.0, "colosimo": 2.0,
    "delmastro": 2.0, "de gennaro": 2.4, "natoli": 2.0, "mafia appalti": 2.6,
    "mafia-appalti": 2.6, "verità": 2.2, "segreti": 1.8, "processo": 1.8,
    "sentenza": 1.8, "indagini": 1.8, "indagato": 1.8, "archiviazione": 2.0,
    "colpevoli": 1.8, "assassini": 1.8, "vittime": 1.8, "testimone": 1.8,
    "minacce": 1.8, "delegittima": 2.0, "attacca": 1.8, "scontro": 1.8,
    "fascisti": 2.0, "sciacquatevi": 2.2, "bocca": 1.5, "vergogna": 2.0,
    "verità scomode": 2.2, "pezzi mancanti": 2.2, "metodo mafioso": 2.2,
}

FALLBACK_KEYWORDS = {"antimafia", "mafia", "stragi", "falcone", "borsellino",
                     "procura", "palermo", "commissione", "depistaggi", "potere",
                     "giustizia", "verità", "costituzione", "magistratura",
                     "indagini", "processo", "sentenza", "mandanti", "servizi",
                     "stato", "senatore", "palermo"}

IMPACT_EXTRA = ("?", "!", "stragi", "depistaggi", "mandanti", "servizi segreti",
                "verità", "vergogna", "fascisti", "sciacquatevi", "commissione è morta",
                "non ci hanno fatto", "potere", "colpevoli", "assassini", "falcone",
                "borsellino", "tradimento", "stato", "mafia", "cosa nostra",
                "metodo mafioso", "buchi neri", "pezzi mancanti")
PEOPLE += [
    "Nino Di Matteo", "Di Matteo", "Antonio Ingroia", "Ingroia",
    "Piergiorgio Morosini", "Morosini", "Raffaele Cantone", "Cantone",
    "Federico Cafiero De Raho", "Cafiero De Raho", "Cafiero", "De Raho",
    "Giovanni Melillo", "Melillo", "Maurizio de Lucia", "de Lucia",
    "Francesco Lo Voi", "Lo Voi", "Giuseppe Santalucia", "Santalucia",
    "Ilda Boccassini", "Boccassini", "Gherardo Colombo", "Colombo",
    "Piercamillo Davigo", "Davigo", "Alessandra Dolci", "Dolci",
    "Marcello Viola", "Viola", "Giovanni Bombardieri", "Bombardieri",
    "Messina Denaro", "Matteo Messina Denaro", "Cosa Nostra", "Camorra",
    "'Ndrangheta", "Anm", "Csm", "Anac",
]

SALIENT.update({
    "di matteo": 3.0, "ingroia": 3.0, "morosini": 3.0, "cantone": 3.0,
    "cafiero": 3.0, "de raho": 3.0, "melillo": 3.0, "de lucia": 3.0,
    "lo voi": 3.0, "santalucia": 3.0, "boccassini": 3.0, "colombo": 2.5,
    "davigo": 3.0, "dolci": 3.0, "viola": 2.5, "bombardieri": 3.0,
    "corruzione": 2.6, "concussione": 2.2, "mafie": 2.4, "antimafia": 2.8,
    "giustizia": 1.8, "magistratura": 2.2, "magistrato": 2.0,
    "procuratore": 2.4, "procura": 2.2, "giudice": 1.8, "processo": 1.8,
    "sentenza": 2.0, "indagini": 1.8, "indagine": 1.8, "messina denaro": 2.8,
    "trattativa": 2.4, "falcone": 2.2, "borsellino": 2.2, "riina": 1.8,
    "provenzano": 1.8, "confisca": 2.2, "beni confiscati": 2.2,
    "pentito": 2.0, "collaboratore": 1.8, "carcere": 1.5, "41 bis": 2.0,
    "riforma": 1.8, "separazione carriere": 2.2, "referendum": 1.8,
    "costituzione": 1.8, "anm": 2.0, "csm": 1.8, "anac": 2.0,
    "arresto": 1.8, "arresti": 1.8, "latitante": 2.0, "boss": 1.8,
    "estorsione": 2.0, "riciclaggio": 2.0, "appalti": 1.8,
    "camorra": 2.2, "ndrangheta": 2.2, "cosa nostra": 2.4,
})
FALLBACK_KEYWORDS |= {"corruzione", "antimafia", "mafia", "mafie", "giustizia",
                      "magistratura", "procuratore", "procura", "giudice",
                      "processo", "sentenza", "indagini", "confisca", "pentito",
                      "carcere", "riforma", "arresto", "boss", "appalti"}
IMPACT_EXTRA += ("mafia", "antimafia", "corruzione", "giustizia", "vergogna",
                 "stato", "potere", "verità", "processo", "sentenza", "arresto",
                 "confisca", "pentito", "boss", "mandanti")

# --- Garlasco / Bugalalla Crime ---
PEOPLE += [
    "Chiara Poggi", "Andrea Sempio", "Alberto Stasi", "Stasi",
    "Marco Poggi", "Giuseppe Poggi", "Garofano", "Lovati", "Marino",
    "De Rensis", "Bruzzone", "Bugamelli", "Strano", "Grimaldi",
    "Pieroni", "De Stefano", "De Giuseppe", "Bugalalla",
]
SALIENT.update({
    "garlasco": 3.2, "sempio": 3.0, "chiara poggi": 3.0, "poggi": 2.4,
    "alberto stasi": 2.8, "stasi": 2.4, "garofano": 2.8, "lovati": 2.8,
    "marino": 2.2, "bruzzone": 2.8, "de rensis": 2.8, "bugamelli": 2.6,
    "impronta": 2.6, "asciugatrice": 2.6, "lavatrice": 2.6,
    "perquisizione": 2.6, "intercettazioni": 2.6, "intercettazione": 2.4,
    "perizia": 2.4, "revisione": 2.2, "indagato": 2.2, "depistaggio": 2.8,
    "sequestro": 2.2, "procura di pavia": 2.8, "pavia": 2.2,
    "tribunale": 2.0, "le iene": 2.8, "13 agosto": 2.8, "2007": 2.4,
    "ergastolo": 2.4, "condanna": 2.2, "cassazione": 2.2, "appello": 2.0,
    "manomissione": 2.6, "dna": 2.2, "consulente": 2.4, "ispettoria": 2.6,
    "giustizia privata": 2.6, "servizio fake": 2.6, "fuori onda": 2.4,
    "gogna": 2.2, "sangue": 2.0, "famiglia": 1.8, "prova": 1.8,
})
FALLBACK_KEYWORDS |= {"garlasco", "sempio", "poggi", "stasi", "perizia",
                      "revisione", "indagato", "depistaggio",
                      "intercettazioni", "perquisizione", "sequestro", "pavia",
                      "tribunale", "condanna", "ergastolo", "prova", "prove",
                      "consulente", "manipolazione", "bugie"}
IMPACT_EXTRA += ("depistaggio", "manipolazione", "verità", "gogna", "minacce",
                 "falso", "vergogna", "bugie", "esclusiva", "prove esclusive",
                 "giustizia privata", "fuori onda")

def mmss(sec):
    total = int(round(sec))
    return f"{total // 60:02d}:{total % 60:02d}"


def clean_text(text):
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = text.replace("&gt;", " ").replace("&lt;", " ")
    text = text.replace(">>", " ").replace("»", " ")
    text = re.sub(r"\b(?:Scarpinato|Scarpinati|Scarpinato')\b", "Scarpinato", text)
    text = re.sub(r"\b(?:Ciavardini|Ciavardino|Ciavardini)\b", "Ciavardini", text)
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


def make_topic(text, used, start_s, fallback_prefix="Roberto Scarpinato"):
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
        # prefer salient windows around ~28 s (up to MAX_CLIP), start inside slot
        def score(p):
            s, e, txt = p
            mid = (s + e) / 2
            in_slot = 1.0 if slot_start <= mid <= slot_end else -2.0
            target = min(28, MAX_CLIP)
            return (salience(txt) + in_slot + 0.15 * min(target, e - s)
                    - 0.05 * abs((e - s) - target))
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
        # avoid overlap with any already selected segment (clips, hooks, micro)
        for a in avoid:
            ov = min(e, a[1]) - max(s, a[0])
            if ov > 1:
                sc -= 50.0
        return sc
    pool = [p for p in pool if (p[0], p[1]) not in used_pairs]
    if not pool:
        return None
    best = max(pool, key=score)
    return best


def _generate_group(group, sources, only):
    urls = sources["urls"]
    titles = sources["titles"]
    channels = sources.get("channels") or [""] * len(urls)
    durations = sources.get("durations") or [0] * len(urls)
    labels = sources.get("requested_for") or [""] * len(urls)
    celebrity = sources.get("celebrity") or group
    folder_id = sources.get("folder_id") or FOLDER
    tags = {}
    for url, title, label, channel in zip(urls, titles, labels, channels):
        vid = url.split("v=")[-1].split("&")[0]
        tags[vid] = (celebrity, channel or (label.split(" / ")[-1] if label else "YouTube / TV"))
    for url, title, channel, duration_src, label in zip(urls, titles, channels, durations, labels):
        vid = url.split("v=")[-1].split("&")[0]
        if only and vid != only:
            continue
        if (HERE / "editorial" / f"{group}-{vid}.json").exists():
            print("SKIP", vid, "editorial exists (gia' processato)")
            continue
        tpath = HERE / "transcripts" / group / f"{vid}.json"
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
        if minutes <= 2.5:
            n_clips, n_hooks, n_micro = 4, 1, 2
        elif minutes <= 6:
            n_clips, n_hooks, n_micro = 5, 2, 2
        elif minutes <= 11.5:
            n_clips, n_hooks, n_micro = 6, 2, 3
        elif minutes <= 20:
            n_clips, n_hooks, n_micro = 8, 2, 3
        elif minutes <= 35:
            n_clips, n_hooks, n_micro = 10, 3, 4
        else:
            n_clips, n_hooks, n_micro = 8, 2, 2

        subject, speaker = celebrity, celebrity
        extra = [subject, "magistrato", "magistratura", "giustizia", "antimafia",
                 "mafia", "procura", "processo", "indagini", "sentenza", "Palermo",
                 "Milano", "Roma", "Calabria"]
        windows = pick_clip_windows(cues, n_clips, dur_i)
        used_pairs = {(w[0], w[1]) for w in windows}
        used_topics = set()
        clips = []
        for i, (s, e, text) in enumerate(windows, 1):
            topic = make_topic(text, used_topics, s, fallback_prefix=subject)
            clips.append({
                "clip_id": i, "start": mmss(s), "end": mmss(e), "topic": topic,
                "vector_description": make_vec(text, extra),
                "summary": make_summary(text, 270, 2),
            })
        hooks = []
        all_ranges = [(w[0], w[1]) for w in windows]
        for i in range(n_hooks):
            got = pick_short(cues, dur_i, used_pairs, 5, min(MAX_CLIP, MAX_HOOK), 10,
                             hook=True, avoid=all_ranges)
            if not got:
                break
            s, e, htext = got
            used_pairs.add((s, e)); all_ranges.append((s, e))
            hooks.append({
                "hook_id": i + 1, "start": mmss(s), "end": mmss(e),
                "topic": make_topic(htext, used_topics, s, fallback_prefix=subject),
                "vector_description": make_vec(htext, extra + ["hook"]),
                "summary": make_summary(htext, 240, 2),
            })
        micro = []
        for i in range(n_micro):
            got = pick_short(cues, dur_i, used_pairs, 4, min(MAX_CLIP, MAX_MICRO), 7,
                             micro=True, avoid=all_ranges)
            if not got:
                break
            s, e, mtext = got
            used_pairs.add((s, e)); all_ranges.append((s, e))
            micro.append({
                "micro_id": i + 1, "start": mmss(s), "end": mmss(e),
                "topic": make_topic(mtext, used_topics, s, fallback_prefix=subject),
                "vector_description": make_vec(mtext, extra + ["micro"]),
                "summary": make_summary(mtext, 220, 5),
            })
        all_text = " ".join(c["text"] for c in cues)
        mentioned = find_people(all_text)
        for extra_person in (celebrity, "Falcone", "Borsellino", "Cosa Nostra"):
            if extra_person not in mentioned:
                mentioned.append(extra_person)
        ed = {
            "group": group, "video_url": url, "title": title, "channel": channel,
            "celebrity": subject, "speakers": [speaker] if speaker else [],
            "mentioned_people": mentioned[:18], "folder_id": folder_id,
            "subfolder_name": f"{SUBFOLDER_PREFIX}{vid}", "max_clip": MAX_CLIP,
            "clips": clips, "hooks": hooks, "micro": micro,
        }
        (HERE / "editorial" / f"{group}-{vid}.json").write_text(
            json.dumps(ed, indent=1, ensure_ascii=False) + "\n"
        )
        print(f"wrote {group}/{vid}: {len(clips)} clips {len(hooks)} hooks {len(micro)} micro ({mmss(duration)})")
        for c in clips:
            print(f"   C{c['clip_id']} {c['start']}-{c['end']} [{c['topic'][:70]}]")
        for h in hooks:
            print(f"   H{h['hook_id']} {h['start']}-{h['end']} [{h['topic'][:70]}]")
        for m in micro:
            print(f"   M{m['micro_id']} {m['start']}-{m['end']} [{m['topic'][:70]}]")


def main():
    sources_all = json.loads((HERE / "sources.json").read_text())
    only = os.environ.get("ONLY", "").strip()
    only_group = os.environ.get("ONLY_GROUP", "").strip()
    for group, sources in sources_all.items():
        if only_group and group != only_group:
            continue
        _generate_group(group, sources, only)


if __name__ == "__main__":
    main()
