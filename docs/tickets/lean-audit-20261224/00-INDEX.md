# Wave LF — Lean time audit · 2026-12-24

**Stato:** wave APERTA (9 ticket, P0/P1/P2)
**Obiettivo:** eliminare gli sprechi misurati nel flusso `script.generate` e ridurre il tempo di attraversamento con correzioni strutturali (pull, poka-yoke, jidoka, flusso continuo).
**Fonte dati:** `refactored/data/jobs/jobs.db.sqlite`, finestra 2026-12-23 00:00 → 2026-12-24 08:40 UTC (105 job `script.generate`), log `pipelinegen.service`, `/metrics`, canary post-release v1.4.101 `job_1798101438619252300_0456e596`.

## Baseline misurata

| Indicatore | Valore |
|---|---:|
| Job `script.generate` | 105 |
| SUCCEEDED (First Pass Yield) | 29 (27,6%) |
| FAILED + CANCELLED | 76 (72,4%) |
| Job-time totale | 1.088 min |
| Job-time bruciato (FAILED+CANCELLED) | 665 min (61%) |
| Attesa coda: mediana / media / p90 / max | 7 / 35 / 94 / 222 min |
| Payload duplicati | 47 job su 22 hash (45%) |
| `remote_final_job` sul wall (campione 24/12) | 88% medio, 94% sul canary v1.4.101 |

## Mappa dei ticket

| ID | Problema | Priorità | File guida |
|---|---|---|---|
| [LF-01](LF-01-remote-final-job-local-finalization.md) | `remote_final_job` domina il wall (88–94%): finalizzazione locale clip-only | P0 | `internal/app/modules/script/finalization_mode_submitter.go`, `internal/capabilities/scripts/finaljob/local_clip_submitter.go`, `config.yaml` |
| [LF-02](LF-02-prewarm-source-uri-rejected.md) | Prewarm rifiutato `HTTP 400 source_uri_rejected` | P0 | `internal/app/modules/script/remote_final_job.go`, `remote_final_job_prewarm.go`, Master `asset_prewarm.go` |
| [LF-03](LF-03-publishing-final-fragment-not-found.md) | `PUBLISHING_DOCUMENTS_FAILED` / `final-fragment asset not found` e spool CAS | P0 | `internal/platform/media/finaljob/segment_prepare.go`, `placement.go`, `remote_final_job.go`, `client_admission.go` |
| [LF-04](LF-04-localized-render-window-clamp.md) | `LOCALIZED_RENDER_ENQUEUE_FAILED` per finestra scena > clip | P0 | `internal/app/wiring/localizedrender/localized_render_request.go`, `handler_preflight_visual_coverage.go` |
| [LF-05](LF-05-provider-timeout-ollama.md) | `PROVIDER_TIMEOUT` Ollama (3m di stallo) | P1 | `internal/app/modules/script/scene_text_generator.go`, `internal/capabilities/scripts/jobs/generation_handler.go` |
| [LF-06](LF-06-asset-not-registered-admission.md) | `ASSET_NOT_REGISTERED`: race di ammissione asset sul Master | P1 | `internal/platform/remotejob/client_admission.go`, `handler_preflight_stock.go` |
| [LF-07](LF-07-render-set-projection.md) | `INCOMPLETE_RENDER_SET` expected/successful divergenti | P1 | `internal/capabilities/scripts/runner_lifecycle.go`, `runner_fixed_render.go` |
| [LF-08](LF-08-queue-variance-effective-concurrency.md) | Mura/Muri: coda p90 94 min, concorrenza effettiva 2 | P1 | `internal/capabilities/scripts/jobs/generation_handler.go`, `disk_admission_adapter.go`, `config.yaml` |
| [LF-09](LF-09-duplicate-payload-dedupe.md) | 45% job su payload duplicati: dedup schedulazione | P1 | `internal/capabilities/script/preflight_duplicate_retry.go`, `internal/platform/sqlite/jobs/recent_failed_submits*` |

## Regola comune di chiusura
Ogni ticket si chiude solo con: commit pushato su `origin/main`, test unitari verdi, evidenza live (job ID + metrica/log) e criterio di rollback documentato.

## Esito deploy 4a8555f99 (2026-12-24)

- LF-01 CHIUSO con live evidence: job `job_1798102611562933506_efcec988`, wall 10,16 s, `remote_final_job` 2,3%, Drive file `1cbwVbfHYM-RGSihZUgB7roLN3PS5zW0O`.
- LF-02..LF-09: fix + test verdi in produzione; resta l'osservazione live sui job reali (prewarm richiede il deploy Master del cambio `velox-asset://` in VeloxEditiingg).
