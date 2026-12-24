# ARCH-08 · Concorrenza non strutturata: 81 `go func(` manuali, 23 `errgroup`, nessun recover

**Stato:** PARZIALE (helper + recover + errgroup vidrush/scene)
**Priorità:** P1
**Area:** concorrenza, error handling, resilienza
**Impatto stimato:** un panic in qualunque worker asincrono abbatte il processo intero; gli errori dei worker vengono raccolti a mano e possono perdersi

## Evidenza misurata

```bash
$ grep -rn '^\s*go func(' internal --include='*.go' | grep -v _test.go | wc -l
81
$ grep -rn 'errgroup' internal --include='*.go' | grep -v _test.go | wc -l
23
```

File con più goroutine manuali:

| File | `go func(` |
|---|---:|
| `internal/platform/sqlite/outboxevents/pool.go` | 4 |
| `internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go` | 4 |
| `internal/capabilities/scripts/scene_ready_coordinator.go` | 4 |
| `internal/capabilities/scripts/renderqueue/render_queue_items_batch.go` | 3 |
| `internal/platform/rustworker/worker.go` | 2 |
| `internal/platform/audio/worker_process.go` | 2 |
| `internal/capabilities/youtube/usecase/extraction_fanout.go` | 2 |
| `internal/capabilities/translation/argos_server_translator.go` | 2 |
| `internal/capabilities/scripts/usecase/gencore/segment_validation.go` | 2 |
| `internal/capabilities/scripts/usecase/gencore/segment_batch.go` | 2 |

Esempio verificato, `internal/capabilities/scripts/scene_ready_coordinator.go:217`:

```go
go func() {
    defer c.wg.Done()
    out, err := c.process(scene)
    c.mu.Lock()
    defer c.mu.Unlock()
    if err != nil {
        c.errors = append(c.errors, err)
        return
    }
    // ...
}()
```

Questo gestisce l'errore, ma:
1. se `c.process` va in panic, il defer `wg.Done()` fa il suo lavoro ma il
   panic **non viene recuperato**: il processo muore (nessun `recover` in tutto
   il path);
2. l'ordine e il "primo errore" non sono deterministici (slice sotto mutex);
3. non c'è cancellazione delle sorelle all'errore: tutte le scene continuano.

In `vidrush_registry_searchers.go` (vedi anche ARCH-04) il `go func` scrive su
`queryErrors[i]` e `resultSets[i]` da indici distinti: sicuro in Go, ma se un
worker panica si perde tutto il fan-out.

## Causa radice

Il repo non ha un helper comune per goroutine "fire and forget" con recover e
non usa `errgroup` in modo sistematico. Ogni file reinventa `sync.WaitGroup` +
`sync.Mutex` + slice di errori.

## Soluzione file-per-file

### 0. Helper condiviso: `internal/kernel/concurrency/go.go`

```go
package concurrency

import (
    "context"
    "fmt"
    "runtime/debug"
)

// Go esegue fn in una goroutine con recover. Un panic diventa errore,
// non un crash del processo. Il context serve solo per il logging/cancel.
func Go(ctx context.Context, name string, fn func() error) <-chan error {
    errCh := make(chan error, 1)
    go func() {
        defer func() {
            if r := recover(); r != nil {
                errCh <- fmt.Errorf("%s: panic: %v\n%s", name, r, debug.Stack())
            }
        }()
        errCh <- fn()
    }()
    return errCh
}
```

Per i fan-out con risultato si usa `errgroup.WithContext` (già in go.mod).

### 1. `internal/capabilities/scripts/scene_ready_coordinator.go`

Riscrivere il fan-out delle scene con `errgroup`:

```go
import "golang.org/x/sync/errgroup"

g, gctx := errgroup.WithContext(ctx)
g.SetLimit(sceneConcurrency) // se esiste un limite, altrimenti omettere
results := make([]sceneResult, len(scenes))
for i, scene := range scenes {
    i, scene := i, scene
    g.Go(func() error {
        out, err := c.processSceneSafe(gctx, scene)
        if err != nil {
            return fmt.Errorf("scene %d: %w", i, err)
        }
        results[i] = out
        return nil
    })
}
if err := g.Wait(); err != nil {
    return nil, err
}
```

con

```go
func (c *sceneReadyCoordinator) processSceneSafe(ctx context.Context, scene SceneInput) (sceneResult, error) {
    defer func() {
        if r := recover(); r != nil {
            // usa il logger già presente nel coordinator
            c.log.Error("scene worker panic", zap.Any("recovered", r), zap.Stack("stack"))
        }
    }()
    return c.process(ctx, scene)
}
```

Nota sul panic: il `recover` deve restituire un errore (non solo loggare),
altrimenti il risultato resta zero-valore. Usare la forma `named returns`:

```go
func (c *sceneReadyCoordinator) processSceneSafe(ctx context.Context, scene SceneInput) (res sceneResult, err error) {
    defer func() {
        if r := recover(); r != nil {
            err = fmt.Errorf("scene worker panic: %v", r)
        }
    }()
    return c.process(ctx, scene)
}
```

### 2. `internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go`

Sostituire `sync.WaitGroup` + `queryErrors`/`resultSets` con `errgroup`:

```go
g, gctx := errgroup.WithContext(ctx)
resultSets := make([][]scriptpkg.SegmentAssetCandidate, len(queries))
for i, query := range queries {
    i, query := i, query
    g.Go(func() error {
        release, err := r.querySlots.Acquire(gctx)
        if err != nil { return err }
        defer release()
        found, err := r.Registry.Search(gctx, ...)
        if err != nil { return fmt.Errorf("query %q: %w", query, err) }
        resultSets[i] = found
        return nil
    })
}
if err := g.Wait(); err != nil {
    return nil, err
}
```

Effetto collaterale positivo: al primo errore le altre query vengono cancellate
(comportamento desiderabile: oggi continuano tutte).

### 3. `internal/platform/sqlite/outboxevents/pool.go`

Le 4 goroutine (reclaim ticker, N worker, stop-wait, renew) sono già
controllate con `wg`, `ctx`, `stopChan`. Non vanno convertite a `errgroup`
(sono long-lived loop, non task). L'unico intervento:

- aggiungere `recover` nel corpo di ciascun worker loop, perché un panic in
  `pollAndProcess` oggi termina il processo;

```go
go func(workerID int) {
    defer p.wg.Done()
    defer func() {
        if r := recover(); r != nil {
            p.log.Error("outbox worker panic", zap.Int("worker", workerID), zap.Any("panic", r), zap.Stack("stack"))
        }
    }()
    // ... loop esistente
}(i)
```

- il `go func() { p.wg.Wait(); close(c) }()` (riga 223) è l'idioma standard per
  attendere con timeout: lasciarlo.

### 4. `internal/capabilities/scripts/renderqueue/render_queue_items_batch.go` (3)

Convertire il batch in `errgroup` con `SetLimit` (vedi punto 1): i 3 `go func`
diventano un solo `g.Go` in loop.

### 5. `internal/platform/audio/worker_process.go` e
`internal/platform/rustworker/worker.go` (2 ciascuno)

Sono process supervisor: hanno bisogno di `recover` + kill del child su panic.
Aggiungere il `defer recover` che chiama `p.Stop()` e propaga l'errore.

### 6. Convenzione

Aggiungere una riga in `docs/architecture/` (o `ARCHITECTURE.md`): "ogni
goroutine fuori da un ticker long-lived si scrive con `errgroup` o con
`concurrency.Go`; nessun `go func` nudo con errori muti".

## Test di regressione

```go
func TestConcurrencyGoRecoversPanic(t *testing.T) {
    err := <-concurrency.Go(context.Background(), "test", func() error {
        panic("boom")
    })
    if err == nil || !strings.Contains(err.Error(), "panic: boom") {
        t.Fatalf("expected recovered panic error, got %v", err)
    }
}

func TestSceneCoordinatorCancelsSiblingsOnError(t *testing.T) {
    // 2 scene: la prima ritorna errore, la seconda osserva ctx.Done()
}
```

Per il fan-out vidrush: test con 2 provider fake, uno con errore → `ResolveProviders`
ritorna errore e il secondo provider vede il ctx cancellato (canale).

## Criterio di chiusura

```bash
# ogni go func rimasto deve avere un defer recover esplicito o essere un loop
# long-lived documentato; conteggio manuale ridotto ai soli supervisori
grep -rn '^\s*go func(' internal --include='*.go' | grep -v _test.go | wc -l   # target < 40
go test ./internal/kernel/concurrency/... ./internal/capabilities/scripts/... ./internal/platform/sqlite/outboxevents/... -race -count=1
```
