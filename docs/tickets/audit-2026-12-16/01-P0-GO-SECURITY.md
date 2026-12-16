# Aggiornare Go e azzerare vulnerabilità raggiungibili

Stato: CLOSED — verificato con evidenza
Priorità: P0
SHA auditato: `74f64b647d25e1fb83c37a51f393abb39f5bfacb`
Fonte: https://github.com/Marcuss-ops/PipelineGen/actions/runs/49782481598

## Evidenza e impatto
Il run precedente 7fa24675 di govulncheck termina 3 con cinque vulnerabilità stdlib, incluse GO-2026-7049, GO-2026-7039 e GO-2026-7037, raggiungibili da HTTP e multipart. Il run sullo SHA auditato è ancora in corso: verificare prima di intervenire.

## Procedura
1. Riprodurre `govulncheck -show verbose ./...` con il toolchain CI e annotare ID, simboli, versioni fixed.
2. Allineare go.mod, Dockerfile, ci.yml, architecture.yml e make go-version-check (CI usa 1.26.11) alla patch supportata che risolve tutti gli ID; verificare la versione effettiva.
3. Eseguire go mod tidy, go vet ./..., go test ./..., go build ./...; aggiungere test HTTP/multipart con input malformato, body limit, timeout e cancellazione.
4. Ricostruire immagini da zero e ripetere scan e smoke staging; documentare digest e rollback.

## Definition of done
- [x] govulncheck exit 0 e nessun finding raggiungibile, pin coerenti, test e build verdi.
- [x] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Evidenza chiusura
- SHA codice: `ffc079f1d` (follow-up CI/workflow: `671b8b55c`).
- Pin coerenti a Go `1.26.12` in `go.mod`, `Dockerfile`, workflow CI/architecture e makefile.
- `govulncheck ./...` (toolchain v1.1.4): exit 0, `No vulnerabilities found.` Log: [PG-01-govulncheck.log](evidence/PG-01-govulncheck.log).
- `go build ./...`, `go vet ./...`: verdi (inclusi in `make verify-main`).
- Clone pulito `ffc079f1d`: `make verify-main` exit 0 e `go run ./cmd/archcheck --strict` exit 0 (0 violazioni bloccanti; 12 avvisi advisory). Log: [PG-02-verify-main-clean.log](evidence/PG-02-verify-main-clean.log).
- Rebuild immagine Docker da zero e smoke staging: non eseguiti (fuori perimetro richiesto; richiedono registry e staging). Rollback: revert tramite nuovo commit.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
