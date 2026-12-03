# Stock 4s Contorno — De Gennaro (2026-12-03)

Estrazione di stock fresco da cinque video su Totuccio Contorno, con clip da
**4 secondi esatti**, pubblicate nella stessa cartella Drive del progetto
De Gennaro (`1QoYtmTOUHD0w7aLNDCx846StULFEHJDI`).

## Richiesta operativa

- 4 secondi per clip, un minuto di girato per video (15 clip).
- `h3DQGJ1AfR0`: cinque finestre da un minuto a 0, 10, 20, 30 e 40 minuti,
  ognuna divisa in clip da 4s (75 clip).
- Due fonti durano meno di un minuto (49s e 57s) e sono state coperte fino
  all'ultima clip intera da 4s.

## Esito

| Video | Titolo | Finestre | Richieste | Processate | Drive |
|---|---|---|---|---:|---:|
| kInoApibnOw | IL TRADITORE — Deposizione di Totuccio Contorno | 00:00-01:00 | 15 | 15 | 15 |
| pR91fQFxIy8 | Maxiprocesso V — Le parole di Contorno | 00:00-01:00 | 15 | 15 | 15 |
| Qjvt-waE_go | L'interrogatorio di Totuccio Contorno | 00:00-00:48 | 12 | 12 | 12 |
| hgLYUlIUM8Y | Contorno trasferito in località segreta | 00:00-00:56 | 14 | 14 | 14 |
| h3DQGJ1AfR0 | intervista di Salvatore Totuccio Contorno | 00:00-01:00, 10:00-11:00, 20:00-21:00, 30:00-31:00, 40:00-41:00 | 75 | 75 | 75 |
| **Totale** | | | **131** | **131** | **131** |

- 0 fallite, 131 asset `INDEXED`, 131 file su Drive, ~113 MB di MP4.
- Durata verificata: 131 clip su 131 da 4 secondi.
- `pR91fQFxIy8` aveva già 12 clip (13:01+); le nuove partono da 00:00 e non
  sovrappongono gli asset esistenti (id deterministici diversi).
- Ordine di esecuzione: prima le quattro fonti brevi, poi il video lungo.
  Totale ~1h32 (11:18 → 12:50), job seriali.

## File

- `payload.<video>.json` — payload `POST /api/clips/process` (uno per fonte).
- `submission.<video>.json` — ACK con `job_id`.
- `job.<video>.latest.json` — snapshot finale del job.
- `results.<video>.json` — asset ID, path locale, SHA-256, riferimenti Drive.
- `manifest.json` — riepilogo aggregato.
- `poll.log` — cronologia degli stati.
- `verify-drive.json` — verifica 2026-12-03: 131/131 clip presenti nella folder.
- `run.py` — generatore payload + submit + poll (idempotente: rilanciarlo
  riprende i job già inviati e salta quelli `SUCCEEDED`).

Riproduzione:

```bash
refactored/scripts/with-velox-auth python3 \
  ops/jobs/de_gennaro_stock_contorno_20261203/run.py
```

## Verifica Drive (2026-12-03)

`GET /api/drive/files?folder_id=1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` ha
restituito 439 entry (423 MP4, 11 sottocartelle, 4 JSON, 1 script), nessun ID
duplicato. Confrontando i 131 `drive_file_id` dei `results.*.json` con il
listing: **131/131 presenti**, nome file identico al locale, MIME `video/mp4`,
parent = folder De Gennaro. 0 mancanti, 0 mismatch. Dettaglio in
`verify-drive.json`.

## Note

- I clip sono stock "grezzo": nome e summary riportano fonte, finestra e
  timecode della singola clip; nessuna selezione editoriale.
- Le copie locali stanno in `data/media/clips/general/yt_<videoID>/`.
- Le fonti non hanno sottotitoli disponibili sulle lingue configurate, quindi
  non è stato aggiunto un track transcript: la ricerca si basa su titolo,
  summary e topics del segmento.
