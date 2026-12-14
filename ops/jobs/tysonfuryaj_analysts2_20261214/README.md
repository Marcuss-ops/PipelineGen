# Fury vs Joshua — analyst clips, secondo batch (2026-12-14)

Destinazione: `Clip/Boxe/Tyson Fury/TysonFuryAj` (`1Vyr9l8m8CZYPsV9FR8GQK3HP3UWRVAiy`), piatta.
Endpoint: `POST /api/clips/process` (job `youtube_clip.extract`).

Sei nuovi video di analisi, tutti di canali con almeno 25k iscritti. Sono video
pubblicati il 12 o 13 dicembre 2026, dopo il match di Cardiff.

| Video | Canale | Iscritti | Job | Segmenti | Esito |
|---|---|---|---|---|---|
| `he5WCMd21SY` | talkSPORT Boxing (Adam & Gareth) | 326k | `job_1797236765679048681_5dddea7d` | 20 | SUCCEEDED, `terminal: true` |
| `xLjTBNoJFeM` | The Ariel Helwani Show | 478k | `job_1797236765716227949_487932b2` | 20 | SUCCEEDED, `terminal: true` |
| `vRHFfpKgPtg` | BBC Sport | 982k | `job_1797236765749869989_c7946b9e` | 18 | SUCCEEDED, `terminal: true` |
| `96f2X79xp-g` | Rummy's Corner | 258k | `job_1797236770088756339_14e75d67` | 19 | SUCCEEDED, `terminal: true` |
| `Pv--19bZJpQ` | Cloister | 38.6k | `job_1797236770129914847_75203509` | 20 | SUCCEEDED, `terminal: true` |
| `R8V0tTB57tw` | Every Clean Shot | 70.7k | `job_1797236770166803144_3a505f97` | 18 | FAILED `delivery_timeout: drive_pending=2`, file 18/18 presenti |

Totale: 115 segmenti (67 clip, 24 hook, 24 microclip), 115 file.

Cartella dopo il batch: 230 file (115 preesistenti + 115 nuovi).

Errore noto su `R8V0tTB57tw`: la barriera di consegna (15 min) è scattata con
`drive_pending=2` e `index_pending=0`, quindi il job è finito FAILED dopo 95%.
I due file sono poi arrivati su Drive. Controllo: la cartella contiene 18 file
`yt_R8V0tTB57tw_*` con dimensione maggiore di zero, uno per segmento.
Nessun reinvio, per non creare doppioni.

## Come è fatto il piano

- `fetch_tx.py` scarica le trascrizioni dal servizio (`/api/clips/transcript`) in `tx/`.
- `make_plan.py` contiene le finestre lette a mano e scrive `plan.analysts.json`.
  Ogni `start`/`end` è un confine di cue della trascrizione.
- `verify.py` ricontrolla le finestre: durata, inizio e fine contro i cue.
  Clip 14-40 s, hook 5-10 s, microclip 4-8 s. Nessuna finestra identica
  dentro lo stesso video.
- `build_payloads.py` legge il piano e scrive `payload.<videoId>.json`.
- `submit.sh`, `poll.py` inviano i payload e leggono lo stato dei job.
- `find.py`, `find2.py`, `cues.py`, `show.py` sono gli attrezzi usati per
  trovare le frasi nelle trascrizioni e allineare le finestre ai cue.

Rigenerare:

```bash
python3 ops/jobs/tysonfuryaj_analysts2_20261214/make_plan.py
python3 ops/jobs/tysonfuryaj_analysts2_20261214/build_payloads.py
bin/payloadlint -dir ops/jobs/tysonfuryaj_analysts2_20261214
```

## Canali scartati

- All In with Otto Wallin (2k iscritti), The Ring Insider (2.3k), MMA reaction
  (TonyHasDiedMMA, 27k ma canale MMA), TstreeT Controversy (105k, canale
  reaction/controversia), Sun Boxing/shorts e canali di soli highlights.

## Limiti noti

- Le clip non sono state guardate: i tagli vengono dalle trascrizioni. Vanno
  rivisti a vista prima della pubblicazione.
- Alcune finestre iniziano o finiscono a metà frase, perché le trascrizioni
  automatiche spezzano i cue in quel punto.
- `scripts/validate-clips-destination.sh` risponde `DESTINATION_OUTSIDE_CANONICAL_ROOT`
  perché confronta con il root `Rap` (`1Csce...`) invece del root `Clips`
  (`1t_Szw...`). La catena reale è `TysonFuryAj < Tyson Fury < Boxe < Clips`.
