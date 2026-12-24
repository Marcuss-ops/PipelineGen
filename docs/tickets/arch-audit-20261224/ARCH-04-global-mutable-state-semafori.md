# ARCH-04 · Stato globale mutabile: 4 semafori-channel di package e stato condiviso non iniettabile

**Stato:** IMPLEMENTATO
**Priorità:** P0
**Area:** concorrenza, dependency injection, testabilità
**Impatto stimato:** elimina 4 sorgenti di stato condiviso fra istanze e processi di test; rende configurabile e verificabile il rate limiting

## Evidenza misurata

```bash
$ grep -rnE '^var [A-Za-z_].*make\(chan' internal --include='*.go' | grep -v _test.go
internal/app/modules/script/prewarm_batcher.go:53
  var finalJobPrewarmInflight = make(chan struct{}, finalJobPrewarmMaxInFlight)   // cap 2
internal/capabilities/cliprender/adapters/whisper_gate.go:21
  var whisperGPUSlots = make(chan struct{}, whisperGPUConcurrency())             // cap da env, default 1
internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go:30
  var vidRushImageSearchSlots = make(chan struct{}, vidRushMaxParallelImageSearches) // cap 15
internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go:34
  var vidRushImageQuerySlots = make(chan struct{}, vidRushMaxParallelImageSearches)  // cap 15
```

Altro stato globale mutabile rilevante (non-channel):

| File:riga | Stato | Rischio |
|---|---|---|
| `internal/platform/renderinggen/queue_asset_prefetch.go:67` | `objectPresence` (map + mutex, TTL 30m, cap 50k) | cache condivisa fra tutte le istanze del processo |
| `internal/platform/renderinggen/queue_asset_prefetch.go:342` | `bundledFontsEnsured sync.Map` | ok, ma non testabile a freddo |
| `internal/platform/httpserver/middleware/middleware_logger.go:42` | `logSink atomic.Pointer[logSinkHolder]` | override globale del logger |
| `internal/platform/runtimefacts/final_job.go:11` | `finalJobHandoffWired atomic.Bool` | flag di boot globale |
| `internal/platform/downloader/youtube_gate.go:52` | `youTubeCooldownClock atomic.Pointer[func() time.Time]` | clock globale (test seam) |
| `internal/platform/downloader/ytdlp_mirror.go:117` | `mirrorRootWarnOnce sync.Once` | warn una volta |

Questi valori sono **documentati come intenzionali** ("process-wide on purpose",
`prewarm_batcher.go:49-52`), ed è vero che due run sullo stesso Producer devono
condividere il budget di rate sulla Master. Il problema non è la semantica, ma
il **meccanismo**: sono variabili di package che il costruttore non vede,
quindi:

- due test nella stessa suite si influenzano (un test che riempie il canale
  blocca il successivo);
- non si può configurare il limite per istanza (es. worker dedicato);
- non si può osservare/metricare l'occupazione senza toccare il globale.

## Causa radice

La concessione del permesso (`sem <- struct{}{}`) e il rilascio (`<-sem`) sono
scritti inline nei chiamanti, con il canale a livello di package. Non esiste un
tipo che incapsuli il limite.

## Soluzione file-per-file

### 0. Nuovo tipo condiviso: `internal/kernel/concurrency/limiter.go`

```go
package concurrency

import "context"

// Limiter è un semaforo a conteggio, iniettabile e osservabile.
type Limiter struct {
    slots   chan struct{}
    max     int
}

func NewLimiter(max int) *Limiter {
    if max < 1 { max = 1 }
    return &Limiter{slots: make(chan struct{}, max), max: max}
}

// Acquire attende un permesso o la cancellazione del contesto.
// Restituisce una funzione di rilascio idempotente.
func (l *Limiter) Acquire(ctx context.Context) (release func(), err error) {
    select {
    case l.slots <- struct{}{}:
        done := false
        return func() {
            if done { return }
            done = true
            <-l.slots
        }, nil
    case <-ctx.Done():
        return nil, ctx.Err()
    }
}

// InFlight è l'occupazione corrente (per /metrics).
func (l *Limiter) InFlight() int { return len(l.slots) }
func (l *Limiter) Cap() int      { return l.max }
```

### 1. `internal/app/modules/script/prewarm_batcher.go`

```go
// PRIMA (riga 53)
var finalJobPrewarmInflight = make(chan struct{}, finalJobPrewarmMaxInFlight)

// DOPO: il campo vive nel batcher
type finalJobPrewarmBatcher struct {
    // ... campi esistenti
    inflight *concurrency.Limiter
}

func newFinalJobPrewarmBatcher(client *remotejob.Client, runID, workerID string,
    maxBytes int64, refresh finalJobPrewarmRefresher, inflight *concurrency.Limiter) *finalJobPrewarmBatcher {
    if inflight == nil {
        inflight = concurrency.NewLimiter(finalJobPrewarmMaxInFlight)
    }
    return &finalJobPrewarmBatcher{
        client: client, runID: runID, workerID: workerID, maxBytes: maxBytes,
        refresh: refresh, inflight: inflight,
        seen: make(map[string]struct{}), offered: make(map[string]int64),
        offeredDrive: make(map[string]string), lastUsed: time.Now(),
    }
}
```

Il punto unico di costruzione (in `internal/app/modules/script`, vedi
`newFinalJobPrewarmBatcher` chiamato dal prewarm adapter) crea **una sola
istanza condivisa** e la passa a tutti i batcher:

```go
// nel composition root del modulo script
prewarmLimiter := concurrency.NewLimiter(finalJobPrewarmMaxInFlight)
// ... passato a ogni batcher creato per run
```

Sostituire nel corpo:

```go
// PRIMA
select {
case finalJobPrewarmInflight <- struct{}{}:
case <-ctx.Done():
    return ctx.Err()
}
defer func() { <-finalJobPrewarmInflight }()

// DOPO
release, err := b.inflight.Acquire(ctx)
if err != nil { return err }
defer release()
```

### 2. `internal/capabilities/cliprender/adapters/whisper_gate.go`

```go
// PRIMA (riga 21)
var whisperGPUSlots = make(chan struct{}, whisperGPUConcurrency())

// DOPO: tipo WhisperGate iniettato
type WhisperGate struct { limiter *concurrency.Limiter }

func NewWhisperGate() *WhisperGate {
    return &WhisperGate{limiter: concurrency.NewLimiter(whisperGPUConcurrency())}
}

func (g *WhisperGate) Acquire(ctx context.Context) (func(), error) {
    if g == nil || g.limiter == nil {
        return func() {}, nil // gate disabilitato in test isolati
    }
    return g.limiter.Acquire(ctx)
}
```

`whisperGPUConcurrency()` resta come funzione di lettura env e va chiamata
**solo** in `NewWhisperGate()`. Il costruttore dell'adapter whisper riceve
`*WhisperGate` da `internal/app/wiring` (unico punto in cui si crea l'istanza
condivisa). I call-site `acquireWhisperGPU(ctx)` diventano
`g.Acquire(ctx)`.

### 3. `internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go`

```go
// PRIMA (righe 29-34)
var vidRushImageSearchSlots = make(chan struct{}, vidRushMaxParallelImageSearches)
var vidRushImageQuerySlots  = make(chan struct{}, vidRushMaxParallelImageSearches)

// DOPO: campi del resolver
type VidRushRegistryMediaResolver struct {
    Registry    *VidRushAssetProviderRegistry
    searchSlots *concurrency.Limiter
    querySlots  *concurrency.Limiter
}

func NewVidRushRegistryMediaResolver(reg *VidRushAssetProviderRegistry) *VidRushRegistryMediaResolver {
    return &VidRushRegistryMediaResolver{
        Registry:    reg,
        searchSlots: concurrency.NewLimiter(vidRushMaxParallelImageSearches),
        querySlots:  concurrency.NewLimiter(vidRushMaxParallelImageSearches),
    }
}
```

Attenzione: il commento originale dice che il limite è "process-wide on
purpose" (`vidrush_registry_searchers.go:24-27`). Per **preservare** la
semantica, `internal/app/wiring` deve creare **un solo** resolver per processo e
passarlo a tutti i consumer. Se il resolver viene creato per-scena oggi, il
limite process-wide si perde: verificarlo prima con

```bash
grep -rn 'NewVidRushRegistryMediaResolver\|VidRushRegistryMediaResolver{' internal --include='*.go' | grep -v _test.go
```

se compare in più punti di costruzione, spostare la costruzione in wiring
(unica istanza) — è una correzione di comportamento voluta e documentata nel
commit.

Sostituire:

```go
case vidRushImageSearchSlots <- struct{}{}:
...
defer func() { <-vidRushImageSearchSlots }()
```

con:

```go
release, err := r.searchSlots.Acquire(ctx)
if err != nil { queryErrors[i] = err; return }
defer release()
```

### 4. Altri globali (hardening consigliato)

- `objectPresence` (`queue_asset_prefetch.go:67`): incapsulare in un tipo
  `PresenceCache` con `NewPresenceCache(ttl, max)` e un campo nella struct che
  oggi lo usa; il wiring ne crea uno per processo. Aggiungere test che usano
  cache distinte.
- `logSink` (`middleware_logger.go:42`): passare per `SetLogSink` esplicito nel
  costruttore del middleware; mantenere `atomic.Pointer` se serve mutazione.
- `finalJobHandoffWired` (`runtimefacts/final_job.go:11`): sostituire con un
  campo del `Registry` di wiring e una funzione `SetFinalJobHandoffWired(bool)`
  ancora globale solo se serve a un health check; altrimenti rimuovere.

### 5. Osservabilità

Aggiungere al registry metriche (se esiste già un exporter Prometheus):

```go
// in wiring, dopo la costruzione
metrics.Gauge("pipelinegen_semaphore_inflight",
    func() float64 { return float64(limiter.InFlight()) },
    "name", "prewarm")
```

## Test di regressione

```go
func TestLimiterAcquireRespectsContext(t *testing.T) {
    l := concurrency.NewLimiter(1)
    release, err := l.Acquire(context.Background())
    if err != nil { t.Fatal(err) }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
    defer cancel()
    if _, err := l.Acquire(ctx); err == nil {
        t.Fatal("expected deadline error on saturated limiter")
    }
    release()
    if _, err := l.Acquire(ctx); err == nil {
        t.Fatal("release must free the slot")
    }
}
```

```go
func TestPrewarmBatchersShareLimiterWithoutGlobalState(t *testing.T) {
    lim := concurrency.NewLimiter(1)
    b1 := newFinalJobPrewarmBatcher(nil, "r1", "w", 1<<20, nil, lim)
    b2 := newFinalJobPrewarmBatcher(nil, "r2", "w", 1<<20, nil, lim)
    release, _ := b1.inflight.Acquire(context.Background())
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
    defer cancel()
    if _, err := b2.inflight.Acquire(ctx); err == nil {
        t.Fatal("two runs must share the injected budget")
    }
    release()
}
```

## Criterio di chiusura

```bash
grep -rnE '^var [A-Za-z_].*make\(chan' internal --include='*.go' | grep -v _test.go  # deve essere vuoto
go build ./...
go test ./internal/kernel/concurrency/... ./internal/app/modules/script/... ./internal/capabilities/cliprender/... ./internal/capabilities/scripts/vidrush/... -count=1
```
