# Rap game — topic caldi 2026-12-20

Batch clip sui video YouTube della settimana nel rap game, selezionati dalla
lista "Più recenti" di Poetik Flakko (topic con più view) e ricondotti alle
**fonti primarie su canali legit** (djvlad, SAY CHEESE!, Cam Capone News,
Tab the Lawyer, Wayno, Hip-Hop Daily, ALL URBAN CENTRAL, Armon Wiggins,
CUFBOYS, End Of Sentence, Ralo Fam Goon, Charleston White, Tavie2x, Say Dat Tv,
B High Atl, Hood Educated, Beyond the Crime Files, Ceddy Nash).

**Nota Papoose:** scartato — le discovery (Malichi Male Network, Keys News
Network) sono solo canali di commento senza fonte primaria legit.

## Stato

- **Solo JSON**: editoriali + output + payload pronti. NESSUN submit: i job
  vanno inviati dopo con `submit.py` quando deciso.
- Discovery: `disc-*.json` (9 query, `youtube_search_videos.py --sort date`,
  catalog check con `with-velox-auth`).
- Video selezionati: **30** in **9 gruppi** (subdir Drive già esistenti).
- Trascrizioni: **30/30 ok, tutte originali EN** (`auto_caption en`, 0
  tradotte; 2 retry per `YTDLP_BAD_RESPONSE` risolti).
- Segmenti: **366** (TBD split) — builder canonico
  `ops/tools/clips_payload_builder.py`, coverage gate superata; override
  motivato solo per i due video ~18 min (bucket 10 min totali = 2 < 3, stessa
  situazione GPdIulkvPTo del batch Garlasco 2026-12-19):
  `output/*8kkYh3wGRK8.coverage-override.json`,
  `output/*U3twXVmTKAc.coverage-override.json`.
- Policy copyright (yes): `{"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
- Clip corte: `max_clip: 14` → tutti i segmenti in [4, 14] s, (start,end)
  distinti per video (validato: 0 problemi).
- Longform VladTV `J9bTv6KRVco` (117 min): 30 clip + 5 hook + 5 micro,
  copertura 0-116 min (tier >90 del builder).

## Pipeline

1. `make_sources.py` → `sources.json` (metadati yt-dlp per 30 video, 9 gruppi)
2. `ops/tools/clips_fetch_transcripts.py --job-dir .` → `transcripts/<group>/<vid>.json` + `transcripts-index.json`
3. `rap_gen.py` → `editorial/<group>-<vid>.json` (finestre ancorate alle cue,
   salience rap-specific, PEOPLE/SALIENT dedicati)
4. `ops/tools/clips_payload_builder.py --job-dir .` → `output/` + `payloads/`

## Gruppi e subdir Drive

| Gruppo | Cartella Drive | Video | Segmenti |
|---|---|---:|---:|
| wack100 | `Clips/Rap/Whack 100` (`12Xm2djLK3Tw5ZDuRJ2FEHPHXqQI5qMTn`) | 4 | 75 |
| fredo_bang | `Clips/Rap/Fredo Bang` (`1vH3zt3V5cUBF6ezIdhz_AulDbbUtfRaD`) | 6 | 62 |
| boosie | `Clips/Rap/DjValdVS Boosie` (`14QmS0wk49bzpR2eArmwcYyGNRSdgGyZS`) | 2 | 20 |
| lil_durk | `Clips/Rap/Lil Durk` (`1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL`) | 4 | 39 |
| ynw_melly | `Clips/Rap/YNW Melly` (`1H_7jp5Ecke_tuhzE470s5z46kooI-ovR`) | 3 | 44 |
| yella_beezy | `Clips/Rap/YellaBezzy` (`1kUJVzULZtQyjLBZ6QbE9w9RtGhqkAyBZ`) | 3 | 32 |
| sauce_walka | `Clips/Rap/Sauca Walka` (`1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l`) | 4 | 47 |
| blueface | `Clips/Rap/Blueface` (`1o16k1CDMK4FpSVM0zlcnMzyxJ-Ggpf1H`) | 2 | 24 |
| gervonta_davis | `Clips/Boxe/Gervonta Davis` (`1ouvQMrjxd8Tttz4ypLgsUCEW96T5nnvg`) | 2 | 23 |

Destination subfolder per video: `20261220-clips-<video_id>` (`create_subfolder: true`).

## Topic coperti

- **Wack 100 arrestato** (DeKalb County 6/12, felony terroristic threats,
  bond $110.200, uscito 7/12; dettagli affidavit: bounty $1.500, minacce alla
  madre della vittima, origine lite con Aaron The Plumber da Ray J's house) +
  intervista VladTV full del 15/12 (Boosie, Meek, Lil Durk, Yella Beezy).
- **Boosie vs Fredo Bang**: $80k YoungBoy loan-vs-booking, diss "They Hate My",
  "Frito", Verzuz Wayne, VladTV parts 1–5 + reazioni Boosie family.
- **Lil Durk bond condizionale** (1/12, giudice Fitzgerald, Sony $1M,
  house arrest "draconian", perché ancora in carcere).
- **YNW Melly retrial**: detective grilled, giudice forza Fredo Bang a
  testimoniare, no death penalty.
- **Yella Beezy**: condanna Mo3, Jose Bodega cooperazione, Wack100 commento.
- **Sauce Walka**: arresto federale human trafficking, fidanzata arrestata,
  HoneyKomb Brazy su Houston.
- **Chrisean Rock / Blueface**: CPS, custodia Jr, rifiuto consegna.
- **Gervonta Davis**: Yaya Mayweather, Nicki Minaj exposure.
