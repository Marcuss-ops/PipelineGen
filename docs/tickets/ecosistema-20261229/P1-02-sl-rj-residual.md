# P1-02 · Residui SL e RJ nei repository locali

**Stato:** APERTO · **Priorità:** P1 · **Repository:** `PipelineGen` (`refactored/`), con dipendenze di build su `RenderingGen` e `BrainRust` solo dove indicato.

Le schede originali restano la fonte di verità: [`SL-05/17/18/19/20/21`](../script-latenza-20261226/00-INDEX.md) e [`RJ-01…RJ-06`](../jobs-20261228/00-INDEX.md). Questo ticket non le riapre: aggrega ciò che è già corretto nel codice e manca di certificazione, evitando di riscrivere work funzionante.

## SL-05 · Budget di rendering persistente

- **Dove:** `internal/capabilities/scripts/runner_retry.go::deriveErrorCode`, `scriptgen.DecideRetry` (usato da `generation_handler_failure.go::incompleteRunError`), `internal/platform/sqlite/jobs` per il ledger del run.
- **Già presente:** il verdetto di retry è professato da `DecideRetry` e richiede `NextRetryAt`; il job non fallisce quando il run ha ancora budget.
- **Manca:** il budget non è esposto nel report `/full`, quindi non si può dimostrare che un defer sia avvenuto per budget residuo e non per errore mascherato.
- **Fix locale:** aggiungere `retry_budget_remaining` e `retry_at` a `contract.RemoteFinalJobResult` e valorizzarli in `incompleteRunError`. Test: `generation_handler_run_retry_test.go` con `waited=true, budget=1` → il receipt contiene i due campi.

## SL-17 · Distinguere cleanup, expiry e mancato upload

- **Dove:** `internal/capabilities/voiceover/service/orphan_sweeper.go` (retention 30 giorni), `internal/capabilities/scripts/jobs/generation_handler_failure.go`, `internal/capabilities/jobs/delivery_visibility.go:294`.
- **Già presente:** `delivery_visibility.go` rifiuta di considerare un sidecar come delivery del master; lo sweeper ha una finestra documentata.
- **Manca:** tre esiti diversi confluiscono ancora in messaggi di errore simili.
- **Fix locale:** introdurre tre codici stabili — `ORPHAN_CLEANUP`, `LEASE_EXPIRED`, `UPLOAD_NOT_CONFIRMED` — in `deriveErrorCode`, con `errors.Is` dedicati. Test: `failure_class_table_test.go` con i tre casi e classi attese (infrastruttura vs configurazione).

## SL-18 · CAS dello spool, replay e crash concorrenti

- **Dove:** `internal/platform/remotejob/cas.go`, `client_spool_cas_test.go`, `client_idempotency_test.go`, `client_admission_race_test.go`, `remote_final_job.go::reconcileStalePrepare`.
- **Già presente:** CAS, idempotency key, riconciliazione delle ricevute stale e test di race all'ammissione.
- **Manca:** il crash *dopo* la pubblicazione dello spool ma *prima* del persist del riferimento non ha un test che conti gli upload.
- **Fix locale:** aggiungere `TestSpoolReplayUploadsOnce` in `client_spool_cas_test.go`: due chiamate con lo stesso envelope e crash simulato tra le due; assertion `uploads == 1` e reference persistita. Collegato a P0-01: la ricevuta autorevole è il riferimento da persistere.

## SL-19 · Benchmark dell'assembly

- **Dove:** `internal/platform/media/assemblyready/{certify.go,probe.go,cache.go,facts.go}`, `internal/platform/media/finaljob/fragment_io.go`, test `assemblyready/*_test.go`.
- **Già presente:** certificato assembly-ready, cache L1/L2 e sidecar di identità dei frammenti.
- **Manca:** benchmark comparativo su dataset reale: copy-only vs ricodifica, cache fredda vs calda.
- **Fix locale:** aggiungere un test bench deterministico in `assemblyready/` con 20 clip certificate e misurare `decode+compose+encode` separatamente; il gate deve restare verde con `copy-only` quando i fatti lo consentono. Nessuna ottimizzazione va accettata senza il benchmark.

## SL-20 · Outbox Drive e recovery senza duplicati

- **Dove:** `internal/app/wiring/finalizedrive/finalize_drive_outbox.go` e `_test.go`, `internal/capabilities/jobs/delivery_visibility.go`, `internal/capabilities/jobs/finalize/job_completion_writer.go`.
- **Già presente:** pubblicazione canonica via outbox, audit sidecar e visibilità che non scambia i sidecar per il video finale.
- **Manca:** test di recovery dopo crash tra `job_completed` e scrittura dell'audit sidecar.
- **Fix locale:** `TestDriveOutboxRecoveryIsIdempotent`: due passaggi di recovery sullo stesso job; un solo Drive ID, un solo evento `job_completed`, audit sidecar identico.

## SL-21 · Audio longform

- **Dove:** `internal/capabilities/audio`, `internal/capabilities/voiceover`, `BrainRust` per la durata fisica (ticket BrainRust #2/#3 in P2-02).
- **Già presente:** timing canonico e gate di durata.
- **Manca:** segmentazione dell'audio longform e misurazione del guadagno.
- **Fix locale:** aggiungere un test con 60 minuti di audio sintetico che verifichi che la durata fisica dichiarata corrisponda al somma dei segmenti, senza ricodifica dell'intero file. Il work reale rimane in BrainRust: qui si certifica il consumatore.

## RJ-01…RJ-06 · Capacità, IPC, mux, recovery

| Ticket | File locale | Stato del codice | Prova mancante |
|---|---|---|---|
| RJ-01 L2 esaurito | `internal/platform/media/assemblyready/cache.go:38`, `internal/capabilities/assets/maintenance/run_cleanup.go` | Prenotazione capacità e retention presenti | Report di uno stress con L2 quasi pieno: zero job persi, zero retry infiniti |
| RJ-02 preset overlay | `internal/capabilities/overlays/model/model.go:500` | Validazione del piano esplicita | 422 prima della coda su preset incompatibile |
| RJ-03 IPC senza causa | `internal/platform/rustworker`, `internal/platform/media/rustexec` | Errori strutturati dal worker | Un caso reale con `stderr` correlato all'ID job |
| RJ-04 sidecar mancante | `internal/platform/media/finaljob/fragment_io.go:238`, `internal/capabilities/jobs/worker/runner_upload.go:211` | Sidecar obbligatorio nel manifest | Verifica HEAD sul sidecar dopo render |
| RJ-05 workspace staging | `internal/capabilities/jobs/worker/workspace.go:49`, `runner_execute.go:141` | Heartbeat del marker | Nessun workspace orfano dopo 39 render |
| RJ-06 errore solo negli eventi | `internal/capabilities/jobs/handler_get_full_test.go`, `failure_class_table_test.go` | `/full` espone error code e evento | Nessun `FAILED` con `error_code` vuoto |

**Approccio comune:** non aggiungere nuovi flag. Per ciascuna riga, un test che produce l'errore e un controllo su `/api/jobs/<id>/full` che lo renda visibile. Solo dopo la certificazione si passa a P2.

## Criteri di chiusura

- [ ] Ogni SL/RJ qui elencato ha un campo osservabile o un test con nome che lo identifica.
- [ ] Le schede originali vengono aggiornate con versione distribuita ed esito runtime.
- [ ] Nessun ticket chiuso solo perché "il codice c'è".
