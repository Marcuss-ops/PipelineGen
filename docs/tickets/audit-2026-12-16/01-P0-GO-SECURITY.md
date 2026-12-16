# Aggiornare Go e azzerare vulnerabilità raggiungibili

Stato: OPEN — remediation non implementata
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
- [ ] govulncheck exit 0 e nessun finding raggiungibile, pin coerenti, test e build verdi.
- [ ] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
