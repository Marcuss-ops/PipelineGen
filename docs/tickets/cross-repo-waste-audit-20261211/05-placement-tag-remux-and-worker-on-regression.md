# 05 — Eliminare `PlacementTag` remux e ripristinare validazione Worker O(n) (regressione merge `14f19ff4`)

**Data:** 2026-12-11  
**Priorità:** **P0** (spreco cross-repo di remux/SHA/upload + regressione O(n²) nel branch `integration/20261211`)  
**Wave:** Wave 2 — Eliminazione di I/O e ricodifiche (Master Checklist #8 e #9)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)
- `VeloxEditiingg`: `branch=integration/20261211`, `HEAD=0f9c77c9c1`, `origin/main=64e75661c7`, `main` locale `f52a42b5`  
**File esatti:**
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go` (righe 393–438)
- `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy_test.go` (righe 250–277)
- `refactored/internal/capabilities/scripts/finaljob/final_job_plan_prepare.go` (righe 120–262)
- `refactored/internal/platform/media/finaljob/placement.go` (righe 21–115, 190–198)
- `refactored/internal/kernel/media/finaljob/` (`VideoSegmentRequest.PlacementTag`, `ReuseFromSHA256`, `ReuseFromURI`)  
**Stato:** Fase A **RISOLTA e PUBBLICATA** (`b1ace868` su `origin/integration/20261211`); restano merge su `main`, deploy Worker 57 e Fasi B/C.

---

## 1. Sintomo & spreco misurato

### Parte A — Regressione critica O(n²) nel Worker (`VeloxEditiingg`)
Il commit `cf565186` su `main` locale aveva già portato la validazione anchor placement in `validateCopyOnlyPlan` da O(n²) a O(n). Tuttavia, il merge commit `14f19ff4` su `integration/20261211` ha **perso quel fix durante la risoluzione dei conflitti**, riportando `HEAD` (`0f9c77c9c1`) al ciclo annidato O(n²). Il test funzionale a 10 placement è sopravvissuto ma non rileva la complessità quadratica.

### Parte B — Remux artificiale per identità duplicata (`PipelineGen`)
Quando lo stesso frammento video certificato (stesso SHA-256, stessi frame) compare N volte sulla timeline (es. 10 volte), il Producer **crea N file MP4 fisici diversi** usando `PlacementTag = segment.SegmentID`:
- per le posizioni 2..N chiama `derivePlacement()`, lancia `ffmpeg` remux per cambiare i metadati del container così da ottenere uno SHA diverso, ricalcola SHA-256 del nuovo file, pubblica N−1 oggetti derivati in Objectstore, aggiorna la cache locale con N−1 copie e costringe il Worker 57 a scaricare/verificare N oggetti invece di **1**.

---

## 2. Evidenza verificata nel codice

### Parte A — `VeloxEditiingg/.../video_assemble_copy.go:418-436` (su `integration/20261211` `HEAD=0f9c77c9c1` E su `origin/main=64e75661c7`)
```go
	for _, segment := range plan.VideoTracks[0].Segments {
		...
		if asset.TimelineStartFrame != segment.TimelineStartFrame {
			matched := false
			for _, use := range plan.VideoTracks[0].Segments { // <-- LOOP ANNIDATO O(n²)!
				if use.AssetID == asset.AssetID && use.TimelineStartFrame == asset.TimelineStartFrame {
					matched = true
					break
				}
			}
			if !matched {
				return ...
			}
		}
	}
```
Su `main` locale (`f52a42b5` / `cf565186`) era invece costruito prima del ciclo:
```go
	type placement struct {
		assetID    string
		startFrame int64
	}
	used := make(map[placement]struct{}, len(plan.VideoTracks[0].Segments))
	for _, use := range plan.VideoTracks[0].Segments {
		used[placement{assetID: use.AssetID, startFrame: use.TimelineStartFrame}] = struct{}{}
	}
```

### Parte B — `refactored/internal/capabilities/scripts/finaljob/final_job_plan_prepare.go:128-182`
```go
	usedSHA := make(map[string]string, len(work))
	usedURI := make(map[string]string, len(work))
	for _, item := range work {
		...
		if _, exists := usedSHA[asset.SHA256]; exists {
			item.request.PlacementTag = segment.SegmentID
			item.request.ReuseFromSHA256 = asset.SHA256
			item.request.ReuseFromURI = usedURI[asset.SHA256]
			tagged, tagErr := prepareFinalJobSegmentMap(ctx, preparer, source, item.request)
			...
		}
```
Che invoca `SegmentPreparer.derivePlacement()` (`internal/platform/media/finaljob/placement.go:28-115`):
- `remuxTaggedFragment(ctx, sourcePath, outPath, tag)` (riga 74)
- `verifyLocalFile(outPath)` (riga 80)
- `publishVerified(ctx, assetID, outPath, sha, size)` (riga 88)
- `storeFragment(cacheKey, ...)` (riga 93)

---

## 3. Causa radice

1. Storicamente (run `r66`), il validatore del Worker rifiutava due segmenti legati allo stesso `asset_id` se `asset.TimelineStartFrame != segment.TimelineStartFrame`. Il Worker è poi stato aggiornato per accettare che `asset.TimelineStartFrame` sia uno qualsiasi dei placement usati da quell'`asset_id` (l'anchor placement), ma:
   - il merge `14f19ff4` ha regressato l'ottimizzazione O(n) del Worker;
   - il Producer non ha mai completato il canary E2E 10× su Master 51 + Worker 57, quindi ha mantenuto il workaround `PlacementTag` + `derivePlacement`.

---

## 4. Procedura completa di risoluzione passo per passo

### Fase A — Ripristinare subito la validazione O(n) nel Worker (`VeloxEditiingg`, zero rischi)

1. In `VeloxEditiingg/RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/video_assemble_copy.go` (`validateCopyOnlyPlan`, righe 393–438):
   - Ripristinare esattamente il set `used := make(map[placement]struct{}, len(segments))` dal commit `cf565186` **prima** del loop sui segmenti:
     ```go
     type anchorPlacement struct {
         assetID    string
         startFrame int64
     }
     usedPlacements := make(map[anchorPlacement]struct{}, len(plan.VideoTracks[0].Segments))
     for _, use := range plan.VideoTracks[0].Segments {
         usedPlacements[anchorPlacement{assetID: use.AssetID, startFrame: use.TimelineStartFrame}] = struct{}{}
     }
     ```
   - Dentro il loop sui segmenti, sostituire il nested `for _, use := range ...` con lookup O(1):
     ```go
     if asset.TimelineStartFrame != segment.TimelineStartFrame {
         if _, ok := usedPlacements[anchorPlacement{assetID: asset.AssetID, startFrame: asset.TimelineStartFrame}]; !ok {
             return ...
         }
     }
     ```
2. In `video_assemble_copy_test.go`:
   - Aggiungere un benchmark `BenchmarkValidateCopyOnlyPlan_SharedAsset1000Segments` (e un test con 500 segmenti sullo stesso `asset_id` che verifichi tempo < 20 ms) così una futura regressione di merge a O(n²) non passi mai inosservata.
   - Verificare che il caso negativo ("`asset.TimelineStartFrame` non corrisponde a NESSUNO dei segmenti che referenziano quell'asset") continui a fallire chiuso.
3. Committare su `integration/20261211` e verificare che rientri nel deploy su Worker 57 ([ticket 12](12-velox-master-worker-capacity-and-rollout.md)).

### Fase B — Canary E2E cross-repo 10× su Master 51 + Worker 57 (OBBLIGATORIO prima di togliere `PlacementTag`)

**Non eliminare `PlacementTag` nel Producer prima di avere questa prova verde lungo tutta la catena** (Producer → Master 51 `preparation_gate` / `asset_resolver` → Worker 57 `validateCopyOnlyPlan` → C++ `media_packet_muxer.cpp` → output MP4 verificato):

1. Verificare lato Master 51 (`DataServer/internal/grpcserver/preparation_gate.go` e `DataServer/internal/assets/`): confermare che un piano compilato con **1 solo `PlanAsset` + 1 sola entry `RuntimeAssetV1`** referenziata da **10 `PlanSegment`** distinti (con `segment_id` `seg-0000`..`seg-0009` e `timeline_start_frame` crescenti) passi:
   - `taskContract.Validate(spec)` senza `manifest binding is not exact` né `duplicate asset_key`;
   - `asset_prefetch` scarichi **1 solo oggetto** (1 SHA);
   - `video.assemble.copy.v1` + `velox_video_engine` C++ muxi 10 segmenti con **packet copy puro** (0 ricodifiche, durata finale esatta `10 × segment_duration`, 0 frame drop/dup, `avcC` canonico intatto).
2. Introdurre temporaneamente in `PipelineGen` un knob esplicito (es. `VELOX_FINAL_JOB_REUSE_IDENTICAL_FRAGMENTS=on|off`, default `off` solo durante il canary, oppure abilitato direttamente dopo canary verde) per generare il piano canary reale con 10 placement dello stesso frammento e lanciarlo su Master 51 + Worker 57.

### Fase C — Eliminare `PlacementTag`, `derivePlacement` e deduplicare `runtimeAssets` (`PipelineGen`)

Una volta che il canary 10× della Fase B è **PASS** end-to-end (con SHA di output e log Master/Worker salvati in questo ticket):

1. **`internal/capabilities/scripts/finaljob/final_job_plan_prepare.go`:**
   - **Phase 2 deduplication (`finalJobPrepareSegments`):** raggruppare i work item per chiave di lavoro fisica `(SourceSHA256, SourceInUS, FrameCount, ExtradataSHA256)` **prima** di lanciare `prepareFinalJobSegmentsWithLaneFallback`, così lo stesso frammento richiesto da 10 segmenti viene preparato **1 sola volta** invece che 10 volte in parallelo!
   - **Phase 3 binding (righe 128–182):**
     - Rimuovere completamente il blocco `if _, exists := usedSHA[asset.SHA256]; exists { item.request.PlacementTag = ... }` (righe 137–158).
     - Tenere `seenPreparedRef := make(map[string]bool)` (chiave `asset.AssetID`, che è già deterministica da `(sourceSHA, SourceInUS, FrameCount)` senza `PlacementTag`!).
     - Se `asset.AssetID` è già in `preparedAssets`:
       - **NON** aggiungere un secondo elemento a `preparedRefs` (deduplica `runtimeAssets` per identità fisica!);
       - verificare coerenza `existing.SHA256 == asset.SHA256 && existing.FrameCount == asset.FrameCount && existing.DurationUS == asset.DurationUS`;
       - mantenere `existing.TimelineStartFrame` come anchor placement del primo segmento che ha introdotto l'asset (e su ogni segmento scrivere `segment.AssetID = existing.AssetID`, `segment.SHA256 = existing.SHA256`, `segment.SourceInUS = 0`, `segment.SourceDurationUS = existing.DurationUS` — le posizioni temporali restano **esclusivamente** nei segmenti!).
   - **Aggiornare `finalJobPreparedSegmentAsset` (righe 511–515):** quando un frammento è riusato da un secondo segmento, `timeline_start_frame` del frammento preparato è quello dell'anchor (primo segmento), mentre il check sul segmento verifica `frameCount`, `timeline_revision` e `timeline_sha256`.
   - **Aggiornare `ValidateFinalJobPlanBindingRules`:** permettere N segmenti con lo stesso `(asset_id, sha256)` purché `asset.TimelineStartFrame` coincida con almeno uno dei segmenti che lo referenziano (esattamente lo stesso invariante O(n) del Worker!).
2. **`internal/platform/media/finaljob/placement.go`:**
   - Eliminare `derivePlacement()` (righe 28–115), `remuxTaggedFragment()`, `downloadReusedFragment()` e il ramo `PlacementTag` in `finalJobPreparedAssetID()` (righe 192–196).
   - Verificare in `segment_prepare.go` che non esistano più chiamanti di `derivePlacement`, `PlacementTag`, `ReuseFromSHA256`, `ReuseFromURI` e rimuovere i campi morti da `internal/kernel/media/finaljob/` e dal contatore `s.derived` (se privo di altri produttori).
3. **Ritirare la cache delle varianti derivate:**
   - Rimuovere la logica `fragmentCacheKey(..., "packet-copy")` usata solo da `derivePlacement` e verificare `make verify-deadcode`.

### Fase D — Cosa NON fare

- **NON** rimuovere le certificazioni di durata, `frame_count`, GOP chiuso, keyframe iniziale, `avcC` (`extradata_sha256`) o `ValidateFinalJobPlanBindingRules`.
- **NON** rimuovere `PlacementTag` in `PipelineGen` finché il Worker 57 non esegue un binario con validazione O(n) e il canary 10× Master+Worker non è verde.

---

## 5. Piano di test e comandi di verifica esatti

### VeloxEditiingg (Fase A)
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test -race -count=1 -v ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan'
go test -bench=BenchmarkValidateCopyOnlyPlan -benchmem ./internal/taskrunner/executors/
```

### PipelineGen (Fase C)
Aggiungere/aggiornare test in `internal/capabilities/scripts/finaljob/`:
- `TestPrepareFinalJobVideoSegments_ReusesSinglePhysicalAssetAcross10Placements`: piano con 10 segmenti identici → `preparer` chiamato **1 sola volta** (non 10, non 1+9 remux), `len(plan.Assets) == 2` (1 video + 1 audio), `len(runtimeAssets) == 2`, `len(plan.VideoTracks[0].Segments) == 10`, tutti con lo stesso `AssetID`/`SHA256` e `TimelineStartFrame` distinti.
- `TestValidateFinalJobPlanBindingRules_RejectsOrphanAnchorStartFrame`: fallisce chiuso se `asset.TimelineStartFrame` non matcha alcun segmento.

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 ./internal/capabilities/scripts/finaljob/... ./internal/platform/media/finaljob/...
make verify-deadcode
```

---

## 6. Criteri di accettazione

- [ ] `VeloxEditiingg` `integration/20261211` (e poi `main`) ripristina il set O(n) in `video_assemble_copy.go` con benchmark e test da 500+ segmenti.
- [ ] Canary live E2E 10× su Master 51 + Worker 57 completato con 1 solo asset video scaricato, 0 ricodifiche, 0 `manifest binding is not exact`.
- [ ] `PlacementTag` e `derivePlacement` rimossi da `PipelineGen`; 10 placement dello stesso frammento producono **1 solo** oggetto fisico in `plan.Assets`, `runtimeAssets` e Objectstore.
- [ ] `make verify-deadcode` verde su `PipelineGen` e `make verify-fast` verde su `VeloxEditiingg`.

---

## 7. Rischi e rollback

- **Rischio:** un vecchio Worker 57 non ancora deployato riceve un piano con 1 asset condiviso su più segmenti e rifiuta con `manifest binding is not exact`.  
  **Mitigazione:** ordine stretto **Fase A (deploy Worker 57) → Fase B (canary 10×) → Fase C (rimozione `PlacementTag` sul Producer)**.
- **Rollback:** prima della Fase C il knob `VELOX_FINAL_JOB_REUSE_IDENTICAL_FRAGMENTS=off` ripristina istantaneamente il comportamento precedente senza rebuild; dopo la Fase C, revert del commit di Fase C su `refactored`.

---

## 8. Verifica Fase A eseguita (2026-12-11)

La regressione descritta dall'audit (`0f9c77c9c1`) è già stata corretta nel
checkout locale da un commit successivo:

```
$ git log -1 --oneline
b1ace868 fix(worker): restore linear anchor-placement validation

$ git branch -r --contains b1ace868
(nessun output: il commit è solo sul branch locale integration/20261211)
```

Il codice ora costruisce `usedPlacements` una volta e fa lookup O(1):
`video_assemble_copy.go:416-438`. Il test funzionale
`TestValidateCopyOnlyPlan_AllowsSamePreparedAssetAtMultiplePlacements` (10
placement), il test da 500 segmenti con ceiling di 20 ms e il benchmark
`BenchmarkValidateCopyOnlyPlan_SharedAsset1000Segments` sono presenti.

```
$ cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
$ go test -race -count=1 ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan'
ok  velox-worker-agent/internal/taskrunner/executors  1.206s
```

### Cosa manca per chiudere il ticket

1. ~~**Pubblicare il fix**~~: fatto il 2026-12-11 con
   `git push -u origin integration/20261211`; `git branch -r --contains b1ace868`
   ora restituisce `origin/integration/20261211`. Resta il merge su `main`.
2. **Deploy Worker 57** con il binario che contiene `b1ace868`; registrare lo
   SHA distribuito nel ticket 12.
3. **Fase B**: canary E2E 10× Producer → Master 51 → Worker 57 → C++ muxer,
   con 1 solo oggetto scaricato, 0 ricodifiche e output verificato.
4. **Fase C**: solo dopo il canary verde, rimuovere `PlacementTag`,
   `derivePlacement` e i campi `ReuseFromSHA256`/`ReuseFromURI`, con i test
   `TestPrepareFinalJobVideoSegments_ReusesSinglePhysicalAssetAcross10Placements`
   e `TestValidateFinalJobPlanBindingRules_RejectsOrphanAnchorStartFrame`.

La Fase A è quindi chiusa nel codice, verificata e pubblicata sul branch di
integrazione; il ticket resta aperto per merge su `main`, deploy Worker 57 e
canary, che richiedono gli host Master/Worker non raggiungibili da questa
sessione.
