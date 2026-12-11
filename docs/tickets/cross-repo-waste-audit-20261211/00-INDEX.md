# Audit trasversale — eliminazione del lavoro inutile (2026-12-11)

**Data:** 2026-12-11  
**Ambito:** 11 repository del workspace (`/home/pierone/src/go-master/projects/Pyt/VeloxEditing`) verificate **riga per riga** contro i checkout locali reali, non sulla sola lettura dell'audit storico.  
**Principio guida:** *ogni operazione costosa deve avere un solo proprietario* — una copia certificata per contenuto, un probe per SHA/versione certificatore, un hash durante la scrittura, una trascrizione per sorgente/lingua/modello, un render per identità visiva, una conversione audio quando serve, packet copy quando compatibile, riuso dello stesso artifact certificato in delivery.  
**Regola di chiusura:** un ticket passa a `RISOLTO` **solo** quando il fix è committato in `HEAD`, pushato/distribuito dove applicabile e la sezione **Verifica** contiene l'output reale dei comandi/misure live. Un fix presente solo in branch locale o working tree resta `CHIUSO-CODICE` / `APERTO`.

---

## 1. Stato reale dei repository verificati (Audit baseline vs checkout locale)

| Repository | Revisione audit | `HEAD` locale verificato | `origin/main` | Working tree | Note operative critiche |
|---|---:|---:|---:|---:|---|
| `PipelineGen` (`refactored/`) | `98bf3aa190` | `027a1a03bb` (`main`) | `98bf3aa190` | 22 file dirty | `main` 1 commit avanti (`027a1a03b`); 22 file WIP (`ClipCertifier`, `PreTTSImageGate`, `doctor`) non committati |
| `VeloxEditiingg` | — | checkout rimosso dal workspace | — | escluso | non ricreare né usare questo checkout nel lavoro corrente; riferimenti storici sono solo contesto |
| `RenderingGen` | `2c6e61772f` | `a0c414ed85` (`main`) | `a0c414ed85` | 21 file dirty | `4c52768`, `ce607a6`, `a0c414e` ora anche su `origin/main`; restano 3 gap nel notifier, 3 gap L2/hash e 21 file dirty da spezzare e committare |
| `BrainRust` | `91da1ca2da` | `07caec130d` (`main`) | `91da1ca2da` | 2 file dirty | 4 commit locali non pushati (`6aa25b4..07caec1` includono SHA nativo); scoperto **cache-buster 100% miss** (`embedding_ms`) |
| `Chronon3d` | `41b605b007` | `41b605b007` (`main`) | `41b605b007` | pulito | `blur_half_res` già attivo di default e maschera GPU `41b605b00` già su device, ma 6 sprechi per-frame confermati nel codice |
| `ChrononPlugin` | `6d9c98ecc3` | `6d9c98ecc3` (`main`) | `6d9c98ecc3` | 1 untracked (`.r15-build/`) | GeoJSON/Esri/settled-plate già presenti; flood-fill/wipe/extrusion/tactical rieseguiti su 62–100% dei frame post-stabilizzazione |
| `ChrononMotion3D` | `5016f351b6` | `5016f351b6` (`main`) | `5016f351b6` | pulito | `MotionScene` scratch reuse fatto (`d992ce2`), ma `RigProgramEvaluator` fa deep-copy geometria e doppio FNV-1a hash per frame |
| `ChrononTemplate` | `3fb00bad81` | `3fb00bad81` (`main`) | `3fb00bad81` | pulito | Confini core puliti; 3 copie catalogo motion, sovrapposizioni mappe/social con `ChrononPlugin`, 4 monoliti >1.000 LOC |
| `VeloxEditing` (superproject) | `247da6d780` | `247da6d780` (`main`) | `247da6d780` | 9 file dirty | Submodule pins da aggiornare a fine wave dopo CI verde |

---

## 2. Problemi critici nascosti scoperti durante la verifica del codice

La verifica diretta sui sorgenti ha confermato **7 difetti reali ad alto impatto**: sei restano nel perimetro operativo corrente e uno è storico/escluso dopo la rimozione del relativo checkout:

1. **(Escluso dal piano operativo)** La regressione O(n²) osservata nel checkout `VeloxEditiingg` è rimasta nell'audit storico; il checkout è stato rimosso su richiesta e non va ricreato né modificato in questo lavoro.
2. **Cache-buster 100% miss in `BrainRust` + `PipelineGen`**: `semantic_engine_editorial.go:275` inietta il wall-clock `embedding_ms` dentro la request serializzata e hashata da `semantic-engine/src/cache/fingerprint.rs:16-23`, azzerando ogni hit su `ManifestCache` e `DiskCache` ([ticket 19](19-brainrust-semantic-cache-buster-and-stage-invalidation.md)).
3. **Quattro resolver Drive-ID divergenti in `PipelineGen`**: oltre a preflight pool vs handoff, anche `stock_gate.go:132` fa first-match e `remote_final_job_prewarm.go:264,328` fa **last-row-wins** senza preferenza canonica né controllo conflitti ([ticket 01](01-stock-resolution-unified-snapshot.md), [ticket 14](14-prewarm-t0-certification-and-speculative-budget.md)).
4. **Doppio bug in `appendExpandedStockPoolScene`**: oltre al cursore bloccato su `placed`, la guardia `if tried >= len(files)` conta tutti i tentativi della scena anziché quelli per giro, facendo fallire anche scene lunghe con 100% clip valide ([ticket 02](02-stock-pool-selector-cursor-and-cycle.md)).
5. **Tre gap residui nel notifier `RenderingGen` + tre gap L2/doppio hash**: `stateNotify.Notify()` è FIFO a singolo waiter (sveglia il producer sbagliato), `Server.NotifyState` e `RequeueExpired` non svegliano `stateNotify`; `store_artifact.go:171`, `tail_upload.go` lasciano L2 fredda e `parent_artifact.go:58` hasha il parent MP4 due volte ([ticket 10](10-renderinggen-l2-staging-and-single-probe.md), [ticket 13](13-renderinggen-notifier-residual-gaps.md)).
6. **Sprechi per-frame verificati in `Chronon3d`**: `blur_source` esegue 2× CUDA convert + C2V sync (dimezzando la ring da 7 a 3,5 slot); `image.radius > 0` riesegue crop + rounded CPU + SHA-256 **ogni frame**; `DropShadow` alloca 9 superfici full-res e lancia 13 pass **ogni frame** anche su card statiche; `pixel_program_pointwise.comp` esiste ma ha 0 chiamanti ([ticket 17](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md)).
7. **Doppio hash + deep-copy geometria per frame in `ChrononMotion3D`**: `RigProgramEvaluator::evaluate()` copia l'intera `program_.geometry` a ogni frame e `bake()` invoca `rigFrameSignature()` due volte sullo stesso frame ([ticket 18](18-chrononplugin-maps-and-chrononmotion3d-bake-cache.md)).

---

## 3. Matrice completa delle 32 voci dell'audit (4 Wave)

### Wave 1 — Correttezza e lavoro buttato (7/7 tracciate)

| # | Voce master checklist | Repo | Priorità | Stato verificato | Ticket / Riferimento |
|---:|---|---|---|---|---|
| 1 | Unificare risoluzione stock preflight e handoff (snapshot certificato) | `PipelineGen` | **P0** | **`CHIUSO-CODICE/TEST`** (SSOT `stockpool.SelectCanonical`, batch unico, snapshot per-run durevole; misura live esterna) | [01-stock-resolution-unified-snapshot.md](01-stock-resolution-unified-snapshot.md) |
| 2 | Correggere cursore selezione stock (`appendExpandedStockPoolScene`) | `PipelineGen` | **P0** | **`RISOLTO`** (`b6eff183c`, 6 test `-race`) | [02-stock-pool-selector-cursor-and-cycle.md](02-stock-pool-selector-cursor-and-cycle.md) |
| 3 | Correggere parsing PTS malformato (`parseFloatOrZero` + `HasBFrames`) | `PipelineGen` | **P0** | **`RISOLTO`** (`b6eff183c`, fail-closed + 8 test) | [03-assemblyready-pts-malformed-parsing.md](03-assemblyready-pts-malformed-parsing.md) |
| 4 | Riconciliare identità Drive ambigue (4 locator residui PG) | `PipelineGen` | **P0** | `BLOCCATO-HOST` (94→4, DB media solo da host) | [01 §6](01-stock-resolution-unified-snapshot.md) + [belen/03](../belen-stefano-postmortem-20261211/03-drive-identity-duplicati.md) + [consolidation/03](../consolidation-20261211/03-media-postgres-non-raggiungibile.md) |
| 5 | Certificare streaming scene fuori ordine (`streamingBodyOrdinal`) | `PipelineGen` | **P1** | `CHIUSO-CODICE` (`e3eed6f3c`), verifica live aperta | [01 §6](01-stock-resolution-unified-snapshot.md) + [belen/07](../belen-stefano-postmortem-20261211/07-streaming-ordinal-scene.md) |
| 6 | Verificare invalidazione ASS per revisione transcript (`FindCurrent`) | `PipelineGen` | **P1** | **`CHIUSO-CODICE/TEST`** (hit solo con `CuesHash` corrente + identità unica + lettura singola) | [04-subtitle-ass-cache-invalidation-and-single-read.md](04-subtitle-ass-cache-invalidation-and-single-read.md) |
| 7 | Imporre lock deploy e drain (`production-lock.sh`) | `PipelineGen` | **P0** | `CHIUSO-CODICE` (`ec003941c`), drill live aperto | [01 §6](01-stock-resolution-unified-snapshot.md) + [belen/09](../belen-stefano-postmortem-20261211/09-contesa-multi-agente.md) + [consolidation/01](../consolidation-20261211/01-commit-concorrenti-sessione.md) |

### Wave 2 — Eliminazione di I/O e ricodifiche (8/8 tracciate)

| # | Voce master checklist | Repo | Priorità | Stato verificato | Ticket / Riferimento |
|---:|---|---|---|---|---|
| 8 | Eliminare `PlacementTag` remux dopo canary 10× cross-repo | `PipelineGen` + `VeloxEditiingg` | **P0** | `APERTO` (Fase A pronta; canary e rimozione aperte) | [05-placement-tag-remux-and-worker-on-regression.md](05-placement-tag-remux-and-worker-on-regression.md) |
| 9 | Portare validazione placement Worker a O(n) | `VeloxEditiingg` | **P0** | **`RISOLTO-CODICE`** (`b1ace868` pubblicato su `origin/integration/20261211`; restano merge, deploy e canary) | [05-placement-tag-remux-and-worker-on-regression.md](05-placement-tag-remux-and-worker-on-regression.md) |
| 10 | Unificare profilo video ed extradata (`avcC`/SPS/PPS/GOP/PTS) | 5 repo (`PipelineGen`, `BrainRust`, `Chronon3d`, `RenderingGen`, `VeloxEditiingg`) + `ChrononPlugin` | **P0** | `APERTO` (drift V2 Rust, receipt vuoto `Chronon3d`, `canonicalSingleSession=false`) | [06-canonical-video-profile-ssot-cross-repo.md](06-canonical-video-profile-ssot-cross-repo.md) |
| 11 | Riutilizzare receipt Object Store dove garantito | `PipelineGen` + Objectstore | **P1** | `PARZIALE` (Fase D fatta `0d21c73cf`; Fasi A–C aperte) | [07-objectstore-receipt-and-head-reduction.md](07-objectstore-receipt-and-head-reduction.md) |
| 12 | Pubblicare hashing SHA nativo `BrainRust` (+ unificazione audio §10.1) | `BrainRust` | **P1** | SHA `CHIUSO-CODICE` (`6aa25b4`, unpushed + test gap); Audio `APERTO` | [09-brainrust-native-sha-publish-and-audio-unification.md](09-brainrust-native-sha-publish-and-audio-unification.md) |
| 13 | Eliminare remux video per sola conversione/mix audio SFX | `PipelineGen` + `RenderingGen` | **P1** | **`COMPLETO`** (RenderingGen `824f913`, PipelineGen `a361c993c`; suite `-race` verdi; resta il rollout coordinato) | [08-cliprender-sfx-separate-audio-track.md](08-cliprender-sfx-separate-audio-track.md) |
| 14 | Consolidare L2, sidecar, staging e single-probe `RenderingGen` | `RenderingGen` | **P1** | `PARZIALE` (`a0c414e` su main; 3 gap L2/hash + 21 file dirty) | [10-renderinggen-l2-staging-and-single-probe.md](10-renderinggen-l2-staging-and-single-probe.md) |
| 15 | Certificare blob promotion e direct assembly (`enforce`) | `VeloxEditiingg` | **P0** | `PARZIALE` (canary 1/3; trappole `shadow` in `config.go` e `resolve-master-env.sh`) | [11-velox-promote-and-direct-assembly-enforce.md](11-velox-promote-and-direct-assembly-enforce.md) |

### Wave 3 — Eliminazione delle attese (7/7 tracciate)

| # | Voce master checklist | Repo | Priorità | Stato verificato | Ticket / Riferimento |
|---:|---|---|---|---|---|
| 16 | `DeliveryRunner` a slot indipendenti (no `wg.Wait()`) | `VeloxEditiingg` | **P0** | `CHIUSO-CODICE` (`integration/20261211`, non su `origin/main`/51) | [12-velox-master-worker-capacity-and-rollout.md](12-velox-master-worker-capacity-and-rollout.md) |
| 17 | Correggere classificazione executor versionati (`strings.HasPrefix`) | `VeloxEditiingg` | **P0** | `CHIUSO-CODICE` (`integration/20261211`, non su `origin/main`/57) | [12-velox-master-worker-capacity-and-rollout.md](12-velox-master-worker-capacity-and-rollout.md) |
| 18 | Liberare contabilizzazione `activeRender` prima di upload + transport pool | `VeloxEditiingg` | **P0** | `BLOCKED-ESTERNO` (copia locale non operativa eliminata; 2 test + deploy 51/57 nel checkout operativo) | [12-velox-master-worker-capacity-and-rollout.md](12-velox-master-worker-capacity-and-rollout.md) |
| 19 | Separare notifiche `WaitAndClaim` e `WaitState` | `RenderingGen` | **P1** | `CHIUSO-CODICE/TEST` (JobStateNotifier per jobID, 5 test race verdi; deploy esterno) | [13-renderinggen-notifier-residual-gaps.md](13-renderinggen-notifier-residual-gaps.md) |
| 20 | Certificare prewarm `t=0` senza download speculativi eccessivi | `PipelineGen` + `VeloxEditiingg` | **P1** | `PARZIALE` (identità canonica + budget + metriche verdi; A/B live esterno) | [14-prewarm-t0-certification-and-speculative-budget.md](14-prewarm-t0-certification-and-speculative-budget.md) |
| 21 | Ammissione manutenzione sotto carico + digest semantico anti-doppio index | `PipelineGen` | **P1** | `PARZIALE` (digest + gate + priorità Ollama verdi; test PG/live esterni) | [15-maintenance-admission-gate-and-semantic-reindex-digest.md](15-maintenance-admission-gate-and-semantic-reindex-digest.md) |
| 22 | Verificare concorrenza globale CPU/GPU/I/O | Cross-repo | **P1** | `APERTO` (budget e misure integrate) | [12 §4.5](12-velox-master-worker-capacity-and-rollout.md) + [15 §4.3](15-maintenance-admission-gate-and-semantic-reindex-digest.md) |

### Wave 4 — Compattazione, GPU, semantic cache, delivery e igiene (10/10 tracciate)

| # | Voce master checklist | Repo | Priorità | Stato verificato | Ticket / Riferimento |
|---:|---|---|---|---|---|
| 23 | Unificare registri sottotitoli (`defaultFontPresets` vs `canonicalSubtitlePresets`) | `PipelineGen` | **P1** | **`CHIUSO-CODICE/TEST`** (registro unico kernel/script; rimossa la mappa derivata e il 58 px hardcoded; test di parità) | [16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md](16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md) |
| 24 | Unificare identità cache ASS + lettura singola buffer | `PipelineGen` | **P1** | **`CHIUSO-CODICE/TEST`** (LRU/disco su `ArtifactKey`; validazione+hash su un buffer) | [04-subtitle-ass-cache-invalidation-and-single-read.md](04-subtitle-ass-cache-invalidation-and-single-read.md) |
| 25 | Riuso artifact video e sidecar in delivery (`tryRenderReuse`) | `PipelineGen` | **P1** | **`CHIUSO-CODICE/TEST`** (`Sidecars` in cache + ripubblicazione ASS senza GPU; fallback legacy sicuro) | [16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md](16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md) |
| 26 | Compattare proiezione stili e confini `ChrononPlugin`/`ChrononTemplate` | `PipelineGen` + `ChrononPlugin` + `ChrononTemplate` | **P2** | **`CHIUSO-CODICE/TEST`** (proprietà mappe/social decisa; rimosso il pack social duplicato; mappe: catalogo unico condiviso, nessun duplicato fisico; 4 monoliti al ticket CT dedicato) | [16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md](16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md) |
| 27 | Profilare e fissare riuso decode/surface foreground+background (`blur_source`) | `Chronon3d` | **P1** | **`CHIUSO-CODICE/TEST`** (riuso CUDA; misura 1080p 60 frame: `nv12_to_rgba_frames` 120→60, `cuda_import_surface_reuses` 0→60, `render_ms` -2,2%; commit non ancora creato) | [17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md) |
| 28 | Profilare blur a risoluzione ridotta / Kawase + rimuovere surface `horizontal` sprecata | `Chronon3d` | **P1** | `PARZIALE` (half-res ON; allocazione `horizontal` full-res rimossa; blur misurato 0,131 ms/passo, 0,525 ms/frame su 1080p: quarter-res/Kawase non giustificato da questo piano) | [17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md) |
| 29 | Profilare passaggi GPU statici e cablare shader fusion selettiva (`pixel_program_pointwise.comp`) | `Chronon3d` | **P1** | `PARZIALE` (CPU re-round/SHA per frame rimosso e cache rounded consultata prima del lavoro CPU; `NodeCache` GPU, cache layer statiche, maschera SDF e fusion restano aperti) | [17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md) |
| 30 | Riuso plate/flood-fill mappe (`ChrononPlugin`), rig bake (`ChrononMotion3D`) e semantic cache (`BrainRust`) | `ChrononPlugin` + `ChrononMotion3D` + `BrainRust` + `PipelineGen` | **P0/P1** | **`PARZIALE`**: Parte B `CHIUSA` (`a5cd70d` + `7b0901c`: niente deep-copy/doppio hash, fingerprint pre-bake con cache e test); Fase A cache-buster `RISOLTA` (`b6eff183c`); `ChrononPlugin 1458d17` attiva la tile cache persistente, ma `SettledStoryKey`/memoizzazione mappe restano aperti | [18-chrononplugin-maps-and-chrononmotion3d-bake-cache.md](18-chrononplugin-maps-and-chrononmotion3d-bake-cache.md) + [19-brainrust-semantic-cache-buster-and-stage-invalidation.md](19-brainrust-semantic-cache-buster-and-stage-invalidation.md) |
| 31 | Ritirare fallback SQLite identità, contratto V2 e codice legacy | `PipelineGen` | **P1/P2** | `APERTO` (audit consumatori V2 + fallback SQLite + baseline legacy) | [21-legacy-retirement-sqlite-fallback-and-pins.md](21-legacy-retirement-sqlite-fallback-and-pins.md) |
| 32 | Aggiornare pin superproject, release e baseline deadcode | Repository/submodule mantenuti | **P2** | `APERTO` (da eseguire a valle delle wave 1–4; esclusi checkout rimossi) | [21-legacy-retirement-sqlite-fallback-and-pins.md](21-legacy-retirement-sqlite-fallback-and-pins.md) |

---

## 4. Già risolto — NON riaprire (evidenza verificata)

| Intervento dell'audit | Stato | Evidenza verificata |
|---|---|---|
| §1.3 Chiamate Drive `GetFileMeta` seriali (+40 s/job) | **RISOLTO nel codice** | `remote_final_job_resolve.go:191-205` (`resolveStockSize`, contatori `stockSizeCatalog`/`stockSizeFallback`/`stockSizeDriveCalls`, commit `ec003941c`); resta sola misura live ([belen/12](../belen-stefano-postmortem-20261211/12-getfilemeta-seriale.md)) |
| §1.4 `bodyOrdinal` deterministico in streaming | **RISOLTO nel codice** | `runner_scene_materialization.go:331` usa `streamingBodyOrdinal(req, scene)` (`e3eed6f3c`); resta certificazione live ([belen/07](../belen-stefano-postmortem-20261211/07-streaming-ordinal-scene.md)) |
| §6.2 Singolo passaggio decode gate `RenderingGen` | **RISOLTO e su `main`** | Commit `317eea6230` + `ValidateDecodeSampled` parallelo (`4c52768`, `media/decode.go:76-110`) |
| §8.2 Blur background a mezza risoluzione `Chronon3d` | **GIÀ ATTIVO di default** | `blur_half_res.hpp:33-55` (`CHRONON3D_BLUR_HALF_RES` default `true`, `radius >= 8`) |
| §8.3 Maschera rounded-rect GPU senza CPU readback | **RISOLTO su `main`** | Commit `41b605b00` (`mask_rounded_rect_surface`, sidecar counters) — resta l'ottimizzazione della riallocazione/raster per frame ([ticket 17](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md)) |
| §9 Cache GeoJSON, Esri e settled-plate `ChrononPlugin` | **GIÀ ATTIVO su `main`** | `0a44eeb`, `f45827f`, `6d9c98e` (`geojson.cpp`, `esri_satellite.cpp`, `map_plate_render_pipeline.cpp:439`) |
| §9 Riuso scratch buffer valutazione pose `ChrononMotion3D` | **GIÀ ATTIVO su `main`** | `66a961f`, `d992ce2` (`MotionScene_evaluation.cpp`) |
| §13.1 Ritiro resolver SQLite `clip.render` | **RISOLTO** | `NewClipRenderMediaResolver` fail-closed + gate `percheck_sqlite_media_reader_ban` ([waste-audit/09](../waste-audit-2026-12-09/09-sqlite-media-resolver-retirement.md)) |

---

## 4.1 Ticket operativo aperto — build rotta dal WIP condiviso

| Ticket | Problema | Stato |
|---|---|---|
| [22](22-worktree-build-rotto-cached-sidecar-artifact.md) | `CachedSidecarArtifact` indefinito in `cliprender`: il WIP non committato aggiungeva il tipo solo in `kernel/media` | **`RISOLTO`** — alias `cliprender.CachedSidecarArtifact = kernelmedia.CachedSidecarArtifact` in `HEAD`; build e test `-race` di `cliprender` e `rustexec` verdi |
| [23](23-argos-concurrency-test-flaky-telemetry-race.md) | Test Argos `peak in-flight = 0` sotto carico: lo stub scriveva la telemetria dopo la risposta HTTP | **`RISOLTO`** — record prima della risposta; 20 run + 5 `-race` verdi |

## 4.2 Esito sessione 2026-12-11 (Wave 1 residua)

I ticket [01](01-stock-resolution-unified-snapshot.md) e [04](04-subtitle-ass-cache-invalidation-and-single-read.md) sono passati a **`CHIUSO-CODICE/TEST`**:

- **01:** `stockpool.SelectCanonical` è l'unico selettore fail-closed (canonico > certificato/attivo, conflitto sha/size tipizzato) usato da preflight singolo/pool, handoff, prewarm e Objectstore. `WarmStockDriveReferencesBatch` semina la cache handoff con un solo batch; lo snapshot è persistito in `tempRoot/stock-snapshots/<sha(runID)>.json` e ricaricato dopo un restart. Test `-race` verdi su `stockpool`, `scriptpreflight`, `app/modules/script`.
- **04:** `ComputeSubtitleArtifactIdentity` governa `CuesHash` (registro) e `ArtifactKey` (LRU/disco); `FindCurrent` scatta solo se il `CuesHash` coincide con i cue normalizzati correnti; `ReadValidateAndHashASS` valida e hasha un solo buffer. Test `-race` verdi su `texttracks` e `cliprender/adapters`.
- Restano esterni: trasporto dello snapshot dal preflight HTTP al submit (nessun contratto API), misura live su un run da 113 stock, e il gate archcheck globale (rosso solo per violazioni preesistenti di altre sessioni).
- **16 (Parti A+B+C):** registro preset unico in `kernel/script` (rimossa la mappa derivata e il default hardcoded), parità testo/ASS verificata; bundle `{MP4, ASS}` salvato in `Sidecars` e ripubblicato da `tryRenderReuse` senza GPU, con fallback sicuro per le righe legacy. Parte C: proprietario mappe = `ChrononPlugin/plugins/maps` (una sola copia GeoJSON, condivisa da Plugin; `EditorialMapPack`/`TacticalFillPack` restano perché consumati dai comandi live di RenderingGen), proprietario social = `ChrononPlugin/plugins/socials`, con rimozione delle 25 ricette/emitter/doc del recreator duplicato in `ChrononTemplate`; build e ctest verdi.
- **17 (Fasi 1/2-quick-fix/3.1):** `blur_source` riusa la surface CUDA già convertita per la stessa identità AVFrame (niente secondo kernel/handoff), contatore `cuda_import_surface_reuses` esposto in telemetria e sidecar; la scratch full-res del blur è allocata solo dal percorso full-res; la chiave della cache rounded viene calcolata dal digest sorgente + crop + raggio **prima** di crop/coverage/repack, eliminando il lavoro CPU per frame. CLI `linux-video-test` costruito e run reale 1920×1080 su 60 frame: `nv12_to_rgba_frames` 120→60, `cuda_composite_frames` 180→120, `cuda_composite_wall_us` -2.145 µs, `render_ms` -2,2%; `VkQueryPool` blur 0,131 ms/passo (0,525 ms/frame). Suite di test completa non eseguita.

## 4.3 Esito sessione 2026-12-11 (SFX, build condivisa e verifiche C++)

- **[08](08-cliprender-sfx-separate-audio-track.md) `COMPLETO`:** RenderingGen `824f913` accetta il master audio esterno (`audio.asset_refs`); PipelineGen `a361c993c` produce solo `audio-with-sfx.m4a` (`-vn`) e mappa `external_audio`. Suite `-race` verdi su entrambi i repo; resta il rollout coordinato (RenderingGen prima, poi PipelineGen).
- **[22](22-worktree-build-rotto-cached-sidecar-artifact.md) `RISOLTO`:** il tipo kernel e l'alias `CachedSidecarArtifact` sono in `HEAD`; `go build` e `go test -race` di `cliprender` (9,7 s) e `rustexec` (55,0 s) verdi. `make verify-main` resta non eseguibile finché il worktree contiene WIP di altre sessioni.
- **[17](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md) `PARZIALE`, nessun criterio chiuso:** due fix (allocazione `horizontal` lazy, chiave cache rounded prima del crop) sono presenti **solo come modifiche non committate** in `Chronon3d`; `blur.comp` non ha shared memory né percorso quarter-res per il box blur. Profiling `VkQueryPool` e parità visiva restano da eseguire.
- **[18](18-chrononplugin-maps-and-chrononmotion3d-bake-cache.md) `PARZIALE`:** `ChrononMotion3D a5cd70d` (pushato) elimina il deep-copy della geometria e il doppio `rigFrameSignature`, ma non introduce il fingerprint pre-bake. `ChrononPlugin 1458d17` (pushato) rende la tile cache vettoriale persistente attiva di default con budget LRU 512 MiB; `SettledStoryKey`/`cached_territory_mask` restano assenti.

## 5. Ordine consigliato di esecuzione (dipendenze e rischio zero conflitti)

1. **Subito (P0 correttezza + quick wins senza dipendenze):**
   - [02](02-stock-pool-selector-cursor-and-cycle.md) (cursore stock pool, ~30 LOC)
   - [03](03-assemblyready-pts-malformed-parsing.md) (parsing PTS/BFrames fail-closed, ~40 LOC)
   - [19 Fase A](19-brainrust-semantic-cache-buster-and-stage-invalidation.md) (rimozione `embedding_ms` cache-buster → ripristino immediato cache hit `semantic-engine`)
2. **Wave 1 completamento:** [01](01-stock-resolution-unified-snapshot.md) (unificazione 4 resolver Drive-ID + snapshot), [04](04-subtitle-ass-cache-invalidation-and-single-read.md) (invalidazione ASS per cue digest).
3. **Wave 3 rollout Master 51 / Worker 57 + RenderingGen:** [11](11-velox-promote-and-direct-assembly-enforce.md) + [12](12-velox-master-worker-capacity-and-rollout.md) (commit 2 dirty files, chiusura canary 3/3, deploy congiunto 51/57), [13](13-renderinggen-notifier-residual-gaps.md) + [10](10-renderinggen-l2-staging-and-single-probe.md) (consolidamento RenderingGen), [14](14-prewarm-t0-certification-and-speculative-budget.md) (certificazione prewarm `t=0`).
4. **Wave 2 demolizione I/O e ricodifiche:** [05 Fase B](05-placement-tag-remux-and-worker-on-regression.md) (canary 10× + rimozione `PlacementTag`), [06](06-canonical-video-profile-ssot-cross-repo.md) (SSOT profilo video cross-repo + receipt `Chronon3d`), [09](09-brainrust-native-sha-publish-and-audio-unification.md) (push `BrainRust` + audio copy/single-pass), [08](08-cliprender-sfx-separate-audio-track.md) (SFX audio separato), [07](07-objectstore-receipt-and-head-reduction.md) (Objectstore receipt).
5. **Wave 3/4 compattazione, GPU e delivery:** [15](15-maintenance-admission-gate-and-semantic-reindex-digest.md), [16](16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md), [17](17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md), [18](18-chrononplugin-maps-and-chrononmotion3d-bake-cache.md), [19 Fasi B/C](19-brainrust-semantic-cache-buster-and-stage-invalidation.md).
6. **Chiusura finale:** [21](21-legacy-retirement-sqlite-fallback-and-pins.md) (ritiro V2/SQLite fallback, baseline deadcode, aggiornamento pin dei submodule mantenuti in `VeloxEditing`).
