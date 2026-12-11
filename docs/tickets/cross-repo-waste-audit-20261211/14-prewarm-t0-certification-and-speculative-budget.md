# 14 — Certificare prewarm `t=0` (`6738fb956`) con parità SHA/size e budget anti-speculazione

**Data:** 2026-12-11  
**Priorità:** **P1** (garantisce che il prewarm anticipi SOLO asset realmente utili con lo stesso SHA del piano finale, senza sprecare banda/disco)  
**Wave:** Wave 3 — Eliminazione delle attese (Master Checklist #20 + audit §12)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb` (commit `6738fb956`)
- `VeloxEditiingg`: `HEAD=0f9c77c9c1` (endpoint `asset.prewarm.v1`)  
**File esatti:**
- `refactored/internal/app/modules/script/remote_final_job_prewarm.go` (righe 24–370)
- `refactored/internal/app/modules/script/prewarm_batcher.go`
- `refactored/internal/app/modules/script/overlay_prewarm_publisher.go`
- `refactored/internal/platform/remotejob/client_prewarm.go`  
**Stato:** `PARZIALE — CODICE/TEST CHIUSI` (identità canonica, budget e metriche implementati e verdi; resta la certificazione live A/B sul Producer/Master/Worker deployati)

---

## 1. Sintomo & spreco misurato

Il commit `6738fb956` ha già implementato il prewarm cache-only a `t=0` (intro/outro, stock binding espliciti, pool stock fino a 200 file / 2 GiB, streaming overlay MP4 pubblicati, esclusione esplicita di immagini/sfondi/BGM locali). Tuttavia la verifica del codice mostra **3 rischi concreti**:

1. **Bug di identità `last-row-wins` nel pool (`remote_final_job_prewarm.go:264-275` e `328-339`)**: `buildFinalJobPrewarmItems` e `refreshFinalJobPrewarmItems` mappano `byDrive[driveID] = stockFact{...}` sovrascrivendo con l'ultima riga SQL → possono prewarmare uno SHA **diverso** da quello scelto dal preflight o dall'handoff (100% traffico sprecato + 409 su Master 51)!
2. **Sovra-speculazione del pool stock**: `buildFinalJobPrewarmItems` manda in blocco fino a `finalJobPrewarmMaxPoolAssets = 200` file / `2 GiB` (`righe 29-32`) **anche per un video breve da 2 minuti** che userà al massimo 15–25 clip, e **senza calcolare gli indici effettivi** che `appendExpandedStockPoolScene` selezionerà (`start = (scene.Index * 7) % len(files)`). Inoltre tronca ciecamente i primi 200 file in ordine alfabetico (`files[:200]`) anche se `start` cade oltre il 200° file!
3. **Mancanza di certificazione live**: non esistono ancora misure reali di `prewarm_hit_rate` (quanti asset prewarmati sono stati effettivamente usati dal `FINALIZE` e trovati caldi sul Worker 57) vs `prewarm_wasted_bytes`, né verifica che il prewarm non tolga banda/concorrenza ai download foreground di un job già in `PREPARE`.

---

## 2. Evidenza verificata nel codice

- `remote_final_job_prewarm.go:150-154`: **già corretto** — immagini overlay, background e BGM/SFX locali NON vengono prewarmati (ottimo: non duplicare).
- `remote_final_job_prewarm.go:242-245`:
  ```go
  if len(files) > finalJobPrewarmMaxPoolAssets {
      files = files[:finalJobPrewarmMaxPoolAssets]
  }
  ```
- `remote_final_job_prewarm.go:264-275` e `328-339`:
  ```go
  for _, candidate := range saved {
      ...
      byDrive[driveID] = stockFact{sha: sha, size: candidate.SizeBytes()} // <-- LAST-ROW-WINS, senza SelectCanonicalDriveAsset né filtro AssemblyReady!
  }
  ```
- `remote_final_job_prewarm.go:278-295`: non verifica `stockPoolAssetVerdict(candidate) == ""` (può prewarmare clip non `AssemblyReady` che l'handoff/Master rifiuterà!).

---

## 3. Causa radice

1. `remote_final_job_prewarm.go` è stato scritto prima di unificare la risoluzione stock con preflight e handoff ([ticket 01](01-stock-resolution-unified-snapshot.md)).
2. Il budget del pool è fisso (`200` file / `2 GiB`) invece che proporzionato alla durata target del video (`req`) e agli offset di selezione deterministici del builder.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Agganciare il prewarm allo stesso `StockInventorySnapshot` / `SelectCanonicalDriveAssetsByID` ([ticket 01](01-stock-resolution-unified-snapshot.md))

In `refactored/internal/app/modules/script/remote_final_job_prewarm.go`:
1. Sostituire entrambi i cicli `byDrive[driveID] = ...` (righe 264–275 e 328–339) con:
   - lettura diretta dallo `StockInventorySnapshot` durevole del run (se già prodotto da `MEDIA_PREFLIGHT`, zero seconda query PG!), oppure
   - `mediaregistry.SelectCanonicalDriveAssetsByID(ids, saved)` filtrando **solo** righe `AssemblyReady()` (`stockPoolAssetVerdict == ""`).
2. Qualsiasi `DriveIdentityConflictError` viene saltato e loggato (`asset prewarm skipped ambiguous drive_id=...`), mai inviato al Worker.

### Passo 2 — Dimensionare il prewarm del pool alla durata stimata e agli indici reali

In `buildFinalJobPrewarmItems` (righe 228–296):
1. Stimare il numero plausibile di clip stock dal payload (`target_duration_ms` / numero scene stimate):
   ```go
   estimatedClips := estimatedStockPoolClipsNeeded(req) // es. ceil(targetDurationMS / 4800) + margine 25%, cap finalJobPrewarmMaxPoolAssets
   ```
   Se un video è da 3 minuti (~38 chunk da 4,8 s), prewarmare ~48 clip (~250 MB) invece di 200 clip (~2 GiB)!
2. Selezionare i candidati nello **stesso ordine deterministico** con cui `appendExpandedStockPoolScene` li sceglierà (`(sceneIndex * 7 + offset) % len(files)`), deduplicando per `SHA256`, invece di prendere `files[:200]` in ordine alfabetico puro.
3. Mantenere rigorosamente:
   - **Priorità 1 (obbligatori, `CertifyVideo: true`):** intro/outro fissi + explicit `StockBindings`.
   - **Priorità 2 (speculativi, cache-only, `CertifyVideo: false`):** pool stock limitato sia per conteggio stimato sia per `VELOX_ASSET_PREWARM_MAX_BYTES`.
   - **Esclusi sempre:** immagini overlay, background renderizzati localmente, BGM/SFX mixati in `final_audio`, file non `AssemblyReady`.

### Passo 3 — Garantire priorità foreground lato Worker 57 & telemetria hit-rate

1. Verificare su `VeloxEditiingg` (Master 51 / Worker 57) che i task `asset.prewarm.v1`:
   - facciano **dedupe immediato** contro la cache locale del Worker (skip 0 byte se SHA già presente e verificato su disco);
   - girino con **priorità inferiore** ai download foreground (`asset_prefetch` / `PREPARE`) e con limite di concorrenza dedicato (es. max 2 download speculativi quando un job attivo è in corso, 0 se il pool foreground è saturo).
2. Aggiungere in `PipelineGen` (nel log/metriche di `handoff_metrics` al `FINALIZE`):
   - `prewarm_offered_assets` / `prewarm_offered_bytes`
   - `prewarm_used_by_final_plan_assets` (intersezione SHA tra prewarm offerto e `envelope.Finalize.RuntimeAssets`)
   - `prewarm_sha_mismatch_count` (deve essere **0**!)
   - `prewarm_wasted_assets = offered - used`

### Passo 4 — Certificazione live

Dopo il deploy del Producer aggiornato + Master 51 / Worker 57 ([ticket 12](12-velox-master-worker-capacity-and-rollout.md)), eseguire **2 run reali** (1 cold cache, 1 warm cache) e registrare nel ticket:
- `prewarm_sha_mismatch_count == 0`;
- riduzione reale di `asset_preparation_ms` sul Worker 57 rispetto a `VELOX_ASSET_PREWARM=off`;
- `prewarm_wasted_bytes / prewarm_offered_bytes` entro budget (< 30% su pool stock).

### Passo 5 — Cosa NON fare

- **NON** creare una seconda coda per il prewarm: usare l'endpoint `asset.prewarm.v1` e `finalJobPrewarmBatcher` esistenti.
- **NON** prewarmare tutte le immagini di una cartella, clip candidate scartate, sorgenti locali del Producer o audio non usati.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere test in `internal/app/modules/script/remote_final_job_prewarm_test.go`:
1. `TestPrewarmStockPool_UsesCanonicalIdentityNotLastRowWins`: due righe SQL `[canonical, stale]` per lo stesso Drive ID → prewarm emette lo SHA della riga `canonical` (identico a preflight/handoff).
2. `TestPrewarmStockPool_SkipsNonAssemblyReadyAndConflictingAssets`: clip senza `VideoFacts` o con conflitto identità non entra negli item prewarmati.
3. `TestPrewarmStockPool_BoundsSpeculativeCountToTargetDuration`: video con target 3 minuti su cartella da 200 clip → offre <= ~50 clip invece di 200, rispettando il byte budget.
4. `TestPrewarm_ExcludesLocalImagesAndBGM`: verifica esplicita che `OverlayImages` e `BGM` non compaiano mai nei payload inviati a `PrewarmAssets`.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v ./internal/app/modules/script/ -run 'Test.*Prewarm'
go test -race -count=1 -v ./internal/platform/remotejob/ -run 'Test.*Prewarm'
```

---

## 6. Criteri di accettazione

- [ ] Parità 100% di `(drive_file_id, sha256, size_bytes)` tra Preflight, Prewarm `t=0` e `FINALIZE` (`prewarm_sha_mismatch_count == 0`).
- [ ] Pool prewarm proporzionato alla durata/indici reali e limitato da byte budget + filtro `AssemblyReady()`.
- [ ] Metriche `prewarm_used_by_final_plan_assets` e `prewarm_wasted_bytes` emesse in `handoff_metrics`.
- [ ] Misura live A/B (`VELOX_ASSET_PREWARM=on` vs `off`) documentata nel ticket senza degradare i download foreground sul Worker 57.

---

## 8. Esito sessione 2026-12-11

- **Identità canonica condivisa:** nuovo package `internal/platform/media/stockpool` (`Verdict`, `Prefer`, `SelectCanonicalByDriveID`). Il preflight (`stock_gate.go`) e il prewarm usano la stessa regola: riga canonica (`asset_id == drive_file_id`) vince; due righe certificate non canoniche con SHA diverso sono `Conflict` e vengono **saltate**, mai scelte a caso. Eliminato il `last-row-wins` sia in `buildFinalJobPrewarmItems` sia in `refreshFinalJobPrewarmItems`.
- **Solo `AssemblyReady`:** il prewarm filtra con `stockpool.Verdict` e logga il motivo per ogni clip scartata (profilo non misurato, codec, PTS, ecc.).
- **Budget reale:** rimosso il troncamento alfabetico a 200 file. `estimatedStockPoolClipsNeeded` usa `MaxDurationMS`/`MinDurationMS`, poi la somma dei segmenti, poi `target_words` (150 wpm), con +25% di margine, minimo 8 e cap 200. `selectPrewarmPoolFiles` replica gli offset del builder (`scene*7 % len(files)`) e deduplica per Drive id; un video di 3 minuti offre ~47 clip invece di 200.
- **Metriche `handoff_metrics`:** `RemoteFinalJobTiming` espone `prewarm_offered_assets/bytes`, `prewarm_used_by_final_plan_assets`, `prewarm_wasted_assets/bytes`, `prewarm_sha_mismatch_count`. Il batcher conserva le identità offerte anche dopo il flush e l'adapter calcola l'intersezione con `Finalize.RuntimeAssets` (split e non-split).
- **Test verdi:** `stockpool` (canonica, conflitto, non misurata), prewarm (`TestEstimatedStockPoolClipsNeededBoundsToTargetDuration`, `TestSelectPrewarmPoolFilesUsesSceneOffsetsAndDedupes`, `TestPrewarmExcludesLocalImagesAndBGM`, `TestAttachPrewarmMetricsCountsUsedAndMismatch`), `go test ./internal/app/modules/script/ ./internal/app/wiring/scriptpreflight/ ./internal/platform/media/stockpool/` → **ok**.
- **Residuo esterno:** 2 run reali (cold/warm) con `VELOX_ASSET_PREWARM=on/off` per misurare hit rate, wasted bytes <30% e nessun degrado dei download foreground; richiede Master 51 / Worker 57 aggiornati (ticket 12) e Producer deployato.

## 7. Rischi e rollback

- **Rischio:** una stima troppo stretta di `estimatedStockPoolClipsNeeded` lascia fredde le ultime clip di una scena più lunga del previsto.  
  **Mitigazione:** il prewarm è solo un acceleratore cache-only; eventuali miss vengono comunque scaricati normalmente in `PREPARE` senza mai fallire il job.
- **Rollback immediato:** `VELOX_ASSET_PREWARM=off` sull'env del Producer (già implementato a `remote_final_job_prewarm.go:38-45`).
