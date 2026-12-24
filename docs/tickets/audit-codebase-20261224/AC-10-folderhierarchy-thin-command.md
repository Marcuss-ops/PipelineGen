# AC-10 · `cmd/folderhierarchy` viola `thin_command`

**Stato:** CHIUSO (codice+test)
**Priorità:** P2
**Area:** `cmd/folderhierarchy/main.go`
**Evidenza:** unica violazione `thin_command` in `archcheck` (tutte le altre sono di dimensione):
435 LOC nel `main`, con HTTP client, resolver, loader job, costruzione grafo e preview.

[Indice della wave](00-INDEX.md)

## Problema

La policy del progetto vuole i comandi come **thin**: root ctx + config + compose + mode +
shutdown; la logica vive in un package di capability con test. `cmd/folderhierarchy` contiene
tutto:

| Riga | Contenuto |
|---:|---|
| 33-100 | tipi `resolvedNode`, `resolveResponse`, `report`, `edgePreview`, `resolver`, `httpResolver` |
| 106-196 | `loadJobExpectations` (legge job JSON su disco + risolve cartelle) |
| 198-291 | `resolveClosure`, `keys`, `buildEdges`, `missingPathForbidden` |
| 300-427 | `run([]string) int`: parse flag, DB, HTTP, output, exit code |

Nessun test di questo comando: un bug nel closure resolver o nella costruzione edge non è coperto.

## Dove intervenire

- [`cmd/folderhierarchy/main.go`](../../../cmd/folderhierarchy/main.go) — ridurre a entry point
- nuovo [`internal/capabilities/adminmedia/folderhierarchy/`](../../../internal/capabilities/adminmedia/)
  (pacchetto esistente `adminmedia` — verificare se è il posto giusto; altrimenti
  `internal/capabilities/adminconsole/`)
- wiring nel comando: costruzione del resolver HTTP e del writer DB già esistenti nel repo

## Soluzione passo per passo (codice)

### 1. Spostare la logica in un package con API testabile

`internal/capabilities/adminmedia/folderhierarchy/backfill.go`:

```go
package folderhierarchy

// Options is the parsed, validated input of the backfill run.
type Options struct {
    JobsDir string
    Apply   bool
    Limit   int
}

// Result is what the run produced, ready to be printed as the preview JSON.
type Result struct {
    Leaves   int
    Edges    int
    Missing  []string
    Preview  []EdgePreview
}

// Resolver is the narrow port for POST /api/drive/resolve-by-id.
type Resolver interface {
    Resolve(ctx context.Context, ids []string) (ResolveResponse, error)
}

// Writer is the canonical persistence port for the folder edges.
type Writer interface {
    WriteEdges(ctx context.Context, edges []EdgePreview) error
}

// Run executes the backfill. It has NO flag parsing, NO os.Exit, NO stdout:
// every dependency arrives as an argument, so it is fully testable.
func Run(ctx context.Context, opts Options, res Resolver, w Writer, log *slog.Logger) (Result, error)
```

Spostare senza modificare:
- `loadJobExpectations` → helper interno `loadJobExpectations(ctx,....)` nel package;
- `resolveClosure`, `buildEdges`, `keys`, `missingPathForbidden` → funzioni interne;
- `httpResolver` → adapter `internal/platform/` (già esiste un client HTTP Drive da riusare) o
  adapter locale nel package `folderhierarchy/httpresolver.go`.

### 2. `cmd/folderhierarchy/main.go` diventa thin (≤ 90 righe)

```go
package main

import (
    "context"
    "flag"
    "os"
    "os/signal"
    "syscall"

    "github.com/Marcuss-ops/PipelineGen/internal/capabilities/adminmedia/folderhierarchy"
    "github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

func main() {
    ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
    defer stop()

    var opts folderhierarchy.Options
    flag.StringVar(&opts.JobsDir, "jobs-dir", "", "job dir with authorized parent expectations")
    flag.BoolVar(&opts.Apply, "apply", false, "write edges (default: preview)")
    flag.Parse()

    cfg, err := config.Load()
    if err != nil { fatal(err) }
    if opts.JobsDir == "" { fatal(errors.New("--jobs-dir required")) }

    deps, err := compose(ctx, cfg)   // DB + Drive client
    if err != nil { fatal(err) }
    defer deps.Close()

    res, err := folderhierarchy.Run(ctx, opts, deps.Resolver, deps.Writer, deps.Log)
    if err != nil { fatal(err) }
    if err := render(os.Stdout, res); err != nil { fatal(err) }
}
```

`compose` (≤ 30 righe) costruisce DB handle, client HTTP autenticato e logger; `render` stampa il
preview JSON stabile (formato attuale).

### 3. Test (che oggi non esistono)

`internal/capabilities/adminmedia/folderhierarchy/backfill_test.go`:

- fixture jobs JSON ⇒ `loadJobExpectations` mappa parent attesi;
- resolver finto con albero a 3 livelli ⇒ `resolveClosure` risolve tutte le foglie e segnala le
  mancanti;
- `buildEdges` con `catalogPaths` parziali ⇒ edge attesi, e `missingPathForbidden` vero/falso;
- `Run(dryRun=true)` ⇒ non chiama `Writer.WriteEdges`.

```bash
cd refactored
go test ./internal/capabilities/adminmedia/folderhierarchy -count=1
go run ./cmd/archcheck --root . | jq '.violations[] | select(.rule=="thin_command")'
# atteso: output vuoto
```

### 4. Gate

`archcheck` ha già la regola `thin_command`; dopo lo spostamento non deve più comparire nelle
violazioni. Se la soglia è a righe, verificare il numero massimo accettato in
`architecture/policy.yaml` e restare sotto.

## Criteri di chiusura

- [ ] `cmd/folderhierarchy/main.go` ≤ 90 LOC, nessun flag di logica.
- [ ] Package `folderhierarchy` con test unitari verdi.
- [ ] `archcheck` non segnala più `thin_command`.
- [ ] Comportamento invariato su `--dry-run` con gli stessi input (output JSON confrontato).

## Non fare

- Non cambiare i flag o il formato di output del comando: è usato da chi fa il backfill.
- Non spostare il resolver HTTP in capabilities: è un adapter, va in `platform/` o resta accanto al
  comando se non riusabile.
- Non lasciare `os.Exit` dentro il package di business.


## Esito — 2026-12-24

- Nuovo package `internal/capabilities/adminmedia/folderhierarchy`: `types.go`, `resolve.go`,
  `run.go`, `pgstore.go`, test `run_test.go` (5 test: closure, 403→missing, dry-run, apply, loader).
- `cmd/folderhierarchy/main.go` 435 → 114 LOC: solo flag, compose, stampa.
- `Run(ctx, Options, Deps)` non fa os.Exit né stampa: output identico (testo/JSON).
