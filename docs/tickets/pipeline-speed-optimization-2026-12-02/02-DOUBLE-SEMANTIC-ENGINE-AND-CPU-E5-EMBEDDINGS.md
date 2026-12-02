# Ticket 02 — Doppia esecuzione di `semantic-engine` + 44s di embeddings E5 su CPU in `editorial_enrichment`

**Data:** 2026-12-02  
**Priorità:** P0 — secondo maggior collo di bottiglia del critical path  
**Stato:** RISOLTO NEL CODICE — E5 saltato quando nessun prodotto editoriale lo usa; la passata whole-script pubblica le entità per scena in una cache run-scoped e `SceneIRSegmentEnricher` non richiama più il worker. Resta la verifica live su `de-r8`  
**Impatto stimato:** **-100s / -145s** su **ogni singolo job** (anche a cache fredda).

---

## 1. Problema ed Evidenza Reale

Su `de-r8-final-20261202` (`job_1796214734393528033_5dd1ef99`, 5 scene / 2.534 parole), l'analisi semantica dello stesso identico testo viene eseguita **due volte in sequenza**, più un pass di embedding su CPU, bloccando l'intera pipeline per **~185 secondi** (`30.2%` dell'intero job):

1. **Passata #1 — `editorial_enrichment` sincrona dentro `generate` (`12:33:07 → 12:35:15` = `128.2s`):**
   - **`12:33:07 → 12:33:51` (`44.0s`)**: 5 richieste HTTP sequenziali `POST /embed_batch` (32 frasi/batch) al sidecar Python CPU `pipelinegen-embedding-server` (`intfloat/multilingual-e5-base`, ~7.2s–7.9s/batch, confermato in `journalctl -u pipelinegen-embedding-server`).
   - **`12:33:51 → 12:35:15` (`84.2s`)**: prima invocazione di `bin/semantic-engine` (`operation: "analyze_script"`) su tutte e 5 le scene + payload `editorial`.
   - Tutto questo gira **sincronamente** prima di `emit_scene_commits`, bloccando l'avvio di `voiceover` (TTS) e `scene_analysis` per 128s, **nonostante nel payload Totti siano disabilitati** `bullets`, `charts`, `recaps`, `quotes`, `docs` e nonostante `semantic_search_batch` venga subito saltato (`"semantic search batch skipped: VidRush entity-image lane owns discovery"`).
2. **Passata #2 — `scene_analysis / nlp / extract` subito dopo (`12:35:15 → 12:36:12` = `56.7s wall`, `204.4s CPU sum`):**
   - `SceneIRSegmentEnricher` chiama `nerPort.Extract(...)` **5 volte** (una per scena).
   - Ogni chiamata finisce in [`SemanticEngineAdapter.Extract`](../../../internal/platform/media/rustexec/semantic_engine.go) (`semantic_engine.go:604-611`), che richiama `bin/semantic-engine` (`analyze_script`) con:
     ```go
     a.semanticBundles(ctx, language, []semantic.SemanticSceneInput{{SceneID: "scene", Text: sourceText}}, nil)
     ```
   - Poiché la Passata #1 ha mandato `{scenes: [scene-01..scene-05], editorial: {...}}` e la Passata #2 manda `{scenes: [{scene_id: "scene", text: ...}], editorial: nil}`, il fingerprint di `SEMANTIC_CACHE_DIR` è completamente diverso → **0% cache hit** → `semantic-engine` ricalcola da zero tutte e 5 le scene 10 millisecondi dopo averle appena analizzate!

Riscontro su altri job della stessa giornata:
- `pl-r7-final-20261202`: `editorial_enrichment` = **85s** + `scene_analysis/nlp/extract` = **88.3s sum (47s max)**.
- `totti-ilary-ptbr-cert-final-r3`: `editorial_enrichment` = **85s** + `scene_analysis/nlp/extract` = **308.9s sum (10 chiamate!)**.

---

## 2. Causa Radice (verificata nel codice)

1. **E5 embeddings non condizionati alle feature richieste:**
   In [`internal/platform/media/rustexec/semantic_engine_editorial.go:200-250`](../../../internal/platform/media/rustexec/semantic_engine_editorial.go), `prepareEditorialRequest` inizia con `lexical_only: true`, ma **se `a.embedder != nil` calcola sempre gli embeddings E5 di tutte le frasi**, anche quando il payload non usa `summary`, `bullets`, `charts`, `chapters` o `docs` (`overlay_categories` disabilitati).
2. **Nessun riuso del risultato di `AnalyzeSemanticEditorial` nella fase `scene_analysis`:**
   - [`runner_phase_script.go:190`](../../../internal/capabilities/scripts/runner_phase_script.go) esegue `applySceneEditorialEnrichment` → ottiene `ScriptSemanticResult` (con **tutte le entità, identità, ruoli, luoghi e fatti di tutte le 5 scene già estratti!**).
   - `adoptSemanticPlannerView` ne usa solo una vista parziale (`consolidation`, `productionPlan`, `searchFeedback`) e **scarta le entità per scena** (`semanticResult.Scenes`).
   - Poi `emitSceneCommits` innesca `SceneIRSegmentEnricher.Enrich` ([`vidrush/semantic_chain.go:70-90`](../../../internal/capabilities/scripts/vidrush/semantic_chain.go)) che richiama `e.nerPort.Extract` → `SemanticEngineAdapter.Extract` → altre 5 invocazioni complete di `bin/semantic-engine`.
3. **Esecuzione sincrona sul critical path di `generate`:**
   `applySceneEditorialEnrichment` gira dentro `assembleSceneTextResult` prima di `emitSceneCommits`, bloccando TTS e media acquisition.
4. **Lentezza di `bin/semantic-engine` stesso (~17s/scena su 500 parole):**
   Anche con una sola passata, 84s per 5 scene da 500 parole (~2.500 parole) su Rust indica un collo di bottiglia interno al worker (es. linking/scoring CPU-bound o concorrenza interna subottimale su `analyze_script`).

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Eliminare gli embeddings CPU E5 quando non necessari (`-44s` immediati)
- In [`internal/capabilities/scripts/runner_scene_text_generation.go:143-151`](../../../internal/capabilities/scripts/runner_scene_text_generation.go) e [`internal/platform/media/rustexec/semantic_engine_editorial.go:190-250`](../../../internal/platform/media/rustexec/semantic_engine_editorial.go):
  1. Definire una policy esplicita `needsSemanticEmbeddings(req contract.GenerateRequest) bool`: restituisce `true` **solo** se il payload abilita almeno una feature che beneficia di clustering semantico E5 (`docs.enabled`, `bullets`, `charts`, `recaps`, `chapter_overlay` estrattivo). Quando sono tutti `disabled` (come nei payload Totti), passare un flag `LexicalOnly: true` a `AnalyzeSemanticEditorial`.
  2. In `prepareEditorialRequest`, se `opts.LexicalOnly == true`, **saltare completamente** `split_sentences` + il loop `a.embedder.EmbedPassagesBatch(...)` e lasciare `request["lexical_only"] = true, request["embeddings"] = [][]float32{}`.
  3. **Verifica compatibilità `overlay_plan`**: `HeavySentences` e `Editorial.Certified` continuano a essere prodotti in modalità `lexical_only` da `semantic-core/src/phrase_impact` (che già usa `lexical_only: true` come fallback), quindi `heavy_phrase_priority` e `editorial_gate` restano 100% compatibili.
  4. **Alternativa / complemento hardware**: se in futuro servono gli embeddings E5, spostare `pipelinegen-embedding-server` su GPU (o ONNX Runtime INT8 su CPU con batch unico da 150 frasi invece di 5 batch sequenziali da 32) per scendere da 44s a <2s.

### Passo 2 — Unificare le due passate `semantic-engine` in UNA sola (eliminare i 5 `Extract()` ridondanti: `-57s wall / -204s CPU`)
Ci sono due vie pulite (in ordine di preferenza):

- **Opzione A (Consigliata — Single-Pass Seed + Cache per-scena condivisa):**
  1. In `runner_phase_script.go` / `runner_scene_text_generation.go`, quando `AnalyzeSemanticEditorial` completa (su run batch), conservare `semanticResult.Scenes` (mappate per `scene.ID` / `text_hash`) su un contesto run-scoped o iniettare le `[]semantic.VisualEntity` direttamente nel `SceneIRSegmentEnricher` / `VidRushPipeline` (o in un adapter wrapper `PrecomputedNERPort` che serve dalla mappa in-memory prima di chiamare `SemanticEngineAdapter.Extract`).
  2. In [`internal/platform/media/rustexec/semantic_engine.go:604`](../../../internal/platform/media/rustexec/semantic_engine.go), estrarre la funzione di proiezione `projectBundleToVisualEntities(bundle, identitiesByID)` (già scritta alle righe `618-661`) e riusarla direttamente sul bundle della Passata #1 senza ri-eseguire `bin/semantic-engine`.
  3. **Per i run streaming (`streamed=true`, dove `scene_analysis` gira per-scena PRIMA di `editorial_enrichment`):**
     - Riusare la cache per-scena dentro `BrainRust/semantic-engine/src/protocol.rs` (`SceneCache` esiste già alla riga 25!): assicurarsi che `analyze_script` con `editorial: Some(...)` riutilizzi i `LocalSceneResult` / `SceneManifest` già calcolati in `SceneCache` per ogni `(language, text_hash)` dalle singole chiamate `Extract()`, eseguendo **solo** `consolidate` + `build_editorial` (pochi millisecondi) invece di rilanciare `visualner::analyze` su tutte e 5 le scene!
     - **Verifica critica**: in `BrainRust/semantic-engine/src/cache/scene.rs`, controllare che la chiave di `SceneCache` sia `(language, text_sha256, analyzer_versions)` e **non** includa `scene_id` (altrimenti `scene_id="scene"` da `Extract()` non farà mai hit su `scene_id="scene-01"` da `AnalyzeSemanticEditorial`!).

- **Opzione B (Fast-path senza `editorial_enrichment` quando non richiesto):**
  - Quando `req.DisableEditorialOverlays == true` oppure quando tutte le categorie editoriali (`bullets`, `charts`, `recaps`, `quotes`, `brand_text`) e `docs` sono `disabled` e `chapter_overlay` è assente/off, saltare del tutto `AnalyzeSemanticEditorial` (creando lo stub `EditorialManifest{SceneHighlightsCertified: true}` esattamente come già fa `shouldComputeEditorialEnrichment` alle righe `160-173` di `runner_scene_text_generation.go`) e lasciare solo la passata di `scene_analysis`.
  - *Attenzione*: in `overlayplan/phrase_projection.go:132`, verificare l'impatto dell'assenza di `HeavySentences` sulla scelta delle frasi lunghe (nel caso, popolare `HeavySentences` dalla singola chiamata `SceneIRSegmentEnricher` / `PhraseSelector`).

### Passo 3 — Spostare `editorial_enrichment` in parallelo a TTS (off critical path)
- Come già documentato nel commento in `runner_scene_text_generation.go:98-100` (`"phraseImpactEnrichment is the value-only Phrase Impact product computed off the critical path (P1-C)"`), `TTS` non dipende da `editorial_enrichment`.
- Emettere i scene commit **subito dopo** `generate_scene_text` (a `t = 52s` invece di `t = 180s`), lanciando `voiceover` (TTS) in parallelo all'unica passata `semantic-engine`, esattamente dentro `parallelFanOut()` in [`runner/execution.go:366`](../../../internal/capabilities/scripts/runner/execution.go).

### Passo 4 — Profilare e ottimizzare `BrainRust/semantic-engine` (84s per 2.500 parole)
- Eseguire un profiling CPU (`perf` / `cargo flamegraph` o timing per modulo in `BrainRust/semantic-engine/src/lib.rs`) su una singola scena tedesca/polacca di Totti (500 parole) per individuare quale sotto-modulo (`visualner`, `entity_linker`, `facts`, `events`, `discourse`, `consolidate`) consuma i ~17s/scena.
- Verificare inoltre il grado di parallelismo `rayon` dentro `analyze_script` (la macchina ha 24 core CPU): parallelizzare le 5 scene dentro `analyze_script` senza contention di lock porta una singola passata da ~84s a **< 20s**.

---

## 4. Test e Criteri di Accettazione

1. **Test Go (`internal/capabilities/scripts` + `internal/platform/media/rustexec`):**
   - Test che dimostra **esattamente 1** invocazione di `semantic-engine` per scena su un run completo (contando le chiamate sull'`executor` mock/spy): 0 chiamate duplicate in `scene_analysis` su run batch; 100% `SceneCache` hit su run streaming.
   - Test che dimostra **0** chiamate a `EmbedPassagesBatch` quando `bullets`, `charts`, `recaps`, `docs`, `chapter_overlay` sono disabilitati (`lexical_only=true`).
   - Test di equivalenza degli overlay generati: `overlay_plan` su payload Totti passa `editorial_gate_policy: strict` senza regressioni su `phrases`, `images`, `maps`.
2. **Verifica live su `de-r8-final` (o equivalente):**
   - `editorial_enrichment` scende da **128.2s** a **≤ 20s** (o 0s se unificato in `scene_analysis`).
   - `scene_analysis/nlp/extract` scende da **56.7s wall (204s CPU)** a **0s** (riuso in-memory) oppure **< 15s** totali per l'intera analisi semantica.
   - `tts_first_started_ms` scende da **180.7s** a **≤ 55s** (o **≤ 15s** con streaming attivo, vedi Ticket 04).
