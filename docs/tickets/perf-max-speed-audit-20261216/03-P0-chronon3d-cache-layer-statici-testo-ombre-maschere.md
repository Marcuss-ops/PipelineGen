# 03 — [P0] Chronon3d per-frame (dopo switch a Release): cache GPU layer statici, `TextRunNode` Vector, `DropShadow` e SDF `mask_rounded_rect`

**Data:** 2026-12-16
**Stato:** APERTO/BLOCCATO (2026-12-16): Passo 0 (profilo per-pass su binario Release) non eseguito; Passo 2 (cache `gpu_text_prepared_cache` per stroke `Vector` con chiave di stile) tentato e poi ritirato perché la build C++ non è ricostruibile: `Chronon3d/vcpkg_installed` è stato rimosso da una pulizia disco esterna e manca `Clipper2Config.cmake`. Nessuna modifica codice Chronon3d lasciata nel repo. Passi 1 (cache GPU statici 128 MB), 3 (shader SDF maschera), 4 (DropShadow half-res), 5 (fusione pointwise) non implementati. **Aggiornamento 19:20Z:** continua BLOCCATO; serve reinstallare `Chronon3d/vcpkg_installed` (`Clipper2Config.cmake`) prima di ricostruire. Il binario Release è attivo dal 18:44Z ma nessun render è stato misurato dopo.
**Priorità:** P0 — seconda leva più grande sul tempo puro di render GPU dopo il passaggio Debug → Release
**Area:** `Chronon3d` (`src/render_graph/executor/node_executor.hpp`, `src/render_graph/nodes/text_run/text_run_draw.cpp`, `src/render_graph/nodes/effect_stack_node_native_detail.cpp`, `src/render_graph/nodes/mask_node.cpp`, `src/backends/vulkan/vulkan_backend_operations_color_private.cpp`, `src/render_graph/nodes/effect_stack_node.cpp`)
**Verdetto rispetto a `perf-waste-20261216/01`:** **CODICE 100% VERIFICATO VERO** su tutti e 5 i colli di bottiglia elencati nel ticket 01; **corretta la sequenza** (prima compilare in `Release` nel Ticket 01 di questa wave, poi misurare e applicare queste ottimizzazioni solo ai pass che restano >5% del frame time).

---

## 1. Evidenza verificata direttamente nel codice di `Chronon3d`

1. **Superfici GPU escluse dalla cache persistente (`Chronon3d/src/render_graph/executor/node_executor.hpp:55-62`):**
   ```cpp
   return !framebuffer.is_arena_allocated() &&
          !std::holds_alternative<ReturnToScratch>(deleter.policy) &&
          !std::holds_alternative<RendererOwned>(deleter.policy) &&
          framebuffer.surface_handle() == runtime::kInvalidRenderSurfaceHandle;
   ```
   Ogni output GPU nativo ha `surface_handle() != kInvalidRenderSurfaceHandle`, quindi `NodeCache` scarta **il 100% dei sotto-alberi GPU statici** e li ricalcola ogni frame (anche per testi/card immutabili per 30–120 frame).
2. **`TextStrokeMode::Vector` salta `gpu_text_prepared_cache` (`Chronon3d/src/render_graph/nodes/text_run/text_run_draw.cpp:124-145`):**
   Quando `stroke_enabled && stroke_mode == TextStrokeMode::Vector`, viene forzato `prepare_vector_stroke_text_run(...)` a ogni singolo frame, incrementando `text_cache_misses` e `gpu_text_prepared_batch_build_count` su ogni frame.
3. **`DropShadow` = 9 superfici full-res + 13 pass GPU per frame (`Chronon3d/src/render_graph/nodes/effect_stack_node_native_detail.cpp:605-735`):**
   Alloca `std::array<RenderSurfaceHandle, 9> scratch` (`solid, mask, contact_shift, contact_h, contact_v, ambient_shift, ambient_h, ambient_v, output`) + eventuale `expanded` (10 superfici!), poi esegue `fill_rect`, `matte`, 2× `initialize_transparent`, 2× `transform`, 4× `blur`, 2× `composite`, `copy` = **13 pass GPU per ogni frame** anche se card/testo non si muovono.
4. **`MaskNode` `rounded-rect` rifatto ogni frame su CPU+GPU (`Chronon3d/src/render_graph/nodes/mask_node.cpp:102-152` + `Chronon3d/src/backends/vulkan/vulkan_backend_operations_color_private.cpp:832-887`):**
   Ogni frame: alloca `coverage`, chiama `initialize_transparent_surface(coverage)`, calcola su CPU `rounded_box_outline(...)` (cos/sin) + `fill_polygon(...)`, esegue `matte(destination, source, coverage, ...)` e rilascia `coverage`.
   Nei log live di `chronon3d` questo contribuisce direttamente alle **23 superfici create e rilasciate per ogni singolo frame** (`+575` ogni 25 frame!).
5. **Post-process pointwise non fuso (`Chronon3d/src/render_graph/nodes/effect_stack_node.cpp:284-453`):**
   Ogni effetto della catena alloca una superficie temporanea, lancia un pass e rilascia la precedente; `pixel_program_pointwise.comp` esiste ma non ha chiamanti.

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Passo 0 — Profilatura per-pass sul binario `Release` (OBBLIGATORIO dopo Ticket 01)
1. Eseguire sullo stesso `plan.json` Malanga (15 overlay + 6 `text_run`) compilato con `linux-video-release`:
   ```bash
   CHRONON3D_DIAG_IMPORT=1 \
     Chronon3d/build/chronon/linux-video-release/bin/chronon3d_cli render /tmp/bench-plan.json \
     -o /tmp/bench-release-profile.mp4 --benchmark-all --report
   ```
2. Estrarre dal sidecar `job.gpu.pass_breakdown_ms` (per `GpuPassKind`), `text_prepare_per_frame_wall_us`, `surfaces_created` per frame e `summary.mean_frame_ms`.
3. **Regola di ingresso:** implementare solo gli step 1–4 sotto per i tipi di nodo che superano **>5% del frame time** sul binario `Release`.

### Passo 1 — Cache GPU job-persistent bounded (128 MB LRU) per sotto-alberi statici
1. Introdurre `GpuStaticLayerCache` con vita legata al singolo job (svuotata a fine job in `daemon_service.cpp` e su cambio `plan_sha256`):
   - Budget rigido: **`128 MB`** (`CHRONON3D_STATIC_LAYER_CACHE_MB=128`), eviction LRU, release esplicito di sia `backend->release_surface` sia `surface_registry->release`.
   - Kill-switch: `CHRONON3D_STATIC_LAYER_CACHE=0` (default `1` solo dopo verifica PSNR/SSIM).
   - Chiave canonica `StaticLayerKey`:
     `hash(node_kind, width, height, origin_x, origin_y, resolved_geometry, style_params_hash, input_content_digest)` — **mai** su nodi con dipendenza temporale attiva nel range di frame (es. video decoding o parametri animati per-frame).
2. In `node_executor.hpp:55-62` (`node_output_is_persistently_cacheable`):
   - Separare la cache CPU dalla `GpuStaticLayerCache`: ammettere superfici GPU **immutabili** con `Deleter` di tipo `CachedGpuSurface` (mai `ReturnToScratch` / arena rotanti) controllate da un refcount esplicito.
   - Garantire la correttezza della sincronizzazione Vulkan: una superficie inserita in cache dopo la barrier di scrittura viene esposta solo in lettura (`SHADER_READ_ONLY_OPTIMAL`) ai frame successivi; nessun frame può mutare in-place una superficie cachata.

### Passo 2 — Abilitare `gpu_text_prepared_cache` per `TextStrokeMode::Vector`
1. In `Chronon3d/src/render_graph/nodes/text_run/text_run_draw.cpp:124-145`:
   - Estendere la chiave di `gpu_text_prepared_cache` da `(*shape.layout, quality_key)` a includere:
     `stroke_enabled`, `stroke_mode`, `stroke_width`, `stroke_color`, `fill_color` (hash completo dello stile `TextPaint`).
   - Cercare in `gpu_text_prepared_cache` anche quando `vector_coverage == true`; su miss chiamare `prepare_vector_stroke_text_run` e inserire in cache.
   - Risultato: per un sottotitolo in hold per 60 frame, **1** preparazione invece di **60** (`text_prepare_per_frame_wall_us` quasi a 0).
2. In combinazione col Passo 1: se il `TextRunNode` (o il suo `DropShadow` figlio) è completamente statico sull'intervallo `[f0, f1]`, la superficie compositata testo+ombra entra in `GpuStaticLayerCache` → 1 solo `composite` per frame invece di rasterizzazione testo + 13 pass `DropShadow`!

### Passo 3 — Sostituire `mask_rounded_rect` (CPU outline + alloc + fill + matte) con 1 shader compute SDF analitico
1. Creare shader GLSL `rounded_rect_mask_sdf.comp`:
   - Input: `source` (RGBA premultiplied), push constants `(center_x, center_y, half_width, half_height, radius, feather, inverted)`.
   - Calcola analiticamente la signed distance di un rounded-box per pixel (`length(max(abs(p - center) - (half_size - radius), 0.0)) - radius`), applica smoothstep sul `feather` e moltiplica RGBA in uscita direttamente su `destination`.
   - **Zero** superficie `coverage` allocata, **zero** `initialize_transparent_surface`, **zero** `rounded_box_outline` CPU, **zero** `fill_polygon`, **zero** pass `matte` separato: da **3 pass + 1 allocazione + loop CPU** a **1 singolo compute dispatch**.
2. In `Chronon3d/src/render_graph/nodes/mask_node.cpp:123-147` e `vulkan_backend_operations_color_private.cpp:832-887`:
   - Instradare `mask_rounded_rect_surface` allo shader SDF (senza allocare `coverage`!).
   - Kill-switch `CHRONON3D_SDF_ROUNDED_MASK=0` per tornare al vecchio path.
   - Test di parità pixel: differenza massima alfa ≤ 1/255 rispetto al path `fill_polygon` su 10 configurazioni `(radius, feather, inverted)`.

### Passo 4 — Ridurre i pass di `DropShadow` anche sui layer dinamici (half-res + riuso scratch)
1. In `effect_stack_node_native_detail.cpp:605-735`:
   - Per card/testi statici: già coperto dal Passo 1 (1 esecuzione per finestra invece di 13 pass/frame).
   - Per layer animati: eseguire il blur dei due lobi (`contact` e `ambient`) su superfici **half-res** (o quarter-res per `ambient_radius > 16`) e riutilizzare i 2 buffer ping-pong invece di allocare **9 superfici distinte full-res** (`contact_shift`, `contact_h`, `contact_v`, `ambient_shift`, `ambient_h`, `ambient_v`, `solid`, `mask`, `output`)! Scende da **9 allocazioni full-res** a **3 scratch** + `output`.

### Passo 5 — Fusione effetti pointwise (solo se Passo 0 mostra >5%)
1. Se dal Passo 0 `ColorAdjust` / `Noise` / `Scanlines` / `Tint` superano il 5%:
   - Estendere `pixel_program_pointwise.comp` con gli op mancanti e rilevare in `effect_stack_node.cpp:284-453` le sotto-sequenze contigue di effetti pointwise per eseguirle in un singolo dispatch (1 superficie invece di N).
   - Kill-switch `CHRONON3D_FUSE_POINTWISE=0`.

---

## 3. Criteri di accettazione e verifica

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d
cmake --preset linux-video-test && cmake --build --preset linux-video-test
ctest --test-dir build/chronon/linux-video-test --output-on-failure \
  -R "text_run|shadow|mask|effect_stack|timing_sidecar|pixel_program_pointwise|blur_half_res"
```

- [ ] Passo 0 misurato su binario `linux-video-release` e numeri per-pass allegati.
- [ ] `surfaces_created` per frame nei log `[vulkan-lifecycle]` ridotto da **23/frame** a **<10/frame**.
- [ ] `mean_frame_ms` sullo stesso piano `Release` ridotto di un ulteriore **≥ 30%**.
- [ ] Parità visiva verificata (PSNR ≥ 45 dB, nessun tearing/artefatto su testo/ombre/maschere).
- [ ] VRAM di picco sotto `CHRONON_VRAM_HARD_LIMIT_MB=12288`, zero OOM, kill-switch provati.

---

## 4. Rischi e rollback

- **VRAM:** tetto LRU 128 MB + rilascio deterministico a fine job.
- **Chiave cache incompleta:** hash di tutti i parametri di stile/geometria/input + test di determinismo con 2 testi diversi e 2 stili diversi nello stesso job.
- **Rollback:** `CHRONON3D_STATIC_LAYER_CACHE=0`, `CHRONON3D_SDF_ROUNDED_MASK=0`, `CHRONON3D_FUSE_POINTWISE=0`.
