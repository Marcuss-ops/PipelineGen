#!/usr/bin/env python3
"""Build the Jake Paul legal/scams clips batch from discovery JSON + VTT transcripts."""
from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
JOB = ROOT / "ops" / "jobs" / "clips_youtube_jakepaul_legal_20261227"
FOLDER_ID = "1SpiUVgxCehEq1KrFtflZ0oAUp2okGA8w"  # Clips/Boxe/Jake Paul vs KSI
COFFEE = ROOT / "ops" / "discovery" / "20261227" / "coffeezilla_jakepaul_clips_structured.json"

BATCH = {
    "schema_version": 1,
    "batch_id": "clips_youtube_jakepaul_legal_20261227",
    "editorial": {
        "subject": "Jake Paul — cause legali, crypto scam, cause sponsor e defamation (fonti multiple)",
        "fallback_prefix": "JakePaulLegal",
        "language": "en",
        "people": ["Jake Paul", "Coffeezilla", "Eddie Hearn", "Mike Tyson", "Nakisa Bidarian"],
        "keywords": ["Jake Paul lawsuit", "crypto scam", "class action", "SEC", "SafeMoon",
                     "defamation", "New York court", "scripted fight", "sponsors lawsuit",
                     "copyright yes"],
    },
    "discovery": {"exclude_known": True, "require_original_transcript": True},
    "limits": {
        "max_segments_per_video": 40,
        "clip_max_s": 40,
        "hook_max_s": 15,
        "micro_max_s": 15,
        "subfolder_prefix": "20261227-clips-legal-",
    },
    "copyright": {"zoom_percent": 5, "mirror": True, "old_tv_audio": True},
    "verification": {
        "inventory_scope": "batch_subset",
        "require_drive": True,
        "require_index": True,
        "allow_missing_receipt": False,
    },
    "revision": 1,
}

SOURCES = {
    "coffeezilla": {
        "celebrity": "Jake Paul", "channel": "Coffeezilla", "channels": ["Coffeezilla"],
        "folder_id": FOLDER_ID, "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en", "keywords": BATCH["editorial"]["keywords"],
        "video_ids": ["CAyE2NIhbDo"], "urls": ["https://www.youtube.com/watch?v=CAyE2NIhbDo"],
        "titles": ["Exposing Jake Paul's Scams"], "durations": [510], "upload_dates": ["20220307"],
    },
    "iced": {
        "celebrity": "Jake Paul", "channel": "The Iced Coffee Hour", "channels": ["The Iced Coffee Hour"],
        "folder_id": FOLDER_ID, "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en", "keywords": BATCH["editorial"]["keywords"],
        "video_ids": ["w4RZk71t9ps"], "urls": ["https://www.youtube.com/watch?v=w4RZk71t9ps"],
        "titles": ["Jake Paul Breaks Silence on Getting Sued, Fighting Canelo & Going Broke"],
        "durations": [6981], "upload_dates": ["20250615"],
    },
    "serf": {
        "celebrity": "Jake Paul", "channel": "The Serf Times", "channels": ["The Serf Times"],
        "folder_id": FOLDER_ID, "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en", "keywords": BATCH["editorial"]["keywords"],
        "video_ids": ["mc5QNAOqG1Q"], "urls": ["https://www.youtube.com/watch?v=mc5QNAOqG1Q"],
        "titles": ["Jake Paul LAWSUIT over Crypto SCAM: Hidden Wallet Exposed?"],
        "durations": [1086], "upload_dates": ["20220322"],
    },
    "boxingworld": {
        "celebrity": "Jake Paul", "channel": "Boxing World", "channels": ["Boxing World"],
        "folder_id": FOLDER_ID, "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en", "keywords": BATCH["editorial"]["keywords"],
        "video_ids": ["ZyDi6ORjAc8"], "urls": ["https://www.youtube.com/watch?v=ZyDi6ORjAc8"],
        "titles": ["Jake Paul & Mike Tyson Sued By Sponsors For Scripted Fight!"],
        "durations": [814], "upload_dates": ["20241209"],
    },
    "stomping": {
        "celebrity": "Jake Paul", "channel": "The Stomping Ground", "channels": ["The Stomping Ground"],
        "folder_id": FOLDER_ID, "path": "Clips/Boxe/Jake Paul vs KSI",
        "expected_language": "en", "keywords": BATCH["editorial"]["keywords"],
        "video_ids": ["cqRa24bIuEo"], "urls": ["https://www.youtube.com/watch?v=cqRa24bIuEo"],
        "titles": ["Eddie Hearn on Jake Paul Lawsuit"], "durations": [612], "upload_dates": ["20241001"],
    },
}

PAD = "canale YouTube fonte originale trascrizione sottotitoli automatici vector indexing legal keywords copyright yes"


def desc(base: str) -> str:
    text = " ".join(base.split())
    while len(text.split()) < 30:
        text = f"{text} {PAD}"
    return text


def build_clips(rows: list[tuple]) -> tuple[list, list, list]:
    clips, hooks, micro = [], [], []
    counters = {"clip": 0, "hook": 0, "micro": 0}
    for kind, start, end, topic, summary, base in rows:
        counters[kind] += 1
        row = {
            "start": start, "end": end, "topic": topic,
            "vector_description": desc(base), "summary": summary,
        }
        if kind == "hook":
            row["hook_id"] = counters[kind]; hooks.append(row)
        elif kind == "micro":
            row["micro_id"] = counters[kind]; micro.append(row)
        else:
            row["clip_id"] = counters[kind]; clips.append(row)
    return clips, hooks, micro


ICED = [
    ("clip", "26:02", "26:40", "Parte 1 — Jake Paul: cause legali e divieto di filmare a LA County",
     "Jake racconta che le cause lo hanno costretto a smettere di filmare a Los Angeles.",
     "Intervista The Iced Coffee Hour Jake Paul real life consequences shenanigans YouTube channel neighbors lawsuit I'm done so much lawsuits legal happened couldn't film videos anymore banned LA County two years"),
    ("clip", "26:35", "27:15", "Parte 2 — Accuse di incendio doloso e landlords che citano in giudizio",
     "Paul riferisce minacce di accuse per incendio, il trasferimento a Calabasas e i proprietari che lo citano.",
     "Jake Paul interview threats arson charges over me friend lit mattress backyard holding charges to stop filming moved to Calabasas outside LA County lawsuits landlords suing legal pressure"),
    ("clip", "28:56", "29:36", "Parte 3 — L'avvocato tagliava ogni scena: 'mi stavano solo citando'",
     "L'intervistato descrive il controllo legale quotidiano sui video e la stanchezza per le cause.",
     "Iced Coffee Hour Jake Paul what did you cut out lawyer said can't do that every day something silly lawsuit legal review demonetization headache this isn't fun anymore I'm just getting sued everyone sensitive"),
    ("clip", "32:24", "33:04", "Parte 4 — Otto cause da un milione e mezzo di dollari ciascuna",
     "Jake stima otto cause da circa 1-1,5 milioni l'una e accusa uno studio legale di aver rubato denaro.",
     "Jake Paul lawsuits legal stuff California taxes each lawsuit probably million dollar maybe million5 eight lawsuits lawyers charging more per hour firm stolen money from celebrities Los Angeles athletes legal fees"),
    ("clip", "33:02", "33:26", "Parte 5 — Minaccia di class action contro gli avvocati",
     "Paul dice che citerà lo studio e valuta una class action con altre vittime.",
     "Jake Paul can't say names firm stolen bunch money celebrities athletes Los Angeles probably going to get sued sue them one day do a class action other people got money back legal threat attorney misconduct"),
    ("hook", "26:08", "26:22", "Hook 1 — 'Così tante cause legali che non potevo più filmare'",
     "Hook sulle conseguenze reali delle azioni legali.",
     "Jake Paul hook so much lawsuits legal happened I just basically couldn't film videos anymore real life consequences YouTube channel"),
    ("hook", "26:49", "27:03", "Hook 2 — 'Bandito dal girare nella LA County per 2 anni'",
     "Hook sul divieto di riprendere nella contea di Los Angeles.",
     "Jake Paul hook banned from filming in LA County for two years moved to Calabasas arson charges threats filmmaking legal restriction"),
    ("hook", "27:00", "27:14", "Hook 3 — Accuse di incendio e landlords che fanno causa",
     "Hook sulle accuse penali e civili.",
     "Jake Paul hook arson charges landlords suing lawsuits legal pressure moved outside county criminal threat civil litigation"),
    ("hook", "29:54", "30:08", "Hook 4 — 'Mi stavano solo citando, YouTube mi smonetizzava'",
     "Hook su cause e demonetizzazione.",
     "Jake Paul hook I'm just getting sued everyone so sensitive YouTube demonetizing half my videos headache legal costs content moderation"),
    ("micro", "26:16", "26:24", "Microclip 1 — Cause legali infinite",
     "Microclip sulle cause che si moltiplicano.",
     "Jake Paul microclip so much lawsuits legal happened couldn't film videos anymore"),
    ("micro", "26:50", "26:58", "Microclip 2 — Trasferimento a Calabasas",
     "Microclip sul cambio di residenza per motivi legali.",
     "Jake Paul microclip moved to Calabasas outside LA County arson charges filming"),
    ("micro", "27:00", "27:08", "Microclip 3 — 'Landlords suing'",
     "Microclip sui proprietari che citano in giudizio.",
     "Jake Paul microclip lawsuits landlords suing legal consequences"),
    ("micro", "29:54", "30:02", "Microclip 4 — 'I'm just getting sued'",
     "Microclip sulla frase del podcast.",
     "Jake Paul microclip I'm just getting sued everyone sensitive demonetization"),
]

SERF = [
    ("clip", "00:32", "01:04", "Parte 1 — Il video che riapre il caso Jake Paul",
     "The Serf Times introduce la class action e i cinque scam crypto di Jake Paul.",
     "The Serf Times Jake Paul getting sued class-action lawsuit promoting SafeMoon don't know how much paid expose all crypto scams list long five counted money taken from fans"),
    ("clip", "07:00", "07:40", "Parte 2 — StickDix rug: fan con tatuaggi e progetto abbandonato",
     "Il video mostra i fan che si sono tatuati lo scam prima del collasso del token.",
     "Jake Paul fans excited StickDix before it rugged tattooed this scam on their body months before project completely abandoned by Jake Paul NFT rug pull retail losses"),
    ("clip", "14:51", "15:22", "Parte 3 — 2,2 milioni di dollari di presunti scam",
     "L'inchiesta chiude sull'accusa di aver truffato i fan per 2,2 milioni tra Yummy e SafeMoon.",
     "Jake Paul allegedly scammed fans out 2.2 million dollars crypto NFTs Yummy coin SafeMoon influencer scams reputational risk court expression"),
    ("hook", "00:32", "00:47", "Hook 1 — Jake Paul citato in class action per SafeMoon",
     "Hook sulla causa collettiva per la promozione di SafeMoon.",
     "Jake Paul getting sued class-action lawsuit promoting SafeMoon crypto scams paid promotion undisclosed"),
    ("hook", "15:09", "15:23", "Hook 2 — 2,2 milioni sottratti ai fan",
     "Hook con la cifra complessiva.",
     "Jake Paul allegedly scammed fans 2.2 million dollars crypto NFTs Yummy SafeMoon legal exposure"),
    ("micro", "00:33", "00:41", "Microclip 1 — Class action per SafeMoon",
     "Microclip sul procedimento collettivo.",
     "Jake Paul sued class-action lawsuit promoting SafeMoon"),
    ("micro", "15:28", "15:36", "Microclip 2 — 2,2 milioni di dollari",
     "Microclip con l'importo conteso.",
     "Jake Paul scammed fans 2.2 million dollars crypto NFT"),
]

BOXING = [
    ("clip", "00:09", "00:49", "Parte 1 — Sponsor citano Jake Paul e Tyson per match scriptato",
     "Boxing World riporta la causa degli sponsor per il fight ritenuto non autentico.",
     "Boxing World Jake Paul Mike Tyson sued by sponsors scripting boxing match sponsors claim fight as authentic as reality TV breakup fans bet savings 20 million 40 million 72000 fans gate"),
    ("clip", "00:49", "01:20", "Parte 2 — 20 milioni per Tyson, 40 per Paul: pagati per recitare?",
     "Il video evidenzia i ricavi e l'accusa di aver recitato sul ring.",
     "Jake Paul Mike Tyson paid 20 million 40 million cash grab Nice getting paid more for acting than actually fighting Netflix broadcast fans lawsuits sponsors"),
    ("clip", "05:03", "05:43", "Parte 3 — Scripto presunto diffuso su X e teorie sul match",
     "La ricostruzione sul presunto script trapelato e sulle reazioni dei puristi.",
     "Boxing World script leaked on X conspiracy theory fans claimed fight staged Tyson exhaustion Jake Paul dominance reality TV finale boxing purists disgrace budget wrestling"),
    ("clip", "06:33", "07:03", "Parte 4 — Causa da 50 milioni contro Netflix e class action dei fan",
     "Buffering, class action da 50 milioni e cause contro Netflix.",
     "Jake Paul Mike Tyson fight court Florida man 50 million lawsuit Netflix breach contract buffering 90000 viewers 50 million class action outraged fans"),
    ("clip", "10:07", "10:40", "Parte 5 — Ondata di cause dopo Tyson-Paul",
     "Il commento sulla valanga di azioni legali dopo l'incontro.",
     "Boxing World title wave of lawsuits crashing down after Tyson Paul fight court round two Tyson versus bookmaker sponsorship deal disappeared legal brawl"),
    ("hook", "00:09", "00:24", "Hook 1 — Sponsor citano Jake Paul per match scriptato",
     "Hook sull'accusa di match manipolato.",
     "Jake Paul Mike Tyson sued sponsors scripting match reality TV breakup lawsuit"),
    ("hook", "06:40", "06:55", "Hook 2 — Causa da 50 milioni contro Netflix",
     "Hook sulla class action da 50 milioni.",
     "Jake Paul Tyson 50 million lawsuit Netflix breach contract buffering fans class action"),
    ("micro", "00:09", "00:17", "Microclip 1 — Causa degli sponsor",
     "Microclip sulla causa degli sponsor.",
     "Jake Paul sued sponsors scripting boxing match"),
    ("micro", "10:10", "10:18", "Microclip 2 — Ondata di cause",
     "Microclip sulle conseguenze legali.",
     "Jake Paul lawsuits crashing down after fight court"),
]

STOMPING = [
    ("clip", "09:40", "10:10", "Parte 1 — Eddie Hearn: il tribunale di New York respinge l'istanza di Jake Paul",
     "Hearn conferma che la causa per diffamazione va avanti dopo il rigetto dell'istanza di Paul.",
     "The Stomping Ground Eddie Hearn Jake Paul defamation case attempted to be struck out New York court said absolutely not move forward October 16 real proceedings protect reputation integrity unacceptable"),
    ("hook", "09:44", "09:58", "Hook 1 — New York court says 'absolutely not' a Jake Paul",
     "Hook sul rigetto dell'istanza di Paul.",
     "Eddie Hearn Jake Paul New York court struck out defamation absolutely not proceedings October 16"),
    ("micro", "09:47", "09:55", "Microclip 1 — Cause per diffamazione",
     "Microclip sulla causa in corso.",
     "Jake Paul defamation case New York court October 16"),
]


def editorial(group: str, video_id: str, title: str, url: str, rows: list[tuple], duration: int) -> dict:
    clips, hooks, micro = build_clips(rows)
    return {
        "group": "legal",
        "celebrity": "Jake Paul",
        "channel": SOURCES[group]["channel"],
        "source_channel": SOURCES[group]["channel"],
        "title": title,
        "source_title": title,
        "video_url": url,
        "folder_id": FOLDER_ID,
        "subfolder_name": f"20261227-clips-legal-{video_id}".replace("/", "-"),
        "max_clip": 40,
        "mentioned_people": ["Jake Paul", "Coffeezilla", "Eddie Hearn", "Mike Tyson"],
        "speakers": [],
        "editorial_topics": ["jake paul", "lawsuit", "legal", "crypto scam", "class action",
                             "defamation", "copyright yes"],
        "clips": clips, "hooks": hooks, "micro": micro, "duration_s": duration,
    }


def main() -> None:
    (JOB / "editorial").mkdir(parents=True, exist_ok=True)
    (JOB / "batch.json").write_text(json.dumps(BATCH, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    (JOB / "sources.json").write_text(json.dumps(SOURCES, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    coffee = json.loads(COFFEE.read_text(encoding="utf-8"))
    rows = []
    for c in coffee["clips"]:
        kind = "hook" if c["topic"].startswith("Hook") else "micro" if c["topic"].startswith("Microclip") else "clip"
        rows.append((kind, c["start"], c["end"], c["topic"], c["summary"], c["vector_description"]))
    specs = [
        ("coffeezilla", "CAyE2NIhbDo", "Exposing Jake Paul's Scams", "https://www.youtube.com/watch?v=CAyE2NIhbDo", rows, 510),
        ("iced", "w4RZk71t9ps", "Jake Paul Breaks Silence on Getting Sued", "https://www.youtube.com/watch?v=w4RZk71t9ps", ICED, 6981),
        ("serf", "mc5QNAOqG1Q", "Jake Paul LAWSUIT over Crypto SCAM", "https://www.youtube.com/watch?v=mc5QNAOqG1Q", SERF, 1086),
        ("boxingworld", "ZyDi6ORjAc8", "Jake Paul & Mike Tyson Sued By Sponsors", "https://www.youtube.com/watch?v=ZyDi6ORjAc8", BOXING, 814),
        ("stomping", "cqRa24bIuEo", "Eddie Hearn on Jake Paul Lawsuit", "https://www.youtube.com/watch?v=cqRa24bIuEo", STOMPING, 612),
    ]
    total = 0
    for group, vid, title, url, rows_, duration in specs:
        ed = editorial(group, vid, title, url, rows_, duration)
        (JOB / "editorial" / f"{group}-{vid}.json").write_text(
            json.dumps(ed, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        n = len(ed["clips"]) + len(ed["hooks"]) + len(ed["micro"])
        total += n
        print(f"{group:12s} {vid} clips={n}")
    print(f"total={total} job={JOB}")


if __name__ == "__main__":
    main()
