# [P1] Budget ciclomatico rosso: 5 regressioni

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 2 — complessità e manutenibilità
**Owner suggerito:** `internal/capabilities/scripts/usecase/gencore`, `internal/app/modules/script`, `internal/platform/media/finaljob`, `internal/capabilities/localization`
**Rischio regressione:** Basso sulle funzioni di supporto, Medio su `generateSegment` (logica LLM/TTS)

## Evidenze

```text
$ go run ./cmd/cyclo-budget -check
❌ cyclo budget failed: 5 regression(s)
  - complexity grew: internal/app/modules/script.(*SceneTextGenerator).generateStreamSegment 46 -> 48
      at internal/app/modules/script/scene_text_generator.go:361
  - complexity grew: internal/capabilities/localization.LocalizedClipPlan.Validate 43 -> 44
      at internal/capabilities/localization/plan.go:219
  - complexity grew: internal/platform/media/finaljob.(*SegmentPreparer).prepareFinalJobVideoSegmentMap 45 -> 46
      at internal/platform/media/finaljob/segment_prepare.go:319
  - new function above budget: internal/capabilities/scripts/usecase/gencore.(*Engine).generateSegment = 49
      at internal/capabilities/scripts/usecase/gencore/segment_validation.go:295
  - new function above budget: internal/capabilities/scripts/usecase/gencore.validateSegmentTexts = 44
      at internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:314
exit status 1
```

Misura indipendente con `gocyclo -over 50`:

```text
54 adapters (*OllamaPersonImageScorer).ScoreImageCandidates internal/platform/ollama/adapters/person_image_scorer.go:84
53 overlayplan SupplementSourceImportantPhrases internal/capabilities/scripts/overlayplan/phrase_projection.go:17
53 overlayplan BuildOverlayAuditWithLineage internal/capabilities/scripts/overlayplan/overlay_audit.go:22
52 scriptgeneration (*Runner).submitFinalJob internal/capabilities/scripts/final_job_source.go:36
52 config (*Config).Validate internal/platform/config/config.go:214
52 audio BuildCanonicalTimelineAndPrimaryAssets internal/capabilities/scripts/audio/canonical_timeline.go:316
51 render (RenderPlan).Validate internal/capabilities/render/plan.go:291
```

## Perché è un problema architetturale

Il budget ciclomatico non è cosmesi: le funzioni in elenco sono **validatori e dispatcher** dei path che hanno generato i ticket di produzione di questa settimana (word budget, TTS, overlay, final job). Una funzione di validazione a complessità 44-49 ha decine di rami non testabili singolarmente; il ratchet serve a impedire che ogni fix puntuale aggiunga un `if` senza che nessuno veda il costo aggregato.

Due dei cinque finding sono **nuovi sopra budget** (`generateSegment` 49, `validateSegmentTexts` 44) e due file sono già nel set di modifiche non committate (`scene_text_generator.go`). Il gate è quindi rosso sia per debito nuovo sia per crescita incrementale.

Nota: `cyclo-budget` è un ratchet con baseline (`architecture/cyclo_budget.json`); "regression" significa che il valore è aumentato rispetto a una baseline già accettata, non che la funzione sia nuova in assoluto.

## Fatto duplicato / owner

- Due oracoli misurano la stessa cosa con soglie diverse: `cyclo-budget` (baseline per funzione) e `gocyclo -over` (soglia fissa). Non sono in contraddizione, ma il secondo non è un gate: le 7 funzioni sopra 50 non compaiono in CI.
- **Owner canonico raccomandato:** `cmd/cyclo-budget` per il gate; `gocyclo` usato solo come diagnostica, non come seconda verità.

## Intervento consigliato

1. `validateSegmentTexts`: estrarre le regole in una slice di predicati (`[]func(...) error`) iterati in un loop, così ogni regola diventa testabile e la funzione scende sotto budget.
2. `generateSegment`: separare il recupero input, la chiamata al modello e la validazione output in tre fasi.
3. `prepareFinalJobVideoSegmentMap`: estrarre la mappatura dei segmenti per tipo (clip/stock/fixed) in helper dedicati.
4. `LocalizedClipPlan.Validate` e `SceneTextGenerator.generateStreamSegment`: i due incrementi (+1, +2) sono recenti; rientrare prima di aggiungere altro.
5. Rieseguire `go run ./cmd/cyclo-budget -check` e aggiornare la baseline **solo verso il basso**.

## Cosa eliminare dopo la migrazione

- Le baseline che restano sopra budget senza owner (verificare `architecture/cyclo_budget.json` per entry orfane).
- I rami duplicati tra `validateSegmentTexts` e `Engine.generateSegment` (la validazione è invocata in entrambi i punti).

## Verifica

```text
go run ./cmd/cyclo-budget -check          # atteso: ✅ passed
go test ./internal/capabilities/scripts/... ./internal/platform/media/finaljob/ ./internal/capabilities/localization/ -count=1
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Le 5 regressioni sono state rientrate estraendo comportamento già esistente, senza cambiare semantica: `validateOverlayLineages`, `reuseExactPreparedFragment`, `validateChainMode`, `segmentCandidateDraft`, `exhaustedAttemptOutcome`, `sourceTextFallbackOutcome`, `validateClipOnlySegmentTexts`, `segmentTotalBounds`, `authoredIntroScene`. I segnaposto di outcome (`exhaustedAttemptOutcome`, `sourceTextFallbackOutcome`) vivono in `internal/capabilities/scripts/usecase/gencore/segment_validation_outcomes.go`, così `segment_validation.go` resta sotto il limite di 800 righe del gate `max_lines_per_file_strict`.

**Verifica eseguita.**

```text
go run ./cmd/cyclo-budget -check
  ✅ cyclo budget passed: 26 functions above 40, 26 baseline entries   exit 0
```
La baseline (`architecture/cyclo_budget.json`) è stata riscritta **solo verso il basso**: rimossa l'entry di `LocalizedClipPlan.Validate`, 52→50 e 45→41 per le funzioni rientrate.
