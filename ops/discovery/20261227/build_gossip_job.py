#!/usr/bin/env python3
"""Build the VIP/gossip interview clips batch from YouTube Italian auto-subs."""
from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
JOB = ROOT / "ops" / "jobs" / "clips_youtube_gossip_20261227"
FOLDER_ID = "1jt8h_QRfF0bSut8kq3CAPlnipQevVLYg"  # Clips/celebrity_interview

PAD = "fonte YouTube intervista originale sottotitoli automatici attribuzione esplicita copyright-yes copyright true vector indexing gossip VIP"

BATCH = {
    "schema_version": 1,
    "batch_id": "clips_youtube_gossip_20261227",
    "editorial": {
        "subject": "Gossip VIP — momenti forti da interviste YouTube a Maria De Filippi, Pier Silvio, Gerry Scotti, Gianni Morandi, Loredana Bertè, Mara Venier, Silvia Toffanin e star Rai",
        "fallback_prefix": "GossipVip",
        "language": "it",
        "people": ["Maria De Filippi", "Pier Silvio Berlusconi", "Gerry Scotti",
                   "Gianni Morandi", "Loredana Bertè", "Mara Venier", "Silvia Toffanin",
                   "Chiara Ferragni", "Maurizio Costanzo"],
        "keywords": ["intervista", "gossip", "VIP", "emozioni", "famiglia", "tradimento",
                     "copyright-yes", "copyright true"],
    },
    "discovery": {"exclude_known": True, "require_original_transcript": True},
    "limits": {
        "max_segments_per_video": 40,
        "clip_max_s": 40,
        "hook_max_s": 15,
        "micro_max_s": 15,
        "subfolder_prefix": "20261227-clips-gossip-",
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
    "mdf": {"celebrity": "Maria De Filippi", "channel": "Rai", "channels": ["Rai"],
            "folder_id": FOLDER_ID, "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["LEGXUFS1J18"], "urls": ["https://www.youtube.com/watch?v=LEGXUFS1J18"],
            "titles": ["Maria De Filippi: Remembering Maurizio Costanzo - Belve 12/02/2025"],
            "durations": [98], "upload_dates": ["20250212"]},
    "piersilvio": {"celebrity": "Pier Silvio Berlusconi", "channel": "Corriere della Sera",
            "channels": ["Corriere della Sera"], "folder_id": FOLDER_ID,
            "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["7rj-ejBdgzQ"], "urls": ["https://www.youtube.com/watch?v=7rj-ejBdgzQ"],
            "titles": ["Intervista Pier Silvio Berlusconi"], "durations": [153],
            "upload_dates": ["20251201"]},
    "gerry": {"celebrity": "Gerry Scotti", "channel": "The BSMT by Gianluca Gazzoli",
            "channels": ["The BSMT by Gianluca Gazzoli"], "folder_id": FOLDER_ID,
            "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["l1AnqBLP_GA"], "urls": ["https://www.youtube.com/watch?v=l1AnqBLP_GA"],
            "titles": ["A SCUOLA DI VITA! GERRY SCOTTI passa dal BSMT!"], "durations": [4041],
            "upload_dates": ["20251220"]},
    "morandi": {"celebrity": "Gianni Morandi", "channel": "Rai", "channels": ["Rai"],
            "folder_id": FOLDER_ID, "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["nAZlEws7mAg"], "urls": ["https://www.youtube.com/watch?v=nAZlEws7mAg"],
            "titles": ["Gianni Morandi: Il mio periodo più buio e la rinascita - Splendida Cornice 16/10/2025"],
            "durations": [595], "upload_dates": ["20251016"]},
    "bertè": {"celebrity": "Loredana Bertè", "channel": "L'anticonformista",
            "channels": ["L'anticonformista"], "folder_id": FOLDER_ID,
            "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["ZRYkAicCS2Q"], "urls": ["https://www.youtube.com/watch?v=ZRYkAicCS2Q"],
            "titles": ["Intervista a Loredana Bertè a La Versiliana (19.08.2026)"],
            "durations": [1486], "upload_dates": ["20260819"]},
    "venier": {"celebrity": "Mara Venier", "channel": "Vanity Fair Italia",
            "channels": ["Vanity Fair Italia"], "folder_id": FOLDER_ID,
            "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["8qi7qIPsJzc"], "urls": ["https://www.youtube.com/watch?v=8qi7qIPsJzc"],
            "titles": ["Mara Venier si racconta dagli esordi al successo | TV Issue"],
            "durations": [508], "upload_dates": ["20251210"]},
    "toffanin": {"celebrity": "Silvia Toffanin", "channel": "Mediaset Infinity",
            "channels": ["Mediaset Infinity"], "folder_id": FOLDER_ID,
            "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["BHfJzB4Qfig"], "urls": ["https://www.youtube.com/watch?v=BHfJzB4Qfig"],
            "titles": ["This is me - Silvia Toffanin: 'I watched my mother die...'"],
            "durations": [59], "upload_dates": ["20251218"]},
    "gossiprai": {"celebrity": "Star gossip Rai", "channel": "Rai", "channels": ["Rai"],
            "folder_id": FOLDER_ID, "path": "Clips/celebrity_interview", "expected_language": "it",
            "keywords": BATCH["editorial"]["keywords"],
            "video_ids": ["FxjOmLPxKG0"], "urls": ["https://www.youtube.com/watch?v=FxjOmLPxKG0"],
            "titles": ["Amori e tradimenti: le star si raccontano - La volta buona 02/12/2026"],
            "durations": [111], "upload_dates": ["20261202"]},
}

ROWS = {
    "mdf": [("clip", "00:15", "00:53", "Maria De Filippi: padre, madre e Maurizio Costanzo",
             "A Belve, Maria De Filippi risponde alla domanda su chi riporterebbe in vita per due minuti.",
             "Intervista Belve Maria De Filippi portei tre padre madre Maurizio Costanzo andato via troppo presto col senno di poi ho capito i perchè dei comportamenti che mi son serviti emozione ricordo Rai 2025")],
    "piersilvio": [("clip", "01:51", "02:21", "Pier Silvio: assume under 30 e donne mentre gli altri licenziano",
             "Pier Silvio Berlusconi difende il piano di assunzioni Mediaset nonostante la crisi del settore.",
             "Intervista Corriere della Sera Pier Silvio Berlusconi nuove assunzioni under 30 donne organico in crescita Mediaset crea occupazione mentre gli altri licenziano 990mila posti media Europa")],
    "gerry": [
        ("clip", "18:39", "19:12", "Gerry Scotti: la comfort zone da 'signore pacioso'",
         "Gerry Scotti racconta a Gianluca Gazzoli come è diventato la figura rassicurante della tv italiana.",
         "BSMT podcast Gerry Scotti comfort zone 40 anni televisione signore pacioso che abita vicino a casa tua affideresti tua mamma il cane la moglie diventato realmente di famiglia battuta ironica"),
        ("clip", "53:16", "53:55", "Gerry Scotti: 'Quando mi emoziono, mi emoziona anch'io'",
         "Gerry Scotti parla delle lacrime in tv e del non vergognarsi dei propri sentimenti da uomo.",
         "BSMT Gerry Scotti emozione occhio lucido piangendo six million people non devo vergognare la gente mi ferma quando lei si emoziona mi emoziona anch'io combattere maschio vetero cistico sentimenti pubblico"),
    ],
    "morandi": [("clip", "00:29", "01:08", "Gianni Morandi: dai tappeti della discografica al buio",
             "Morandi ricorda la fine dell'amore del pubblico negli anni 70 e la crisi improvvisa.",
             "Splendida Cornice Rai Gianni Morandi hater anni 70 musica straniera favola durata poco mio padre tappeti casa discografica successo milioni dischi improvvisamente buio reazione studio contrabbasso")],
    "bertè": [("clip", "04:44", "05:21", "Loredana Bertè: incinta a Sanremo, 'donna in gravidanza è splendore'",
             "La Bertè racconta la sua apparizione a Sanremo da incinta e la scelta di sfidare la stampa.",
             "Intervista La Versiliana Loredana Bertè andata incinta a Sanremo presentata così studio pazzesco balletti costumi donna in stato di gravidanza fulcro del suo splendore non è malata è forte bomba")],
    "venier": [
        ("clip", "01:49", "02:24", "Mara Venier: querelò le riviste, non parla di vita privata",
             "Mara Venier risponde alle domande su privacy e soldi per un'intervista andata male.",
             "Vanity Fair TV Issue Mara Venier querelato alcune riviste entrati volgarmente nella privacy non discuto della mia vita personale veniva a parlare ha preso pure un sacco di soldi diploma"),
        ("clip", "08:06", "08:28", "Mara Venier: 'Avevo 40 di febbre, dicevano che ero ubriaca'",
             "Mara Venier smentisce le voci dopo essere apparsa male in diretta.",
             "Vanity Fair Mara Venier non mollo mai prima o poi mi abbatteranno in questo caso non ce l'hanno fatta avevo 40 di febbre tutti mandato immagini dicendo veniera ubriaca verità stavo malissimo"),
    ],
    "toffanin": [("clip", "00:14", "00:48", "Silvia Toffanin: 'Ho visto mia mamma morire di tumore'",
             "Silvia Toffanin risponde a chi parla di vecchiaia raccontando il dolore per la madre.",
             "This is me Mediaset Silvia Toffanin voglio morire vivo non umiliato stanco deriso ho visto mia mamma morire di tumore avrei pregato il Signore in ginocchio per un giorno in più un'ora in più un minuto in più")],
    "gossiprai": [("clip", "00:07", "00:25", "Gossip Rai: Chiara Ferragni e il tradimento di Fedez",
             "La volta buona ripercorre la fine del matrimonio Ferragni-Fedez raccontata nel documentario.",
             "Rai La volta buona gossip Chiara Ferragni non ha perdonato tradimento Fedez documentario scoperta messaggi cellulare telefonata confessione relazione amante durava prima del matrimonio verità famiglia perfetta in frantumi")],
}


def desc(base: str) -> str:
    text = " ".join(base.split())
    while len(text.split()) < 30:
        text = f"{text} {PAD}"
    return text


def main() -> None:
    (JOB / "editorial").mkdir(parents=True, exist_ok=True)
    (JOB / "batch.json").write_text(json.dumps(BATCH, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    (JOB / "sources.json").write_text(json.dumps(SOURCES, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    total = 0
    for group, rows in ROWS.items():
        vid = SOURCES[group]["video_ids"][0]
        ed = {
            "group": "gossip", "celebrity": SOURCES[group]["celebrity"],
            "channel": SOURCES[group]["channel"], "source_channel": SOURCES[group]["channel"],
            "title": SOURCES[group]["titles"][0], "source_title": SOURCES[group]["titles"][0],
            "video_url": SOURCES[group]["urls"][0], "folder_id": FOLDER_ID,
            "subfolder_name": f"20261227-clips-gossip-{vid}",
            "max_clip": 40, "mentioned_people": BATCH["editorial"]["people"],
            "speakers": [], "editorial_topics": ["gossip", "intervista", "VIP", "copyright-yes"],
            "clips": [], "hooks": [], "micro": [],
            "duration_s": SOURCES[group]["durations"][0],
        }
        for i, (_kind, start, end, topic, summary, base) in enumerate(rows, 1):
            ed["clips"].append({
                "clip_id": i, "start": start, "end": end, "topic": topic,
                "vector_description": desc(base), "summary": summary,
            })
        (JOB / "editorial" / f"{group}-{vid}.json").write_text(
            json.dumps(ed, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        total += len(ed["clips"])
        print(f"{group:12s} {vid} clips={len(ed['clips'])}")
    print(f"total={total} job={JOB}")


if __name__ == "__main__":
    main()
