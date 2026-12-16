# Eliminare simboli unused e ripristinare lint

Stato: CLOSED — verificato con evidenza
Priorità: P1
SHA auditato: `74f64b647d25e1fb83c37a51f393abb39f5bfacb`
Fonte: https://github.com/Marcuss-ops/PipelineGen/actions/runs/49782481598

## Evidenza e impatto
Il log mostra linter eseguito: overlayBackgroundSelectionIsBlank, clipOnlySingleClipID, buildCanonicalTimelineAndPrimaryAssets, pruneCertifiedRenderFailures, hasLinkedMononymIdentity, clampUnit, beatRemainderSlack, angle, requiringAny unused.

## Procedura
1. Eseguire stessa versione/configurazione di golangci-lint del workflow, inventario completo per package.
2. Per ogni simbolo cercare caller, build tag, test e consumer; eliminare solo codice morto dimostrato, collegare funzioni necessarie al caller con test.
3. Rimuovere alias inutili in internal/capabilities/scripts/public_aliases.go senza duplicazioni; preservare invarianti in internal/kernel/script.
4. gofmt, go test ./internal/capabilities/scripts/... ./internal/kernel/script/..., go test ./..., lint completo; nessun nolint generico. Rinominare lo step CI per distinguere installazione e analisi.

## Definition of done
- [x] Lint exit 0 senza soppressioni aggiuntive; test invarianti verdi.
- [x] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Evidenza chiusura
- SHA codice: `ffc079f1d` (follow-up CI/workflow: `671b8b55c`).
- `golangci-lint run --timeout=10m` (v2.15.0): `0 issues.` Log: [PG-04-golangci-lint.log](evidence/PG-04-golangci-lint.log).
- Rimossi tutti i 51 finding originali + 5 extra; nessun nuovo `//nolint`; `style_resolver.go` a 222 righe e `style_resolver` sotto budget package-size.
- `gofmt`/format check, `go build ./...`, `go vet ./...` verdi in clone pulito.
- Test pieni: `go test ./internal/kernel/... ./internal/capabilities/... ./internal/app/... ./cmd/... ./pkg/...` verdi in clone pulito (`verify-unit-fast`), inclusi `internal/capabilities/scripts` e `internal/kernel/script`. Log: [PG-02-verify-main-clean.log](evidence/PG-02-verify-main-clean.log).
- `ci.yml`: step lint separato in `Install golangci-lint (pinned v2.15.0)` e `Run golangci-lint analysis`.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
