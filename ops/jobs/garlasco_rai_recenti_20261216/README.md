# Garlasco — video Rai recenti 15–16/12/2026 — 20261216

Job per processare i video Rai su Garlasco non presenti nel batch interviste
`garlasco_interviste_nomi_20261216` (selezionati dal canale Rai
`UCKUzdt2sELyxd6mz-bAx3bA` il 16/12/2026). Tutti i payload usano la policy
copyright completa: `copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.

## Esito

- Fonti selezionate: 5 video (1 del 16/12/2026 + 4 del 15/12/2026).
- Video processati: 5. Segmenti unici caricati: 30 (6 per video: 4 clip + 1 hook + 1 micro).
- Job inviati: 6 (5 principali + 1 job `-hook` di recupero). Tutti `SUCCEEDED`.
- Cartelle Drive: 5 (`20261216-clips-<video_id>`), sotto
  `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`).
- Trascrizioni: 5/5 in italiano originale (`audit_transcripts.py`: 0 tradotte,
  0 originali mancanti). Il server con `source_language=en` restituiva la
  traccia inglese: scaricati i VTT `it-orig` in `data/media/subtitles/` e
  rifatta la richiesta con `language=it` (`refetch_it.py`).
- Validazione payload: `0 violazioni`.
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=6`,
  `jobs_ok=6`, `segments_total=30`, `issues=0`; 5 cartelle e 5 inventari
  corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

## Video processati

| Video ID | Upload | Richiesto per | Titolo | Durata | Segmenti | Job | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|
| `lU7ixPfVoAw` | 20261216 | I Genetisti / Francesco De Stefano / Luciano Garofano | Garlasco, indagato il genetista Francesco De Stefano - 1mattina News 16/12/2026 | 1:08 | 6 | `garlasco-lU7ixPfVoAw`: SUCCEEDED | `20261216-clips-lU7ixPfVoAw` (`1ICnphFcPQWDerl4-H8BOnivllk2Mn3X9`) |
| `yzN_iub7JGo` | 20261215 | Garlasco / verbali 2007 / Garofano / Fabbri | Garlasco, sotto esame i verbali del 2007 e le ultime deposizioni - Storie italiane 15/12/2026 | 7:51 | 6 | `garlasco-yzN_iub7JGo`: SUCCEEDED | `20261216-clips-yzN_iub7JGo` (`1wQ4VPl6H6twQsWn4To7JkfVyY7f6Ge6m`) |
| `WQg_v_4tzQM` | 20261215 | I Genetisti / analisi DNA / Matteo Fabbri | Delitto di Garlasco, nuove ombre sulle analisi del DNA - 1mattina News 15/12/2026 | 1:05 | 6 | `garlasco-WQg_v_4tzQM` (4) + `-hook` (2): SUCCEEDED | `20261216-clips-WQg_v_4tzQM` (`1VePvLpJFN93WXnUXxMhyZKpv6GHStpVL`) |
| `D2Arcq3sZKw` | 20261215 | Garlasco / Luciano Garofano | Garlasco, il Generale Garofano domani in Procura - Ore 14 del 15/12/2026 | 1:54 | 6 | `garlasco-D2Arcq3sZKw`: SUCCEEDED | `20261216-clips-D2Arcq3sZKw` (`1TZK1_8yQ2o_En9Ejcw9Pf-rKxXgMlkdH`) |
| `3sd22hENcLE` | 20261215 | Garlasco / nuove audizioni in Procura | Garlasco, nuove audizioni in Procura: a che ora si sapeva dell'omicidio? - Storie italiane 15/12/26 | 8:27 | 6 | `garlasco-3sd22hENcLE`: SUCCEEDED | `20261216-clips-3sd22hENcLE` (`1uexqEkSJRZekJb7mdvRTNFYBwgnnSDfm`) |

## Note

- Il builder arrotonda/snap i bordi dei segmenti ai confini delle cue: per
  `WQg_v_4tzQM` hook e micro iniziali finivano sugli stessi secondi delle clip
  1 e 4 e il server li ha deduplicati. Ho scelto hook `00:03-00:14` e micro
  `00:53-01:00` su confini di cue, archiviato il payload originale in
  `submitted-original/` e inviato un job `garlasco-WQg_v_4tzQM-hook` con i 2
  segmenti mancanti nella stessa cartella.
- Escluso `KKjjzXfPt30` (Ore 14 15/12/2026): parla del caso Tulissi (Trieste),
  non di Garlasco, anche se cita Garofano.
- Controllati anche i canali Rai e Tg1: nessun altro video Garlasco
  del 15–16/12/2026 non processato.

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/garlasco_rai_recenti_20261216 --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_rai_recenti_20261216
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/garlasco_rai_recenti_20261216 \
  --sources ops/jobs/garlasco_rai_recenti_20261216/sources.json \
  --drive --output-json ops/jobs/garlasco_rai_recenti_20261216/verify-result.json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `5/5 originali`;
verifica `TOTAL jobs 6/6 segments=30 issues=0`.

Nessun commit/push eseguito.
