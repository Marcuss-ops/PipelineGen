# 14 — [P2] Sprechi nel codice Go di PipelineGen: claim aging, retry sweeper, `/ready`, cache embedding, log migrazioni, timeout cleanup

**Data:** 2026-12-16
**Stato:** IMPLEMENTATO E TESTATO in locale (20:22Z) — deploy/restart non eseguito: un'altra sessione sta usando servizio e repo (onboard-folder attivo, commit `477ae0f62` alle 20:16Z).
**Area:** `internal/platform/sqlite/jobs/`, `internal/capabilities/jobs/`, `internal/platform/httpserver/transport/health.go`, `internal/app/modules/search/embedding_adapters.go`, `internal/platform/sqlite/migrations_discovery.go`, `internal/capabilities/jobs/scheduling/registry_media.go`

## Evidenza (audit 20:06–20:09Z)

1. `system.cleanup` con timeout 2 min: il giro 20:06:32–20:08:32 ha fatto retention, poi `VACUUM` di `jobs.db` (2,49 GB) è stato tagliato con `context deadline exceeded`; db2/db3 non toccati. Durante il job `/ready` ha dato 503 e `database is locked`.
2. `refreshClaimAging` faceva un `UPDATE` a ogni `ClaimNext`: 42 worker × poll 2 s.
3. `requeueDueRetries` era chiamato da tutti i 42 worker a ogni giro: 42 scansioni identiche `RETRY_WAIT`.
4. `/ready`: cache TTL 60 s ma refresh sincrono alla scadenza (3,08 s misurati); 503 durante VACUUM.
5. Ricerca semantica: `EmbedQuery` senza cache; log live `embed_ms` 336–900 (freddo 3652).
6. Startup: 4 DB × ~9 `migration version gap detected` per avvio; `migrations complete` ripetuto per piano.

## Fix applicati

| # | File | Modifica | Test |
|---|---|---|---|
| 1 | `internal/capabilities/jobs/scheduling/registry_media.go` | `TypeSystemCleanup` timeout 2 min → 30 min (copre retention + VACUUM su 4 piani). Il doppio VACUUM era già saltato da `1dd0103ac`. | `go test ./internal/capabilities/jobs/scheduling/ -count=1` |
| 2 | `internal/platform/sqlite/jobs/repository_claims_lane.go`, `repository.go`, `repository_jobs_crud.go`, `repository_claims.go`, `lifecycle_aggregation.go`, `transition.go` | Guardia in memoria `agingNextCheck`: `refreshClaimAging` salta l'UPDATE finché nessuna riga QUEUED ha superato la soglia oraria. Dopo il refresh legge `MIN(claim_next_age_millis)` (una lettura, tetto 1 h). `Create`/`CreateInTx`/`Retry`/`RequeueDueRetries`/`RequeueDeferredLongform`/`RequeueExpiredLeases`/`Transition→QUEUED` invalidano la guardia. | `TestRefreshClaimAgingSkipsUntilCachedBoundary` |
| 3 | `internal/capabilities/jobs/runner.go` (già presente) + test | Un solo worker per pool fa `RequeueDueRetries` (`sweepRetries=false` sugli altri). | `TestRunnerBuildWorkersEnablesSingleRetrySweeper` |
| 4 | `internal/platform/httpserver/transport/health.go` | Stale-while-revalidate: cache scaduta → risposta immediata con ultimo esito buono + 1 probe in background (`refreshReadyCache`). Cache fredda e `?fresh=true` restano sincroni. Probe fallito non viene messo in cache. | `TestReadyResponseReusesCacheWithinTTLAndHonorsFresh`, `TestReadyResponseServesStaleWhileBackgroundProbeRuns` |
| 5 | `internal/app/modules/search/embedding_adapters.go` | Cache LRU 512 voci (~1,5 MB) su `(channel, text)` in `EmbedQuery`; copia del vettore in ingresso/uscita; errori non in cache. | `TestEmbeddingRegistryAdapterCachesQueryVectors` |
| 6 | `internal/platform/sqlite/migrations_discovery.go`, `migrations.go` | Gap aggregati in un solo `Warn` per directory per processo (`migrationGapWarned`); i piani successivi non ripetono gli stessi warning. | `TestWarnOnGapsAggregatesAndLogsOncePerDirectory` |

## Verifiche eseguite

```bash
cd refactored
export GOWORK=off GOFLAGS=-mod=mod GOPROXY=off
go test ./internal/platform/httpserver/transport/ -run 'TestReady|TestHealthHandler' -count=1   # ok
go test ./internal/platform/sqlite/jobs/ -run 'TestRefreshClaimAging|TestRequeueDueRetries|TestClaimNextMatching_MaterializedAging' -count=1  # ok
go test ./internal/app/modules/search/ -run 'TestEmbeddingRegistryAdapterCachesQueryVectors' -count=1  # ok
go test ./internal/capabilities/jobs/ -run 'TestRunnerBuildWorkersEnablesSingleRetrySweeper' -count=1   # ok
go test ./internal/platform/sqlite/ -run 'TestWarnOnGaps' -count=1   # ok
go test ./internal/platform/sqlite/assets/imagesregistry/ -run 'TestIncrementalVacuum' -count=1  # ok
go test ./internal/capabilities/jobs/scheduling/ -count=1   # ok
go build -o /tmp/pipelinegen-check ./cmd/server   # ok
```

Build essenziale: `pipelinegen` compilato in `/tmp/pipelinegen-check`. Nessuna build C++.

## Non fatto / prossimi passi

- Deploy del nuovo binario e restart `pipelinegen`: rimandato per non interrompere la sessione parallela e il job `onboard-folder` attivo. Dopo il restart verificare: 1 sola riga `migration version gap detected` per directory, `/ready` resta <100 ms dopo la prima chiamata, `system.cleanup` completa senza `context deadline exceeded`.
- Misurare su ricerca semantica: seconda query identica deve mostrare `embed_ms` ~0.

## Criteri di chiusura

- [x] Fix 1–6 nel codice con test mirati verdi.
- [x] Build essenziale `pipelinegen` ok.
- [x] Ticket 03 e 09 aggiornati con questi esiti.
- [ ] Deploy e verifica live post-restart (rimandati: servizio occupato da altra sessione).
