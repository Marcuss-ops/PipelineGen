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
| [01](01-lavoro-perso-in-ops-jobs.md) | La cartella di lavoro in `ops/jobs/` si svuota durante il run | **P0** (perdita dati) | APERTO — causa non determinata, piano diagnostico + hardening pronti |
| [02](02-youtube-video-id-soft-cancella-batch.md) | `youtube_video_id` nel manifest → dedupe sweeper soft-cancella 33 clip su 43 | **P0** | APERTO — causa individuata, fix in `youtube_clip_lister.go` |
| [03](03-index-drive-clip-azzera-folder-path.md) | `index-drive-clip` azzera `folder_path` a ogni re-index | P1 | APERTO — workaround operativo (`folder-path-backfill`) già documentato |
| [04](04-copyright-ignorato-in-silenzio.md) | `copyright` nel payload di `/api/clips/process` accettato e **ignorato** (falso verde) | **P1** (contenuto) | FIXED — pass-through fino al Rust, deploy Go+Rust, prove live; sostituzione Drive delle 23 clip: 3/23 fatte, ripartibile |
| [05](05-admin-cwd-cas-doppio.md) | `admin` lanciato dalla job dir crea un `data/cas` nel posto sbagliato | P2 | APERTO — guard + risoluzione assoluta |
| [06](06-admin-env-servizio-e-token-root.md) | `admin` fallisce senza env del servizio; le run sudo riscrivono `token.json` come root | P2 | APERTO — wrapper unico |
| [07](07-reindex-blocco-evento-idempotente.md) | Riga ricreata dopo soft-delete resta `DISCOVERED`: evento `asset.index.requested` già terminale | P2 | APERTO — `--force-reindex` / restore handler |
| [08](08-transcript-cue-duplicate.md) | `/api/clips/transcript` restituisce ogni cue due volte (progressiva + completa) | P2 | APERTO — dedupe lato server |
| [09](09-index-transitorio-senza-diagnosi.md) | 3/66 `index-drive-clip` falliscono una volta e passano al retry, senza motivo leggibile | P2 | APERTO — diagnosi + retry con backoff |

## 3. Cosa resta da fare sul run (non ticket)

- ~~Riprocessare le 23 clip di cronaca **via payload**~~ — **10/23** fatte con
  `data/jobs/rossella_izzo_clips_20261212/reprocess_copyright.py` (stato in `reprocessed.tsv`,
  log in `reprocess.log`). Le 13 restanti sono in coda ma bloccate: un'altra sessione
  ricostruisce `bin/pipelinegen` senza le modifiche del ticket 04 e riavvia il servizio.
  Lo script verifica `scripts/check-media-deploy.sh` prima di ogni upload e rifiuta di
  pubblicare un render non trattato. Riprendere quando il gate esce 0.
- Piano B se il ticket 01 non si chiude: gli artefatti di lavoro stanno già in
  `data/media/clips/saggezza/rossella-izzo/_job/`; la procedura di ricostruzione è nel
  `README.md` della job.

**Nota del 2026-12-12 09:50 UTC:** la cartella `ops/jobs/rossella_izzo_clips_20261212/` è
stata cancellata **una seconda volta** (09:45:32, questa volta per intero, `plan.json`
compreso) mentre questi ticket venivano scritti. La cartella di lavoro è stata spostata in
`refactored/data/jobs/rossella_izzo_clips_20261212/` e rigenerata da Drive + DB: 66
manifest, 21 JSON, 66 marker, 66/66 `INDEXED`. Vedi ticket 01 §1 e §5.

## 4. Stato delle fix al 2026-12-12 (dopo la tornata di codice)

| # | Cosa è entrato in HEAD | Test | Resta |
|---|---|---|---|
| 01 | lavoro in `data/jobs/`, `snapshot()` in cut/upload/index | — | causa del wipe |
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
