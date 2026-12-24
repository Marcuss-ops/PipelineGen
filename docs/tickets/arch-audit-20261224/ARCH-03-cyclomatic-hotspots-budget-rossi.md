# ARCH-03 · Cyclo budget rosso: 32 regressioni e hotspots fino a cc 104

**Stato:** PARZIALE (32 -> 20 regressioni)
**Priorità:** P0
**Area:** complessità ciclomatica/cognitiva, `internal/capabilities/scripts`, `internal/platform`
**Impatto stimato:** riporta `verify-cyclo` a verde e abbatte i punti che concentrano bug e regressioni

## Evidenza misurata

```bash
$ go run ./cmd/cyclo-budget -check
❌ cyclo budget failed: 32 regression(s)
```

Le prime regressioni (output reale):

```
complexity grew: internal/app/modules/script.(*SceneTextGenerator).generateStreamSegment 46 -> 47
complexity grew: internal/capabilities/scripts.(*Runner).submitFinalJob 52 -> 60 at final_job_source.go:75
complexity grew: internal/capabilities/scripts/finaljob.alignFinalJobCompiledPlanAssetIDs 47 -> 50 at final_job_compiled_plan_assets.go:143
new function above budget: internal/app/modules/script.(*RemoteFinalJobAdapter).buildFinalJobPrewarmItems = 43 at remote_final_job_prewarm.go:171
new function above budget: internal/app/modules/script.(*internetImageSearchAdapter).searchImageProviders = 50 at internet_image_search.go:195
new function above budget: internal/capabilities/scripts/audio.BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy = 67 at canonical_timeline.go:393
new function above budget: internal/capabilities/scripts/finaljob.DiagnoseFinalJobAsset = 52 at final_job_asset_diagnose.go:104
```

Baseline (`architecture/cyclo_budget.json`, soglia 40) con 26 funzioni; tra le
peggiori, dal `architecture/quality/complexity_go_baseline.txt`:

| Funzione | CC | Cognitiva | LOC |
|---|---:|---:|---:|
| `vidrush/vidrush_registry_searchers.go` (`VidRushProviderFanout.ResolveProviders`, :127) | 104* | 386* | 352* |
| `adapters/processor_internet_images.go:62 Process` | 95 | 282 | 329 |
| `capabilities/scripts/usecase/source_resolver_research.go:282 Resolve` | 85 | 142 | 284 |
| `cmd/admin/audit/repair_drive_links.go:38` | 83 | 174 | 361 |
| `adapters/reconciliation_process.go:27 Process` | 78 | 251 | 269 |
| `adapters/processor_vidrush_materialization.go:240 materializeOne` | 76 | 180 | 232 |
| `platform/sqlite/jobs/finalize_attempt.go:123 FinalizeAttempt` | 71 | 60 | 183 |
| `scripts/runner_phase_audio.go:13 runAudioCompilePhase` | 70* | 176* | 339* |
| `platform/ollama/adapters/person_image_scorer.go:84 ScoreImageCandidates` | 54→63 | — | — |

\* valore del baseline storico; il file `adapters/vidrush_registry_searchers.go` è stato
spostato in `capabilities/scripts/vidrush/vidrush_registry_searchers.go` e il
baseline non è stato riallineato (da qui i due warning `stale baseline entry`
stampati dal tool: `audio.BuildCanonicalTimelineAndPrimaryAssets` e
`finaljob.prepareFinalJobVideoSegmentMap`).

> Il gate cyclo è quindi **rotto su main**: `verify-cyclo` fallisce. Va
> riportato a verde prima di qualunque altro refactor su `scripts/`, altrimenti
> non si distingue il debito nuovo da quello vecchio.

## Causa radice

Le funzioni sopra sono "fasi" scritte come monoliti con:
- 5–10 `if err != nil` con gestione diversa (log, failRunWithRetry, failExecutionStepBestEffort, return false);
- `switch` su modalità audio/overlay;
- codice di orchestrazione e codice di dominio nello stesso corpo;
- ricevitori `*Runner` con decine di dipendenze.

L'estrazione delle sotto-fasi non richiede cambi di comportamento: sono blocchi
con una sola uscita e variabili condivise.

## Soluzione file-per-file

### Procedura standard (usare per tutte le 32)

1. Estrarre blocchi `if err != nil { <gestione> }` in una funzione
   `func (r *Runner) <azione>Err(ctx, runID string, cause error) bool`.
2. Estrarre la decisione (`switch mode`, `if invalidated`) in una funzione pura
   che restituisce una struct di esito.
3. Tenere la funzione orchestratrice lineare: 3–4 chiamate e un `if !ok { return false }` per ciascuna.
4. Dopo ogni estrazione: `go test ./<pkg> -run TestXxx` e `go run ./cmd/cyclo-budget -check`.
5. Alla fine del wave su un package, aggiornare il baseline con `go run ./cmd/cyclo-budget -write`
   (mai alzare la soglia; le voci migliorate vanno rimosse).

### 1. `internal/capabilities/scripts/final_job_source.go:75` — `submitFinalJob` 52→60

Il corpo oggi mescola: guardia submitter, audit reuse, invalidazione
`final_assembly`, lookup receipt durevole, recovery terminale, calcolo attempt,
submit. Estrarre tre funzioni:

```go
// final_job_source.go

// 1) invalidazione final assembly (righe 82-104)
func (r *Runner) invalidateFinalAssembly(ctx context.Context, runID string, result *GenerateResult, receipt *RemoteFinalJobResult) (int, *RemoteFinalJobResult) {
    if result == nil { return 0, receipt }
    if !reqInvalidatesAssembly(result) { /* ... */ }
    // ... sposta qui il blocco 82-104, restituisce forcedAttempt e receipt
    return forcedAttempt, receipt
}

// 2) risoluzione attempt + receipt (righe 118-140)
func (r *Runner) resolveFinalJobAttempt(ctx context.Context, runID string, result *GenerateResult, receipt *RemoteFinalJobResult, forcedAttempt int) int {
    // ...
}

// 3) submit effettivo
func (r *Runner) submitFinalJob(ctx context.Context, runID string, req GenerateRequest, result *GenerateResult) bool {
    if r.finalJobSubmitter == nil {
        r.failRunWithRetry(ctx, runID, StagePublishingDocuments, errFinalJobSubmitterMissing)
        return false
    }
    r.auditFinalJobArtifactReuse(runID, req, result)
    receipt := finalJobReceipt(result)
    forced, receipt := r.invalidateFinalAssemblyIfRequested(runID, req, result, receipt)
    receipt = r.resolveDurableFinalJobReceipt(ctx, runID, result, receipt)
    if finalJobReceiptSucceeded(receipt) {
        recordFinalJobReport(ctx, receipt)
        r.log.Info("final job already completed; reusing receipt", zap.String("run_id", runID))
        return true
    }
    if r.recoverTerminalFinalJobReceipt(ctx, runID, result, receipt) {
        return true
    }
    attempt := resolveFinalJobAttempt(receipt, forced)
    return r.submitFinalJobAttempt(ctx, runID, req, result, receipt, attempt)
}
```

Ogni funzione estratta ha cc ≤ 10. `submitFinalJob` scende a ~8.
Il criterio: la parte `if err != nil` va centralizzata in `submitFinalJobAttempt`
usando l'esistente `failRunWithRetry` (o helper dedicato).

### 2. `internal/capabilities/scripts/runner_phase_audio.go:66` — `runAudioCompilePhase` 41

Il file è 339 LOC con `runAudioCompilePhase` (:66) e `renderAndCertifyFinalAudio`
(:277, cc 49). Estrarre:

```go
// runner_phase_audio.go
func (r *Runner) runAudioCompilePhase(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult, out *audioCompileState) bool {
    mode, ok := r.resolveAudioMode(ctx, runID, req, result)
    if !ok { return false }
    if audioPhaseSkipped(resumeIdx, req, mode) { return true }
    if !r.beginAudioCompileStage(ctx, runID, exec, out) { return false }
    if !r.validateAudioCompileSceneIdentity(ctx, runID, req, exec, out.Step, result) { return false }
    if mode == capabilityaudio.AudioModeCombinedTimeline {
        return r.runCombinedAudioCompile(ctx, runID, req, exec, out, result)
    }
    return r.finishNonCombinedAudioCompile(ctx, runID, exec, out, result)
}
```

`runCombinedAudioCompile` e `finishNonCombinedAudioCompile` assorbono lo
`switch` (righe 118-…). `resolveAudioMode` è una funzione pura testabile.

### 3. `internal/capabilities/scripts/audio/canonical_timeline.go:393` — `BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy` = 67

Il nome stesso dichiara tre compiti: build timeline, risoluzione asset
primari, applicazione mix policy. Spezzare in tre funzioni nello stesso file:

```go
func BuildCanonicalTimelineAndPrimaryAssetsWithMixPolicy(ctx context.Context, in TimelineInput) (TimelineOutput, error) {
    tl, err := BuildCanonicalTimeline(ctx, in)
    if err != nil { return TimelineOutput{}, err }
    assets, err := ResolvePrimaryAssets(ctx, in, tl)
    if err != nil { return TimelineOutput{}, err }
    return ApplyMixPolicy(in.MixPolicy, tl, assets), nil
}
```

`BuildCanonicalTimeline`, `ResolvePrimaryAssets` e `ApplyMixPolicy` restano
pubbliche e testabili singolarmente (test già esistenti: `canonical_timeline_test.go`).

### 4. `internal/capabilities/scripts/vidrush/vidrush_registry_searchers.go:127` — `ResolveProviders` (cc storico 104)

Il file contiene anche due canali globali (vedi ARCH-04). La function fa:
fan-out provider, merge risultati, dedupe, errore. Estrarre:

- `func (f *VidRushProviderFanout) fanoutQueries(ctx, seg, queries) ([]resultSet, []error)`
- `func mergeProviderSets(sets []resultSet) []candidate`
- `func (f *VidRushProviderFanout) ResolveProviders(...)` → solo orchestrazione (cc ≤ 15)

Test: aggiungere un caso con 2 provider fake che restituiscono lo stesso
asset (dedupe) e uno che restituisce errore (aggregazione).

### 5. `internal/platform/config/config.go:285` — `(*Config).Validate` 50→51

Spezzare per sezione:

```go
func (c *Config) Validate() error {
    for _, check := range []func() error{
        c.validateServer, c.validatePostgres, c.validateMedia,
        c.validateFinalization, c.validateJobs, c.validatePaths,
    } {
        if err := check(); err != nil { return err }
    }
    return nil
}
```

Ogni `validateX` è un metodo di `*Config` nel file `config_validate_*.go`, con i
propri test table-driven. Il test esiste già: `config_test.go`.

### 6. `internal/platform/ollama/adapters/person_image_scorer.go:84` — `ScoreImageCandidates` 54→63

Estrarre il punteggio per singolo candidato (`scoreCandidate`), la chiamata al
modello (`callScorer`), e la aggregazione (`rankCandidates`). Il corpo attuale
diventa un loop lineare.

### 7. Riallineare il baseline

Dopo che i 32 sono a posto:

```bash
go run ./cmd/cyclo-budget -write   # aggiorna architecture/cyclo_budget.json
go run ./cmd/cyclo-budget -check   # verde
```

Verificare che il diff del JSON **rimuova** le voci stale
(`audio.BuildCanonicalTimelineAndPrimaryAssets`,
`finaljob.prepareFinalJobVideoSegmentMap`) e non alzi nessuna soglia.

## Test di regressione

- Unit test per ogni funzione estratta (tabella di input/output; nessuna
  dipendenza da DB).
- `go test ./internal/capabilities/scripts/... ./internal/capabilities/scripts/audio/... ./internal/platform/config/... ./internal/platform/ollama/... -count=1`.
- Gate: `make verify-cyclo` (esegue `go run ./cmd/cyclo-budget -check`).

## Criterio di chiusura

```bash
go run ./cmd/cyclo-budget -check   # 0 regression, 0 stale
go build ./...
go test ./internal/capabilities/scripts/... -count=1
```
