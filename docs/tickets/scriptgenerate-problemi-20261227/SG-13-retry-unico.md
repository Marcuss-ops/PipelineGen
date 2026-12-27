# SG-13 — Unificare la decisione di retry run/job

**Stato:** FATTO
**Priorità:** P3
**Area:** `script.generate` / retry
**Evidenza:** internal/capabilities/scripts/retry.go DecideRetry; generation_handler.go/failure uses it; retry_test.go

## Problema
La decisione di retry è distribuita tra `GenerationRun.NextRetryAt`, `pendingRunRetry`, `clearRunRetrySchedule` e commenti che dichiarano `ShouldRetry` senza caller di produzione. Esistono due budget (run e job) e la pulizia del retry avviene con una scrittura detached. Rischio di schedule orfani o job FAILED mentre il run aspetta un retry.

Evidenza: `generation_handler.go:486-534`, `generation_handler.go:719-760`.

## Soluzione strutturale
Un solo owner della decisione: il `GenerationRun` decide `RetryDecision`, il job handler la traduce solo in `job.DeferredAfter` o fail terminale.

### File: `internal/capabilities/scripts/retry.go` (nuovo)
```go
type RetryDecision struct {
    Retry bool
    Delay time.Duration
    Terminal bool
    Reason string
}
func DecideRetry(run *GenerationRun, class FailureClass) RetryDecision
```
Eliminare `pendingRunRetry` duplicato e usare `DecideRetry` in un unico punto.

### File: `generation_handler.go`
```go
decision := scriptgen.DecideRetry(updated, class)
switch {
case decision.Terminal:
    return nil, terminalErr
case decision.Retry:
    return nil, job.DeferredAfter(decision.Delay, decision.Reason)
}
```

### File: `runner.go` / run repo
Assicurare che `NextRetryAt` sia scritto nella stessa transazione del fallimento del run; nessun `clearRunRetrySchedule` detached: se il retry è terminale, il campo viene scritto `nil` nella transazione di FailRun.

### Test di chiusura
- Tabella di verità per classi retryable/non-retryable.
- Simulazione crash tra `FailRun` e deferral: nessun retry orfano.
- Test con `-race` sul handler.
