# 18 — ChrononPlugin (mappe: stop flood-fill post-stabilizzazione & cache tile) e ChrononMotion3D (rig bake cache, no deep-copy/double-hash)

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina Canny + GaussianBlur full-res su 62–100% dei frame mappa + elimina deep-copy geometria e doppio FNV-1a per frame nei rig 3D)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #30 parte C++ + audit §9)  
**Repo & Revisioni verificate:**
- `ChrononPlugin`: `HEAD=6d9c98ecc3` (`origin/main=6d9c98ecc3`)
- `ChrononMotion3D`: `HEAD=5016f351b6` (`origin/main=5016f351b6`)  
**File esatti:**
- `ChrononPlugin/plugins/maps/src/map_plate_render_pipeline.cpp` (righe 311–316, 439–456)
- `ChrononPlugin/plugins/maps/src/map_plate_render_frames.cpp` (righe 58–104)
- `ChrononPlugin/plugins/maps/src/map_story_effects_territory.cpp` (righe 18–86, 228–251, 310–347)
- `ChrononPlugin/plugins/maps/src/map_story_effects_tactical.cpp` (righe 19–187)
- `ChrononPlugin/plugins/maps/src/map_plate_render_payload.cpp` (righe 144–171)
- `ChrononPlugin/plugins/maps/src/map_plate_render_encoder.cpp` (righe 35–91)
- `ChrononMotion3D/include/chrononmotion/motion/RigBaking.hpp` (righe 79–99)
- `ChrononMotion3D/src/chrononmotion/motion/RigProgram.cpp` (righe 50–99, 232–234, 292–320)
- `ChrononMotion3D/tools/rigged_glb_to_renderplan.cpp` (righe 716–836, 1144–1148, 1230)  
**Stato:** `PARZIALE` — Parte B (`ChrononMotion3D`) **CHIUSA-CODICE/TEST** con `7b0901c` (fingerprint pre-bake + cache); Parte A (`ChrononPlugin`) resta aperta: `SettledStoryKey`/`cached_territory_mask` assenti, tile cache già default-on (`1458d17`).

---

## 1. Sintomo & spreco misurato

### Parte A — `ChrononPlugin` mappe dinamiche (62–100% dei frame ripetono lavoro già stabilizzato!)
Le cache di geometria GeoJSON (`0a44eeb`), Esri, area-glow (`f45827f`) e `cached_plate` per camera ferma (`6d9c98e`) **esistono già** — non riscriverle.  
Tuttavia:
1. In `map_plate_render_frames.cpp:58-60`, `story_progress = clamp((linear_progress - 0.08) / 0.30, 0.0, 1.0)` raggiunge **`1.0` al 38% della clip** e resta `1.0` per il restante **62% dei frame** (e `1.0` per il **100% dei frame** nelle preview `map_place`!).
2. Nonostante `zoom == cached_plate_zoom` E `story_progress == 1.0` (tutti gli elementi immobili!), **5 effetti territorio ricalcolano tutto da capo a ogni singolo frame**:
   - `draw_territory_flood_fill()` (`map_story_effects_territory.cpp:228-251`): riproietta tutti gli anelli GeoJSON + `cv::fillPoly` + `cv::addWeighted` + **`cv::Canny` full-res** + **`cv::GaussianBlur` full-res (`sigma=6.0`)** + tag location!
   - `draw_territory_wipe()` (`lines 18-86`): **due `cv::GaussianBlur` full-res** (`11*scale` e `4*scale`) a ogni frame!
   - `draw_territory_extrusion()` (`lines 310-347`): `warpAffine` + `Canny` + `GaussianBlur` full-res a ogni frame!
   - `draw_named_place_fill()` (`map_plate_render_payload.cpp:144-171`): `fillPoly` + `Canny` a ogni frame!
   - `draw_tactical_territory()` (`map_story_effects_tactical.cpp:19-187`): griglia + `territory_mask` + `moments` + `findContours` + 2× blur + label a ogni frame!
3. La cache persistente su disco dei vector tile (`CHRONON_MAP_TILE_CACHE_DIR`, `map_plate_render_pipeline.cpp:311-316`) è solo **opt-in** (spenta di default!) e `cached_plate` vive solo per la durata di una singola chiamata `render_map_plate()` (nessun riuso cross-job di una plate statica identica quando cambia solo durata o `job_id`).

### Parte B — `ChrononMotion3D` rig baking (deep-copy geometria + doppio hash per frame + zero cache di bake)
I commit `66a961f` e `d992ce2` hanno già ottimizzato `MotionScene_evaluation.cpp` — non toccarlo.  
In `RigProgramEvaluator` (`RigProgram.cpp`), invece, sono rimasti **3 sprechi concreti**:
1. **Deep-copy integrale della geometria a OGNI frame (`RigProgram.cpp:232-234`)**: `auto layers = program_.poses; auto ik = program_.ik; auto geometry = program_.geometry;` copia **tutti i vertici, normali, morph target, skin weights e inverse bind matrices** ad ogni singolo frame solo per scrivere pesi scalari transitori!
2. **Doppio hash FNV-1a sull'intera mesh a OGNI frame (`RigProgram.cpp:292` e `310`)**: `evaluate()` chiama `(void)rigFrameSignature(output)` come finiteness check, poi `bake()` chiama subito `rigFrameSignature(result.frames.back())` una seconda volta sugli stessi identici vertici!
3. **Zero cache di riuso del bake**: `BakedRigProgram::signature` (`RigBaking.hpp:79-83`) è calcolata solo *dopo* aver valutato tutti i frame (output digest), quindi non esiste un **input fingerprint** pre-bake per saltare il bake quando la stessa composizione (stesso rig + animazione + `[firstFrame, lastFrame, fps]`) viene ri-eseguita.

---

## 2. Evidenza verificata nel codice

- **`ChrononPlugin`:**
  - `map_plate_render_frames.cpp:58-60, 70-73, 103-104`
  - `map_story_effects_territory.cpp:18-86, 228-251, 310-347`
  - `map_story_effects_tactical.cpp:19-187`
  - `map_plate_render_payload.cpp:144-171`
  - `map_plate_render_pipeline.cpp:311-316, 439-456`
- **`ChrononMotion3D`:**
  - `src/chrononmotion/motion/RigProgram.cpp:232-234` (deep copy `program_.geometry`)
  - `src/chrononmotion/motion/RigProgram.cpp:292` + `310` (doppio `rigFrameSignature`)
  - `tools/rigged_glb_to_renderplan.cpp:1144-1148` (nessun lookup di cache pre-bake)

---

## 3. Causa radice

1. In `ChrononPlugin`, la memoizzazione introdotta da `6d9c98e` ha coperto solo il layer basemap (`cached_plate`), lasciando fuori i layer di overlay/reveal territorio anche dopo che camera e `story_progress` si sono stabilizzati.
2. In `ChrononMotion3D`, `RigProgramEvaluator` non aveva ancora ricevuto la separazione scratch-buffer applicata a `MotionScene`, né un input digest pre-bake distinto dal post-bake verification digest `BakedRigProgram::signature`.

---

## 4. Procedura completa di risoluzione passo per passo

### Parte A — `ChrononPlugin` mappe dinamiche

#### Passo A1 — Memoizzare lo stato stabilizzato di flood-fill / wipe / extrusion / tactical / named-place
In `ChrononPlugin/plugins/maps/src/map_plate_render_frames.cpp` (e struct stato render di `map_plate_render_pipeline.cpp`):
1. Introdurre una chiave di stato deterministico del composito pre-finish:
   ```cpp
   struct SettledStoryKey {
       double zoom_quantized;       // es. round(zoom * 1e5)
       double center_lat_quantized;
       double center_lon_quantized;
       double story_progress_q;     // == 100000 quando story_progress >= 1.0
       bool has_dynamic_time_fx;    // false per flood_fill/wipe/extrusion/named_place quando settled; true se c'è scanline/particella/pulse animata per frame_index!
   };
   ```
2. Quando `has_dynamic_time_fx == false` e `key == cached_settled_key` (es. camera ferma e `story_progress == 1.0`):
   - **saltare completamente** `territory_mask`, `fillPoly`, `Canny`, `GaussianBlur`, `warpAffine`, `draw_location_tag`;
   - riusare `cached_settled_frame` (e se anche il documentary finish ha grain statico o deterministico per frame, applicare solo il grain/finish leggero sul clone!).
3. Per `draw_tactical_territory` (che può avere elementi animati leggeri come radar/pulse anche dopo `story_progress == 1.0`):
   - separare il **layer statico del territorio + griglia + halo blur + label** (cachato una sola volta appena la camera si ferma!) dal solo layer animato temporale (`pulse`/`scan`) disegnato sopra.
4. Aggiungere anche una cache per-render della **maschera territorio rasterizzata** `cached_territory_mask` indicizzata da `(territory_id, zoom_q, center_q)` così anche durante i frame di reveal `0 < story_progress < 1` a camera ferma, `territory_mask()` (proiezione GeoJSON + `fillPoly`) e `Canny` vengano calcolati **1 volta sola** invece che su ogni frame di transizione!

#### Passo A2 — Cache persistente su disco di default per vector tile e plate statiche (content-keyed, MAI per `job_id`)
1. In `map_plate_render_pipeline.cpp:311-316`: dare a `CHRONON_MAP_TILE_CACHE_DIR` un default sicuro sotto `~/.cache/chrononplugin/maps/vector-tiles` (esattamente come `EsriSatellitePyramid` fa già a `esri_satellite.cpp:74-223`), disabilitabile con `CHRONON_MAP_TILE_CACHE_DIR=off`, con cap di dimensione/LRU (es. 512 MB).
2. Aggiungere una cache opzionale delle **plate statiche renderizzate** indicizzata **esclusivamente** da hash di `(basemap_style, territory_geojson_hash, center, zoom, width, height, renderer_version)` — **escludendo esplicitamente `job_id`, `plate_id` e `duration_ms`** — così cambiare durata dell'animazione o rilanciare un job sullo stesso territorio riusa geometria e plate in millisecondi!

#### Passo A3 — Allineamento encoder ([ticket 06](06-canonical-video-profile-ssot-cross-repo.md))
Assicurarsi che `map_plate_render_encoder.cpp:35-91` includa `-video_track_timescale 90000` sul percorso canonico `libx264`.

---

### Parte B — `ChrononMotion3D` rig baking

#### Passo B1 — Eliminare il doppio hash FNV-1a (`RigProgram.cpp:292, 310`)
1. In `RigProgramEvaluator`: aggiungere metodo interno `evaluateWithSignature(int frame, std::uint64_t* outSignature)` (oppure restituire `std::pair<RigProgramFrame, std::uint64_t>`).
2. Durante `evaluate(frame)`, calcolare `sig = rigFrameSignature(output)` **una sola volta** (mantenendo il check di finitezza su tutti i float!) e restituirla al chiamante `bake()`, che la piega direttamente dentro `signature` senza richiamare `rigFrameSignature` una seconda volta!

#### Passo B2 — Eliminare il deep-copy di `program_.geometry` a ogni frame (`RigProgram.cpp:232-234`)
1. Separare i **dati immutabili** della geometria (`positions`, `normals`, `morphTargets`, `skinWeights`, `inverseBindMatrices`) dai soli **pesi/stato mutabili per frame** (piccoli vettori `morphWeights`, `deformerWeights`, `poseOverrides` allocati come **scratch buffer riusabili** sul membro dell'evaluator, stesso pattern del commit `d992ce2`!).
2. Passare `const GeometryBinding&` per riferimento read-only al valutatore, scrivendo i soli buffer di output del frame (`output.geometry`) — **zero deep-copy di `program_.geometry` per frame**.

#### Passo B3 — Input fingerprint pre-bake e cache di riuso del bake
1. Definire in `include/chrononmotion/motion/RigBaking.hpp` una funzione deterministica `rigProgramInputFingerprint(const RigProgram& program, int firstFrame, int lastFrame, double fps) -> std::string` (SHA-256 / FNV-1a 128-bit su topologia rig, IDs, tracce/keyframe, driver, morph, geometria sorgente, `firstFrame`, `lastFrame`, `fps`, `kRigBakeAlgorithmVersion`).
2. Introdurre un `RigBakeCache` bounded (in-process LRU + opzionale directory su disco per `rigged_glb_to_renderplan.cpp`) indicizzato da `rigProgramInputFingerprint(...)`:
   - su **HIT**, restituire direttamente il `BakedRigProgram` verificando che `cached.signature == expected_signature` (la firma deterministica di bake resta il sigillo di integrità!);
   - su **MISS**, eseguire `bake()`, salvare `(inputFingerprint -> BakedRigProgram + signature)` e restituire.

### Passo C — Cosa NON fare
- **NON** reintrodurre alcun renderer mappe Python (il vecchio renderer di `ChrononTemplate` è ritirato).
- **NON** riscrivere `ChrononMotion3D` né rimuovere la verifica di finitezza e la `BakedRigProgram::signature`.
- **NON** includere `job_id` o timestamp nella chiave di cache delle plate mappe o dei rig bake.

---

## 5. Piano di test e comandi di verifica esatti

### ChrononPlugin
Aggiungere test in `ChrononPlugin/plugins/maps/tests/`:
- `map_settled_story_cache_test`: render di 120 frame `territory_flood_fill` e `territory_wipe` con `CHRONON_MAP_PROFILE=1` → verifica: (a) output **byte-identico** (o diff 0 pixel) rispetto al path non cachato; (b) sui 74 frame post-stabilizzazione (`story_progress == 1.0`) il contatore `canny_calls` e `blur_calls` è **0** (eseguito 1 volta al frame di stabilizzazione, non 75 volte!).
- `map_tile_cache_default_test`: due render con `plate_id` diversi e durata diversa sullo stesso territorio colpiscono la cache tile/plate senza rileggere/ricostruire.

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/ChrononPlugin
cmake -S . -B build-native-maps -DCMAKE_BUILD_TYPE=Release && cmake --build build-native-maps -j8
CHRONON_MAP_PROFILE=1 ctest --test-dir build-native-maps --output-on-failure
```

### ChrononMotion3D
Aggiungere test in `ChrononMotion3D/tests/`:
- `rig_program_no_double_hash_and_scratch_reuse_test`: verifica identità **bit-per-bit** di `BakedRigProgram::signature` e di ogni `RigProgramFrame` prima/dopo la rimozione del deep-copy e del doppio hash.
- `rig_bake_cache_hit_and_invalidation_test`: due composizioni con stesso rig+animazione+range → 2ª invocazione = cache hit (0 frame valutati) con stessa `signature`; variazione di 1 keyframe o di `lastFrame` → cache miss e nuovo bake.

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/ChrononMotion3D
cmake --preset release-fast && cmake --build --preset release-fast
ctest --preset release-fast --output-on-failure -R "motion_rig"
```

---

## 6. Criteri di accettazione

- [ ] `ChrononPlugin`: sui frame stabilizzati (`story_progress == 1.0`, camera ferma), `flood_fill`/`wipe`/`extrusion`/`named_place`/`tactical` statico eseguono `territory_mask`+`Canny`+`GaussianBlur` **1 volta**, non su tutti i frame; output pixel-identico al riferimento.
- [ ] `ChrononPlugin`: cache tile/plate persistente attiva con budget LRU e chiave indipendente da `job_id`/`duration` (tile vettoriale: fatto in `1458d17`, default-on 512 MiB LRU; la plate intera resta per-render, manca il riuso cross-job).
- [x] `ChrononMotion3D`: `RigProgramEvaluator::bake()` chiama `rigFrameSignature()` **1 volta** per frame, non copia `program_.geometry` per frame, e riusa il bake tramite `rigProgramInputFingerprint` con `BakedRigProgram::signature` identica bit-per-bit (deep-copy e doppio hash: `a5cd70d`; fingerprint e cache: `7b0901c`, coperti da `motion_rig_program`).
- [ ] Tutti i test `ChrononPlugin` e `ChrononMotion3D` verdi + misura `CHRONON_MAP_PROFILE=1` prima/dopo allegata.

---

## 7. Rischi e rollback

- **Rischio (`ChrononPlugin`):** cachare erroneamente un effetto mappa che ha elementi animati continui anche a `story_progress == 1.0` (es. particelle, laser scan, pulse) congelerebbe l'animazione.  
  **Mitigazione:** `has_dynamic_time_fx` esplicitamente `true` per tutti i treatment con animazione dipendente da `frame_index`; cachare solo la base statica per quelli e il composito intero solo per i treatment puramente statici post-reveal, con test pixel-diff su ogni treatment del catalogo.
- **Rischio (`ChrononMotion3D`):** un campo del `RigProgram` dimenticato in `rigProgramInputFingerprint` causerebbe un falso cache hit.  
  **Mitigazione:** serializzare la struct completa (o derivare l'hash dallo stesso visitor di validazione di `RigProgram`) e aggiungere un mutation-test che muta ogni singolo campo di `RigProgram` verificando che il fingerprint cambi sempre.
- **Rollback:** env flag kill-switch `CHRONON_MAP_SETTLED_CACHE=0` e `CHRONON_RIG_BAKE_CACHE=0` + revert indipendenti per repo.

---

## 8. Stato al 2026-12-11 (verifica dei due repository)

### ChrononPlugin

`HEAD=1458d17` (`perf(maps): enable bounded persistent tile cache`, pushato su `origin/main`).

- Il commit rende la cache vettoriale persistente **attiva di default**: `map_plate_render_pipeline.cpp:306-330` usa `DiskCacheOptions` con `max_bytes = 512 MiB` (eviction LRU per mtime, `map_plate_raster.hpp:50-51`), directory da `CHRONON_MAP_TILE_CACHE_DIR`, altrimenti `XDG_CACHE_HOME/chrononplugin/maps/vector-tiles` o `~/.cache/...`; `CHRONON_MAP_TILE_CACHE_DIR=off` disattiva.
- Una ricerca su `plugins/maps/src/` non trova né `SettledStoryKey` né `cached_territory_mask`: la memoizzazione dei treatment stabilizzati (`flood_fill`, `wipe`, `extrusion`, `named_place`, `tactical`) non è stata implementata.
- Resta una modifica non committata di 6 righe in `plugins/maps/src/map_plate_render_encoder.cpp` e la directory `.r15-build/`; non riguardano questo ticket e vanno lasciate alla sessione che le sta scrivendo.

### ChrononMotion3D

`HEAD=a5cd70d` (`perf(rig): avoid geometry copies and duplicate bake hashes`, pushato su `origin/main`); working tree pulito.

- Il deep-copy integrale di `program_.geometry` non c'è più: `RigProgram.cpp:240-243` legge i binding per riferimento e `RigDeformers.cpp` applica i pesi senza duplicare la geometria.
- `rigFrameSignature()` compare **una sola volta** in `RigProgram.cpp` (riga 312, dentro `bake()`); `evaluate()` non lo usa più come finiteness check.
- Manca ancora il punto 3: non esiste `rigProgramInputFingerprint` e `BakedRigProgram::signature` resta solo un digest di output, quindi un secondo bake della stessa composizione viene rieseguito.

Il ticket resta `PARZIALE`: la Parte B è stata completata nella sessione successiva (§8.1); restano la memoizzazione mappe e i test pixel-identici della Parte A.

---

## 8.1 Esito Parte B (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST` per `ChrononMotion3D`; il ticket resta `PARZIALE` per la Parte A mappe.

Implementato in `7b0901c`:

- `rigProgramInputFingerprint(program, firstFrame, lastFrame, fps)`: FNV-1a su grafo (nodi, bind/rest, dipendenze, constraints), driver, animazione, spazi, pose, IK, geometria (sorgenti, normali, morph, morphTracks, skin, inverse bind, indici, deformatori), pesi, campioni secondary, range e fps. Gli operatori IK/geometria/animazione sono ordinati per ID, come fa il costruttore, quindi l'ordine di input non cambia il fingerprint.
- `RigProgramEvaluator::bakeShared()`: cache a una entrata per evaluator, protetta da mutex; su hit restituisce lo stesso oggetto senza valutare alcun frame. `bake()` usa la stessa cache; `bakeInputFingerprint()`, `bakeCacheStats()` e `clearBakeCache()` espongono lo stato.
- `BakedRigProgram::inputFingerprint` e `bake_input_fingerprint` nel manifest del CLI `chrononmotion_character_plan`.
- `bakeUncached()` conserva la valutazione pura; la validazione di range e budget resta in `bakeShared()`.

Prove eseguite:

- Build `release-fast` (Werror) dei target `chrononmotion_rig_program`, `chrononmotion_rig_pipeline`, `chrononmotion_rig_canaries`, `chrononmotion_rig_performance`, `chrononmotion_face_rig` → exit 0.
- `ctest -R "chrononmotion_rig_program|chrononmotion_rig_pipeline|chrononmotion_rig_canaries|chrononmotion_rig_performance|chrononmotion_face_rig"` → **5/5 PASS**.
- `chrononmotion_rig_program` → **1759 checks, 0 failures**. Nuovi test: hit/miss, stesso puntatore restituito, range/fps diversi, mutazione di ogni categoria di input, canonicalizzazione per ID.
- Build `chrononmotion_character_plan` con `CHRONON3D_INCLUDE_DIR` (Werror) → exit 0; `tests/check_character_plan_cli.cmake` → exit 0.
- Due run CLI sullo stesso rig producono la stessa `bake_signature` (`1737689337923211312`) e lo stesso `bake_input_fingerprint` (`8689035179878922841`).

Limite: la cache è per evaluator e a una entrata, non un archivio cross-process; un nuovo processo ricalcola il primo bake. La Parte A (`SettledStoryKey`, `cached_territory_mask`, pixel-diff mappe) resta aperta.

## 9. Sequenza residua per la chiusura

### ChrononPlugin

1. Aggiungere `SettledStoryKey` dai soli input visivi stabili: digest geometry/feature, viewport, zoom, tema/palette, treatment e versione algoritmo. Escludere `job_id`, `duration` e progress quando il risultato è davvero fermo; includere `frame_index` o disattivare il cache hit per effetti dinamici.
2. Memoizzare separatamente la maschera base (`territory_mask`, Canny/blur) per i cinque treatment elencati al §1. Non cachare automaticamente l'intero composito se contiene pulse, particelle o animazioni.
3. Usare tile cache persistente esistente come livello raster/vector; aggiungere LRU/budget e invalidazione per versione dati/stile. Testare restart, eviction, cache disabilitata e due job con durata/job ID differenti.
4. Per ciascun treatment, fissare fixture e confrontare output prima/dopo pixel-per-pixel; il test deve contare che la preparazione costosa venga invocata una sola volta dopo la stabilizzazione e si invalida se cambia un input della chiave.

### ChrononMotion3D

1. Costruire `rigProgramInputFingerprint` prima del bake serializzando in ordine canonico ogni campo che influenza il risultato (`RigProgram`, animazione, rig/mesh, intervallo frame, fps e versione baker). Evitare hash delle geometrie di output per decidere se avviare il bake.
2. Conservare `BakedRigProgram::signature` come digest dell'output e aggiungere un campo/key separato per fingerprint d'input. Una hit restituisce bake immutato; una miss esegue bake e poi memorizza fingerprint+risultato.
3. Aggiungere mutation test: mutare ogni campo dell'input deve invalidare; input identico deve riusare; cambiare solo un campo irrilevante deve essere escluso solo se dimostrato dal contratto. Verificare identità bit-per-bit dei frame generati.
4. Eseguire i test `motion_rig`, l'intera suite dei due repo e misurare `CHRONON_MAP_PROFILE=1` sullo stesso workload, riportando p50/p95, conteggio pass costosi e hit ratio.

**Chiusura:** commit e push separati nei due repository, test di parità e profilo allegati. La tile cache e l'eliminazione del deep-copy/doppio hash già pushate non chiudono il ticket da sole.
