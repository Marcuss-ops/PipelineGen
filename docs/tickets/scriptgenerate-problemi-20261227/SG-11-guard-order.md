# SG-11 — Guard infrastrutturali prima dei gate costosi

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.generate` / ordine validazione
**Evidenza:** nil-submitter guard first in handler_generate_handler.go; header validation before body in handler_generate_request.go; handler_guard_order_test.go

## Problema
Il controlla `h.submitter == nil` avviene dopo stock, final job, duplicate retry e preflight; se il servizio non è cablato, la richiesta esegue comunque I/O costoso prima di rispondere 503. Anche `Idempotency-Key` viene validata dopo il parse completo del payload.

Evidenza: `handler_generate_handler.go:255-275`, `handler_generate_request.go:297`.

## Soluzione strutturale
Definire un ordine fisso di guard: infrastruttura → header → schema → gate. I test devono pinning l'ordine.

### File: `handler_generate_handler.go`
All'inizio di `Generate`:
```go
if h == nil || h.submitter == nil {
    c.JSON(http.StatusServiceUnavailable, gin.H{"ok":false,"error":"operations service not initialized"})
    return
}
```
Poi `buildGenerateCommand` (che può leggere e validare l'header prima del body).

### File: `handler_generate_request.go`
In `buildGenerateCommand`, validare `Idempotency-Key` prima di `bindGenerateEnvelopeForSubmit`. Il body malformato e l'header mancante devono avere priorità definita nei contract test.

### Test di chiusura
- Handler senza submitter + body valido: 503 senza chiamate reader.
- Header mancante + body malformato: decidere e documentare la precedenza (raccomandato header → 400 IDEMPOTENCY_KEY_REQUIRED).
- Test di regressione per l'ordine.
