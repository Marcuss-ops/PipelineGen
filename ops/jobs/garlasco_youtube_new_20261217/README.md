# Garlasco — ricerca YouTube e batch clip 2026-12-17

Ricerca YouTube `garlasco` del 17/12/2026: scelti i **10 video più recenti e
importanti non presenti nel catalogo** (verifica puntuale
`velox clips search --query "" --source-id <vid>` → `total=0` per tutti).
Destinazione: `Clips/Saggezza/Garlasco`
(`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`), la stessa usata dai batch Garlasco
del 15–16/12.

**Policy copyright (yes):** ogni payload ha
`copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
**Clip corte:** `max_clip: 14` in tutti gli editoriali → 82/82 segmenti
(clip, hook, micro) hanno durata <= 14 s (max misurato 14 s, nessuno >= 15 s).

## Esito

- Video processati: 10. Segmenti unici caricati: 82.
- Job inviati: 10. Tutti `SUCCEEDED`.
- Cartelle Drive: 10 (`20261217-clips-<video_id>`), sotto
  `Clips/Saggezza/Garlasco`.
- Trascrizioni: 10/10 in italiano originale (Whisper ASR sul tracciato audio,
  vedi nota sotto); `audit_transcripts.py`: 0 tradotte, 10/10 originali.
- Validazione payload: 0 violazioni; copertura editoriale `OK` su tutti.
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=10`,
  `jobs_ok=10`, `segments_total=82`, `issues=0`; 10 cartelle e 10 inventari
  corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

## Video processati

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Stato | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|---|
| `TXHrtibkGfs` | 20261209 | Tg1 | Garlasco, Garofano si presenta davanti ai pm: "Io estraneo alle accuse" | 83s | 7 | `job_1797496170097884299_140d4837` | SUCCEEDED | `20261217-clips-TXHrtibkGfs` (`19kTBY-QFcxbJ3FpVzodCayrEwnJwqyzL`) |
| `ZC-FebEjcL4` | 20261216 | TG La7 | Garlasco, Garofano rompe il silenzio in Procura: cosa ha detto ai magistrati | 176s | 9 | `job_1797496174157439171_229dea4d` | SUCCEEDED | `20261217-clips-ZC-FebEjcL4` (`14oa4dgRlBX9YwaSDPwRB2Dmqjl9JhU2T`) |
| `VY-2RNagvJM` | 20261216 | La Repubblica | Garlasco, Garofano arriva in procura a Pavia: "Sono tranquillissimo" | 70s | 7 | `job_1797496172143577363_14f4ed1b` | SUCCEEDED | `20261217-clips-VY-2RNagvJM` (`14i5O1_JK2BqCVE3QynSSokoDkBPzqzrW`) |
| `hgT-uhf1iNM` | 20261216 | Il Mattino | Garlasco, Garofano all'uscita dalla procura di Pavia | 87s | 7 | `job_1797496178180160490_48be721f` | SUCCEEDED | `20261217-clips-hgT-uhf1iNM` (`1wJN-uGx8FNNZSsXmdq9eyYrxLdKMOglJ`) |
| `g3Rft3UMqP4` | 20261216 | Canale 122 - Fatti di Nera | GARLASCO, SCONTRO SULLA TABELLA DEL RIS TRA PALMEGIANI E TAORMINA | 90s | 7 | `job_1797496176168781012_0b7b80af` | SUCCEEDED | `20261217-clips-g3Rft3UMqP4` (`1lRuYXGqoGaEc_kKY8npI1VBVrU__8fyG`) |
| `GZwkAV_1u7Q` | 20261216 | Telecittà Official Channel | GARLASCO: CHI HA MENTITO, DEPISTATO E NASCOSTO LE PROVE? | 129s | 7 | `job_1797496160372683015_e4dd8cd5` | SUCCEEDED | `20261217-clips-GZwkAV_1u7Q` (`1giFN9BY1jishC0LucjlDzNZWBUQ8dcuj`) |
| `Gz_gebKfn4Q` | 20261216 | Rai | Garlasco, tutti gli errori dei RIS nel 2007 - Storie italiane 16/12/2026 | 149s | 7 | `job_1797496162386989768_e8aff8e8` | SUCCEEDED | `20261217-clips-Gz_gebKfn4Q` (`1MKiPsu4wj2Y2icLEMuwLW3h8XSzJnqJ5`) |
| `QtQ2n5_QjL0` | 20261216 | Rai | Garlasco, l'indagine si allarga al perito De Stefano - Storie italiane 16/12/2026 | 558s | 11 | `job_1797496166426754470_e22065a9` | SUCCEEDED | `20261217-clips-QtQ2n5_QjL0` (`1uf5n_tXWuql_la8O-QyirJlf4aKGRrsv`) |
| `09OQepWLPwA` | 20261216 | Rai | Garlasco, i rapporti tra il perito De Stefano e Marzio Capra - Ore 14 16/12/2026 | 382s | 11 | `job_1797496158352897845_0e9b2f11` | SUCCEEDED | `20261217-clips-09OQepWLPwA` (`1U4xO3Z1z_TkLvsESxAGf3xAPUERlWrsC`) |
| `NnaoioJ0yIc` | 20261216 | AGENZIA ITALIA NEWS | GILETTI SU GARLASCO: «SENTIRE GAROFANO IN QUEL FUORIONDA FA PAURA, PERDE CREDIBILITÀ L'ISTITUZIONE» | 205s | 9 | `job_1797496164411789112_48a47bbe` | SUCCEEDED | `20261217-clips-NnaoioJ0yIc` (`1-xuUrPiru9eSOmazPstMnfve0JXXNSLZ`) |

Totale: **82 segmenti**.

## Note operative

- **Trascrizioni:** il primo fetch canonico
  (`clips_fetch_transcripts.py --fallback-audio`) ha restituito 9/10 tracce
  in inglese (caption automatiche YouTube) perché `language=it` viene
  ignorato dal server; `refetch_it.py` ha riscritto i 9 file con
  `whisper_transcript(..., language="it")`. Dettagli nel ticket
  `docs/tickets/garlasco-youtube-new-20261217/01-P1-trascrizioni-server-traccia-inglese.md`.
- **Limite 14 s:** il builder con `max_clip: 14` aveva prodotto 2 hook da 15 s
  (tolleranza +1 s); `gen.py` è stato limitato a `MAX_CLIP` anche per hook e
  micro e il payload è stato rigenerato prima del submit. Ticket 02.
- **Metadata speakers:** `gen.py` ora usa `speaker-review-map.json`; i payload
  hanno `speakers` per-item (nessun `Marco Travaglio`). I 82 asset storici sono
  stati riparati con `cmd/repairspeakers` (`speaker-repair-report.json`:
  `applied=81, unchanged=1, errors=0`) e riletti (`speaker-verification.json`:
  82/82 coerenti, tutti `INDEXED`). Ticket 05.
- **Copyright:** il batch è stato consegnato prima della ricevuta per-asset;
  `verify-result.json` è quindi la verifica di consegna con 82/82
  `copyright_indeterminate`. La ricevuta end-to-end è verificata su un nuovo
  job staging in `copyright-staging/` (ticket 06).

## File del batch

- `sources.json`, `make_sources.py` — metadati dei 10 video
- `transcripts/garlasco/<vid>.json`, `transcripts-index.json`, `refetch_it.py`
- `editorial/garlasco-<vid>.json`, `gen.py`, `gen.log`
- `payloads/garlasco-<vid>.json`, `output/garlasco-<vid>.json`, `build_payloads.py`
- `jobs.json`, `submit.py`, `submit.log`, `ack-<vid>.json`
- `wait.log`, `wait-result.json`, `verify.log`, `verify-result.json`
- `speaker-review-map.json`, `speaker-repair-map.json`, `speaker-repair-report.json`, `speaker-verification.json`
- `folderhierarchy-backfill.json`, `folder-inspection-verification.json`
- `copyright-staging/` (payload/job/verify-result/asset del nuovo job con ricevuta)
- `build_payloads.py`, `fetch_transcripts.py`, `wait_all.py` (wrapper canonici)

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/jobs/garlasco_youtube_new_20261217/build_payloads.py --job-dir ops/jobs/garlasco_youtube_new_20261217 --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_youtube_new_20261217
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/garlasco_youtube_new_20261217 --drive \
  --allow-missing-copyright-receipt \
  --output-json ops/jobs/garlasco_youtube_new_20261217/verify-result.json
./scripts/with-velox-auth ./scripts/velox clips inspect-folder \
  1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp --recursive --json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `10/10 originali`,
`incompatible_language=false`; verifica `TOTAL jobs 10/10 segments=82 issues=0`
(82 `copyright_indeterminate` storici); `inspect-folder` `total=1018`,
`ready=870`, `not_ready=16`, `unmeasured=132`, `folders=107`.

## Ticket

`docs/tickets/garlasco-youtube-new-20261217/00-INDEX.md` — **10/10 RISOLTI**
(commit `90890c8cf`, BrainRust `8d8895b6b`; dettagli e comandi in ogni ticket).

Commit locale: `90890c8cf` (nessun push).
