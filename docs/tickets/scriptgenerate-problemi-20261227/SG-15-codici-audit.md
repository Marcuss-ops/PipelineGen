# SG-15 — Consolidare codici e costanti dei gate

**Stato:** FATTO
**Priorità:** P3
**Area:** `script.generate` / contratto errori
**Evidenza:** internal/capabilities/script/contract/errors.go specs+Status; contract/errors_test.go

## Problema
I codici di errore sono stringhe sparse (`STOCK_VALIDATION_FAILED`, `DUPLICATE_RETRY_LIMIT`, `SCRIPT_DUPLICATE_OVERLAP`, ecc.) in file diversi. La stessa stringa viene ricostruita in più punti; un rename o un nuovo gate può divergere dalla documentazione e dai client.

Evidenza: `handler_stock_pool.go`, `preflight_duplicate_retry.go`, `handler_generate_response.go`, `handler_preflight*.go`.

## Soluzione strutturale
Un package `internal/capabilities/script/contract/errors.go` con costanti tipizzate e una tabella di mapping codice → HTTP status.

### File: `internal/capabilities/script/contract/errors.go` (nuovo)
```go
const (
    CodeStockValidation = "STOCK_VALIDATION_FAILED"
    CodeDurationBudget = "DURATION_BUDGET_FAILED"
    CodeDuplicateRetry = "DUPLICATE_RETRY_LIMIT"
    CodeIdempotencyConflict = "IDEMPOTENCY_KEY_CONFLICT"
)
type ErrorSpec struct { Code string; Status int; Retryable bool }
var specs = map[string]ErrorSpec{ ... }
func Status(code string) int
```
Use `contract.Code...` in handler, gate e test; aggiungere un test che verifica che ogni codice emesso abbia uno spec.

### File: `handler_generate_response.go`, `handler_preflight*.go`
Sostituire le stringhe con costanti; `writeGateErrors` usa `contract.Status(code)`.

### Test di chiusura
- Test che estrae tutti i codici dalle risposte di errore e verifica presenza in `specs`.
- Contract test client/HTTP.
