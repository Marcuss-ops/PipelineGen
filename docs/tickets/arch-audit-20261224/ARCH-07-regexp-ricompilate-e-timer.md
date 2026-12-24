# ARCH-07 · Allocazioni nascoste: 2 `regexp` ricompilate per chiamata e `time.After` nei loop di retry

**Stato:** IMPLEMENTATO
**Priorità:** P2
**Area:** micro-allocazioni, hot path
**Impatto stimato:** basso sul wall, ma elimina allocazioni inutili nei retry e chiude un pattern che il grep non distingue più dalle regexp di package

## Evidenza misurata (verificata con AST, non con grep)

Un primo conteggio per grep dava 99 occorrenze di `regexp.MustCompile` indentate;
l'analisi AST (`go/parser`, `FuncDecl` bodies) mostra che **quasi tutte sono in
`var (...)` di package** (compilate una sola volta all'init) — quindi innocue.
Le **uniche 2** compilazioni dentro una funzione sono:

```
2  internal/capabilities/images/ingest_utils.go
```

`time.After(...)` in codice di produzione: 25 occorrenze; quelle dentro un loop
(retry/backoff) sono le uniche a rischio di allocazione ripetuta del timer:

| File:riga | Contesto |
|---|---|
| `internal/platform/remotejob/client.go:575` | retry loop di long-poll (`for { ... continue }`) |
| `internal/platform/remotejob/client.go:641` | retry loop di attesa stato |
| `internal/platform/sqlite/retention.go:308` | retry loop busy (max 2 iterazioni) |
| `internal/platform/sqlite/retention.go:360` | retry loop checkpoint |
| `internal/capabilities/jobs/worker/runner_lease.go:196` | retry loop claim lease |
| `internal/platform/sqlite/outboxevents/pool.go:232` | shutdown una-tantum (ok) |
| `internal/app/modules/lifecycle/lifecycle_sweepers.go:31,108,220,265` | delay iniziale una-tantum (ok) |
| `internal/platform/sqlite/jobs/result_store.go` (2), `internal/platform/sqlite/retention.go:308` | loop |

## Causa radice

- `regexp.MustCompile` dentro la funzione: ricompila la RE2 a ogni chiamata
  (allocazione + CPU). In `ingest_utils.go` la funzione è chiamata per ogni
  ingestione immagine.
- `time.After` in un loop: crea un `Timer` nuovo a ogni iterazione; il timer
  vecchio resta fino allo scadere (fino a `next` secondi), quindi in un loop
  stretto si accumulano timer non raccolti.

## Soluzione file-per-file

### 1. `internal/capabilities/images/ingest_utils.go`

```go
// PRIMA (funzione con compilazione per chiamata)
func normalizeImageName(s string) string {
    re := regexp.MustCompile(`[^a-z0-9]+`)
    return re.ReplaceAllString(strings.ToLower(s), "-")
}

// DOPO: variabile di package, compilata una volta
var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func normalizeImageName(s string) string {
    return nonAlnumRe.ReplaceAllString(strings.ToLower(s), "-")
}
```

Aggiungere un benchmark per evitare regressioni:

```go
func BenchmarkNormalizeImageName(b *testing.B) {
    for i := 0; i < b.N; i++ { _ = normalizeImageName("My Image Name 01") }
}
```

### 2. `internal/platform/remotejob/client.go` (righe 575 e 641)

Pattern corretto per un wait ripetuto con deadline esterno:

```go
// PRIMA
for {
    // ... poll ...
    select {
    case <-ctx.Done():
        return finish(last, ctx.Err())
    case <-deadline.C:
        return finish(last, errDeadline)
    case <-time.After(next):
    }
    if next *= 2; next > interval { next = interval }
    continue
}

// DOPO: un solo timer riusato con Reset
timer := time.NewTimer(next)
defer timer.Stop()
for {
    // ... poll ...
    select {
    case <-ctx.Done():
        return finish(last, ctx.Err())
    case <-deadline.C:
        return finish(last, errDeadline)
    case <-timer.C:
    }
    if next *= 2; next > interval { next = interval }
    if !timer.Stop() {
        select {
        case <-timer.C:
        default:
        }
    }
    timer.Reset(next)
    continue
}
```

Identico per `client_admission.go` se ha lo stesso pattern.

### 3. `internal/platform/sqlite/retention.go:308,360`

Stesso pattern: `timer := time.NewTimer(delay)` prima del `for`, `Reset` a fine
iterazione. Il retry è max 2 iterazioni, quindi il guadagno è minimo, ma il
cambio uniforma il file e rimuove l'allocazione.

### 4. `internal/capabilities/jobs/worker/runner_lease.go:196`

Identico: `NewTimer` fuori dal loop di claim.

### 5. Audit automatico per il futuro

Aggiungere al check archcheck (report-only) un AST scan:

```go
// percheck_no_regexp_compile_in_func: fallisce se
// regexp.MustCompile/Compile compare dentro un FuncDecl body.
// percheck_no_time_after_in_loop: report-only, segnala time.After dentro un ForStmt.
```

## Test di regressione

- `go test ./internal/capabilities/images/... -run TestNormalize -count=1`
- Test del retry con `deadline` breve che deve interrompersi esattamente alla
  scadenza (verifica che il timer riusato non perda il primo tick):
  `TestRemoteJobClientRetriesUntilDeadline`.
- Benchmark opzionale: `go test -bench BenchmarkNormalizeImageName -benchmem`
  (deve mostrare `0 allocs/op` per il regex compilato una volta).

## Criterio di chiusura

```bash
go run /tmp/regexscan/main.go internal   # (o il check archcheck) -> 0
grep -rn 'time.After(' internal --include='*.go' | grep -v _test.go  # nessuno dentro un ForStmt
go test ./internal/capabilities/images/... ./internal/platform/remotejob/... ./internal/platform/sqlite/... -count=1
```
