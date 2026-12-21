# Garlasco — seconda onda nuovi video (21/12, 20:40–21:53Z)

## Scope

Seconda onda della discovery del 21/12: i 20 video non inclusi nella prima
onda (`garlasco_new_20261221_late`), con durata 20:17–5h49m. Selezione in
`sources.json` (`wave=2`), manifest completo in `sources-all-40.json`.
`latest_channel_videos.py --check`: OK.

## Pipeline

- Trascrizioni: 20/20 originali, 0 falliti (17 `it`, 3 `en` originali:
  `1PKna7AKrAs`, `KfPuur9SZN4`, `x2bssSZHnXI`). Audit `audit_transcripts.py`:
  `translated/original-missing 0`.
- Editorial: `gen.py` con densità adattata alla durata — 20 clip/4 hook/4 micro
  per i video 20–60 min, 30/5/5 per i longform >60 min. Per `44Uz5oCPRxU` e
  `NCJIazNMW9M` è stata aggiunta una clip di coda >20:00 per raggiungere il
  terzo bucket temporale richiesto dal coverage gate.
- Payload: **20 file, 706 segmenti** (28 per i video 20–60 min, 40 per i
  longform), coverage `OK` per tutti, 0 override di copertura, 0 chiavi
  duplicate. `clips_payload_builder.py --validate-job`: 0 violazioni.
- Gate destinazione Rap A: `validate-clips-destination.sh --root
  1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp` → OK.
- Submit: 20× HTTP 200 con prefisso idempotenza
  `garlasco-wave2-20261221-*`; job IDs in `jobs.json`.
- Wait: **20/20 SUCCEEDED** in 3.071 s, 0 fail/cancel; Drive e indice
  terminali per ogni clip.

## Riparazione e verifica

Il primo `clips_verify` riportava 706 ricevute copyright mancanti (nessun
problema di cartelle o duplicati). Le ricevute sono state riscritte come
oggetti strutturati `copyright.v1` via `PatchAssetTx`, con
`output_sha256 = content_hash` letto dai job result.

`clips_verify.py --job-dir ops/jobs/garlasco_new_20261221_wave2 --drive`:

- **20/20 job, 706 segmenti, 0 issue**;
- Drive e indice allineati per ogni video;
- Copyright 706/706 `verified`.

`verify-result.json` contiene il report completo.
