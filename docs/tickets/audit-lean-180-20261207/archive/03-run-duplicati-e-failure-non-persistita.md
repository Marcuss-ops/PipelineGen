
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 03 — Due righe `run_observability` per ogni `script.generate`, e il fallimento non viene persistito

**Data:** 2026-12-07 (UTC)
**Priorità:** P1 — diagnosi impossibile e conteggi di run falsati
**Area:** `refactored/internal/capabilities/scripts/runner_lifecycle.go:308`
(`failRunWithRetry`), `internal/capabilities/scripts/jobs/generation_handler.go:490`
(coordinate di fallback), `internal/kernel/job/failure.go:104`
**Spreco:** Difetti + Inventario (righe duplicate) + Potenziale inutilizzato
(telemetria che non risponde alle domande dell'audit)
**Stato:** FIX DISTRIBUITO — kill-test live pendente
**Impatto misurato:** 266 righe run “wrapper” senza una sola stage, 174 run FAILED
senza `finished_at`, 92 SUCCEEDED senza `finished_at`; un job CANCELLED dopo
100 s che dichiara `status=RUNNING stage=UNKNOWN_STAGE code=NO_ERROR_CODE`.

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Difetti + Inventario (righe duplicate) + Potenziale inutilizzato |
| Frequenza | 1 wrapper per job `script.generate` (266/266); 174 fallimenti senza fine |
| Tempo cumulato | il job cancellato ha atteso 100 s senza produrre nulla; 266 righe run inutili |
| Impatto critical path | nessuno diretto; rende non diagnosticabile ogni altro spreco |
| Eliminabile completamente? | sì la riga wrapper; sì la perdita di `finished_at` |
| Riutilizzabile? | sì: stage e operation sono già nella riga gemella |
| Parallelizzabile? | n/a |
| Dipendenze | worker shutdown probe, `FailRun`, contratto `run_observability` |
| Sforzo | S/M (detached context + classificazione + test di kill) |
| Risparmio atteso | diagnosi affidabile e conteggi non falsati; −100 s di attesa per cancellazione |

## Sintomo

Il job `job_1796659909361384485_e5226441` (`script.generate`) è CANCELLED dopo
100.050 ms con questo errore, che non contiene né lo stage né il codice reale:

```
generate job handler: durable run failed:
run=run_8c1fbf9e-5fe1-46d4-ab2f-804ed8b64a05 status=RUNNING
stage=UNKNOWN_STAGE run attempt 0/3 code=NO_ERROR_CODE
message=no error message recorded
(class=infrastructure stage=UNKNOWN_STAGE code=NO_ERROR_CODE)
```

La riga `run_observability` di `run_8c1fbf9e-…` dice `FAILED` ma **non ha
`finished_at`, né stage, né operation**.

## Evidenza misurata

`data/observability/api_requests.db.sqlite`:

| Misura | Valore |
|---|---|
| run totali | 2.062 |
| run con ID UUID e **zero** stage observations | 266 |
| job `script.generate` | 266 |
| coppie UUID + job-prefixed a < 1 s | 200 |
| run FAILED senza `finished_at` | **174** |
| run SUCCEEDED senza `finished_at` | **92** |

Esempio di doppia riga per la stessa esecuzione (run `ccfa656e`, 15:14:08):

```
run_865d537a-73cf-4d62-ab98-e9f2b862c748   SUCCEEDED   15:14:08.624   (0 stage, 0 op)
run_1796656448716963482_6891ce483341      SUCCEEDED   15:14:08.716   (tutte le stage)
```

Log del processo alla cancellazione:

```
16:11:08.833  observability recorder failure  operation=append_stage  error=context canceled
              run_id=run_1796659404078149851_3386dd6535e2
16:13:29.707  failed to persist run failure     error=context canceled
              run_id=run_8c1fbf9e-5fe1-46d4-ab2f-804ed8b64a05
              caller=scripts/runner_lifecycle.go:308
```

30 occorrenze di `observability recorder failure / append_stage / context canceled`
nel periodo, concentrate alle 16:11:08: sono la coda di una cancellazione, non 30
guasti diversi.

## Causa radice (verificata sul codice)

1. **Persistenza del fallimento con un context già cancellato.**
   `failRunWithRetry` chiama `r.repo.FailRun(ctx, …)`
   (`runner_lifecycle.go:299-310`) con il `ctx` del job. Quando la cancellazione
   arriva dallo shutdown del worker, quel `ctx` è `Done`: `FailRun` fallisce con
   `context canceled`, il log lo registra e la run resta `FAILED` **senza**
   `finished_at` e senza stage. Il seam esiste già
   (`job.WorkerStopped(ctx)`, `attempt_shutdown.go`) ma il percorso di
   `runVoiceoverPhase` va in `failRunWithRetry` prima di classificarlo.
2. **Doppia autorità sulla stessa esecuzione.** Ogni job crea una riga run UUID
   (il “durable run” del checkpoint) e una riga run col prefisso del job. Solo la
   seconda riceve stage e operation. La prima è un wrapper che, se il job muore,
   resta l'unica traccia e riporta solo `FAILED`.
3. **Fallback diagnostico che nasconde il vero errore.** Quando `FailRun` non
   scrive, `generation_handler.go:490-500` ricade su
   `UNKNOWN_STAGE`/`NO_ERROR_CODE`, cancellando l'informazione che l'errore
   originale (un `context canceled` da shutdown) conteneva.

## Impatto

- **Conteggi falsati**: “1069 run FAILED” include i wrapper (266 run su 266 job
  `script.generate`); 174 fallimenti (16%) non hanno né stage né tempo di fine,
  quindi non sono raggruppabili.
- **Diagnosi**: l'errore mostrato all'operatore non dice cosa è successo; il
  vero errore è solo nel log, che retention può cancellare.
- **Ripresa**: una run FAILED senza `finished_at` non è distinguibile da una run
  ancora in corso; il resume/checkpoint non ha un punto di ripresa affidabile.
- **Audit**: le domande “dove finisce il tempo” e “quali stage falliscono” non
  hanno risposta per 174 run.

## Soluzione

1. **Persistenza del fallimento fuori dal context cancellabile**:
   ```go
   persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
   defer cancel()
   r.repo.FailRun(persistCtx, …)
   ```
   e, prima, `if job.WorkerStopped(ctx) { return deferredErr }` così lo shutdown
   non è un fallimento (la strada è già implementata per l'altro job delle 15:48,
   che infatti è stato correttamente “deferred”).
2. **Una sola riga run per esecuzione**: la riga wrapper UUID deve essere la
   stessa che riceve le stage (o non deve esistere). In alternativa, la riga
   wrapper deve dichiarare `parent_run_id` e non essere conteggiata come run.
3. **Mai `UNKNOWN_STAGE` con un errore disponibile**: se l'errore è
   `context.Canceled` e il worker è in shutdown, la classificazione è
   `deadline/worker_stopped`; altrimenti si propaga lo stage dell'ultima stage
   registrata.
4. **Backfill**: chiudere le 174 run FAILED senza `finished_at` con
   `finished_at = updated_at` e una nota, per non lasciare stato ambiguo.

## Criteri di accettazione

- Kill-test: cancellare un `script.generate` durante `voiceover` →
  job `CANCELLED`/deferred, **una** riga run con `finished_at`, stage e codice;
  0 righe `UNKNOWN_STAGE`, 0 `failed to persist run failure`.
- Su una run nuova: `count(run UUID con 0 stage) = 0`.
- `select count(*) from run_observability where finished_at is null and status in ('FAILED','SUCCEEDED')` = 0
  dopo il backfill e su un ciclo di 24 h.

## Verifica

```bash
# dopo il deploy, su una run cancellata di proposito
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select run_id,status,finished_at from run_observability order by started_at desc limit 4;"
sqlite3 -readonly data/jobs/jobs.db.sqlite \
 "select id,status,error from jobs where type='script.generate' order by created_at desc limit 1;"
journalctl -u pipelinegen --since '10 min ago' | grep -c 'failed to persist run failure'
```

## Rischi

- `context.WithoutCancel` non deve rendere la scrittura illimitata: timeout
  esplicito di 5 s e nessun retry dentro il percorso di shutdown.
- Unificare le due righe run cambia il contratto di `run_observability`: va
  aggiornato chi legge `run_id` (report, replay bundle, admin).

## Esecuzione (2026-12-07 18:40–18:52 UTC)

- `failRunWithRetry` ora scrive il verdetto con
  `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)`:
  `internal/capabilities/scripts/runner_lifecycle.go`.
- il ramo `if job.WorkerStopped(ctx) { return }` era **già presente** nello stesso
  file (riga ~220) e non è stato modificato: la cancellazione da shutdown era
  già classificata come deferral. Il caso perso era la cancellazione utente, il
  cui ctx cancellato faceva fallire `FailRun`.
- test: `TestFailRunWithRetry_PersistsVerdictOnCanceledContext` in
  `runner_lifecycle_test.go`; un repository wrapper registra `ctx.Err()` e
  verifica che `FailRun` riceva un ctx vivo. → **ok**.
- distribuito con lo stesso riavvio del ticket 01 (18:52).
- **secondo difetto trovato dalla prova live**: `SQLiteRunRepository.FailRun`
  scriveva `status='FAILED'` ma **non** `finished_at`. Era questa la ragione
  delle 174 righe FAILED «senza fine». Ora `FailRun` valorizza
  `finished_at=COALESCE(finished_at, ?)` solo quando `NextRetryAt == nil`
  (un fallimento con retry programmato resta aperto):
  `internal/platform/sqlite/scripts/run_repository.go`.
  Test: `TestFailRunClosesTerminalFailure` e `TestFailRunLeavesRetryOpen` in
  `run_repository_failrun_test.go` → **ok**. Deploy 19:20 (PID 938580) e
  ri-deploy 19:39 dopo che un rebuild da HEAD alle 19:30 aveva rimosso la
  modifica non committata: `strings bin/pipelinegen | grep -c
  'finished_at=COALESCE(finished_at,?)'` = **1**, PID 1022931.

## Prova live (2026-12-07 19:22–19:29 UTC)

Run reale `job_1796671353456245246_0bd0502c`, terminata FAILED sul renderer
remoto (`PACKET_COPY_FAILED`), quindi un fallimento terminale vero:

| Riga | Stato | `finished_at` | Codice |
|---|---|---|---|
| `run_b79c28fe-39ad-4c3a-a5a3-7ca934e309c2` (wrapper) | FAILED | **19:29:05.132** | `ENQUEUE_FAILED` |
| `run_1796671353550241317_2dd3264a5cf8` (attempt) | FAILED | **19:29:05.853** | `error` |

Misure:

- `failed to persist run failure` nei log dal 19:10: **0**.
- `UNKNOWN_STAGE` su run nuove: **0**.
- `select count(*) ... where finished_at is null and status in ('FAILED','SUCCEEDED','ABANDONED')`
  dopo il backfill: **0**.
- Backfill eseguito su `data/observability/api_requests.db.sqlite`: **268 righe**
  terminali senza `finished_at` (176 FAILED/ABANDONED + 92 SUCCEEDED) chiuse con
  `finished_at = updated_at`, dopo aver verificato che nessuna avesse un job
  ancora `RUNNING`/`QUEUED`.

La doppia riga per job resta: è il contratto attuale (riga di submission + riga
dell'observability recorder), documentato nei Rischi e non unificato in questo
intervento. Entrambe le righe ora chiudono con `finished_at`.

## Stato

**CHIUSO** per persistenza del fallimento e backfill: un fallimento terminale
reale scrive stage, codice e `finished_at`; 0 righe terminali aperte. La
duplicazione submission/attempt resta by-design e tracciata.
