# SG-05 — Parallelizzare i collector di preflight

**Stato:** FATTO
**Priorità:** P1
**Area:** `script.preflight`
**Evidenza:** preflight_parallel.go runParallel; preflight_plan.go runPreflightCollectors; preflight_parallel_test.go

## Problema
`buildPreflightReport` esegue in serie asset, sottotitoli, stock, publishing, Drive folder, background, clip semantic, semantic engine, overlap e duplicate retry. Un collector lento blocca tutti gli altri.

Evidenza: `handler_preflight.go:572-616`.

## Soluzione strutturale
Dividere i collector in un DAG esplicito con dipendenze e eseguire i rami indipendenti con `errgroup` e `context.WithTimeout` per ramo.

### File: `internal/capabilities/script/preflight_plan.go` (nuovo)
```go
type collector struct {
    name string
    deps []string
    run  func(context.Context, *preflightReport) error
}
```
Registrare i collector e risolvere in livelli; ogni livello va in parallelo.

### File: `internal/capabilities/script/handler_preflight.go`
Sostituire la sequenza di chiamate con:
```go
if err := runPreflightCollectors(ctx, h, env, &report); err != nil { ... }
```
I collector che devono leggere asset già risolti dichiarano `deps: []string{"assets"}`; gli indipendenti vanno in parallelo.

### File: `internal/capabilities/script/preflight_parallel.go` (nuovo)
Helper:
```go
func runParallel(ctx context.Context, timeout time.Duration, fns []func(context.Context) error) error
```
usare `errgroup.Group` con `SetLimit(4)` (o configurabile) e contesto derivato per ogni ramo.

### Cautela
- Conservare l'ordine deterministico di `report.Errors` e `Warnings` (raccogliere per indice, non per ordine di completamento).
- Un ramo va in timeout → `report.Unverified` e warning, non crash.
- Nessun accesso concorrente a `preflightReport` senza mutex o slice per-ticket.

### Test di chiusura
- Un collector con `time.Sleep(100ms)` non rallenta gli altri.
- Output JSON identico a parità di input (ordinamento stabile).
- Test con `-race`.
