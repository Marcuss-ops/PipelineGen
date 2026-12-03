# Cyclo budget: funzioni estratte sopra la soglia 40

**Data:** 2026-12-03 (aggiornata 2026-12-03, wave di chiusura)
**Priorità:** P2
**Stato:** **CHIUSO**
**Area:** `internal/capabilities/scripts/overlayplan`, `internal/platform/geocoding`,
`internal/capabilities/scripts/geography`, `internal/kernel/script/detail`,
`internal/capabilities/overlays`, `internal/capabilities/scripts/finaljob`,
`internal/capabilities/scripts/jobs`, `internal/capabilities/scripts/usecase/gencore`,
`internal/capabilities/scripts/vidrush`

## 1. Misura di partenza (albero di lavoro, 2026-12-03)

Il ticket registrava 2 offender (`resolveReanchoredPhraseOverlaps` 66,
`selectCandidate` 53) più uno su HEAD pulito. All'apertura di questa wave la
misura era già **peggiore**, perché l'albero condiviso era cresciuto:

```text
$ go run ./cmd/cyclo-budget -check
❌ cyclo budget failed: 10 regression(s)
  - complexity grew: internal/capabilities/overlays.StyleParams 63 -> 65
  - complexity grew: internal/capabilities/scripts.(*Runner).runAudioCompilePhase 41 -> 42
  - complexity grew: internal/capabilities/scripts/finaljob.ScheduleFinalJobOverlayFrames 45 -> 47
  - complexity grew: internal/capabilities/scripts/jobs.(*GenerateJobHandler).Handle 45 -> 49
  - complexity grew: internal/capabilities/scripts/usecase/gencore.(*Engine).generateSegment 43 -> 54
  - complexity grew: internal/capabilities/scripts/vidrush.personCatalogIdentityForSegmentQuery 42 -> 45
  - complexity grew: internal/kernel/script/detail.(*MapPresentationSpec).Normalize 42 -> 43
  - new function above budget: internal/capabilities/scripts/geography.geocodeGroundedPlaceNames = 66
  - new function above budget: internal/capabilities/scripts/overlayplan.resolveReanchoredPhraseOverlaps = 66
  - new function above budget: internal/platform/geocoding.selectCandidate = 53
```

## 2. Intervento (estrazioni che non cambiano comportamento)

Ogni funzione è stata divisa in passi con nome, così ogni regola si legge (e si
testa) da sola; nessuna soglia è stata alzata e nessuna funzione è stata
esclusa.

| Funzione | Prima | Dopo | Estrazione |
|---|---:|---:|---|
| `overlayplan.resolveReanchoredPhraseOverlaps` | 66 | ≤40 | 4 passi puri (dedup numerico, serializzazione metriche, trim delle code, ammissione per priorità) + `windowsOverlap`/`cardTokens`/`singleToken` |
| `geography.geocodeGroundedPlaceNames` | 66 | ≤40 | `groundedNameSeeds`, `groundedCandidateQueries`, `candidateLacksGrounding`, `candidateHasPersonConflict`, `candidateIsWeakEvidence`, `geocodeGroundedCandidate` (nuovo file `grounded_name_candidates.go`) |
| `geocoding.selectCandidate` | 53 | ≤40 | `scoreCandidateHits`/`scoreCandidateHit`, `placeRankScore`, `hasCrossRegionCityNamesake`, `narrowScoredByGroundedRegion`, `scoredHitSortLess`, `ambiguousRunnerUp` (nuovo file `candidate_selection.go`) |
| `detail.(*MapPresentationSpec).Normalize` | 43 | ≤40 | `defaultMapPresentation` + un `apply*` per campo (mode, selection_mode, style, level, max_pins, camera) + `validateExactMapSelection` |
| `overlays.StyleParams` | 65 | ≤40 | un `apply*` per gruppo (colore, size, card background, glow, cursor, transition, image, text shadow) + `cardBackgroundShadow` |
| `finaljob.ScheduleFinalJobOverlayFrames` | 47 | ≤40 | `finalJobSceneWindow` + `finalJobConflictEnd` |
| `jobs.(*GenerateJobHandler).Handle` | 49 | ≤40 | `loadRunForJob` + `recoverRunByIdempotencyKey` |
| `gencore.(*Engine).generateSegment` | 54 | ≤40 | `scopeSegmentPlan` + `segmentRepairSuffix` + `repairTargetFor` |
| `vidrush.personCatalogIdentityForSegmentQuery` | 45 | ≤40 | `segmentPersonIdentityMatch` + `segmentUniqueAliasIdentity` |

`runAudioCompilePhase` (41 → 42) è rientrata nell'albero durante la wave per
mano di un altro attore (8 → 22 righe di diff su `runner_phase_audio.go`) ed è
tornata sotto soglia con il suo lavoro: non è stata toccata qui.

## 3. Ratchet: baseline rigenerata solo verso il basso

```text
$ cp architecture/cyclo_budget.json /tmp/cyclo_before.json
$ go run ./cmd/cyclo-budget -write
wrote architecture/cyclo_budget.json: 30 functions above 40
$ # confronto programmatico prima/dopo
raised: []
added: []
removed: 7
lowered: []
entries before/after: 37 30
```

Nessun valore alzato, nessuna entry aggiunta, 7 entry rimosse: il ratchet è
sceso, come prescrive la testa di `cmd/cyclo-budget`.

## 4. Verifiche eseguite

```text
$ go run ./cmd/cyclo-budget -check
✅ cyclo budget passed: 30 functions above 40, 30 baseline entries

$ go build ./...                      → exit 0
$ go vet ./...                        → exit 0
$ gofmt -l internal cmd pkg            → nessun output

$ go test ./internal/capabilities/scripts/overlayplan/ ./internal/capabilities/scripts/ \
    ./internal/kernel/script/detail/ ./internal/capabilities/overlays/ -count=1
ok  …/internal/capabilities/scripts/overlayplan     0.122s
ok  …/internal/capabilities/scripts                47.046s
ok  …/internal/kernel/script/detail                 0.006s
ok  …/internal/capabilities/overlays                0.361s

$ go test ./internal/capabilities/scripts/geography/ -count=1        → ok  0.062s
$ go test ./internal/platform/geocoding/ -count=1                    → ok  0.951s
$ go test ./internal/capabilities/scripts/finaljob/ -count=1          → ok  0.285s
$ go test ./internal/capabilities/scripts/jobs/ -count=1              → ok  5.065s
$ go test ./internal/capabilities/scripts/usecase/gencore/ -count=1   → ok  0.165s
$ go test ./internal/capabilities/scripts/vidrush/ -count=1           → ok  1.773s
```

## 5. Acceptance

1. [x] `go run ./cmd/cyclo-budget -check` exit 0.
2. [x] Nessuna nuova entry aggiunta alla baseline (7 rimosse, nessun valore
       alzato — confronto programmatico in §3).
3. [x] `go build ./...` e test dei package toccati verdi.

## 6. Riesame nella wave di chiusura (2026-12-03)

Il gate è stato rieseguito sull'albero condiviso, dopo la sweep dead-code e
senza toccare la baseline:

```text
$ go run ./cmd/cyclo-budget -check
✅ cyclo budget passed: 30 functions above 40, 30 baseline entries   → exit 0
```

La misura coincide con §3 (30 entry, nessun valore alzato, nessuna entry
aggiunta): il ratchet resta chiuso.
