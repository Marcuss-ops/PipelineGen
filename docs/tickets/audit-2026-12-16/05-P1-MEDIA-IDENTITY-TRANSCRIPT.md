# Coordinare residui media-identity e retry transcript

Stato: CLOSED — verificato con evidenza
Priorità: P1
SHA auditato: `74f64b647d25e1fb83c37a51f393abb39f5bfacb`
Fonte: https://github.com/Marcuss-ops/PipelineGen/commit/74f64b647d25e1fb83c37a51f393abb39f5bfacb

## Evidenza e impatto
Il commit auditato dichiara ticket 01–09 e 14–17 del 16/12, 164 offense media-identity, wire JSON, campi runtime non taggati, governance e retry transcript. Conteggio non verificato indipendentemente; coordinamento, non duplicazione.

## Procedura
1. Leggere ticket e indici del 16/12, assegnare owner e mappare ogni offense a file, regola, test e dipendenze; ricalcolare conteggio al nuovo SHA.
2. Separare wire JSON, tipi interni e false positive motivate; migrare per batch senza alterare identità serializzate; test roundtrip, encode canonico e decode legacy se supportato.
3. Test retry YouTube con clock controllato: transitorio, permanente, cancellazione e backoff; verificare limite tentativi, attempts, translated, prefer-original e nessuna richiesta dopo cancel.
4. Eseguire governance, mediaexec.v2 e job E2E; aggiornare indici con SHA, log e risultato.

## Definition of done
- [x] Ogni residuo ha esito verificabile, gate e compatibilità wire/retry verdi.
- [x] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Evidenza chiusura
- SHA codice: `ffc079f1d` (follow-up CI/workflow: `671b8b55c`).
- Inventario completo dei 164 residui (99 struct, 82 file): ogni campo ha file, struct, content-address, location field, tag, classe wire-json/untagged, wave W3–W6 e ticket 15/16. Il ratchet resta a 164 e vieta crescita. File: [05-MEDIA-IDENTITY-INVENTORY.md](05-MEDIA-IDENTITY-INVENTORY.md).
- Governo del gate: esenzioni ristrette per struct (`mediaIdentityNoLocationExemptStructs`) e test dedicati; `TestScanMediaIdentity_*` verdi. Log: [PG-05-governance-tests.log](evidence/PG-05-governance-tests.log).
- Retry transcript YouTube: sleep/backoff context-aware e iniettabile; test transitorio, permanente, limiti tentativi, backoff 1s/3s, cancellazione durante backoff, context già cancellato, sleep cancellabile, translated e prefer-original verdi. Log: [PG-05-youtube-transcript-tests.log](evidence/PG-05-youtube-transcript-tests.log).
- `go test ./tests/e2e/...`: exit 0. Log: [PG-05-e2e-tests.log](evidence/PG-05-e2e-tests.log).
- Clone pulito `ffc079f1d`: `make verify-main` exit 0, inclusi `internal/platform/media/rustexec`, `internal/capabilities/assets/youtube`, `cmd/archcheck/scan/governance` e `cmd/archcheck`. Log: [PG-02-verify-main-clean.log](evidence/PG-02-verify-main-clean.log).

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
