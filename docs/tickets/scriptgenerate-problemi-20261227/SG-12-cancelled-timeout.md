# SG-12 — Distinguere cancel client e timeout enqueue

**Stato:** FATTO
**Priorità:** P3
**Area:** `script.generate` / error mapping
**Evidenza:** writeGenerateSubmitError splits DeadlineExceeded (504) and Canceled (499) in handler_generate_response.go; handler_guard_order_test.go

## Problema
`writeGenerateSubmitError` mappa sia `context.Canceled` sia `context.DeadlineExceeded` su `504 JOB_ENQUEUE_TIMEOUT`. Una cancellazione del client viene presentata come timeout del server, rendendo difficile la diagnostica e i retry.

Evidenza: `handler_generate_response.go:54-60`.

## Soluzione strutturale
Separare i due casi e propagare un codice distinto; il client può decidere se ritentare con la stessa idempotency key.

### File: `handler_generate_response.go`
```go
if errors.Is(err, context.DeadlineExceeded) {
    c.JSON(http.StatusGatewayTimeout, gin.H{"ok":false,"error":"JOB_ENQUEUE_TIMEOUT"})
    return
}
if errors.Is(err, context.Canceled) {
    c.JSON(499, gin.H{"ok":false,"error":"REQUEST_CANCELED"})
    return
}
```
Se 499 non è accettato dall'infra, usare `408 Request Timeout` con `code: REQUEST_CANCELED`.

### File: `handler_generate_handler.go`
Non trattare `c.Request.Context().Err()` come errore di submit: se il client ha annullato dopo il commit, il job può esistere. Loggare `job_id` e idempotency key.

### Test di chiusura
- Context cancellato prima del submit → 499/408 con codice corretto.
- Timeout del submit → 504 invariato.
- Replay con stessa idempotency key dopo cancel → restituisce il job esistente.
