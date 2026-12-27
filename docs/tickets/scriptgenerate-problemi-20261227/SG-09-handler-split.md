# SG-09 — Separare HandlerGenerate in servizi

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.generate` / struttura
**Evidenza:** preflight_service.go PreflightService; submission_service.go SubmissionService; handler services()

## Problema
`HandlerGenerate` è presentato come “narrow” ma possiede ~20 campi opzionali, setter e dipendenze di preflight. Il costruttore e i test devono conoscere troppe cose; il file mischia trasporto HTTP, orchestrazione gate e wiring.

Evidenza: `handler_generate_handler.go:85-160`, `handler_preflight.go:451-548`.

## Soluzione strutturale
Spostare i gate in un `PreflightService` e lasciare all'handler solo: bind, idempotency, call service, risposta.

### Nuovi file
- `internal/capabilities/script/preflight_service.go`: possiede reader asset/stock/publishing/semantic e `BuildReport`.
- `internal/capabilities/script/submission_service.go`: possiede `ValidateForSubmit` e `Submit`.
- `internal/capabilities/script/handler_generate_handler.go`: ridotto a 5 campi (`submitter`, `scriptgenSvc`, `factory`, `log`, `validator`).

### Modifiche
1. Spostare i metodi `collectPreflight*` nel `PreflightService` (stesso package, file separati).
2. `HandlerGenerate.Preflight` chiama `h.preflightService.Report`.
3. `HandlerGenerate.Generate` chiama `h.submissionService.Validate` e poi `Submit`.
4. I setter `SetAssetPreflight`, etc. si spostano sul servizio; i test usano un costruttore unico.

### Test di chiusura
- Test handler con un solo fake service: nessun accesso a reader.
- `go test ./internal/capabilities/script/...` invariato.
- Contratto HTTP identico (golden JSON).
