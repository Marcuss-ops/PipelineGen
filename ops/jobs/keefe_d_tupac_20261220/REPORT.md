# Job keefe_d_tupac_20261220 — clip Keefe D (killer accusato per Tupac)

Data: 2026-12-20 · Destinazione Drive: `Clips/Rap/Keefe D` = `1Qdg9xwZfJxdHoaaN-26tHsQmg4oTF4VP` (creata dentro Rap A canonico — nota: l'ID Rap A negli appunti aveva una maiuscola sbagliata `BPtT7Gyx` vs reale `PbT7Gyx`, causa del 404 iniziale)

## Fonti (12 video, solo Keefe D che parla: VladTV ×6, Art of Dialogue ×5, ABC7 court ×1)
`x3uoB8zvLdI` (pull up alla BMW di 2Pac, Part 14), `SftAm5apmNE` (remorse / green light), `H_LE1x_v7fs` (Diddy lo chiama dopo l'omicidio, offerta $1M), `c95R5ytPvdY` (Part 15, niente liquor), `gwNi-e1CfHY` (rivela il killer di 2Pac), `YoWqNUYbD7k` (risponde a Boosie "rat"), `OogSGFkMZSw` (warning a Mike Tyson), `XuQQRsFdE4I` (si arrabbia su Big Dre), `9rRgWD04GwY` (messaggio a Puffy "you owe me"), `FznaQn58oDA` (Big Dre non era spaventato), `f-SLuUxOorU` (parla in tribunale, ABC7), `HArWsoummwI` (se può ancora essere accusato)

## Pipeline
1. Discovery `youtube_search_videos.py` ("keefe d tupac interview", relevance, limit 40)
2. Trascrizioni `clips_fetch_transcripts.py` → **12/12 OK** (originale en)
3. Editoriale `gen_editorials.py` (boost: keefe/tupac/orlando/anderson/diddy/puffy/suge/confession/snitch/shooter/bmw/crips/trial/immunity…) → clips ≤14s + hooks ≤12s + micro ≤10s
4. Payload `clips_payload_builder.py` → **143 segmenti** (96 clip / 24 hook / 23 micro), copyright ON (zoom 5%, mirror, old_tv_audio)
5. Submit idempotency `clips-keefed-20261220-*` → 12× HTTP 200
6. Verify → **ok: true, 12/12 job, 143 segmenti, 0 issues**

## Incidenti gestiti
- **GC ha cancellato `/var/tmp/pipelinegen/stock_pipeline_staging` a metà processing** → `staging free-space probe failed: no such file or directory` → 3 job terminal FAILED (H_LE1x, OogSGFkMZSw, HArWsoummwI). Fix: directory ricreata (mtime 16:40), risubmit r2/r3 con dedup → tutti SUCCEEDED.
- **Overflow EOF su 3 job** (video più corti della trascrizione): `f-SLuUxOorU` hook 03:05–03:15→03:05–03:12; `HArWsoummwI` hook 03:10–03:17→03:04–03:09; `nUsElRY2rYk`/`kbEsGCbQGhM` gestiti nel batch Lil Durk.
- Job falliti r1 conservati in `jobs-history.json`.

## Note
- Policy confermata dall'utente: **a verify verde si eliminano gli MP4 locali consegnati** (vedi pulizia disco 5,8 GB il 20/12).
