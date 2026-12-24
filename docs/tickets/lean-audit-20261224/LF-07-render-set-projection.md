# LF-07 · `INCOMPLETE_RENDER_SET`: expected e successful divergono (5 vs 69)

**Stato:** IN CORSO (fix + test verdi, manca evidenza live) (fix di riproiezione committato, certificazione live mancante)
**Priorità:** P1
**Area:** render set localized/fixed-media, barriera di completezza
**Impatto:** 2 job falliti dal 23/12 con set di render già completato.

## Evidenza misurata

`job_1797991942006695591_23f7c864`:
```
code=INCOMPLETE_RENDER_SET
INCOMPLETE_RENDER_SET: expected=5 successful=69 failed=0 failed_ids=none
```
Il render non è mancante: `expected` è proiettato da una cardinalità diversa dal set
effettivamente eseguito (5 contro 69).

## Causa radice

1. `internal/capabilities/scripts/runner_lifecycle.go` (righe ~400-415) confronta
   `expectedRenderUnits` con i render registrati; `renderSetSatisfiesExpectation`
   considera fallace anche `successful > expected` (test `TestRenderSetSatisfiesExpectation`
   riga 53: "unexpected additional renders").
2. La proiezione del denominatore in `internal/capabilities/scripts/runner_fixed_render.go`
   conta matrix diverse (fixed-media per lingua contro render matrix per scena), mentre
   il contatore `successful` raccoglie anche render riusati/cache e varianti.
3. Il fix JOBWASTE-12 (`da05b54e6`) ha riproiettato il set atteso ma non esiste un test
   che copra il caso reale con code fixed-media ripetute e render condivisi.

## Soluzione file-per-file

### 1. Un solo denominatore

`internal/capabilities/scripts/runner_lifecycle.go`:
```go
func renderSetSatisfiesExpectation(expected, successful, failed int) bool {
    if failed > 0 { return false }
    // una barriera di completezza: i render certificati devono coprire
    // tutte le unità attese; un successo extra (es. coalesced) non invalida il set
    return successful >= expected
}
```
Aggiornare `runner_lifecycle_test.go` (riga 53) al nuovo contratto e aggiungere il caso
`expected=5 successful=69 failed=0 → true`.

### 2. Chiave di unità canonica

`internal/capabilities/scripts/runner_fixed_render.go` + `runner_localized_render.go`:
definire un'unica `RenderUnitKey(sceneID, clipID, placementIdx, sourceIn, sourceOut, lang)`
usata sia per `expectedRenderUnits` sia per il contatore dei successi (rimuovere le
chiavi parziali che ammettono doppi conteggi).

### 3. Test e metrica

- nuovo test di integrazione con 3 clip × più scene fixed-media e coalescing attivo:
  `expected == successful`, check finale verde;
- metrica `render_set_expected_units`, `render_set_successful_units` esposte per
  verificare in produzione.

## Criteri di chiusura

- [ ] 0 `INCOMPLETE_RENDER_SET` su job nuovi per 7 giorni.
- [ ] Test con render extra/condivisi passa.
- [ ] Canary con code fixed-media ripetute `SUCCEEDED`.

## Implementazione

Implementazione 2026-12-24: `RenderSetSatisfiesExpectation` ora richiede `successful >= expected && failed == 0`; test aggiornato e verde (`expected=3 successful=6` valido).
