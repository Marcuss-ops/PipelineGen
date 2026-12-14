# 01 — Il report degli sprechi non può vedere un render doppio

**Data:** 2026-12-14
**Priorità:** P1 (la metrica che dovrebbe misurare lo spreco è sempre 0)
**Area:** `internal/capabilities/scripts/renderqueue/` + `internal/capabilities/scripts/performance/`
**Stato:** FATTO (2026-12-14)
**Evidenza (misura prima, 2026-12-14):**

```
sqlite3 data/observability/api_requests.db.sqlite "
select count(*) n, sum(cache_hit) hits, count(distinct source_sha256) uniq_src
from run_operation_observations where operation='render' and created_at>='2026-12-12';"
n=791  hits=0  uniq_src=1
```

791 render dal 12 dicembre, `source_sha256` vuoto su tutte le righe, `cache_hit`
sempre 0, un solo valore distinto di hash. Nello stesso periodo il journal mostra
`localized render checkpoint reused` su 45/45 clip: il riuso avviene davvero, ma
la misura non lo vede.

## Sintomo

`performance.WasteSummary` (in `internal/capabilities/scripts/performance/waste.go`)
conta i render doppi così:

```go
case kernobs.OperationRender:
    out.RenderRequests++
    if op.CacheHit { out.RenderCacheHits++ }
    unique[renderIdentity(op)] = struct{}{}
```

e `renderIdentity` (`waste.go:96`) usa `SourceSHA256`, `OutputDurationMS` e
`Strategy`. Se `SourceSHA256` è vuoto usa `"observation:"+ObservationID`, che è
unico per costruzione. Risultato: `RenderUnique == RenderRequests` sempre, quindi
`DuplicateRenders()` vale sempre 0, e `RenderCacheHits` vale sempre 0.

La proiezione è corretta e ha test (`performance/waste_test.go`), ma nessun
produttore reale riempie quei campi.

## Causa

`internal/capabilities/scripts/renderqueue/render_queue_completion.go:170`:

```go
func recordRenderingGenPhases(ctx context.Context, artifact *contract.RenderArtifact) {
    ...
    for _, phase := range phases {
        if phase.durationMS <= 0 { continue }
        kernobs.RecordOperation(ctx, kernobs.OperationInfo{
            Stage:     kernobs.StageOverlayRender,
            Component: kernobs.ComponentRenderingGen,
            Operation: phase.operation,
        }, phase.durationMS)
    }
}
```

`kernobs.OperationInfo` non ha campi di identità; `kernobs.RecordOperation` li
lascia vuoti. L'API che li accetta esiste ed è
`kernobs.RecordMeasuredOperation(ctx, kernobs.MeasuredOperation{...})`
(`internal/kernel/observability/measured_operation.go:21`).

Secondo difetto nello stesso punto: quando il render viene servito dalla cache,
tutte le fasi sono 0, quindi il ciclo non registra nulla e l'operazione `render`
non esiste. Un cache hit non aumenta né `RenderRequests` né `RenderCacheHits`.

I dati mancano anche per il secondo motivo: al call site
(`render_queue_submit.go:261`) il piano sorgente è disponibile (`semanticPlan`),
e `cacheHit` è già calcolato, ma non vengono passati.

## Come risolverlo

### Passo 1 — Estendere il produttore

Sostituire la funzione in `internal/capabilities/scripts/renderqueue/render_queue_completion.go`:

```go
// renderingGenPhaseFacts carries the render identity the worker cannot report:
// the source bytes it consumed, the output window it produced, the backend that
// produced it, and whether this submission was served from the certified cache.
// Without them the waste projection collapses every render into a unique
// observation id and can never flag a duplicate.
type renderingGenPhaseFacts struct {
	SourceSHA256     string
	OutputDurationMS int64
	Strategy         string
	CacheHit         bool
	CacheLookupMS    int64
}

func recordRenderingGenPhases(ctx context.Context, artifact *contract.RenderArtifact, facts renderingGenPhaseFacts) {
	if artifact == nil {
		return
	}
	source := strings.ToLower(strings.TrimSpace(facts.SourceSHA256))
	record := func(op kernobs.OperationName, ms int64, bytes int64) {
		kernobs.RecordMeasuredOperation(ctx, kernobs.MeasuredOperation{
			Stage:            string(kernobs.StageOverlayRender),
			Component:        string(kernobs.ComponentRenderingGen),
			Operation:        string(op),
			ElapsedMS:        ms,
			SourceSHA256:     source,
			OutputDurationMS: facts.OutputDurationMS,
			Strategy:         facts.Strategy,
			CacheHit:         facts.CacheHit && op == kernobs.OperationRender,
			OutputSizeBytes:  bytes,
			CreatedAt:        time.Now().UTC().Format(time.RFC3339Nano),
		})
	}
	if facts.CacheHit {
		// A cache hit produces no worker phases. Record the fact explicitly, or
		// the request and the hit both disappear from the projection.
		record(kernobs.OperationRender, facts.CacheLookupMS, artifact.SizeBytes)
		return
	}
	// ... il ciclo esistente, ma con record(phase.operation, phase.durationMS, sizePerPhase)
}
```

Note di attuazione:

- `MeasuredOperation` non ha un campo `Bytes`: per i byte usare `OutputSizeBytes`
  e, nel ciclo, valorizzarlo solo per `objectstore_upload` e `drive_publish`
  (ticket 02).
- `ElapsedMS` non deve mai essere 0 per un fatto registrato: usare la durata
della lookup della cache (`wait.CacheLookup`, già valorizzata da
`applyOverlayRenderCacheTiming` in `overlay_render_cache.go:515`) per l'hit.
- `kernobs.RecordMeasuredOperation` è la strada indicata dal commento
  `Deprecated` su `MeasuredOperation`: non introdurre un secondo recorder.

### Passo 2 — Passare i fatti dal call site

In `internal/capabilities/scripts/renderqueue/render_queue_submit.go:261`:

```go
recordRenderingGenPhases(ctx, done.Artifact, renderingGenPhaseFacts{
	SourceSHA256:     semanticPlan.Source.SHA256,
	OutputDurationMS: done.Artifact.DurationUS / 1000,
	Strategy:         string(done.Artifact.Backend),
	CacheHit:         cacheHit,
	CacheLookupMS:    wait.CacheLookup.Milliseconds(), // già propagato da applyOverlayRenderCacheTiming
})
```

`semanticPlan.Source` è `capmodel.OverlaySource` con `SHA256`
(`internal/capabilities/overlays/model/model.go:148`).
`RenderArtifact.DurationUS` e `RenderArtifact.Backend` esistono
(`internal/kernel/script/renderqueue/contract.go:36`).

### Passo 3 — Allineare l'identità

`waste.renderIdentity` usa `strategy` come terzo campo. Per questo produttore
`Backend` vale `chronon_vulkan` (verificato nei log
`clip.render.localization.completed`). Va bene: è stabile per backend. Non usare
il `jobID` del render, che cambia a ogni retry (`:render:<nano>:<seq>`).

### Passo 4 — Non rompere la somma degli stage

`recordQueueBoundaryPhases` (`render_queue_completion.go:212`) registra
`submit` e `wait_completion` senza identità: non toccarlo. I fatti servono solo
alle fasi del worker.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `renderqueue/render_queue_completion_test.go` (nuovo o esistente) | render fresco | l'operazione `render` ha `SourceSHA256` = hash del piano, `OutputDurationMS` > 0, `CacheHit=false` |
| idem | cache hit | esiste una sola operazione `render` con `CacheHit=true` e `ElapsedMS` > 0 |
| `performance/waste_test.go` (esistente) | report con le righe prodotte dai due casi sopra | `DuplicateRenders()==1` quando lo stesso `source+durata+strategy` compare due volte |
| idem | hit + miss stessa identità | `RenderCacheHits==1`, `RenderRequests==2`, `RenderUnique==1` |

Il test esistente `TestWasteSummaryCountsDuplicateRendersAndReencode` usa righe
sintetiche: aggiungere un test che parta da un `RunReport` prodotto dal
produttore reale (o da un suo estratto), altrimenti la regressione non si vede.

## Verifica

```bash
# 1. i test del pacchetto
go test ./internal/capabilities/scripts/renderqueue/... ./internal/capabilities/scripts/performance/...

# 2. dopo un job reale con render
sqlite3 data/observability/api_requests.db.sqlite "
select count(*) n, sum(source_sha256<>'') con_hash, sum(cache_hit) hits,
       count(distinct source_sha256||'|'||output_duration_ms||'|'||strategy) identita
from run_operation_observations where operation='render' and created_at>=date('now','-1 day');"
```

Esito atteso: `con_hash` uguale a `n` e `identita` minore di `n` quando lo stesso
clip viene reso due volte.

## Criterio di chiusura

- [x] `source_sha256` non vuoto su ogni riga `render` nuova (test dell'operazione misurata).
- [x] `cache_hit=1` sulle righe servite dalla cache (test del ramo cache hit).
- [x] Due render identici condividono la chiave di identità; il report calcola i duplicati (test `waste_test.go`).
- [x] Test aggiunti e verdi con `go test`.
- [ ] Misura su job reale con render duplicato: richiede due run GPU dopo il deploy.

## Rischi

- Il render è multi-item (batch): un artifact può coprire più item. In quel caso
  l'identità è del batch, non del singolo item: documentarlo nel campo
  `metadata_json` (`items=N`) invece di duplicare le righe.
- `DurationUS` può essere 0 se il worker non certifica la durata: in quel caso
  l'identità resta `sha||0||strategy`, che è accettabile (meglio di un hash
  vuoto).

## Esito (2026-12-14)

**File modificati**

- `internal/capabilities/scripts/renderqueue/render_queue_completion.go`:
  `recordRenderingGenPhases(ctx, artifact, facts)` accetta `renderPhaseFacts`
  (`SourceSHA256`, `SourceSizeBytes`, `OutputDurationMS`, `Strategy`,
  `CacheHit`, `CacheLookupMS`) e registra con
  `kernobs.RecordMeasuredOperation` invece di `RecordOperation`, così ogni
  operazione porta l'identità del render.
- Cache hit: prima non veniva registrata nessuna fase, quindi la richiesta
  servita dalla cache spariva dal report. Ora è **una** operazione `render` con
  `CacheHit=true` e durata = lookup misurato (minimo 1 ms).
- `internal/capabilities/scripts/renderqueue/render_queue_submit.go`: il call
  site passa `semanticPlan.Source.SHA256`, `done.Artifact.DurationUS/1000`,
  `done.Artifact.Backend` e `wait.CacheLookup`.

**Test**

- `internal/capabilities/scripts/renderqueue/render_queue_phase_identity_test.go`
  (nuovo): le fasi portano sha/durata/strategy; il cache hit è una sola
  operazione con la durata del lookup; due render identici producono la stessa
  chiave di identità `sha|durata|strategy`.

**Verifica**

```bash
go test ./internal/capabilities/scripts/renderqueue/ -count=1   # ok
go test ./internal/capabilities/scripts/performance/ -count=1   # ok
```

**Criteri**

- [x] Le operazioni `render` hanno `source_sha256`, `output_duration_ms`,
      `strategy`.
- [x] Il cache hit compare nel report con la sua durata.
- [ ] Misura "dopo" su un job reale (servono 2 run sulla GPU).
