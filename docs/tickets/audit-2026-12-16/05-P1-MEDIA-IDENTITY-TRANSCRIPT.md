# Coordinare residui media-identity e retry transcript

Stato: OPEN — remediation non implementata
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
- [ ] Ogni residuo ha esito verificabile, gate e compatibilità wire/retry verdi.
- [ ] Allegare SHA, comandi e log; aggiornare stato soltanto con evidenza.

## Rollback
Revert con nuovo commit in caso di regressione; non riscrivere main né disabilitare gate.
