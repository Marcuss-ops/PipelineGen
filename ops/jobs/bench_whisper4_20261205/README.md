# Bench — Whisper 4, mirror full-source, gate 4, merge 60 s (2026-12-05)

Misura end-to-end e A/B di staging eseguiti dopo il deploy pulito
`8b6954c02` (HEAD `b1531036c` + solo la patch della wave) e l'aggiornamento
yt-dlp a 2026.10.21.

## Job reale (Whisper 4)

- Job: `job_1796473667797249464_7dd9f31b`
- Video: `xqUHX9QWUeI` (Scarpinato), 12 finestre **nuove** da 50 s, ID
  `yt_xqUHX9QWUeI_<start>_<end>_v1`
- Destinazione: `Clips/_bench_20261205`
  (`15CViufK__xpSxYsXOyGD3u2Uqh14CEvD`)
- Mirror: full-source in cache (caldo), 4 slot ASR

| Stage | Tempo |
|---|---:|
| Wall | 213,4 s |
| Staging (12 blocchi) | 138,7 s |
| Fan-out | 74,0 s |
| Cut (12) | 10,2 s (copia) |
| Transcript (12, 4 slot) | 212,4 s cumulati |
| Upload (12) | 38,2 s |
| Commit (12) | 0,8 s |

Esito: 12/12 `processed`, 12 `INDEXED`, 12 con `drive_file_id`; cartella test
con 12 file. Le trascrizioni partono in gruppi di 4, quindi i 4 slot sono
effettivamente usati.

## A/B staging (harness `cmd/benchstage`, nessun DB/Drive)

Stesso video, 17 blocchi, 905 s di sorgente, 4 lane.

| Ramo | Wall | Byte | Esito | File |
|---|---:|---:|---|---|
| OFF, merge 15 s, gate 3 | 462,4 s | 145,0 MiB | 17/17 | `staging-off-tol15.json` |
| ON cold (full-source da zero) | 442,8 s | 158,3 MiB | 17/17 | `staging-on-cold.json` |
| ON warm (full-source in cache) | 273,8 s | 158,3 MiB | 17/17 | `staging-on-warm.json` |
| OFF, merge 15 s, gate 4 | 387,7 s | 145,0 MiB | 17/17 | `staging-gate4-tol15.json` |
| OFF, merge 60 s, gate 3 | 613,9 s | 184,3 MiB | 10/11 | `staging-off-tol60.json` |

Conclusioni:

- mirror cold **neutro** (−4,2%) perché scarica 2,25× i byte; mirror warm
  **−40,8%** (retry/cache);
- gate 4 **−16,2%**, nessun 429; candidato cold da confermare su più video;
- merge 60 s **+32,8%** e un blocco fallito (`Please sign in`): leva scartata.

## Note

- Il cutter del mirror usava `-fps_mode`, non supportato da ffmpeg 4.4.2;
  corretto in `-vsync cfr` (`internal/platform/downloader/mirror_sections.go`).
  Senza il fix il mirror scaricava il full-source e poi falliva ogni taglio.
- I 12 clip in `Clips/_bench_20261205` sono evidenza di misura, non produzione:
  vanno spostati nel cestino quando non servono più.
- `full.json` è la risposta `/api/jobs/{id}/full` del job reale; `queue.log` è
  il poll.
