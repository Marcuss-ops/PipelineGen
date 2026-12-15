# Saggezza — Massimo Carminati, stock 2026-12-15

## Cartelle create oggi

| Cartella | ID | URL |
|---|---|---|
| Stock/Saggezza/Carminati | `1KFZ99aHy5gxuFbLPxq2VY8ubMPy-IzJ5` | https://drive.google.com/drive/folders/1KFZ99aHy5gxuFbLPxq2VY8ubMPy-IzJ5 |
| Stock/Saggezza/Carminati/20261215-stock | `15slpJ03MBar_8gg3tlKI_9K8g441iXvn` | https://drive.google.com/drive/folders/15slpJ03MBar_8gg3tlKI_9K8g441iXvn |
| Clips/Saggezza/Carminati | `15np7pWsPZgpMQ6qXwrR0-NNiBSKZdZx1` | https://drive.google.com/drive/folders/15np7pWsPZgpMQ6qXwrR0-NNiBSKZdZx1 |
| Clips/Saggezza/Carminati/20261215-clips | `1gMOOwyoj18RZbZG5rmzXsA8jfcyMlEp3` | https://drive.google.com/drive/folders/1gMOOwyoj18RZbZG5rmzXsA8jfcyMlEp3 |

Prima non esisteva nessuna cartella Carminati in Saggezza, né in Stock né in Clips.

## Regole applicate

- 12 interviste diverse (richieste 10-15), durate misurate con yt-dlp.
- Clip massimo 5 secondi: `clip_duration_seconds = 5`.
- Estrazione massima 60 secondi per intervista: 12 clip x 5 s = 60 s.
- Totale: 12 sorgenti x 12 clip = 144 clip, 720 secondi estratti.
- Destinazione nuova e vuota `20261215-stock`. Mai la cartella del gruppo.
- Nessun campo copyright: il contratto stock non ha quel campo. Il flag
  `no_effects` del contratto stock è rimasto falso, quindi gli effetti
  standard stock restano attivi. Per zoom/mirror/audio vecchio-tv serve
  il flusso Clips (`/api/clips/process`).

## Sorgenti

| Video | Canale | Durata | Clip |
|---|---|---:|---:|
| `u4-tSOM29og` | Spazio70 | 717 s | 12 |
| `BqNbMx_UYnI` | Spazio70 | 810 s | 12 |
| `MGz63Mn5qQA` | Italia Mistero | 970 s | 12 |
| `KLYaxwcr6RY` | Bosco Arancio | 810 s | 12 |
| `XomBMNGuBF8` | Spazio70 | 1072 s | 12 |
| `-afRW6oAhoo` | Jeantoneria Podcast | 5967 s | 12 |
| `IP1qA-UZA3A` | identikitblog | 6371 s | 12 |
| `jPL4NpxJ1BQ` | Archivio Criminale | 6434 s | 12 |
| `thd4hMPNxks` | Storie Nere d'Italia | 5281 s | 12 |
| `723aZJhoudw` | Archivio Criminale | 7417 s | 12 |
| `9jwKuvoQCxg` | Archivio Criminale | 6221 s | 12 |
| `oJltFLoX1U0` | Lirio Abbate | 7206 s | 12 |

Esclusi: video corti sotto 3 minuti, video dove Carminati non parla in prima
persona (solo racconti di altri), TgLa7 arresto, clip di repertorio brevi.

## Esecuzione

- Submit 1: `job_1797319666116998609_01985e9b`, QUEUED, stessa chiave
  di idempotenza del secondo submit.
- Submit 2 accidentale dallo script: `job_1797319767735092626_05f06225`,
  annullato con POST /api/jobs/:id/cancel prima di produrre file.
- Job tenuto: `job_1797319666116998609_01985e9b` -> SUCCEEDED, clips=144.
- Verifica Drive con `drive-ls --recursive` su `20261215-stock`:
  144 MP4, 12 per sorgente, 2 file metadata JSON, 0 duplicati.

## File

- `sources.json` — sorgenti, durate, ID cartelle.
- `carminati.stock-run.json` — payload inviato.
- `build_payload.py` — costruzione e controlli limiti.
- `run_stock.sh`, `poll_only.sh`, `poll.log` — submit e polling.
- `ack.json`, `job_id.txt` — esito submit.
