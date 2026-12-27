# SG-02 — Error code corretto per ogni gate di submit

**Stato:** FATTO
**Priorità:** P1
**Area:** `script.generate` / contratto HTTP
**Evidenza:** internal/capabilities/script/submission_errors.go; handler_gate_codes_test.go; gate_errors typed projection in preflightReport

## Problema
`collectFinalJobStockPoolIdentity`, `collectDurationBudget` e `collectFinalJobCapabilities` scrivono in `report.Errors`; poi il codice chiama `writeStockSubmissionError`, che risponde sempre con `code: STOCK_VALIDATION_FAILED`. Un errore di durata o di capability viene quindi comunicato come stock pool.

Evidenza: `internal/capabilities/script/handler_generate_handler.go:236-252`, `handler_stock_pool.go:37`.

## Soluzione strutturale
Un solo tipo di errore per gate, con codice, stage e dettagli. Non usare `report.Errors []string` come contenitore semantico.

### File: `internal/capabilities/script/submission_errors.go` (nuovo)
```go
type GateError struct {
    Code    string   `json:"code"`
    Stage   string   `json:"stage"`
    Message string   `json:"message"`
    Details []string `json:"details,omitempty"`
}
func (e GateError) Error() string { return e.Message }
```

### File: `internal/capabilities/script/handler_generate_handler.go`
```go
if errs := h.submitGates(ctx, cmd.Envelope); len(errs) > 0 {
    writeGateErrors(c, errs)
    return
}
```

`writeGateErrors` sceglie `errors[0].Code` (o `MULTIPLE_GATE_FAILURES` con `extra.errors`) e restituisce 422. I messaggi restano quelli dei collector.

### File: `internal/capabilities/script/handler_stock_pool.go`
Rinominare `stockSubmissionErrors` in `stockGateErrors` e restituire `[]GateError` con:
- `STOCK_VALIDATION_FAILED` per ref stock
- `DURATION_BUDGET_FAILED`
- `FINAL_JOB_CAPABILITY_FAILED`
- `FINAL_JOB_HANDOFF_NOT_WIRED`

### File: `handler_preflight_duration_budget.go`, `handler_preflight.go`
I collector devono ritornare `[]GateError` oppure popolare un campo tipizzato `report.GateErrors` mantenendo `Errors` per compatibilità JSON. `preflightReport` può esporre `gate_errors` senza rompere i client.

### Test di chiusura
- POST `/generate` con stock pool rotto → `STOCK_VALIDATION_FAILED`.
- Con duration budget corto → `DURATION_BUDGET_FAILED`.
- Con capability mancante → `FINAL_JOB_CAPABILITY_FAILED`.
- Contract test sul JSON di risposta.
