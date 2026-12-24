# ARCH-06 · Perdita di cancellazione: 93 `context.Background/TODO` di codice e 5 processi avviati senza Context

**Stato:** PARZIALE (exec.CommandContext fatto; 93 context.Background con allowlist)
**Priorità:** P1
**Area:** lifecycle dei job, cancellazione, sottoprocessi
**Impatto stimato:** i job cancellati/timeout smettono di lasciare goroutine e processi orfani; i worker possono drainare correttamente

## Evidenza misurata

```bash
# escludendo commenti e test
$ grep -rn 'context\.\(Background\|TODO\)()' internal --include='*.go' \
  | grep -v _test.go | grep -v '//' | wc -l
93
```

Distribuzione su file (top):

| File | Occorrenze |
|---|---:|
| `internal/platform/observability/run_recorder.go` | 8 |
| `internal/platform/sqlite/logsink/sqlite_request_log_sink.go` | 4 |
| `internal/kernel/job/activity.go` | 3 |
| `internal/platform/sqlite/sqlite.go` | 2 |
| `internal/platform/media/assemblyready/cache.go` | 2 |
| `internal/platform/drive/uploader_put.go` | 2 |
| `internal/kernel/observability/slot_wait.go` | 2 |
| `internal/kernel/observability/context.go` | 2 |
| `internal/capabilities/translation/argos_server_translator.go` | 2 |
| `internal/capabilities/scripts/run_starter.go` | 2 |
| `internal/capabilities/scripts/runner_stage_heartbeat.go` | 2 |
| `internal/capabilities/jobs/worker_execution.go` | 2 (uno deliberato) |

Sottoprocessi:

```bash
$ grep -rn 'exec\.Command(' internal --include='*.go' | grep -v _test.go
internal/app/workerruntime/preflight.go:42          exec.Command("nvidia-smi", "-L").Run()
internal/platform/rustworker/multiplexed.go:143     cmd := exec.Command(binary)
internal/platform/rustworker/worker.go:148          cmd := exec.Command(binary)
internal/platform/audio/worker_process.go:84        exec.Command("python3", scriptPath, ...)
internal/capabilities/translation/argos_server_translator.go:191  exec.Command(a.pythonBin, a.script, ...)
```

Di questi, `worker_execution.go:372` è commentato come deliberato
(overdraft di finalizzazione: `finalizationCtx, finalCancel := context.WithTimeout(context.Background(), finalizationTimeout)`)
— va lasciato ma documentato con una allowlist esplicita, non confuso con gli
altri.

## Causa radice

1. Molte funzioni di logging/metrics non hanno un `ctx` in firma, quindi
   ricorrono a `context.Background()` per chiamare `db.ExecContext`/`pg.QueryContext`.
   Questo rende shutdown e test non deterministici.
2. Alcuni goroutine (heartbeat, run starter, upload) avviano il ctx dal nulla
   invece di derivarlo dal ctx del job.
3. I 5 `exec.Command` non hanno `CommandContext`: un job cancellato non uccide
   il processo figlio (ffmpeg/python/nvidia-smi/rust worker).

## Soluzione file-per-file

### Regola

- Nessun `context.Background()` in codice che gira dentro un job: va passato
  `ctx` del job o derivato con `context.WithTimeout(ctx, d)`.
- Per i punti di boot (es. `sqlite.go` init, `run_recorder.go` quando parte da
  HTTP handler) `context.Background()` è accettabile ma va concentrato in una
  allowlist verificata da archcheck (vedi in fondo).
- Ogni `exec.Command` diventa `exec.CommandContext(ctx, ...)` e i `cmd.Wait`
  sono legati a `ctx.Done()` via `cmd.Cancel`/`CommandContext`.

### 1. `internal/platform/observability/run_recorder.go` (8)

Tutte le `ctx = context.Background()` (righe 42, 149, 168, 204, 296, 365, 439,
487) sono fallback per parametri `ctx` nil. Sostituire il fallback silenzioso
con un requisito esplicito:

```go
// prima
func (r *RunRecorder) Record(ctx context.Context, id string, op string, err error) {
    if ctx == nil { ctx = context.Background() }
    ...
}

// dopo
func (r *RunRecorder) Record(ctx context.Context, id string, op string, err error) {
    if ctx == nil {
        panic("observability: RunRecorder.Record requires a non-nil context") // oppure return errore
    }
    ...
}
```

Se il panico non è accettabile in produzione, restituire errore
`ErrRunRecorderContextRequired` (pattern già usato in
`internal/capabilities/remote/artifact_uploader.go:386` con
`ErrArtifactCtxRequired`). I chiamanti devono passare il ctx che già hanno
(HTTP request ctx o job ctx).

### 2. `internal/platform/sqlite/logsink/sqlite_request_log_sink.go` (4)

Il sink scrive log di richiesta: ha bisogno del ctx della richiesta. Le 4
occorrenze sono probabilmente in `Write` e nel flush. Aggiungere `ctx` alla
firma del metodo di scrittura (se implementa un'interfaccia di log, derivare da
`c.Request.Context()` nel middleware che la chiama).

### 3. `internal/platform/drive/uploader_put.go` (2)

`uploader_put.go` fa upload resumable: qui il `Background` è pericoloso (upload
lungo, cancellazione richiesta da job). Cambiare in `ctx` del chiamante; se la
firma attuale non lo espone, aggiungerlo (è un adapter, il chiamante è in
`platform/drive` o `capabilities/delivery`).

### 4. `internal/capabilities/scripts/run_starter.go` (2) e
`runner_stage_heartbeat.go` (2)

Sono i punti più critici del flow job: l'heartbeat deve vivere quanto il job.
Esempio:

```go
// PRIMA
go func() {
    ticker := time.NewTicker(interval)
    for range ticker.C {
        r.heartbeat(context.Background(), runID)
    }
}()

// DOPO
jobCtx, cancel := context.WithCancel(parentCtx)
defer cancel()
go func() {
    ticker := time.NewTicker(interval)
    defer ticker.Stop()
    for {
        select {
        case <-jobCtx.Done():
            return
        case <-ticker.C:
            r.heartbeat(jobCtx, runID)
        }
    }
}()
```

Se `parentCtx` non esiste nella firma, derivarlo dal `Run` (che ha già il ctx
del worker/job). Test: cancellare il ctx e verificare che il goroutine termini
in < 100ms (canale `done`).

### 5. `internal/capabilities/jobs/worker_execution.go:372`

Lasciare com'è ma registrarlo in una allowlist:

```go
// internal/capabilities/jobs/worker_execution.go
// ALLOWLIST: finalizationCtx intentionally detaches from the worker ctx so a
// cancelled worker still records the terminal ledger row (see comment above).
```

Nel check archcheck leggere un file `architecture/context-background-allowlist.txt`
con path e riga.

### 6. Sottoprocessi → `exec.CommandContext`

Ogni chiamata va convertita e collegata a un kill pulito:

```go
// internal/platform/rustworker/worker.go:148 (e multiplexed.go:143)
cmd := exec.CommandContext(ctx, binary)
cmd.Cancel = func() error { return cmd.Process.Kill() }
cmd.WaitDelay = 5 * time.Second
```

Per `nvidia-smi` (`workerruntime/preflight.go:42`) usare un contesto con
timeout breve:

```go
ctx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
defer cancel()
gpuErr = exec.CommandContext(ctx, "nvidia-smi", "-L").Run()
```

La sfida principale è passare il ctx nella catena: `worker.go`, `multiplexed.go`
hanno già `ctx` nei metodi di start? Verificare con
`grep -n 'func.*Start' internal/platform/rustworker/*.go`; dove manca, è parte
del ticket.

`internal/platform/audio/worker_process.go:84` e
`argos_server_translator.go:191` avviano un server long-lived: il ctx in cui
gira il server è quello del processo; collegarlo al lifecycle del worker (che
oggi ha già un `Shutdown`) così la cancellazione del job / drain lo termina.

## Test di regressione

```go
func TestRustWorkerKillsChildOnContextCancel(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())
    w := newTestWorker(t)
    done := make(chan error, 1)
    go func() { done <- w.Start(ctx) }()
    cancel()
    select {
    case <-done:
    case <-time.After(2 * time.Second):
        t.Fatal("worker did not stop on context cancellation")
    }
}
```

```go
func TestHeartbeatStopsOnContextCancel(t *testing.T) { /* come sopra */ }
```

Gate statico (in `cmd/archcheck/scan/`):

```go
// percheck_context_background.go: conta le occorrenze di
// context.Background()/context.TODO() in internal/ escludendo test e
// la allowlist; deve restare <= baseline (93) e non crescere.
```

## Criterio di chiusura

```bash
grep -rn 'context\.\(Background\|TODO\)()' internal --include='*.go' \
  | grep -v _test.go | grep -v '//' | wc -l     # <= baseline, idealmente ~boot-only
grep -rn 'exec\.Command(' internal --include='*.go' | grep -v _test.go  # 0
go build ./...
go test ./internal/capabilities/jobs/... ./internal/platform/rustworker/... ./internal/platform/audio/... -count=1
```
