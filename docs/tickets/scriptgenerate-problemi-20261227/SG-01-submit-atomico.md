# SG-01 — Submit atomico di run, job e outbox

**Stato:** FATTO
**Priorità:** P1
**Area:** `script.generate` / persistenza
**Evidenza:** internal/capabilities/scripts/submission/submission.go; deterministic run id (run_starter.go); run_id nel payload outbox (generation_submission_transaction.go); recordRunJobID/ReconcileJobID; run_starter_deterministic_test.go; consumer outbox materializza il run da run_id (EnsureSubmissionRun + test)

## Problema
`HandlerGenerate.Generate` esegue tre scritture separate: `scriptgenSvc.Start` (run ledger su observability DB), `submitter.Submit` (job + operation + outbox su jobs DB), `scriptgenSvc.SetJobID`. Un errore dopo `Submit` lascia un job in coda con run `FAILED`; un crash tra `Start` e `Submit` lascia un run orfano. Il chiamante può ricevere 500/504 pur avendo un job attivo.

Evidenza: `internal/capabilities/script/handler_generate_handler.go:290-340`.

## Soluzione strutturale
Il commit del job deve essere l'evento che rende visibile il run. Non introdurre una transazione distribuita tra SQLite diversi: usare il patron **submit-first + run ledger idempotente** con riconciliazione, oppure una singola transazione nel DB jobs con outbox verso `GenerationRun`.

### File: `internal/capabilities/scripts/submission/submission.go` (nuovo)
Definire un contratto unico:

```go
type SubmissionCommit struct {
    JobID     string
    RunID     string
    PayloadHash string
    IdempotencyKey string
}

type AtomicSubmitter interface {
    SubmitAndRecordRun(ctx context.Context, req SubmitRequest, run CreateRunInput) (*SubmissionCommit, error)
}
```

### File: `internal/capabilities/script/handler_generate_handler.go`
Sostituire il blocco Start/Submit/SetJobID con una sola chiamata:

```go
commit, err := h.submitter.SubmitAndRecordRun(submitCtx, submitReq, runReq)
if err != nil { writeGenerateSubmitError(c, err); return }
writeGenerationRunSuccess(c, commit.Run, commit.JobID, res, replay, cmd.Envelope)
```

### File: `internal/capabilities/scripts/*` e `jobs/repo.go`
1. Nel DB jobs, inserire job + operation + outbox nella transazione esistente.
2. Inserire nella stessa transazione un evento `script.run.requested` con `run_id` deterministico (`hash(idempotency_key)`).
3. Un consumer idempotente crea/aggiorna il run in observability DB. Se il consumer muore, l'evento resta e viene ripreso.
4. `SetJobID` diventa un update idempotente derivato da `run_id`; non è più sul percorso HTTP.

### Test di chiusura
- Test che simula errore del run ledger dopo il commit: il job resta QUEUED e un reconciler crea il run.
- Test replay con stessa `Idempotency-Key`: nessun secondo job né secondo run.
- `go test ./internal/capabilities/script/... ./internal/capabilities/scripts/... -count=1`.

## Rollback
Mantenere il fallback attuale dietro feature flag `SCRIPT_ATOMIC_SUBMIT=1`; il flag si attiva dopo che il consumer outbox è in produzione.
