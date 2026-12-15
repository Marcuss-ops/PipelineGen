# Garlasco stock nuovo — 20261215

Stock pipeline da zero per l'epilogo Ep01. Nessuna trascrizione, nessun
`/api/clips/process`. Una sola chiamata `POST /api/stock-pipeline/run`.

## Contratto eseguito

- 22 video fonte (interviste/telegiornali Garlasco mai usati in `ops/jobs/**`).
- 6 clip per video. Ogni clip dura 5 secondi. Ogni video dà 30 secondi.
- Totale: 22 × 30 = 660 secondi. Clip totali attese: 132.
- `download_mode: sections_only` (scarica solo le sezioni utili).
- `async: true`, `persist: true`.
- Cartella Drive nuova: `garlasco-stock-new-20261215`
  (`1v59bXWC3A-4UJ-33lVCQwpNfXDKLVySt`, sotto Garofano). Era vuota prima del run.
  `drive_folder_id` impostato su questa cartella, `folder_name` vuoto:
  lo stock è entrato direttamente nella cartella nuova, senza sottocartella run.

## Fonti

Elenco completo in `sources.json` (22 URL + titoli). Durate da ricerca yt-dlp
in `/tmp/garlasco-search.txt`: 22/22 note, minima 392 secondi (> 30 richiesti).
Preflight `POST /api/stock-pipeline/preflight`: HTTP 200, 22/22 disponibili,
`unavailable: []` (`stock-preflight.json`).

## Invio e esito (letti dall'API)

- Payload: `stock-pipeline.payload.json` (costruito da `build_stock_payload.py`).
- Ack invio: `stock-pipeline.ack.json` — HTTP 202, `status: QUEUED`,
  `deduplicated: false`.
- Job: `job_1797331022172385201_f9978ae6`.
- Poll: `stock-pipeline.poll.log` — RUNNING progress 5 → SUCCEEDED progress 100.
- Dettaglio finale job: `stock-job-full.json` (status SUCCEEDED).

## Verifiche reali

- Drive (`drive-ls -recursive`, `drive-ls-recursive.txt`):
  Total 134 entries = 132 mp4 + 2 metadata.json.
  Conteggio per fonte: 22 fonti distinte, esattamente 6 clip ciascuna.
  Nomi `clip_NNN__<video_id>.mp4`, da `clip_001__HqshVryJ6lg.mp4` a
  `clip_132__zL3n86GlTYo.mp4`.
- Ricerca catalogo (`media-search-garlasco.json`, `asset_kind: stock_video`,
  `source: youtube`): pagine da 50, `duration_ms` = 5000 su tutte le clip
  della prima pagina. 44/50 della prima pagina con `folder_id` = cartella nuova
  (il resto è catalogo precedente, non di questo run).
- Clip campione `planner:3635393763393539:0` (`clip-inspect.json`):
  `metadata.index_state = INDEXED`,
  `metadata.folder_id = 1v59bXWC3A-4UJ-33lVCQwpNfXDKLVySt`,
  `metadata.job_id = job_1797331022172385201_f9978ae6`.

## Server e disco

- `/health`: commit `ff9d63a7e889`, binario `f86f199bf642c620...` (tree dirty),
  build `2026-12-15T08:53:42Z`.
- Disco `/`: 8.9G liberi prima, 5.8G dopo il run. Nessun ENOSPC visto.

## Cosa NON è stato fatto

- Vecchia cartella stock `1af5FidEsOQyPiKvowEvfLdqaph0jOGhE` NON cancellata:
  cancellazione su Drive è definitiva, serve conferma esplicita finale.
- Ep01 NON inviato: resta il gate ticket 12 (confermare il fix audio nel
  binario installato prima del canarino).
- Ep02–Ep10 NON avviati.
- Trascrizioni in `transcripts/` non usate (decisione utente: serve solo stock).

## Spostamento Drive (20261215)

- Sottocartella creata nella cartella Garlasco `1QhWP636eQLu40KDJgqu78Y6MKU3rlDwf`:
  `garlasco-stock-new-20261215` (`1-dCccX7QOvaAl8Pk-CJgxfLxMSMk6WEw`).
- Spostati tutti i 134 file (132 mp4 + 2 metadata) dalla vecchia
  cartella `1v59bXWC3A-4UJ-33lVCQwpNfXDKLVySt` alla sottocartella nuova.
  Esito comando: moved=134, errors=0.
