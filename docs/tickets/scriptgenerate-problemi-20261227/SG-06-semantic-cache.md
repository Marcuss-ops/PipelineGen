# SG-06 — Cache del probe semantico

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.preflight` / motore semantico
**Evidenza:** handler_preflight_semantic.go probeCache + singleflight; handler_preflight_semantic_cache_test.go

## Problema
`collectPreflightSemanticEngine` esegue un probe del binario semantico a ogni richiesta. Stessa lingua e stesso motore producono lo stesso esito, quindi il costo è ripetuto inutilmente.

Evidenza: `handler_preflight_semantic.go:40-62`.

## Soluzione strutturale
Cache per lingua con TTL breve e `singleflight`; il probe non deve girare dentro il lock.

### File: `internal/capabilities/script/handler_preflight_semantic.go`
```go
type probeCache struct {
    mu sync.Mutex
    ttl time.Duration
    entries map[string]probeEntry
}
type probeEntry struct { err error; expires time.Time }
```
Aggiungere al `HandlerGenerate` un campo `semanticProbeCache *probeCache` inizializzato in `NewHandlerGenerate` con TTL da configurazione (`SCRIPT_SEMANTIC_PROBE_TTL`, default 30s).

### File: `internal/capabilities/scripts/preflight/semantic.go` o punto di wiring
Avvolgere `SemanticEngineProbe` in un adapter con cache; usare `golang.org/x/sync/singleflight` per deduplicare chiamate concorrenti sulla stessa lingua.

### File: `internal/capabilities/script/handler_preflight_semantic.go`
Prima del probe:
```go
if err, ok := h.semanticProbeCache.Get(language); ok {
    if err != nil { add error } else { report.SemanticEngine = "ok" }
    return
}
```
Dopo il probe, salvare anche l'errore (con TTL più breve per errore, es. 5s) per evitare martellamento su motore spento.

### Test di chiusura
- Due chiamate consecutive con stessa lingua → un solo `Probe`.
- Lingua diversa → nuovo probe.
- Scadenza TTL → nuovo probe.
- Errore transitorio non resta in cache oltre il TTL breve.
