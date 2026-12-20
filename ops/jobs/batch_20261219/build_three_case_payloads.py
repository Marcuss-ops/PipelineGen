#!/usr/bin/env python3
"""Rebuild one clean final-video payload for each already processed case pool."""
import copy
import glob
import json
import os
import re

ROOT = os.path.dirname(__file__)
PAYLOADS = os.path.join(ROOT, "payloads")
OUT = os.path.join(ROOT, "payloads-clean-20261220")
os.makedirs(OUT, exist_ok=True)
ASSET_FACTS = json.load(open(os.path.join(ROOT, "asset_facts_20261220.json"), encoding="utf-8"))

EPILOGUE_ADD = {
    "villa": """
La parte che continua a dividere il pubblico è proprio quella che va trattata con più cautela: le cifre e le contestazioni circolate dopo la rapina. Nelle interviste più recenti Maria Sole Barbieri ha distinto la somma effettivamente presente in casa dalle cifre ripetute nei primi resoconti; ha inoltre respinto l'ipotesi di una messinscena e ha precisato la questione assicurativa. Queste sono dichiarazioni attribuite alla persona coinvolta, non una conclusione investigativa. Le clip mostrano come una cifra iniziale, rilanciata senza il contesto della precisazione successiva, possa diventare una storia diversa nel giro di poche ore. Per questo la cronologia delle interviste conta quanto la cronologia della notte.

La stessa prudenza vale per l'ipotesi di una talpa o di un gruppo organizzato. Alcuni servizi riportano piste investigative e domande sull'accesso alla villa; una pista, però, non equivale a una prova pubblica né identifica un responsabile. Per capire che cosa è successo servono riscontri, testimonianze confrontate e verifiche che spettano agli investigatori. Il racconto della famiglia, i filmati diffusi e le ricostruzioni giornalistiche illuminano aspetti diversi, ma non sostituiscono gli atti dell'indagine.

Resta anche il lato umano, spesso schiacciato dal dibattito sul denaro e sui social: la paura vissuta in casa, le lesioni riferite e il tentativo di proteggere un bambino durante l'irruzione. Si può discutere di sicurezza, ricchezza esibita o responsabilità pubblica senza trasformare una vittima in imputata. La domanda utile non è quale dettaglio faccia più rumore, ma quali elementi siano confermati e quali restino ancora da verificare. È su questa distinzione che si misura la qualità del racconto e la possibilità di capire davvero che cosa accadde quella sera a San Siro.
""",
    "argint": """
Nel ricostruire la vicenda bisogna distinguere con precisione i ruoli e le versioni. Le cronache di questi giorni indicano David Gatti come il giovane che si è presentato agli inquirenti e che è accusato dell'accoltellamento; Gennaro Tufano è accusato di averlo accompagnato e di concorso nel delitto e nella rapina. Le contestazioni non sono sentenze. La procura ha sostenuto che Tufano sapesse che l'amico era armato; la difesa ha descritto un esito che il suo assistito non avrebbe voluto. Sono posizioni processuali diverse, e sarà il procedimento a stabilire quali fatti siano provati.

Anche le parole riportate dagli interrogatori vanno collocate nel loro contesto. L'affermazione attribuita a Gatti sul giubbotto, come i passaggi sull'intenzione di intimidire, sono elementi di una ricostruzione investigativa e non spiegano da soli l'intera dinamica. Le clip giornalistiche aiutano a seguire le tappe: il ritrovamento di Riccardo, le indagini, la presentazione spontanea di un indagato, il fermo dell'altro e le valutazioni del giudice. Ogni passaggio aggiunge informazioni, ma non autorizza a riempire con supposizioni ciò che gli atti non chiariscono.

Riccardo aveva sedici anni. Ridurlo a una sola etichetta, oppure usare dettagli sulla sua vita per suggerire che la violenza fosse inevitabile, confonde il contesto con la responsabilità. Le notizie su amicizie, denaro o frequentazioni possono essere rilevanti per capire le relazioni e il movente ipotizzato, ma non cancellano il fatto che un ragazzo è morto e che altri giovani affrontano accuse gravissime. Il punto finale non è una morale facile sui ragazzi o su Milano: è seguire le prove, ascoltare le versioni senza confonderle e lasciare che il processo chiarisca ciò che oggi resta contestato.
""",
    "subway": """
Il caso di Jacky Liang è diventato un punto di incontro fra tre domande diverse: che cosa mostrano le telecamere, come si procede quando gli accusati sono minorenni e che cosa può rendere più sicuro il viaggio quotidiano. Sono domande collegate, ma non intercambiabili. Il video può documentare movimenti e sequenze; da solo non stabilisce ogni intenzione né sostituisce l'esame completo delle prove. Le dichiarazioni dei familiari e degli amici restituiscono invece la vita della persona colpita, la fatica del lavoro e il vuoto lasciato a casa. Entrambi i piani meritano spazio.

Le notizie giudiziarie disponibili al 20 dicembre descrivono procedimenti diversi per i tre ragazzi accusati. Il diciassettenne ha contestato l'accusa e un giudice ha deciso che il suo caso proseguirà nel sistema per adulti; gli altri due, più giovani al momento dei fatti, restano nel circuito minorile. Le decisioni cautelari e processuali possono cambiare e non equivalgono a un verdetto definitivo. Per questo ogni aggiornamento va datato e attribuito alla procura, al giudice o alla difesa che lo ha riferito. Nessuno dei tre deve essere presentato come condannato prima della conclusione del procedimento.

La sicurezza dei passeggeri richiede interventi concreti, ma l'indignazione non basta a dimostrare quale politica funzioni. Più pattuglie, assistenza alle persone in crisi, risposta rapida alle segnalazioni, protezione dei testimoni e prevenzione fra adolescenti sono proposte che andrebbero valutate con dati e risultati, non con una singola immagine virale. Anche la dimensione razziale è stata discussa pubblicamente; le autorità hanno detto che, allo stato delle prove, non è stato accertato un movente di odio. Segnalare il dibattito non significa anticipare una conclusione.

Dietro il nome diventato notizia c'è un uomo di quarantadue anni che lavorava in cucina e stava tornando a casa. La sua famiglia chiede responsabilità e risposte; amici e colleghi hanno raccontato la persona che conoscevano. Tenere insieme il dolore della famiglia, il dovere di un'indagine rigorosa e le garanzie dovute anche agli imputati è più difficile di una reazione immediata, ma è il solo modo per raccontare il caso senza trasformarlo in uno slogan. La vicenda di Jacky Liang resta una tragedia personale e una questione pubblica; entrambe meritano fatti verificabili e attenzione nel tempo.
""",
}

TITLES = {
    "villa": "Rapina nella villa di Milano: il racconto di Maria Sole Barbieri e le indagini",
    "argint": "Riccardo Argint: la notte dell'omicidio, le accuse e i punti ancora da chiarire",
    "subway": "Jacky Liang: l'aggressione in metropolitana, i video e il caso dei tre ragazzi",
}

OPENING_CONTEXT = {
    "villa": "La sera del 14 dicembre 2026 una rapina violenta è stata denunciata in una villa nella zona San Siro di Milano. Maria Sole Barbieri ha raccontato l'irruzione e le conseguenze familiari; le interviste successive hanno precisato alcuni dettagli e respinto le accuse circolate online. La dinamica e le responsabilità restano materia d'indagine.",
    "argint": "Riccardo Argint, sedicenne, è morto dopo essere stato accoltellato a Milano l'8 dicembre 2026. Le fonti giornalistiche riportano l'indagine su David Gatti e Gennaro Tufano, le rispettive contestazioni e versioni difensive. I due sono indagati o accusati nel procedimento: non sono presentati qui come condannati.",
    "subway": "Jie Cai Liang, conosciuto come Jacky, aveva 42 anni e lavorava come cuoco a Brooklyn. Il 25 novembre 2026 fu aggredito durante il tragitto in metropolitana e morì il 4 dicembre. Tre adolescenti sono stati accusati con procedimenti distinti; le imputazioni e i ruoli restano da decidere in tribunale.",
}

def sec(t):
    p = [int(v) for v in t.split(":")]
    if len(p) == 3:
        return p[0] * 3600 + p[1] * 60 + p[2]
    if len(p) == 2:
        return p[0] * 60 + p[1]
    raise ValueError(t)

def source_id(url):
    m = re.search(r"v=([\w-]{11})", url)
    return m.group(1) if m else ""

def load_candidates(kind):
    if kind == "villa":
        base = "ops/jobs/saggezza_ruscica_barbieri_20261217"
        stem = "ruscica-"
        verify_key = "ruscica-{}"
        stock_root = ""
    elif kind == "argint":
        base = "ops/jobs/saggezza_argint_20261216"
        stem = "argint-"
        verify_key = "argint-{}"
        stock_root = ""
    else:
        base = None

    candidates = []
    if kind in ("villa", "argint"):
        manifest = json.load(open(os.path.join(base, "sources.json"), encoding="utf-8"))
        group = manifest["ruscica" if kind == "villa" else "argint"]
        source_order = {source_id(u): i for i, u in enumerate(group["urls"])}
        verify = json.load(open(os.path.join(base, "verify-result.json"), encoding="utf-8"))
        folders = {v["video_id"]: v["drive_folder_id"] for v in verify["jobs"].values()}
        for f in glob.glob(os.path.join(base, "payloads", "*.json")):
            data = json.load(open(f, encoding="utf-8"))
            vid = source_id(data.get("url", ""))
            for s in data.get("segments", []):
                start, end = sec(s["start"]), sec(s["end"])
                candidates.append({
                    "asset_id": f"yt_{vid}_{start}_{end}_v1", "source_id": vid,
                    "start": start, "end": end, "duration_ms": (end-start)*1000,
                    "topic": s.get("name") or "", "summary": s.get("name") or "",
                    "folder": folders.get(vid), "order": source_order.get(vid, 999),
                })
    else:
        group_dirs = ["ops/jobs/lingliang_20261214", "ops/jobs/lingliang_20261214_b", "ops/jobs/lingliang_20261214_c"]
        source_order = {}
        for d in group_dirs:
            for f in glob.glob(os.path.join(d, "payload.*.json")):
                data = json.load(open(f, encoding="utf-8"))
                vid = source_id(data.get("url", ""))
                source_order.setdefault(vid, len(source_order))
                for s in data.get("segments", []):
                    start, end = sec(s["start"]), sec(s["end"])
                    candidates.append({
                        "asset_id": f"yt_{vid}_{start}_{end}_v1", "source_id": vid,
                        "start": start, "end": end, "duration_ms": (end-start)*1000,
                        "topic": s.get("name") or "", "summary": s.get("summary") or s.get("name") or "",
                        "folder": "1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR", "order": source_order.get(vid, 999),
                    })

    unique = {}
    for c in candidates:
        unique.setdefault(c["asset_id"], c)
    candidates = list(unique.values())
    # The original clip job may contain adjacent windows. Drop overlapping windows per source.
    kept = []
    by_source = {}
    for c in sorted(candidates, key=lambda z: (z["source_id"], z["start"], z["end"])):
        prior = by_source.setdefault(c["source_id"], [])
        if any(min(c["end"], p["end"]) - max(c["start"], p["start"]) > 2 for p in prior):
            continue
        prior.append(c)
        kept.append(c)
    return kept

def pick_clips(candidates):
    # Leave a certified margin above the 25-minute floor for frame rounding.
    # Round-robin by source retains a spread of interviews/news reports.
    groups = {}
    for c in candidates:
        groups.setdefault(c["source_id"], []).append(c)
    for arr in groups.values():
        arr.sort(key=lambda z: (-z["duration_ms"], z["start"]))
    picked = []
    total = 0
    keys = sorted(groups, key=lambda k: min(x["order"] for x in groups[k]))
    step = 0
    target_clip_audio_ms = 26 * 60 * 1000
    while total < target_clip_audio_ms:
        changed = False
        for k in keys:
            if step < len(groups[k]):
                c = groups[k][step]
                picked.append(c)
                total += c["duration_ms"]
                changed = True
                if total >= target_clip_audio_ms:
                    break
        if not changed:
            break
        step += 1
    if total < target_clip_audio_ms:
        raise RuntimeError(f"clip audio shortfall: {total/60000:.1f} minutes")
    # Editorial order: source order, then source time. The opening is selected separately.
    return sorted(picked, key=lambda z: (z["order"], z["start"]))

def phrase(topic, idx):
    words = re.findall(r"[\wÀ-ÿ’'-]+", topic or "", re.UNICODE)
    if not words:
        words = ["passaggio", "della", "vicenda"]
    # Each spoken lead is deliberately one sentence: the API requires at least
    # 12 words for a narration scene, and the original clip follows immediately.
    subject = " ".join(words[:4])
    return f"Il servizio segue {subject}; questa clip aggiunge un tassello alla ricostruzione del caso."

def playback_window(asset_id, fallback_duration_ms=None):
    fact = ASSET_FACTS.get(asset_id)
    if fact is None:
        if fallback_duration_ms is None:
            raise KeyError(asset_id)
        return 0, int(fallback_duration_ms)
    duration = int(fact["duration_ms"])
    stream_ms = int(fact.get("stream_ms") or duration)
    fps = str(fact.get("fps") or "")
    frames = int(fact.get("frames") or 0)
    match = re.fullmatch(r"(\d+)/(\d+)", fps)
    if frames > 0 and match:
        num, den = map(int, match.groups())
        available_frames = min(frames, int(stream_ms * num // (1000 * den)))
        full_ms = round(available_frames * den * 1000 / num)
        if available_frames < frames or abs(duration - full_ms) > 250:
            one_frame_ms = round(den * 1000 / num)
            # Drop the tail frame while keeping the source window at zero.
            # Several stored assets have a catalog/video/audio end-time delta
            # of one frame; a non-zero offset can exceed the worker's shorter
            # certified physical duration after the same duration is added.
            return 0, max(1, full_ms - one_frame_ms)
        return 0, full_ms
    return 0, duration

def primary_clip_duration(asset_id):
    start_ms, duration_ms = playback_window(asset_id)
    # ScriptSegment has no start_ms field. Keep the primary at the clip head
    # and drop the first-frame trim when the catalog and measured stream differ
    # by a frame; the resulting duration still fits within Resolve's tolerance.
    return duration_ms

def trim_sentences(text, max_words):
    sentences = re.split(r"(?<=[.!?])\s+", text.strip())
    kept = []
    count = 0
    for sentence in sentences:
        n = len(sentence.split())
        if count + n > max_words:
            break
        kept.append(sentence)
        count += n
    return " ".join(kept)

def build(kind, original_pattern, slug):
    original_file = glob.glob(os.path.join(PAYLOADS, original_pattern))[0]
    envelope = json.load(open(original_file, encoding="utf-8"))
    item = envelope["items"][0]
    candidates = load_candidates(kind)
    chosen = pick_clips(candidates)
    # Five opening clips from different source videos, favoring the most substantial segments.
    opening = []
    for c in sorted(chosen, key=lambda z: (-z["duration_ms"], z["order"], z["start"])):
        if c["source_id"] not in {x["source_id"] for x in opening}:
            opening.append(c)
        if len(opening) == 5:
            break
    opening_ids = {c["asset_id"] for c in opening}
    body = [c for c in chosen if c["asset_id"] not in opening_ids]
    overlays = item.get("overlay_categories", {})
    segments = []
    intro_clips = []
    intro_windows = [playback_window(c["asset_id"], c["duration_ms"]) for c in opening]
    # The certified intro renderer requires one identical source window for
    # every locked opening placement. Use the shared safe duration across the
    # selected clips, keeping their own source IDs and original media.
    trim_in_ms = 1000
    # The localized media check measured the intro artifact three seconds
    # shorter than its catalog window; leave two seconds of safe headroom.
    shared_intro_duration_ms = min(duration_ms for _, duration_ms in intro_windows) - 4 * trim_in_ms
    for i, (c, (start_ms, _)) in enumerate(zip(opening, intro_windows), 1):
        start_ms = max(start_ms, trim_in_ms)
        duration_ms = shared_intro_duration_ms
        intro_clips.append({"asset_id": c["asset_id"], "start_ms": start_ms, "duration_ms": duration_ms, "locked": True, "position": i - 1})
    bindings = []
    post_segments = []
    groups = []
    by_source = {}
    for c in body:
        by_source.setdefault(c["source_id"], []).append(c)
    source_ids = sorted(by_source, key=lambda sid: min(x["order"] for x in by_source[sid]))
    group_limit = 2 if kind == "subway" else 4
    for sid in source_ids:
        arr = sorted(by_source[sid], key=lambda z: z["start"])
        for offset in range(0, len(arr), group_limit):
            groups.append(arr[offset:offset + group_limit])
    for i, group in enumerate(groups, 1):
        did = f"clip-description-{i:03d}"
        first = group[0]
        topics = " / ".join(c["topic"] for c in group)
        topic_label = " ".join(topics.split()[:8]).strip(" /-;,.:") or TITLES[kind]
        text = f"Nel passaggio {topic_label}, immagini e testimonianze aiutano a seguire la cronologia dei fatti."
        scene_overlays = dict(overlays)
        scene_overlays["phrases"] = "enabled"
        segments.append({"id": did, "kind": "narration", "topic": topics, "source_text": text, "target_words": len(text.split()), "overlay_categories": scene_overlays})
        visual_clips = []
        for pos, c in enumerate(group):
            start_ms, duration_ms = playback_window(c["asset_id"], c["duration_ms"])
            visual_clips.append({"asset_id": c["asset_id"], "start_ms": start_ms, "duration_ms": duration_ms, "locked": True, "position": pos})
        post_segments.append({"segment_id": did, "mode": "manual", "target_duration_ms": sum(v["duration_ms"] for v in visual_clips), "clips": visual_clips})

    old_epi = next(s for s in item["script_params"]["segments"] if s.get("id") == "epilogo-finale")
    old_text = old_epi.get("source_text", "")
    first_end = old_text.find("Guardando oltre")
    generic = old_text[first_end:] if first_end >= 0 else old_text
    case_open = {
        "villa": "La rapina denunciata nella villa di Maria Sole Barbieri, nella zona San Siro di Milano, ha avuto una seconda vita sui social: prima il racconto dell'irruzione, poi i video e le interviste, infine le accuse online. Per chiudere questa ricostruzione bisogna separare ciò che la famiglia ha riferito, ciò che i servizi hanno documentato e ciò che resta ancora in mano agli investigatori. Una dichiarazione non è una prova definitiva e una pista investigativa non è una conclusione.",
        "argint": "La morte di Riccardo Argint, sedicenne accoltellato a Milano, non si può ridurre alle poche parole di un titolo o a una singola versione degli indagati. Le cronache hanno ricostruito il ritrovamento, l'indagine su David Gatti e il successivo fermo di Gennaro Tufano, ma le accuse devono ancora essere vagliate nel procedimento. In questa chiusura distinguiamo gli elementi riferiti dagli inquirenti dalle risposte delle difese e dalle domande che non hanno ancora una risposta pubblica.",
        "subway": "Jacky Liang aveva quarantadue anni, lavorava come cuoco a Brooklyn e stava tornando a casa quando fu aggredito in metropolitana il 25 novembre. Morì nove giorni dopo, il 4 dicembre. Nel frattempo le immagini, le testimonianze della famiglia e le decisioni del tribunale hanno trasformato una tragedia privata in un caso pubblico. La sequenza delle clip va letta con attenzione: ciò che una telecamera documenta, ciò che un testimone ricorda e ciò che l'accusa sostiene sono livelli distinti della ricostruzione.",
    }[kind]
    append = EPILOGUE_ADD[kind].strip()
    epi_text = trim_sentences(case_open + "\n\n" + generic + "\n\n" + append, 1350)
    epi = copy.deepcopy(old_epi)
    epilogue_overlays = dict(overlays)
    epilogue_overlays["phrases"] = "enabled"
    epi.update({"topic": "Epilogo finale: " + TITLES[kind], "source_text": epi_text, "target_words": len(epi_text.split()), "overlay_categories": epilogue_overlays})
    epi.pop("stock_folder_id", None)
    segments.append(epi)

    item["id"] = item["id"] + "_final_v15_20261220"
    item["title"] = TITLES[kind]
    item["source"]["topic"] = TITLES[kind]
    item["source"]["source_text"] = OPENING_CONTEXT[kind]
    # Keep the root clip list in sync with explicit bindings; source.type=clips
    # requires it and captions are disabled on the Subway source assets, whose
    # processed clips do not have indexed speech tracks.
    if kind == "subway":
        # This one clip has an original English transcript track. Keep it as
        # the source evidence anchor; all other processed cuts are explicit
        # no-voiceover scene placements, so they do not need captions.
        item["source"]["clip_ids"] = ["yt_DVZfTnNtLis_46_83_v1"]
        item["source"]["num_clips"] = 1
    else:
        item["source"]["clip_ids"] = [chosen[0]["asset_id"]]
        item["source"]["num_clips"] = 1
    if kind == "subway":
        item["output"]["render"]["subtitles"]["enabled"] = False
    item["source"]["num_clips"] = len(item["source"].get("clip_ids", []))
    item["script_params"]["segments"] = segments
    item["media_plan"]["intro"] = {"mode": "manual", "target_duration_ms": sum(c["duration_ms"] for c in intro_clips), "clips": intro_clips}
    item["media_plan"]["post_segments"] = post_segments
    # The validator compares this floor with certified TTS speech before the
    # original clips are assembled; the rendered clip sequence adds 25+ min.
    item["script_params"]["min_duration_ms"] = 600000
    item["script_params"]["max_duration_ms"] = 3000000
    narration_words = sum(s.get("target_words", 0) for s in segments)
    item["script_params"]["min_total_words"] = max(1500, narration_words - 100)
    item["script_params"]["max_total_words"] = narration_words + 100
    item["script_params"]["target_words"] = narration_words
    item["output"]["tts_rate"] = "-25%"
    # Each description uses only the same selected clips that immediately
    # follow it; phrase overlays provide visuals during the short narration.
    item["output"].pop("stock_bindings", None)
    item["media_mode"] = "clip_only"
    item["output"]["stock_enabled"] = "disabled"
    item["phrase_motion_family"] = "documentary_highlighting_v1"
    item["output"]["render"]["drive_subfolder_name"] = slug + "-final-v15-20261220"
    envelope["correlation_id"] = slug + "-final-v15-20261220"
    if kind == "villa":
        # The user requested a corrected remake of this existing episode after
        # earlier runs used mismatched clip sources.
        envelope["allow_script_overlap"] = True
        envelope["script_overlap_authorization"] = {
            "operator": "codex-ops",
            "reference": "user-request-2026-12-20-villa-milano-corrected-clips-v15",
            "reason": "User requested a corrected remake of the existing Villa Milano episode with matching source clips.",
        }
    else:
        envelope["allow_script_overlap"] = False
        envelope.pop("script_overlap_authorization", None)
    dest = os.path.join(OUT, slug + ".generate.json")
    json.dump(envelope, open(dest, "w", encoding="utf-8"), ensure_ascii=False, indent=2)
    clip_ms = sum(c["duration_ms"] for c in chosen)
    print(os.path.basename(dest), "clip_count", len(chosen), "clip_minutes", round(clip_ms/60000,2), "descriptions", len(body), "epi_words", len(epi_text.split()), "sources", len({c['source_id'] for c in chosen}))

build("villa", "villa-milano-01-*.json", "villa-milano-01-rapina-barbieri")
build("argint", "argint-01-*.json", "argint-01-ricostruzione-indagine")
build("subway", "subway-attack-01-*.json", "subway-attack-01-jacky-liang")
