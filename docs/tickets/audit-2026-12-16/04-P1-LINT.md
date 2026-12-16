# Eliminare simboli unused e ripristinare lint

Stato: OPEN — remediation non implementata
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
- [ ] Lint exit 0 senza soppressioni aggiuntive; test invarianti verdi.
- [ ] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
