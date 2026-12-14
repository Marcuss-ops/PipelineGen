# Rossella Izzo — clip editoriali + cronaca, 2026-12-12

**Origine:** richiesta operatore di costruire clip editoriali (momenti + hook + micro-clip)
dai video YouTube su Rossella Izzo, indicizzarle nel catalogo media, poi aggiungere il
blocco cronaca (9–12 dicembre) e processare **sempre** con il blocco `copyright`.

**Regola:** ogni problema incontrato durante il run ha un ticket. Un ticket è chiuso solo
con codice in HEAD, test eseguito e prova live.

---

## 1. Risultato del run

| Gruppo | Sorgenti | Clip | Esito |
|---|---:|---:|---|
| Interviste archivio (`0pcjzDyJ42s`, `bQWMeFg_LU8`, `-P9WAvksMig`) | 3 | 43 | **OK** — 43/43 Drive + catalogo |
| Cronaca (`Fh1Ug7_8qoo`, `GABN929_Xn4`, `Af91a8G05ZA`, `GufQfs5yiwQ`) | 4 | 23 | **OK** — 23/23 Drive + catalogo, con trattamento copyright |
| **Totale** | 7 | **66** | 66/66 `ACTIVE`+`INDEXED`, 66 embedding, 23 con `copyright` |

Destinazione:

```text
parent   1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4  "Clips/Saggezza"
subdir   1D06PJchhwCa2xlp16UBLZEjUYzVe34oK  "Clips/Saggezza/Rossella Izzo"
locale   data/media/clips/saggezza/rossella-izzo/  (66 mp4, 377 MB, + _job/ backup)
```

Verifiche: ffprobe 66/66 entro ±0,25 s dal piano; `--verify-md5` su tutti gli upload;
`folder_path` 66/66; ANN «funerale Rossella Izzo applauso Simona» → cronaca 0.857–0.868.

## 2. Ticket

| # | Problema | Gravità | Stato |
|---|---|---|---|
| [01](01-lavoro-perso-in-ops-jobs.md) | La cartella di lavoro in `ops/jobs/` si svuota durante il run | **P0** (perdita dati) | PARZIALE — **terza occorrenza il 2026-12-13 04:15Z, causa nota**: cron `retention_ops_jobs.sh --apply` (2205 file, tutti in `HEAD`). Le due del 12-12 restano senza causa |
| [02](02-youtube-video-id-soft-cancella-batch.md) | `youtube_video_id` nel manifest → dedupe sweeper soft-cancella 33 clip su 43 | **P0** | APERTO — causa individuata, fix in `youtube_clip_lister.go` |
| [03](03-index-drive-clip-azzera-folder-path.md) | `index-drive-clip` azzera `folder_path` a ogni re-index | P1 | APERTO — workaround operativo (`folder-path-backfill`) già documentato |
| [04](04-copyright-ignorato-in-silenzio.md) | `copyright` nel payload di `/api/clips/process` accettato e **ignorato** (falso verde) | **P1** (contenuto) | **CHIUSO** (2026-12-13) — pass-through fino al Rust, deploy Go+Rust, prove live; sostituzione Drive delle 23 clip: **23/23 fatte e verificate** |
| [05](05-admin-cwd-cas-doppio.md) | `admin` lanciato dalla job dir crea un `data/cas` nel posto sbagliato | P2 | **CHIUSO-CODICE** (2026-12-13) — `f6900628d`, guard + risoluzione assoluta, test verdi |
| [06](06-admin-env-servizio-e-token-root.md) | `admin` fallisce senza env del servizio; le run sudo riscrivono `token.json` come root | P2 | APERTO — wrapper unico |
| [07](07-reindex-blocco-evento-idempotente.md) | Riga ricreata dopo soft-delete resta `DISCOVERED`: evento `asset.index.requested` già terminale | P2 | APERTO — `--force-reindex` / restore handler |
| [08](08-transcript-cue-duplicate.md) | `/api/clips/transcript` restituisce ogni cue due volte (progressiva + completa) | P2 | **CHIUSO-CODICE** (2026-12-13) — `f6900628d`, dedupe nel parser, `TestParseVTT` verde |
| [09](09-index-transitorio-senza-diagnosi.md) | 3/66 `index-drive-clip` falliscono una volta e passano al retry, senza motivo leggibile | P2 | APERTO — diagnosi + retry con backoff |

## 3. Cosa resta da fare sul run (non ticket)

- ~~Riprocessare le 23 clip di cronaca **via payload**~~ — **23/23** fatte con
  `data/jobs/rossella_izzo_clips_20261212/reprocess_copyright.py` (stato in `reprocessed.tsv`,
  log in `reprocess.log`, `driver_exit=0`). Ogni render è nuovo e il driver esegue
  `scripts/check-media-deploy.sh` prima di ogni upload. Il riuso dei file già su disco è
  stato rimosso: un render del 13:41–14:44 prodotto dal binario ricostruito senza il fix
  era non trattato pur avendo mtime recente.
- Piano B se il ticket 01 non si chiude: gli artefatti di lavoro stanno già in
  `data/media/clips/saggezza/rossella-izzo/_job/`; la procedura di ricostruzione è nel
  `README.md` della job.

**Nota del 2026-12-13 07:45 UTC:** terza svuotata, questa volta di **8 altre
directory** di `ops/jobs/` (2205 file tracciati) alle 04:15:03Z. Causa: cron utente
`15 4 * * * /home/pierone/retention_ops_jobs.sh --apply`, non git-aware. Ripristino:
`git checkout -- ops/jobs`. Dettaglio in ticket 01 §1.1 e in
[APERTI-20261213-COSA-MANCA.md](../APERTI-20261213-COSA-MANCA.md) §3.

**Nota del 2026-12-12 09:50 UTC:** la cartella `ops/jobs/rossella_izzo_clips_20261212/` è
stata cancellata **una seconda volta** (09:45:32, questa volta per intero, `plan.json`
compreso) mentre questi ticket venivano scritti. La cartella di lavoro è stata spostata in
`refactored/data/jobs/rossella_izzo_clips_20261212/` e rigenerata da Drive + DB: 66
manifest, 21 JSON, 66 marker, 66/66 `INDEXED`. Vedi ticket 01 §1 e §5.

## 4. Stato delle fix al 2026-12-12 (dopo la tornata di codice)

| # | Cosa è entrato in HEAD | Test | Resta |
|---|---|---|---|
| 01 | lavoro in `data/jobs/`, `snapshot()` in cut/upload/index | — | il cron retention deve saltare le directory tracciate (terza occorrenza, causa nota) |
| 02 | predicato finestra nel sweeper + guardia | `folder_path_update_test.go` | prova live `soft_deleted=0` |
| 03 | update folder conservativo + clear esplicito | `folder_path_update_test.go` | re-index live di 1 clip |
| 08 | dedupe cue nel path strutturato | `subtitles_parse_test.go` | — |
| 04 | DTO `copyright` validato, decode strict (anche dentro `UnmarshalJSON`), campo fino a `cut_and_normalize`, cache saltata con trattamento, re-encode forzato | `apiutil_strict_test.go`, `types_copyright_test.go`, `protocol_test.go`, `process_segment_step3to5_test.go`, `extraction_fanout_command_test.go`, `youtube_pipeline_test.go`, `job_handler_test.go` | sostituzione Drive delle 23 clip (`reprocessed.tsv`) |
| 05 | `resolveDefaultConfigPath` + `anchorDataDirToConfigFile` + `guardCASPath` | `data_dir_anchor_test.go`, `cas_guard_test.go` | — |
| 06 | `scripts/admin-service-env` | `bash -n` | token in `/etc/velox` (deploy) |
| 07 | reindex su `--asset-id` via `RequestIndex` | build | prova live |
| 09 | errore completo, retry 3×, attesa outbox per-asset | `CountByEventTypeStatusAndAggregate` | prova live 23 index |

Verifiche eseguite: `go build ./...` pulito; `go test` verde su `internal/platform/youtube`,
`internal/platform/postgres/media`, `pkg/apiutil`, `internal/capabilities/youtube/dto`,
`internal/capabilities/assets/youtube`.
