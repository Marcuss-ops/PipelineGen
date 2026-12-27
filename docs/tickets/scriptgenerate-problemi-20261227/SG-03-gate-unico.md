# SG-03 — Unico SubmissionGate tra preflight e generate

**Stato:** FATTO
**Priorità:** P1
**Area:** `script.preflight` / `script.generate`
**Evidenza:** internal/capabilities/script/gate/gate.go; preflight_cache.go; submission_gate.go; submission_gate_test.go

## Problema
`buildPreflightReport` e `HandlerGenerate.Generate` eseguono gli stessi gate pesanti con chiamate separate. La stessa regola esiste in due posti: un fix in uno può divergere dall'altro (semantic drift), e `/generate` paga di nuovo Drive/DB/stock pool già verificati.

Evidenza: `handler_preflight.go:572`, `handler_generate_handler.go:224-265`, `handler_stock_pool.go:24`.

## Soluzione strutturale
Estrarre un servizio `SubmissionGate` che produce un `GateReport` immutabile. Preflight e generate chiamano lo stesso servizio; il submit può riusare il report se il payload hash coincide.

### File: `internal/capabilities/script/gate/gate.go` (nuovo)
```go
type Report struct {
    PayloadSHA256 string
    Errors []GateError
    Warnings []string
    Verified bool
    ExpiresAt time.Time
}
type Gate interface {
    Evaluate(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) (Report, error)
}
```

### File: `internal/capabilities/script/handler_preflight.go`
`buildPreflightReport` prepara il report descrittivo (assets, stock, warning) ma delega i gate bloccanti a `h.gate.Evaluate`. Il JSON di risposta resta identico.

### File: `internal/capabilities/script/handler_generate_handler.go`
1. Calcolare `sha := scriptpkg.CanonicalPayloadSHA256(cmd.Envelope)` una volta.
2. Cercare un report in cache (in-memory LRU + TTL 60s, chiave `sha+project`).
3. Se presente e valido, saltare i gate pesanti; altrimenti `Evaluate`.
4. Se `len(report.Errors) > 0`, rispondere 422 con lo stesso formato del preflight.

### File: `internal/capabilities/script/preflight_cache.go` (nuovo)
Implementare cache con `sync.RWMutex` e scadenza; includere un HMAC opzionale se il token deve essere passato tra processi. In caso di miss, nessun comportamento nuovo.

### File: `internal/app/wiring/wire_script.go`
Costruire una sola istanza `gate.New(...)` con tutti i reader già esistenti e passarla sia a `NewHandlerGenerate` sia al route preflight.

### Test di chiusura
- Preflight e generate con stesso payload condividono il conteggio delle chiamate reader (test fake).
- Payload modificato → cache miss e nuovo verdetto.
- Un gate rimosso da `SubmissionGate` fallisce un test che verifica la lista dei codici.
