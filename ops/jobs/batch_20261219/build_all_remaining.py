#!/usr/bin/env python3
"""Build ALL remaining 19 longform payloads (Sauce Walka 4, Argint 5, Villa Milano 5, Subway 5)
plus write the ordered 22-job queue_manifest.json for queue_runner.py.

Automatically filters out NO_SPEECH / invalid clips via /api/script/preflight!
Every payload: 30-45 min, @rapdailyofficial style, rounded borders, bgm6, NO noise,
all 11 overlay_categories disabled, duration_ms on every cap-XX, <=98 segs, final_job=true.
"""
import copy
import json
import os
import subprocess
import urllib.request
from pathlib import Path

SCRATCH = Path("/home/pierone/.gemini/antigravity-cli/brain/a6b18a95-c47b-4cbd-9bcf-127d893eab33/scratch")
TEMPLATE = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/garlasco_updates_serie5_20261218/payloads/garlasco-upd-02-garofano-interrogatorio-pavia.generate.json")
OUT_ROOT = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/batch_20261219")
PAYLOAD_DIR = OUT_ROOT / "payloads"
PAYLOAD_DIR.mkdir(parents=True, exist_ok=True)

DISABLED_CATS = {
    "phrases": "disabled", "images": "disabled", "numbers": "disabled",
    "quotes": "disabled", "brand_text": "disabled", "maps": "disabled",
    "charts": "disabled", "recaps": "disabled", "titles": "disabled",
    "bullets": "disabled", "entities": "disabled",
}
EFFECTS = [
    [{"type": "vignette", "amount": 0.18, "radius": 0.85, "softness": 0.6}],
    [{"type": "chromatic_aberration", "amount": 3}],
    [{"type": "scanlines", "amount": 0.14, "wavelength": 0.022}],
]

EN_LEADS = [
    "Then the stakes shifted fast, and nobody in the room expected what came out next.",
    "Hours later, the tone changed completely, turning a quiet story into a full showdown.",
    "Then came the exact detail that set every comment section on fire within minutes.",
    "The very next day, the other side came straight back with an answer of its own.",
    "Wait until you hear what came out right after the cameras kept rolling in studio.",
    "Behind the scenes, the timeline and the records started telling a very different story.",
    "Even former allies started speaking out on camera once this clip hit the web.",
    "And through all the noise online, the real legal pressure never stopped building quietly.",
    "Two days later, screenshots and receipts started making rounds across every feed online.",
    "Listen to how calmly this line landed before the whole internet lost its mind.",
    "That single sentence split the entire timeline in half before the afternoon ended.",
    "At that point, going silent looked even louder than putting out another viral response.",
]
IT_LEADS = [
    "Poi il quadro cambia all'improvviso e nessuno si aspettava la mossa successiva.",
    "Poche ore dopo il tono diventa durissimo e la vicenda esplode davanti a tutti.",
    "Qui arriva il dettaglio esatto che ha acceso i commenti nel giro di pochi minuti.",
    "Il giorno dopo arriva la risposta diretta, punto per punto, senza giri di parole.",
    "Ascolta cosa emerge subito dopo quando le telecamere restano ancora accese in studio.",
    "Dietro le quinte le date e i fatti raccontano una storia molto diversa dalle voci.",
    "A quel punto anche chi era rimasto in silenzio inizia a prendere posizione chiaramente.",
    "Mentre online cresce il rumore, la pressione reale continua a salire sotto traccia.",
    "Nel giro di quarantotto ore iniziano a girare dettagli che cambiano ogni lettura.",
    "Questa frase spacca in due il dibattito ancora prima che finisca la giornata.",
    "Chi guarda con attenzione nota subito la contraddizione rispetto a quanto detto prima.",
    "Da questo momento smette di essere solo una polemica e diventa un caso vero.",
]

EN_EPI_TAIL = (
    " Look past the viral five-second edits and the full sequence tells a much sharper story. "
    "First comes the headline moment designed to trigger instant outrage. Then come the missing dates, the unanswered questions, and the real-world stakes waiting quietly off camera. "
    "In the comments, viewers always split fast between people reacting emotionally to the loudest clip and people asking for the complete timeline before picking a side. "
    "Notice the pattern across every case like this: whenever hard facts take time to surface, speculation fills the gap within hours, and once a rumor gets repeated ten thousand times, people treat it like a settled verdict. "
    "Yet time and paperwork almost always move slower than social media. "
    "Compare both angles honestly: what the cameras clearly captured on record, and what still has no verified proof behind it. "
    "That gap between clip and confirmation is where the entire debate lives — and why this story refuses to fade out of the news cycle. "
    "Whether the next update brings real receipts or just another round of viral reactions, everybody watching knows the clock is still ticking. "
    "So drop your take in the comments below: what part of this timeline stood out to you the most, and what question do you still want answered?"
)
IT_EPI_TAIL = (
    " Guardando oltre le clip brevi e i titoli urlati, la sequenza completa racconta una storia molto più netta. "
    "Prima arriva il momento costruito per accendere subito la reazione del pubblico. Poi emergono le date precise, i passaggi rimasti sospesi e le conseguenze concrete fuori dallo studio. "
    "Nei commenti il pubblico si divide sempre tra chi reagisce d'istinto alla frase più forte e chi chiede di vedere tutti gli atti e la cronologia intera prima di giudicare. "
    "Il meccanismo è sempre lo stesso: quando la conferma richiede tempo, le voci riempiono il vuoto in poche ore, e basta ripeterle abbastanza volte perché qualcuno le scambi per certezze. "
    "Eppure i fatti verificabili si muovono sempre più lentamente dei social. "
    "Confrontando entrambe le letture senza tifoserie, la linea resta chiara: da una parte ciò che risulta nero su bianco o in diretta, dall'altra tutto ciò che non ha ancora una prova solida. "
    "È proprio dentro questo spazio tra dichiarazione e riscontro che la vicenda continua a tenere alta l'attenzione. "
    "Finché non arriverà il prossimo aggiornamento ufficiale con nuovi elementi concreti, la discussione resta aperta. "
    "Scrivi nei commenti cosa ti ha colpito di più in questa ricostruzione e quale domanda, secondo te, non ha ancora ricevuto una risposta vera."
)


def make_epilogue(lang: str, lead: str, min_words: int = 940, max_words: int = 1220) -> str:
    tail = EN_EPI_TAIL if lang == "en" else IT_EPI_TAIL
    txt = lead.strip() + tail
    while len(txt.split()) < min_words:
        txt += tail
    ws = txt.split()
    if len(ws) > max_words:
        txt = " ".join(ws[:max_words])
    return txt


def get_auth_token() -> str:
    out = subprocess.check_output(
        ["refactored/scripts/with-velox-auth", "bash", "-c", "printf %s \"$VELOX_ADMIN_TOKEN\""],
        cwd="/home/pierone/src/go-master/projects/Pyt/VeloxEditing",
    ).decode().strip()
    return out


def preflight_payload(payload: dict, tok: str) -> dict:
    data = json.dumps(payload).encode()
    req = urllib.request.Request(
        "http://127.0.0.1:8000/api/script/preflight",
        data=data,
        headers={"X-Velox-Admin-Token": tok, "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        return json.loads(e.read().decode())


def build_one(base, pool, tok, spec, eff_idx):
    slug = spec["slug"]
    lang = spec["lang"]
    title = spec["title"]
    topic = spec["topic"]
    epi_lead = spec["epi_lead"]
    leads = EN_LEADS if lang == "en" else IT_LEADS

    # Sort pool: prioritize clips whose title matches spec keywords, then longer duration
    kws = [k.lower() for k in spec.get("keywords", [])]
    def score_clip(c):
        t = (c.get("title") or "").lower()
        hits = sum(1 for k in kws if k in t)
        return (hits, int(c.get("duration_ms") or 0))

    candidates = sorted(pool, key=score_clip, reverse=True)
    # Rotate starting slice slightly per episode number for variety
    rot = (spec.get("ep_num", 1) - 1) * 5
    bad_ids = set()

    for attempt in range(10):
        avail = [c for c in candidates if c["asset_id"] not in bad_ids]
        if rot and len(avail) > rot + 40:
            avail = avail[rot:] + avail[:rot]
        # Pick up to 80 clips targeting 29-33 min of clip audio (so total video lands right in 35-43 min!)
        chosen = []
        total_ms = 0
        # 5 short intro clips (<= 20s preferred)
        intros = [c for c in avail if 7000 <= int(c["duration_ms"]) <= 20000][:5]
        if len(intros) < 5:
            intros = avail[:5]
        seen = {c["asset_id"] for c in intros}
        total_ms += sum(int(c["duration_ms"]) for c in intros)

        for c in avail:
            aid = c["asset_id"]
            if aid in seen:
                continue
            if len(chosen) >= 80 or total_ms >= 29 * 60 * 1000:
                break
            chosen.append(c)
            seen.add(aid)
            total_ms += int(c["duration_ms"])

        payload = copy.deepcopy(base)
        payload["correlation_id"] = f"{slug}-20261219"
        payload["final_job"] = True
        payload["force_refresh"] = False

        item = payload["items"][0]
        item["id"] = slug.replace("-", "_")
        item["project"] = f"{slug}-20261219"
        item["title"] = title
        item["language"] = lang
        item["media_mode"] = "mixed"
        item["overlay_categories"] = dict(DISABLED_CATS)
        item.pop("overlap_authorization", None)
        payload.pop("overlap_authorization", None)
        item["script_params"].pop("overlap_authorization", None)

        item["audio"]["voiceover_languages"] = [lang]
        item["audio"]["background_music"][0]["asset_id"] = "bgm6"
        item["output"]["languages"] = [lang]
        item["output"]["tts_rate"] = "+0%" if lang == "en" else "+10%"

        render = item["output"]["render"]
        render["enabled"] = True
        render["drive_folder_id"] = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
        render["drive_subfolder_name"] = f"{slug}-20261219"
        render["effects"] = EFFECTS[eff_idx % len(EFFECTS)]
        render["source_frame"] = {
            "border": {"width_px": 5, "color": "#EDEDED", "radius_px": 28},
            "stroke": {"width_px": 2, "color": "#FFFFFF"},
            "clip_radius_px": 22,
        }

        segs = []
        for idx, c in enumerate(intros, 1):
            segs.append({
                "id": f"intro-clip-{idx:02d}",
                "kind": "clip",
                "topic": (c.get("title") or f"Intro {idx}")[:60],
                "source_text": (c.get("title") or "").strip(),
                "clip_ids": [c["asset_id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(c["duration_ms"]),
                "overlay_categories": dict(DISABLED_CATS),
            })

        max_leads = max(0, 98 - len(intros) - len(chosen) - 1)
        lead_used = 0
        for idx, c in enumerate(chosen, 1):
            dur_ms = int(c["duration_ms"])
            if lead_used < max_leads and dur_ms >= 20000:
                base_lead = leads[lead_used % len(leads)]
                # Guarantee unique TTS text across every cap-XX (avoids conflicting voiceover source identity)
                topic_hint = (c.get("title") or "").strip().split()[:5]
                hint_txt = " ".join(w.strip(".,;:!?\"'") for w in topic_hint if w.strip(".,;:!?\"'"))
                if lang == "en":
                    lead = f"{base_lead} Point {lead_used+1}: {hint_txt}." if hint_txt else f"{base_lead} Here is moment {lead_used+1}."
                else:
                    lead = f"{base_lead} Punto {lead_used+1}: {hint_txt}." if hint_txt else f"{base_lead} Ecco il passaggio {lead_used+1}."
                segs.append({
                    "id": f"cap-{lead_used+1:02d}",
                    "kind": "narration",
                    "topic": (c.get("title") or f"Chapter {idx}")[:60],
                    "source_text": lead,
                    "target_words": len(lead.split()),
                    "duration_ms": dur_ms,
                    "clip_ids": [c["asset_id"]],
                    "overlay_categories": dict(DISABLED_CATS),
                })
                lead_used += 1
            segs.append({
                "id": f"clip-{idx:02d}",
                "kind": "clip",
                "topic": (c.get("title") or f"Clip {idx}")[:60],
                "source_text": (c.get("title") or "").strip(),
                "clip_ids": [c["asset_id"]],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": dur_ms,
                "overlay_categories": dict(DISABLED_CATS),
            })

        epi_text = make_epilogue(lang, epi_lead)
        epi_w = len(epi_text.split())
        segs.append({
            "id": "epilogo-finale",
            "kind": "narration",
            "topic": "Conclusion & Open Question" if lang == "en" else "Conclusioni e domanda finale",
            "source_text": epi_text,
            "target_words": epi_w,
            "overlay_categories": dict(DISABLED_CATS),
        })

        all_cids = [c["asset_id"] for c in intros + chosen]
        target_w = sum(s["target_words"] for s in segs)
        item["source"]["clip_ids"] = all_cids
        item["source"]["num_clips"] = len(all_cids)
        item["source"]["topic"] = topic
        item["source"]["source_text"] = epi_lead[:400]
        item["script_params"]["target_words"] = target_w
        item["script_params"]["min_words"] = int(target_w * 0.8)
        item["script_params"]["segments"] = segs

        pf = preflight_payload(payload, tok)
        if pf.get("ok"):
            out_path = PAYLOAD_DIR / f"{slug}.generate.json"
            out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
            est_m = total_ms / 60000.0 + target_w / 150.0
            print(f"OK   {slug:48s} | {len(all_cids)} clips ({total_ms/60000:.1f}m) | {len(segs)} segs | ~{est_m:.1f}m | eff={render['effects'][0]['type']}")
            return str(out_path)

        # Strip bad assets reported by preflight and retry automatically!
        new_bad = set()
        for a in (pf.get("assets") or []):
            if not a.get("ok"):
                new_bad.add(a["clip_id"])
        if not new_bad:
            print(f"FAIL {slug}: {pf.get('errors')[:3] if pf.get('errors') else pf}")
            return None
        bad_ids |= new_bad
        print(f"  retry {attempt+1} {slug}: dropped {len(new_bad)} bad clips ({len(bad_ids)} total dropped)")

    print(f"FAIL {slug}: exceeded retries")
    return None


SPECS = [
    # --- 4 Sauce Walka News ENG ---
    {"slug": "sauce-walka-01-memphis-westin-ambush", "lang": "en", "ep_num": 1, "pool": "sauce_walka_pool.json",
     "keywords": ["sauce walka", "memphis", "sayso", "westin", "shoot"],
     "title": "Sauce Walka Memphis Ambush: Sayso P Killed, Leg Shot & The Full Timeline",
     "topic": "The March 22, 2025 ambush outside the Westin Hotel in Memphis that killed Sayso P and wounded Sauce Walka.",
     "epi_lead": "On March twenty-second, twenty twenty-five, outside the Westin Hotel in Memphis, gunfire changed everything for The Sauce Factory in seconds. Sayso P lost his life; Sauce Walka took a shot to the leg and survived to speak on camera about what really happened that night."},
    {"slug": "sauce-walka-02-dandridge-brown-manhunt", "lang": "en", "ep_num": 2, "pool": "sauce_walka_pool.json",
     "keywords": ["dandridge", "brown", "arrest", "marshals", "clarksville", "houston"],
     "title": "Suspect Found Dead In Houston & Second Arrest In Clarksville: Sauce Walka Case Update",
     "topic": "The federal manhunt after the Memphis ambush: suspect Jayden Dandridge found killed in Houston and Kevin L. Brown arrested in Clarksville, Tennessee.",
     "epi_lead": "Within weeks of Memphis, the investigation stretched across three states. Suspect Jayden Dandridge was found dead in Houston before investigators could ever put him in a courtroom, and U.S. Marshals closed in on second suspect Kevin L. Brown in Clarksville, Tennessee."},
    {"slug": "sauce-walka-03-tsf-federal-pressure-raid", "lang": "en", "ep_num": 3, "pool": "sauce_walka_pool.json",
     "keywords": ["traffick", "federal", "indict", "raid", "sauce lean", "tsf"],
     "title": "Federal Heat On The Sauce Factory: Indictments, Raids & Pressure Inside TSF",
     "topic": "Federal indictments, raids, and ongoing legal pressure surrounding Sauce Walka, Sauce Lean, and The Sauce Factory in Houston.",
     "epi_lead": "Even before the Memphis shooting faded from the headlines, federal pressure around The Sauce Factory kept stacking up. Court filings, arrests, and viral jail-call commentary turned Houston's loudest independent collective into one of the most closely watched rap cases in America."},
    {"slug": "sauce-walka-04-akademiks-independence-2026", "lang": "en", "ep_num": 4, "pool": "sauce_walka_pool.json",
     "keywords": ["akademiks", "interview", "cybertruck", "money", "label", "independent"],
     "title": "Sauce Walka Speaks Out In 2026: Akademiks, Independence & What Comes Next For TSF",
     "topic": "Sauce Walka's recent interviews with Akademiks and commentators on staying independent, surviving the ambush, and navigating 2026.",
     "epi_lead": "Sitting down for longform interviews in twenty twenty-six, Sauce Walka pushed the same message he started with: stay independent, trust nobody blindly, and survive long enough to tell your own story. Still, every time his name trends, legal rumors and street talk collide right back on the front page."},

    # --- 5 Riccardo Argint ITA ---
    {"slug": "argint-01-saggezza-vita-reale", "lang": "it", "ep_num": 1, "pool": "argint_pool.json",
     "keywords": ["argint", "riccardo", "vita", "tempo", "scelte"],
     "title": "Riccardo Argint: Le Verità Scomode Su Tempo, Scelte E Vita Reale",
     "topic": "Riflessioni dirette di Riccardo Argint su disciplina quotidiana, gestione del tempo e scelte decisive nella vita reale.",
     "epi_lead": "Quando Riccardo Argint va dritto al punto, elimina ogni alibi. Non conta ciò che prometti nei momenti facili, ma la coerenza delle scelte ripetute ogni singolo giorno quando nessuno guarda."},
    {"slug": "argint-02-soldi-lavoro-indipendenza", "lang": "it", "ep_num": 2, "pool": "argint_pool.json",
     "keywords": ["soldi", "lavoro", "economia", "azienda", "guadagn"],
     "title": "Riccardo Argint: Soldi, Lavoro E Perché La Vera Indipendenza Ha Un Prezzo",
     "topic": "Analisi senza filtri di Riccardo Argint su lavoro, denaro, indipendenza economica e trappole moderne.",
     "epi_lead": "Sui soldi e sul lavoro Riccardo Argint smonta le scorciatoie che vendono online ogni giorno. La libertà economica nasce da competenze vere, pazienza e gestione lucida del rischio, mai dall'illusione del colpo veloce."},
    {"slug": "argint-03-psicologia-relazioni-rispetto", "lang": "it", "ep_num": 3, "pool": "argint_pool.json",
     "keywords": ["rispetto", "persone", "relazioni", "amicizia", "mente", "psicol"],
     "title": "Riccardo Argint: Rispetto, Relazioni E Come Riconoscere Chi Ti Frena Davvero",
     "topic": "Riccardo Argint analizza dinamiche umane, rispetto, confini personali e relazioni tossiche.",
     "epi_lead": "Nel modo in cui parla di rispetto e relazioni, Riccardo Argint mette davanti a uno specchio le abitudini più diffuse: restare dove non si cresce, cercare conferme esterne e confondere l'abitudine con la lealtà."},
    {"slug": "argint-04-disciplina-silenzio-focus", "lang": "it", "ep_num": 4, "pool": "argint_pool.json",
     "keywords": ["disciplina", "silenzio", "focus", "abitudini", "forza"],
     "title": "Riccardo Argint: Disciplina, Silenzio E Costruzione Di Una Mente Lucida",
     "topic": "Le lezioni pratiche di Riccardo Argint su concentrazione, autocontrollo e capacità di restare freddi sotto pressione.",
     "epi_lead": "Il filo rosso di Riccardo Argint torna sempre sullo stesso principio: meno rumore, più direzione. Chi impara a reggere il silenzio e la pressione senza reagire d'impulso guadagna un vantaggio enorme sul lungo periodo."},
    {"slug": "argint-05-sistema-liberta-critica", "lang": "it", "ep_num": 5, "pool": "argint_pool.json",
     "keywords": ["sistema", "libert", "italia", "societ", "verit"],
     "title": "Riccardo Argint: Sistema, Società E Come Restare Liberi In Un Mondo Che Corre",
     "topic": "Uno sguardo critico di Riccardo Argint su società moderna, consumi, informazione e autonomia individuale.",
     "epi_lead": "Chiudendo il percorso sulle idee di Riccardo Argint, resta una domanda concreta: quanta parte delle nostre decisioni nasce davvero da noi, e quanta viene spinta dal rumore continuo che ci circonda ogni giorno?"},

    # --- 5 Villa Milano ITA ---
    {"slug": "villa-milano-01-architettura-storia", "lang": "it", "ep_num": 1, "pool": "villa_milano_pool.json",
     "keywords": ["villa", "milano", "storia", "palazzo", "architet"],
     "title": "Villa Milano: Storia, Architettura E I Dettagli Nascosti Dietro Le Facciate",
     "topic": "Viaggio tra le ville e i palazzi storici di Milano, tra architettura d'autore e memorie urbane.",
     "epi_lead": "Dietro ogni cancello storico di Milano si nasconde una storia diversa fatta di architettura, scelte urbanistiche e famiglie che hanno cambiato il volto della città."},
    {"slug": "villa-milano-02-mercato-immobiliare-lusso", "lang": "it", "ep_num": 2, "pool": "villa_milano_pool.json",
     "keywords": ["milano", "casa", "lusso", "euro", "milion", "mercato"],
     "title": "Villa Milano: Quanto Costa Davvero Il Lusso Immobiliare Nel Cuore Della Città",
     "topic": "Prezzi, quartieri esclusivi e retroscena del mercato delle ville e residenze di lusso a Milano.",
     "epi_lead": "Il mercato di lusso milanese corre con regole sue: pochi immobili iconici, domanda internazionale fortissima e cifre che raccontano molto più di una semplice compravendita."},
    {"slug": "villa-milano-03-design-interni-dettagli", "lang": "it", "ep_num": 3, "pool": "villa_milano_pool.json",
     "keywords": ["design", "interni", "villa", "camera", "salone", "spazio"],
     "title": "Villa Milano: Design, Interni E Le Scelte Che Trasformano Una Casa In Icona",
     "topic": "Come luce, materiali, spazi e design italiano definiscono il carattere delle ville milanesi.",
     "epi_lead": "Quando si entra in una residenza di pregio a Milano non è la metratura a restare impressa, ma la proporzione tra luce, materiali e silenzio nel mezzo della metropoli."},
    {"slug": "villa-milano-04-quartieri-esclusivi-lombardia", "lang": "it", "ep_num": 4, "pool": "villa_milano_pool.json",
     "keywords": ["lombardia", "quartiere", "zona", "milano", "parco"],
     "title": "Villa Milano: I Quartieri Più Riservati E Il Confronto Con La Lombardia",
     "topic": "Dalle vie più riservate di Milano alle ville immerse nel verde lombardo: due modi opposti di vivere il prestigio.",
     "epi_lead": "Da un lato il centro storico di Milano con i suoi cortili nascosti; dall'altro la privacy totale delle grandi ville lombarde. La scelta tra i due mondi dipende da ciò che si cerca davvero: velocità o quiete."},
    {"slug": "villa-milano-05-futuro-citta-investimenti", "lang": "it", "ep_num": 5, "pool": "villa_milano_pool.json",
     "keywords": ["futuro", "milano", "progetto", "nuov", "citt"],
     "title": "Villa Milano: Il Futuro Dell'Abitare E Dove Si Sta Spostando Il Valore",
     "topic": "Nuovi progetti, trasformazione urbana e dove si concentrerà il valore immobiliare a Milano nei prossimi anni.",
     "epi_lead": "Milano cambia più velocemente di qualsiasi altra città italiana: i cantieri di oggi disegnano la mappa del valore dei prossimi dieci anni, ridisegnando confini e quartieri simbolo."},

    # --- 5 Subway Attack ENG ---
    {"slug": "subway-attack-01-nyc-rush-hour-flashpoints", "lang": "en", "ep_num": 1, "pool": "subway_pool.json",
     "keywords": ["subway", "nyc", "new york", "train", "platform"],
     "title": "NYC Subway Attacks: Inside The Rush-Hour Flashpoints Catching Commuters Off Guard",
     "topic": "Breaking down high-tension New York subway incidents, station flashpoints, and commuter safety debates.",
     "epi_lead": "For millions of commuters, stepping onto a subway platform is supposed to be routine. Yet the clips compiled in this report show how fast an ordinary ride can spiral into chaos with nowhere to step back."},
    {"slug": "subway-attack-02-security-cameras-response", "lang": "en", "ep_num": 2, "pool": "subway_pool.json",
     "keywords": ["camera", "police", "nypd", "arrest", "security", "suspect"],
     "title": "Caught On Platform Cameras: How Police Track Subway Suspects After Viral Incidents",
     "topic": "How surveillance cameras, transit alerts, and rapid NYPD response play out after major subway incidents.",
     "epi_lead": "Once a subway clip goes viral, the second clock starts immediately: tracking suspects through station cameras, piecing together witness accounts, and answering why response times vary wildly from line to line."},
    {"slug": "subway-attack-03-bystanders-heroism-tension", "lang": "en", "ep_num": 3, "pool": "subway_pool.json",
     "keywords": ["fight", "attack", "people", "passenger", "man", "woman"],
     "title": "When Commuters Step In: Bystander Reactions Inside New York's Most Tense Rides",
     "topic": "Inside the split-second decisions commuters make when confrontations erupt inside crowded subway cars.",
     "epi_lead": "In a crowded train car between stations, every bystander faces the same impossible calculation in less than a second: step back and record, try to de-escalate, or physically intervene before someone gets hurt."},
    {"slug": "subway-attack-04-policy-mental-health-debate", "lang": "en", "ep_num": 4, "pool": "subway_pool.json",
     "keywords": ["city", "mayor", "law", "repeat", "street", "crime"],
     "title": "Why Transit Crime Keeps Exploding: The Policy Debate Behind Every Subway Headline",
     "topic": "The political and legal debate over repeat offenders, transit policing, and mental health resources in New York City.",
     "epi_lead": "Every time another subway headline dominates the evening news, the same fight erupts at City Hall: more officers on platforms, tougher rules on repeat arrests, or deeper intervention before a crisis ever enters the turnstiles."},
    {"slug": "subway-attack-05-commuter-safety-survival-guide", "lang": "en", "ep_num": 5, "pool": "subway_pool.json",
     "keywords": ["safe", "night", "station", "subway", "train"],
     "title": "Late-Night Subway Reality Check: What Frequent Riders Watch For Every Single Day",
     "topic": "How late-night riders read platform awareness, distance, and exit paths across busy urban transit lines.",
     "epi_lead": "Ask anyone who rides the train after midnight and you hear the same quiet rules: stay aware of your surroundings, keep distance from the edge, know which car has the conductor, and leave before tension boils over."},
]


def main():
    base = json.loads(TEMPLATE.read_text())
    tok = get_auth_token()
    pool_cache = {}
    built = []

    for i, spec in enumerate(SPECS):
        pn = spec["pool"]
        if pn not in pool_cache:
            pool_cache[pn] = json.loads((SCRATCH / pn).read_text())
        out_path = build_one(base, pool_cache[pn], tok, spec, i)
        if out_path:
            built.append({"slug": spec["slug"], "payload": out_path, "status": "pending", "retries": 0})

    # Prepend the 3 Boosie vs Fredo Bang payloads (Ep.01 already running!)
    boosie_dir = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/boosie_fredo_rapdaily_20261219/payloads")
    manifest = [
        {
            "slug": "boosie-fredo-01-family-ban-tbg-chain",
            "payload": str(boosie_dir / "boosie-fredo-01-family-ban-tbg-chain.generate.json"),
            "status": "running",
            "job_id": "job_1797706140096438760_ff02a71b",
            "retries": 0,
        },
        {
            "slug": "boosie-fredo-02-80k-loan-vladtv-war",
            "payload": str(boosie_dir / "boosie-fredo-02-80k-loan-vladtv-war.generate.json"),
            "status": "pending",
            "retries": 0,
        },
        {
            "slug": "boosie-fredo-03-gee-money-baton-rouge-legacy",
            "payload": str(boosie_dir / "boosie-fredo-03-gee-money-baton-rouge-legacy.generate.json"),
            "status": "pending",
            "retries": 0,
        },
    ] + built

    mpath = OUT_ROOT / "queue_manifest.json"
    mpath.write_text(json.dumps(manifest, indent=2, ensure_ascii=False))
    print(f"\nWrote {mpath}: {len(manifest)} total jobs in ordered queue!")


if __name__ == "__main__":
    main()
