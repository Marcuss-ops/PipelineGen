# P1-01 · LEAN-01…LEAN-09: tramutare i fix presenti in evidenza

**Stato:** APERTO · **Priorità:** P1 · **Repository:** `PipelineGen` (`refactored/`). Le nove remediation risultano in larga parte implementate; il lavoro mancante è dimostrarle sul runtime, non riscriverle.

**Regola di chiusura:** per ogni riga servono (a) test verde sul checkout, (b) versione distribuita identificata da `make deploy-status`, (c) conteggio/risultato osservato su un job reale. Senza (c) lo stato resta `PARZIALE`.

## LEAN-01 — `asset_not_registered` evitabili

- **Codice:** `internal/capabilities/script/preflight_assets.go:78` emette `ASSET_NOT_REGISTERED` quando non esiste una riga `media_assets` con `local_path` o `drive_link`. `internal/capabilities/script/stock_source_window.go` e il suo test confermano il rifiuto.
- **Cosa è già strutturale:** il controllo è prima della coda e il codice è stabile, non un messaggio libero.
- **Da fare:** in `preflight_assets.go` distinguere `ASSET_NOT_REGISTERED` da `ASSET_UNREADABLE` (riga presente ma `local_path` non leggibile/drive_link scaduto). Oggi i due casi sono aggregati e il retry bot non può separare "catalogo incompleto" da "contenuto non disponibile".
- **Test:** aggiungere `TestPreflightDistinguishesUnregisteredFromUnreadable` in `internal/capabilities/script/preflight_assets_test.go` con due fixture: riga assente e riga con path inesistente.
- **Prova runtime:** conteggio dei 422 `ASSET_NOT_REGISTERED` su 100 invii dopo il deploy; l'obiettivo è l'azzeramento dei casi evitabili, non la soppressione del codice.

## LEAN-02 — Range invalidi rifiutati prima della coda con 422

- **Codice:** `internal/capabilities/script/submission_errors.go:26` è lo scrittore canonico dei 422 dei gate; `internal/capabilities/script/contract/errors.go:91` mappa i codici; `internal/capabilities/audio/frames.go:131` rifiuta `start_us/duration_us` negativi; `internal/capabilities/script/stock/source_window.go` copre le finestre sorgente.
- **Cosa è già strutturale:** la classificazione è centralizzata e il 422 non è mescolato al 400 di payload invalido.
- **Da fare:** aggiungere una validazione esplicita di `source_start_ms >= 0`, `source_end_ms > source_start_ms` e `source_end_ms <= durata certificata` nello stesso gate che produce il 422, con il percorso `items[i].source...` nel messaggio. Evitare che il range passi a `preflight_assets.go` e fallisca più tardi come `asset_not_registered`.
- **Test:** `handler_preflight_duration_budget_test.go` esteso con `invalid negative range`, `end <= start`, `end > certified duration`; tutti devono dare 422 e zero enqueue.
- **Prova runtime:** nessun job `QUEUED` con errore di range nei log del periodo di osservazione.

## LEAN-03 — Ogni job fallito ha error code ed evento

- **Codice:** `internal/capabilities/scripts/jobs/failure_class_rules.go::classifyRunFailure`, `generation_handler_failure.go::incompleteRunError`, `internal/capabilities/jobs/handler_get_full_test.go` (eventi e result esposti da `/full`).
- **Da fare:** aggiungere un test di torta che, per ogni classe restituita da `classifyRunFailure`, richieda `ErrorCode != ""` e almeno un evento terminale. Oggi la tabella copre molte classi ma non garantisce l'invariante per tutte.
- **Test:** `failure_class_table_test.go` → `TestEveryFailureClassHasCodeAndTerminalEvent`.
- **Prova runtime:** query su `/api/jobs?status=FAILED` con `error_code` vuoto o evento terminale assente; l'elenco deve essere vuoto.

## LEAN-04 — Meno di 5 invii future-prefetch per job

- **Codice:** `internal/capabilities/scripts/runner/execution.go:546` (prefetch non tentato), `internal/capabilities/scripts/contracts/audio/prefetch.go:24` (report per asset), `internal/capabilities/scripts/renderqueue/render_queue_map_once.go:351` (log di cache hit/miss/download).
- **Da fare:** introdurre un contatore per `run_id` in `AudioPrefetchReport` e rifiutare il quinto invio con `ErrPrefetchBudgetExceeded`, preservando il report dei primi quattro. Il contatore deve essere persistito con il run, non in una variabile di pacchetto.
- **Test:** `audio_prefetch_budget_test.go` con cinque chiamate: quattro accettate, quinta rifiutata, un solo download per SHA.
- **Prova runtime:** distribuzione di `prefetch_attempts` per job, con massimo < 5.

## LEAN-05 — Lease accettati oltre il 95%

- **Codice:** `internal/capabilities/jobs/worker/runner_lease.go:37` (`ErrLeaseLostDuringRun`), `worker/runner.go`, `worker/tools.go`, `worker/registry.go`, `internal/platform/sqlite/jobs/repository_claims.go::RenewLease` (revisione incrementata a ogni rinnovo).
- **Da fare:** non modificare la macchina a stati; aggiungere una metrica `lease_renew_total{result=accepted|lost}` in `internal/capabilities/jobs/worker_metrics.go` vicino a `wall_time_ms`/`queue_wait_ms`, con etichette per worker e tipo, non per job id.
- **Test:** `worker_observability_test.go` esteso con un rinnovo perso e uno accettato; il rapporto deve essere calcolabile senza leggere i log.
- **Prova runtime:** `accepted / (accepted + lost) > 0.95` su finestra di 24 h; se sotto soglia, il problema è infrastrutturale e va aperto ticket separato, non mascherato nel codice.

## LEAN-06 — Nessun asset ammesso ma non trovato dal bridge

- **Codice:** `internal/capabilities/mediamemory/resolver_projection.go:31` definisce il bridge `media_bindings.asset_id → media_assets.id`; `internal/capabilities/script/preflight_assets.go` verifica il catalogo prima della coda.
- **Da fare:** aggiungere un controllo incrociato in preflight: ogni `asset_id` ammesso nel piano deve essere risolvibile dal bridge; se la riga `media_bindings` esiste ma `media_assets` no, emettere codice dedicato `BRIDGE_ASSET_UNRESOLVED` invece di `ASSET_NOT_REGISTERED`.
- **Test:** `preflight_assets_test.go` con binding orfano e con binding valido.
- **Prova runtime:** zero occorrenze di `BRIDGE_ASSET_UNRESOLVED` nei job ammessi.

## LEAN-07 — Retention attiva e DB sotto 2 GB

- **Codice:** `internal/capabilities/assets/maintenance/run_cleanup.go:77` (piano di retention condiviso), `:142` (`runDBOptimize`: retention + WAL checkpoint + VACUUM), `internal/capabilities/assets/maintenance/retention_planes_test.go` (due piani, tabelle diverse).
- **Da fare:** esporre in `run_cleanup.go` un risultato aggregato `db_bytes_after` per ogni repository, già disponibile dopo il checkpoint, e registrarlo nel report di cleanup. Oggi il test verifica le righe eliminate ma non la dimensione finale.
- **Test:** `retention_planes_test.go` esteso con due DB fittizi sopra/sotto soglia; il report deve segnalare quale supera 2 GB.
- **Prova runtime:** ultimo report di cleanup con `db_bytes_after < 2 GB` per entrambi i piani.

## LEAN-08 — Benchmark delle lane e concorrenza longform

- **Codice:** `internal/platform/sqlite/jobs/repository_claims_scale_bench_test.go` (claim order + `EXPLAIN QUERY PLAN`), `internal/capabilities/jobs/worker_metrics.go` (metriche run), `internal/capabilities/scripts/renderqueue/render_queue_submit.go:156` (`acquireProjectRenderSlot`).
- **Da fare:** convertire il benchmark in test deterministico con dataset fisso e misurare separatamente: attesa eleggibilità → claim, claim → start, start → fine, per lane e per priorità. Aggiungere un caso `longform=1` e `longform=2` sullo stesso dataset.
- **Test:** `repository_claims_scale_bench_test.go` con `EXPLAIN QUERY PLAN` assertato: l'indice `(status, type, execution_lane, claim_effective_priority DESC, created_at ASC, id ASC)` deve restare usato.
- **Prova runtime:** mediana e p95 di `queue_wait_ms` per lane, con numero di worker e capacità L2 annotati. Nessuna conclusione di capacità senza questi numeri.

## LEAN-09 — Quarantena dopo tre errori sullo stesso asset

- **Codice:** non esiste una quarantena per asset in `internal/capabilities/assets`; la quarantena presente (`internal/capabilities/animreg/vulkan_capabilities.go:49`, `internal/capabilities/overlays/preset_image_selection.go:22`) riguarda i motion Vulkan, non gli asset multimediali.
- **Da fare:** aggiungere una tabella `asset_failures(asset_id, failure_count, last_code, quarantined_at)` nel repository assets esistente; incrementare il contatore solo su errori deterministici dello stesso SHA; a 3, escludere l'asset dal pool di selezione e scrivere un evento. La lettura del pool deve filtrare per `quarantined_at IS NULL`.
- **Test:** `asset_quarantine_test.go` con tre errori sullo stesso SHA e un quarto su SHA diverso: solo il primo viene escluso.
- **Prova runtime:** elenco asset in quarantena con codice di errore e data; nessun asset con 3+ errori deterministici ancora selezionabile.

## Criteri di chiusura del ticket

- [ ] Ogni LEAN-xx ha il suo test verde e un campo osservabile nel receipt/metrica.
- [ ] `make verify-main` verde sul checkout che contiene i test.
- [ ] Report runtime salvato per ogni criterio con data, versione binario e conteggio.
- [ ] Nessun criterio chiuso per solo "codice presente".
