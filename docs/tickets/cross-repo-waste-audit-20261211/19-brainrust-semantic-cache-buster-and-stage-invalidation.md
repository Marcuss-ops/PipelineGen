# 19 — BrainRust & PipelineGen: rimuovere il cache-buster `embedding_ms` (100% miss) e disaccoppiare cache semantiche per stadio

**Data:** 2026-12-11  
**Priorità:** **P0** (Fase A: bug attivo che causa **100% cache miss** su `ManifestCache` e `DiskCache`!) / **P1** (Fase B: invalidazione granulare per stadio e cache `overlay-compiler`)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #30 parte semantica + audit §10.2) — **Fase A da applicare in Wave 1 subito!**  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb`
- `BrainRust`: `HEAD=07caec130d` (`origin/main=91da1ca2da`)  
**File esatti:**
- `refactored/internal/platform/media/rustexec/semantic_engine_editorial.go` (riga 275)
- `BrainRust/semantic-core/src/phrase_impact.rs` (righe 107, 139–145, 321, 325)
- `BrainRust/semantic-engine/src/cache/fingerprint.rs` (righe 16–23)
- `BrainRust/semantic-engine/src/cache/scene.rs` (righe 117–138, 188–242)
- `BrainRust/semantic-engine/src/cache/disk.rs` (righe 31–33, 99–431)
- `BrainRust/semantic-engine/src/lib.rs` (righe 341–424, 493–494)
- `BrainRust/semantic-engine/src/protocol.rs` (righe 265–571)
- `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/mod.rs` (righe 124–436) & `request/types.rs` (riga 253)  
**Stato:** **Fase A RISOLTA** il 2026-12-11 (commit `b6eff183c` + test Rust); Fasi B/C **APERTE**.

---

## 1. Sintomo & spreco misurato

### Problema P0 scoperto in verifica: 100% cache miss in `semantic-engine`!
Ogni chiamata `analyze_script` con embedding E5 inietta **il tempo wall-clock dell'embedding in millisecondi** (`embedding_ms`, un float diverso a ogni chiamata!) dentro il payload `request.editorial`, e `semantic-engine` hasha l'intera struct `&request.editorial` nella chiave di **entrambe** le cache (`ManifestCache` in RAM e `DiskCache` su disco)!  
Risultato: **due run identiche sullo stesso testo di scena hanno sempre chiavi diverse → 0% hit rate** su `ManifestCache` e `DiskCache`, ripetendo UDPipe, GLiNER, entity linking, consolidamento e pianificazione editoriale a ogni singolo retry o rilancio!

### Problemi P1 di accoppiamento di stadi (§10.2)
1. **Chiave monolitica del manifest (`fingerprint.rs:16-23`):** hasha `&request.editorial` (inclusi `chapter_overlay.style_family`, `duration_ms`, `timings`) insieme al testo delle scene → cambiare solo lo stile di un chapter overlay invalida l'intera analisi NLP, entity linking e media search seeds! (Inoltre `SEMANTIC_CACHE_DIR` è spento di default → anche `SceneCache` è disattivata se l'env non è impostata.)
2. **Invalidazione globale di `SceneCache` per modifica in 1 sola scena (`scene.rs:188-201`):** `context_digest` hasha i nomi/alias di persone estratti da **tutte** le scene dello script → modificare un nome in scena 12 invalida la `SceneCache` Phase 1 di tutte le altre 11 scene invariate!
3. **`overlay-compiler` ha zero cache (`planner/mod.rs:124-436`):** cambiare `canvas.entity_badge_color` (applicato solo alla fine alla riga 358!) o `editorial_bullet_styles` non invalida `semantic-engine` (bene!), ma ri-esegue l'intero `overlay-compiler` (admission, overlap resolution, coalescing, presentation, sealing) da capo.

---

## 2. Evidenza verificata nel codice

1. **Il cache-buster `embedding_ms`:**
   - `refactored/internal/platform/media/rustexec/semantic_engine_editorial.go:275`:
     ```go
     request["embedding_ms"] = float64(time.Since(started).Microseconds()) / 1000
     ```
   - `BrainRust/semantic-core/src/phrase_impact.rs:325`:
     ```rust
     pub embedding_ms: f64, // serializzato senza #[serde(skip_serializing)]!
     ```
   - `BrainRust/semantic-engine/src/cache/fingerprint.rs:16-23`: serializza l'intero `&request.editorial` dentro `request_body` per calcolare lo SHA-256 che indicizza sia `ManifestCache` sia `DiskCache`!
2. **Accoppiamento stile/timing nel manifest:** `phrase_impact.rs:107, 139-145, 321` (`chapter_options.chapter_overlay.{mode, style_family, duration_ms}`, `timings`) vengono tutti serializzati dentro `fingerprint.rs:16-23`, forzando il ricalcolo completo di `lib.rs:341-424` (`finalize_scene_with_search`, `events`, `discourse`, `routes`, `entity_linker::link_all_with_threads`, `consolidate::build`, `build_editorial`).
3. **Zero cache in `overlay-compiler`:** `semantic-engine/src/protocol.rs:485-543` (`compile_editorial_plan`) e `overlay-compiler/src/editorial_plan_v2/planner/mod.rs:124-436` (colore applicato a `line 358`).
4. **Confermato positivo (NON toccare):** la destinazione di pubblicazione NON è presente né in `ScriptRequest` né in `EditorialPlanV2Request`, quindi cambiare destinazione già non invalida `semantic-engine` né `overlay-compiler`.

---

## 3. Causa radice

1. Campi puramente telemetrici (`embedding_ms`, `timings`) sono stati inseriti nella stessa struct di input serializzata dal fingerprint della cache.
2. Manca la separazione tra la chiave dello **stadio semantico puro** (testo canonico delle scene + lingua + versioni analizzatori) e la chiave dello **stadio editoriale/presentazionale** (opzioni editoriali, chapter styling, badge color).

---

## 4. Procedura completa di risoluzione passo per passo

### Fase A — Fix P0 immediato: eliminare `embedding_ms` (e ogni campo telemetrico) dalla chiave di cache

1. **`BrainRust/semantic-engine/src/cache/fingerprint.rs:16-23`** (difesa autorevole lato Rust):
   - Creare una struct/proiezione `CacheableEditorialRequest` (o clonare/normalizzare `editorial` azzerando `embedding_ms = 0.0` e qualsiasi campo solo-telemetrico/diagnostico prima della serializzazione del fingerprint!).
   - **Nota:** preservare `embedding_ms` nel log/telemetria di risposta se un chiamante lo legge, ma **escluderlo categoricamente** dal digest di `ManifestCache` e `DiskCache`!
2. **`BrainRust/semantic-core/src/phrase_impact.rs:325`**:
   - Valutare `#[serde(default, skip_serializing)]` su `embedding_ms` (solo se nessun consumer downstream richiede che `embedding_ms` venga ri-serializzato in uscita; altrimenti azzerarlo esplicitamente in `fingerprint.rs`).
3. **`refactored/internal/platform/media/rustexec/semantic_engine_editorial.go:275`**:
   - Spostare `embedding_ms` fuori dalla richiesta semantica (registrarlo direttamente nelle metriche/log Go `kernobs` del Producer, oppure in un campo `telemetry` esplicitamente ignorato dal fingerprint Rust).

### Fase B — Separare cache per stadio (`SemanticCore` → `Editorial` → `OverlayPresentation`)

Senza creare nuovi worker (mantenendo `semantic-engine` come unico proprietario canonico!):

1. **Stadio 1 (`SemanticCoreCache` in `semantic-engine/src/lib.rs:341-424`):**
   - Chiave: `hash(format_version, language, canonical_scene_texts, analyzer_versions, reference_date, safety_cap)` — **ZERO dipendenza da `request.editorial`, `chapter_overlay`, `timings`, `entity_badge_color`**.
   - Contenuto cachato (in `ManifestCache` + `DiskCache`): output di Phase 1 + Phase 2 (`scenes`, `events`, `discourse`, `routes`, `linked_entities`, `story`, `consolidated_media_seeds`).
   - Risultato: cambiare un'opzione editoriale, una durata di chapter overlay o uno stile **colpisce al 100% la cache dello Stadio 1** e riesegue solo `build_editorial()` (< pochi ms) invece di UDPipe + GLiNER + linker + consolidatore!
2. **Stadio 2 (`SceneCache` per-scena senza invalidazione a cascata, `scene.rs:188-201`):**
   - Separare l'estrazione NLP raw per-scena (dipendente **solo** da `(language, scene_text, analyzer_versions, reference_date)`) dal pass leggero di coreference/person-alias cross-scena (`context_digest`): così modificare un nome di persona nella scena 12 **non** invalida l'analisi UDPipe/GLiNER delle scene 1..11!
   - Configurare `SEMANTIC_CACHE_DIR` nella unit systemd del Producer 77 (es. `/var/cache/pipelinegen/semantic`, cap 1 GiB) così `SceneCache` e `DiskCache` siano effettivamente attive in produzione e sopravvivano ai restart.
3. **Stadio 3 (separazione planning vs styling in `overlay-compiler/src/editorial_plan_v2/planner/mod.rs`):**
   - Calcolare una chiave di cache in-process LRU (es. 128 entry) sul planning strutturale **escludendo** i campi puramente cosmetici (`canvas.entity_badge_color`, `editorial_bullet_styles`, palette colori):
     - `planning_key = hash(manifest_digest, timeline_timings, admission_policy, budget, geometry)` → cacha il piano pre-styling (dopo admission, overlap resolution, coalescing).
     - Applicare il solo pass di styling finale (`entity_badge_color` alla riga 358, bullet styles, seal) sopra il piano cachato → cambiare il colore di un overlay o stile bullet costa < 1 ms senza rifare l'intero planner!

### Fase C — Cosa NON fare

- **NON** reintrodurre worker separati per `Phrase Impact`, `Scene Intelligence` o `ImageCatalog` (ritirati permanentemente).
- **NON** creare cache senza limite di dimensione (mantenere cap RAM 128 MiB e disco 1 GiB con eviction LRU/FIFO).

---

## 5. Piano di test e comandi di verifica esatti

### Test da aggiungere (`BrainRust`)
1. `semantic-engine/src/cache/fingerprint.rs` (`#[cfg(test)]`):
   - `fingerprint_ignores_embedding_ms_wall_clock`: due `ScriptRequest` identiche con `embedding_ms = 12.34` e `embedding_ms = 987.65` producono **lo stesso identico fingerprint** → 2ª chiamata colpisce `ManifestCache` e `DiskCache` (`cache_hit == true`).
   - `stage1_semantic_core_hits_when_chapter_style_changes`: mutare `chapter_overlay.style_family` o `duration_ms` colpisce lo Stadio 1 (0 nuove invocazioni di UDPipe/GLiNER/entity_linker) e ricalcola solo `build_editorial`.
   - `scene_cache_single_scene_edit_does_not_bust_other_scenes`: su script di 5 scene, modificare il nome persona nella scena 5 produce **4/5 hit** su Phase 1 NLP.
2. `overlay-compiler/src/editorial_plan_v2/planner/tests/`:
   - `badge_color_change_reuses_structural_plan_and_updates_output_color`: cambiare `canvas.entity_badge_color` produce un output con il nuovo colore riusando il planning strutturale cachato.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/BrainRust
cargo test -p semantic-core -p semantic-engine -p overlay-compiler --locked
cargo clippy --workspace --all-targets --locked -- -D warnings

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 ./internal/platform/media/rustexec/...
```

---

## 6. Criteri di accettazione

- [ ] `embedding_ms` escluso dal fingerprint di `ManifestCache` e `DiskCache`; 2ª chiamata identica con embedding E5 registra **100% cache hit** (era 0%!).
- [ ] Cambiare `chapter_overlay.style_family` / `duration_ms` non riesegue NLP / linking / media seeds.
- [ ] Modificare 1 scena non invalida Phase 1 delle scene invariate; `SEMANTIC_CACHE_DIR` cablata nella config di produzione.
- [ ] Cambiare `entity_badge_color` non riesegue admission/overlap/coalescing in `overlay-compiler`.
- [ ] Binari `semantic-engine` ricostruiti, `make verify-rust-binary` verde e hit-rate misurato sui log live.

---

## 7. Rischi e rollback

- **Rischio:** un campo semantico reale viene erroneamente classificato come "solo cosmetico" nello Stadio 3 dell'`overlay-compiler` (es. cambiando dimensioni font che alterano l'overlap).  
  **Mitigazione:** escludere dalla `planning_key` **solo** i campi puramente cromatici (`entity_badge_color`, colori hex) che non influenzano bounding box né durate; mantenere font/size/margini dentro `planning_key`.
- **Rollback:** Fase A (`embedding_ms`) è un bugfix puro senza controindicazioni; Fase B può essere disattivata con `SEMANTIC_CACHE_DIR=""` e revert per-commit.

---

## 8. Verifica Fase A eseguita (2026-12-11)

Commit: `b6eff183c`.

1. **Go** — `internal/platform/media/rustexec/semantic_engine_editorial.go`:
   rimosso `request["embedding_ms"] = …`; il campo non viaggia più nel payload
   editoriale. La misura resta disponibile nei log/metriche del chiamante, ma
   non è più un input.
2. **Rust** — `semantic-engine/src/cache/fingerprint.rs`: `request_body()`
   clona `request.editorial` e azzera `request.embedding_ms` prima della
   serializzazione. È la difesa autorevole: anche un chiamante vecchio che
   invia ancora il campo non può più cambiare la chiave di `ManifestCache` e
   `DiskCache`.

```
$ cargo test -p semantic-engine fingerprint_ignores_embedding_ms_wall_clock --locked
test cache::fingerprint::tests::fingerprint_ignores_embedding_ms_wall_clock ... ok
test result: ok. 1 passed; 0 failed; 234 filtered out

$ # worktree pulito su origin/main + solo il file Go del ticket
$ go test -count=1 ./internal/platform/media/rustexec/
ok  github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec  5.657s
```

Il test Rust costruisce due `ScriptRequest` identiche con `embedding_ms =
12.34` e `987.65`, verifica che `request_body()` e `request_fingerprint()`
coincidano, e che cambiare il testo della scena cambi ancora il fingerprint
(nessun falso hit).

Restano aperti: separazione degli stadi (Fase B), `SEMANTIC_CACHE_DIR` nella
unit di produzione, cache dell'`overlay-compiler` (Fase C) e la misura
live dell'hit-rate.

## 9. Piano residuo per chiudere le Fasi B/C

La Fase A P0 è chiusa. Non riaprire né modificare il fingerprint di Fase A salvo regressione. Eseguire il residuo in quest'ordine:

1. **Stage 1 cache (`SemanticCore`):** introdurre una chiave versionata con lingua, testi canonici, versioni analyzer, reference date e safety cap. Escludere editorial settings, overlay style e telemetria. Aggiungere un test che cambia `chapter_overlay.style_family` e `duration_ms` e dimostra hit Stage 1 + ricostruzione editoriale corretta.
2. **Cache NLP per scena:** separare la cache di analisi raw (testo/lingua/versioni) dalla risoluzione cross-scena (digest contesto). Con 5 scene, cambiare solo la quinta deve produrre almeno 4 hit NLP e risultati di linking corretti; includere mutation tests per lingua, testo e versioni modello.
3. **Persistenza:** cablare `SEMANTIC_CACHE_DIR` nella unit/config di produzione solo dopo aver definito proprietario, permessi, cap (max 1 GiB), eviction e comportamento read-only/spazio esaurito. Riavvio del servizio deve mantenere gli hit; empty path deve disabilitare senza cambiare output.
4. **Overlay compiler:** separare piano strutturale e pass cosmetico. La chiave può escludere soltanto colori che non cambiano geometria/overlap; font, size, margini, timing e admission restano nella chiave. Test: cambiando badge color cambia l'output colore ma non si rieseguono admission/overlap/coalescing; mutando un campo geometrico deve invalidare.
5. **Misura e rilascio:** `cargo test -p semantic-core -p semantic-engine -p overlay-compiler --locked`, clippy workspace con `-D warnings`, test Rustexec Go `-race`; raccogliere contatori hit/miss su un workload ripetibile cold/warm, ricostruire i binari Rust e verificare `make verify-rust-binary`. Non dichiarare chiuso il ticket sulla sola unit test.

**Criterio di chiusura:** Fasi B/C committate e pushate nei repository attivi, cache configurata e limitata in produzione, test e hit-rate allegati. Se il rollout non è disponibile, aggiornare lo stato a `CHIUSO-CODICE/TEST` e lasciare separato il blocco live.
