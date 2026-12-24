# AC-08 · Audit `context.Background()` e goroutine senza `recover`

**Stato:** CHIUSO (2026-12-24)
**Priorità:** P2
**Area:** 121 occorrenze di `context.Background()` in codice non-test; 81 `go func(...)` senza recover
**Evidenza:** grep su `internal/` e `cmd/` (esclusi i test). Concentrazione:

- `cmd/velox` 15, `cmd/admin/internal/{drive,soundeffects,maintenance,backfill,database,cleanup}` ~45
- `internal/platform/observability` 9, `internal/app/wiring` 8, `internal/kernel/observability` 6
- `internal/capabilities/jobs` 6, `internal/platform/sqlite/logsink` 4

[Indice della wave](00-INDEX.md)

## Problema

Due pattern pericolosi in contesti concorrenti:

1. **`context.Background()` dentro il flusso di richiesta** annulla la cancellazione e il deadline
   del chiamante: una richiesta HTTP cancellata dall'utente lascia comunque andare la chiamata a
   Drive/Ollama/database finché non finisce da sé (o per sempre).
2. **`go func` senza `recover`**: una panic in una goroutine figlia termina tutto il processo Go
   (non è catturabile dal chiamante) — o, se il lancio è dentro un handler HTTP, uccide il server.

Casi già annotati come bug in commenti del repo (da usare come test-fix):
`internal/capabilities/remote/artifact_uploader.go:244-262,386` documenta esplicitamente che il
silent-degrade a `context.Background()` è un bug P1 #10.

## Dove intervenire

Categoria per categoria, non un sweep cieco:

- **A. Handler HTTP / usecase** — `internal/capabilities/script/handler_preflight.go:786`,
  `internal/capabilities/images/search/provider_drive.go:42`, `internal/capabilities/script/handler_preflight.go`
  (usa `h.preflightBackground.BackgroundAvailable(context.Background(), assetID)`): derivare `c.Request.Context()`.
- **B. Retry/background legittimo con timeout** —
  `internal/capabilities/system/health/readyz_checkers_ytdlp.go:173`:
  `context.WithTimeout(context.Background(), ytdlpRefreshTimeout)` è accettabile (checker lanciato dal
  probe di readiness, non da una richiesta). Va solo documentato con commento.
- **C. Cleanup che deve sopravvivere alla cancellazione** —
  `internal/capabilities/images/storage_download.go:53` (`Release` con `context.Background()`):
  va usato `context.WithoutCancel(ctx)` + `context.WithTimeout`.
- **D. Goroutine senza recover** — `internal/capabilities/scripts/*` (17),
  `internal/capabilities/scripts/vidrush` (5), `internal/capabilities/scripts/renderqueue` (5),
  `internal/app/modules/script` (5), `internal/platform/sqlite/outboxevents` (4).

## Soluzione passo per passo (codice)

### 1. Rendere l'audit eseguibile una volta per sempre

Aggiungere un check in `cmd/archcheck` che vieta `context.Background()` nei package di richiesta
(handler/usecase) con allowlist esplicita per i casi legittimi già classificati:

```go
// cmd/archcheck/scan/callgraph/context_background.go
// scans *_test.go-excluded files in internal/capabilities/**, internal/app/modules/**
// forbid: context.Background() unless file is in policy.allowlist[context_background]
// severity: warn -> error after cleanup (same path as AC-06)
```

`architecture/policy.yaml`:

```yaml
- id: no_context_background_in_request_paths
  severity: warn
  targets: ["internal/capabilities/**", "internal/app/modules/**"]
  allowlist:
    - internal/capabilities/system/health/readyz_checkers_ytdlp.go  # readiness probe with own timeout
    - internal/platform/observability/**                            # async exporters
  note: "AC-08: use the caller ctx or context.WithoutCancel + WithTimeout"
```

### 2. Fix tipo A (handler) — esempio guidato

`internal/capabilities/script/handler_preflight.go:786`:

```go
- ok, _, _ := h.preflightBackground.BackgroundAvailable(context.Background(), assetID)
+ bgCtx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
+ defer cancel()
+ ok, _, _ := h.preflightBackground.BackgroundAvailable(bgCtx, assetID)
```

`internal/capabilities/images/search/provider_drive.go:42`:

```go
- hits := p.bridge.SearchBySlug(context.Background(), slug, 1)
+ ctx, cancel := context.WithTimeout(ctx, 3*time.Second)   // ctx diventa parametro della funzione
+ defer cancel()
+ hits := p.bridge.SearchBySlug(ctx, slug, 1)
```

La regola: se la funzione è chiamata da un handler, prende `ctx context.Context` come primo
parametro; se non ce l'ha, si aggiunge e si propaga fino all'handler.

### 3. Fix tipo C (cleanup che deve sopravvivere)

```go
- if releaseErr := s.sourceStager.Release(context.Background(), prepared.CleanupToken); releaseErr != nil {
+ cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
+ defer cancel()
+ if releaseErr := s.sourceStager.Release(cleanupCtx, prepared.CleanupToken); releaseErr != nil {
```

`context.WithoutCancel` (Go ≥1.21) preserva i valori del ctx ma non la cancellazione: la
compensazione gira anche se la richiesta è stata annullata, con un timeout proprio.

### 4. Fix tipo D (goroutine sicure)

Dove esiste già un helper `SafeGo` o equivalente (il repo lo usa in `internal/platform/sqlite/outboxevents/pool.go`):
usare quello. Altrimenti introdurre un helper unico, per esempio in `pkg/concurrent` (già kernel
usato da 35 package):

```go
package concurrent

// GoSafe runs fn in a goroutine and converts a panic into an error reported to
// onPanic. This is the ONLY sanctioned way to spawn fire-and-forget work in
// request paths.
func GoSafe(ctx context.Context, name string, onPanic func(name string, r any), fn func()) {
    go func() {
        defer func() {
            if r := recover(); r != nil {
                if onPanic != nil { onPanic(name, r) }
            }
        }()
        fn()
    }()
}
```

Sostituzione meccanica nei 4 package più densi (`scripts`, `vidrush`, `renderqueue`,
`app/modules/script`), passando il logger del package come `onPanic`.

## Test da aggiungere

- Test del check archcheck: fixture con `context.Background()` in un handler ⇒ violazione.
- Test `GoSafe`: panic nella funzione ⇒ `onPanic` chiamato, processo vivo.
- Test sui fix A: richiesta cancellata ⇒ la funzione di background ritorna `context.Canceled`.

```bash
cd refactored
go test ./cmd/archcheck/... ./pkg/concurrent -count=1
go build ./... && go vet ./...
```

## Criteri di chiusura

- [ ] Check `no_context_background_in_request_paths` attivo; allowlist solo per i casi legittimi
      documentati.
- [ ] 0 `context.Background()` in `internal/capabilities/**` handler/usecase (fuori allowlist).
- [ ] 0 `go func` senza recover nei 4 package elencati.
- [ ] Test di cancellazione e di panic verdi.

## Non fare

- Non sostituire meccanicamente tutti i 121: alcuni sono legittimi (probe, exporter asincroni) e
  devono stare in allowlist, non essere "sistemati".
- Non aggiungere `recover` muti: ogni recover deve loggare (panic + nome della goroutine).
- Non usare `context.TODO()` come scorciatoia: fallisce lo stesso check.


## Esito parziale — 2026-12-24

Corretti i casi di richiesta individuati nel ticket:
- `internal/capabilities/script/handler_preflight_split.go`: `backgroundAvailableFunc(ctx)` deriva il
  contesto della richiesta con timeout 5s (non più `context.Background()`).
- `internal/capabilities/images/search/provider_drive.go`: `Search(ctx, ...)` propaga il ctx.
- `internal/capabilities/images/storage_download.go`: cleanup con `context.WithoutCancel(ctx)` +
  timeout 30s.

Nota: l'helper sicuro per goroutine esiste già (`pkg/concurrent.SafeGo` / `SafeGoFunc`, con
recovery e metrica `panicsRecovered`) — i 81 `go func` vanno migrati a quello, non a un nuovo helper.

Restano: sweep dei restanti `context.Background()` nei package di richiesta e la regola
`no_context_background_in_request_paths` in `cmd/archcheck` (con allowlist).


## Esito finale — 2026-12-24

- Nuovo gate `no_context_background_in_request_paths` + `context_background_allowlist_stale`
  in `cmd/archcheck/scan/governance/percheck_context_background.go` (AST-based su
  `internal/capabilities/**` e `internal/app/modules/**`), registrato in `checks.go` e
  `architecture/policy.yaml`. Allowlist esplicita `architecture/context-background-allowlist.txt`
  con motivo per ogni sito legittimo (worker, probe, fallback nil-ctx, wrapper storici).
- Sweep: `internal/capabilities/images/search_engine_wikidata.go` ora riceve il `ctx` del
  chiamante (`searchWikidata(ctx, ...)`); gli altri siti di richiesta sono stati classificati
  e documentati.
- Tutte le `go func` senza recover nei package citati (`capabilities/scripts`,
  `scripts/vidrush`, `scripts/renderqueue`, `app/modules/script`, `platform/sqlite/outboxevents`)
  sono state sostituite con `pkg/concurrent.SafeGo`, che recupera la panic e la reporta con
  nome goroutine + stack.
- Test: 3 casi per il gate context.Background + test esistenti di `pkg/concurrent`.
