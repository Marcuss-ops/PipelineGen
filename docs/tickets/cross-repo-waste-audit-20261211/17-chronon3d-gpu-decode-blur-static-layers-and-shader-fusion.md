# 17 — Chronon3d: eliminare lavoro GPU duplicato per frame (`blur_source`, blur, layer statici, shader fusion)

**Data:** 2026-12-11  
**Priorità:** **P1** (su 35 minuti @ 24 fps = **50.400 frame**, ogni pass o copia inutile per frame pesa decine di secondi)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #27, #28, #29 + audit §8.1–§8.4)  
**Repo & Revisione verificata:** `Chronon3d` `HEAD=ffcf09455` (`origin/main=41b605b007`, 1 commit avanti; 3 file dirty fuori dal riuso surface)  
**File esatti:**
- `src/media/video/native_video_frame_decoder_decode.cpp` (righe 138–171) & `native_video_frame_decoder_decode_at.cpp` (righe 192–202)
- `src/backends/vulkan/vulkan_cuda_frame_importer.cpp` (righe 52–257)
- `src/render_graph/nodes/blur_half_res.hpp` (righe 33–55) & `effect_stack_node_native_filter.cpp` (righe 234–487)
- `src/backends/vulkan/shaders/blur.comp` (righe 1–143)
- `src/render_graph/executor/node_executor.hpp` (righe 55–62) & `nodes/source_node_execute.cpp` (righe 737–743)
- `src/render_graph/nodes/source_node_native_image.cpp` (righe 187–335)
- `src/render_graph/nodes/mask_node.cpp` (righe 102–152) & `src/backends/vulkan/vulkan_backend_operations_color_private.cpp` (righe 781–887)
- `src/render_graph/nodes/effect_stack_node_native_detail.cpp` (righe 605–735) & `shadow_node.cpp` (righe 18–204)
- `src/render_graph/nodes/text_run/text_run_draw.cpp` (righe 83–233)
- `src/render_graph/nodes/effect_stack_node.cpp` (righe 284–453) & `effect_stack_node_native_color.cpp` (righe 497–620)
- `src/backends/vulkan/shaders/pixel_program_pointwise.comp` (righe 1–137) & `pixel_program_pointwise_encoder.hpp`  
**Stato:** voce #27 `CHIUSO-CODICE`, voce #28 `CHIUSO-DECISIONE` (WONTFIX documentato, §10), voce #29 `PARZIALE`. Fase 1 (riuso surface CUDA) è committata in `ffcf09455` (10 file) e il test sidecar `A5 sidecar: the job section key set is frozen` passa (23/23 asserzioni). La misura 1080p citata (120→60 conversioni, 60 riusi, `render_ms` -2,2%) era stata rilevata sul working tree pre-commit: vanno rifatti run di misura e parità visiva sul commit. Fase 2 quick-fix (allocazione `horizontal` lazy) e Fase 3.1 (chiave rounded prima del lavoro CPU) restano **non committate** (3 file dirty); shared memory box blur, quarter-res/Kawase, cache layer statiche, fusione pointwise e misura su un `clip.render` di produzione restano aperti.

---

## 1. Sintomo & spreco misurato (tutto confermato nel codice)

Su un video di 35 minuti @ 24 fps (**50.400 frame**), la verifica diretta di `Chronon3d` `41b605b007` ha individuato **6 sprechi per-frame reali** (e confermato cosa è già stato ottimizzato per non rifarlo):

### Già implementato (NON rifare)
- NVDEC decode condiviso tra layer sullo stesso file/timestamp via `session.retained_frames` (`kRetainedWindowSize=6`).
- Blur a mezza risoluzione (`960×540`) **già attivo di default** (`CHRONON3D_BLUR_HALF_RES=1`) per `radius >= 8.0`.
- Maschera `rounded-rect` su video già su device GPU senza CPU readback (`41b605b00`).
- `VkQueryPool` hardware per misurare tempo GPU per singolo `GpuPassKind` già cablato (`vulkan_kernel_replay_private.cpp:17-120`, emesso nel timing sidecar v2 con `--benchmark-all`).

### 6 sprechi reali ancora aperti in `41b605b007`
1. **§8.1 `blur_source` esegue 2× CUDA NV12→RGBA32F + 2× external semaphore sync per frame:** `decode_frame_at_impl()` (`native_video_frame_decoder_decode_at.cpp:192-202`) esclude le GPU surface da `session->cache`, quindi `VulkanCudaFrameImportSession::import()` (`vulkan_cuda_frame_importer.cpp:52-257`) alloca 2 slot della ring (dimezzandone la profondità da 7 a ~3,5 frame!), lancia il kernel CUDA due volte e sincronizza C2V due volte sullo stesso `AVFrame*`!
2. **§8.2 Allocazione full-res sprecata + `blur.comp` senza shared memory + assenza quarter-res/Kawase:**
   - `effect_stack_node_native_filter.cpp:270, 310-312` alloca una surface `horizontal` full-res `1920×1080` **prima** di controllare `half_res` e poi non la usa mai!
   - `blur.comp:107-142` (`box_kernel == 0, 1`) non usa `shared` memory né running sum (140 `imageLoad` non condivisi/pixel su half-res `radius=28`; fino a 257 su Gaussian full-res).
   - Per blur background intensi (`radius >= 24 px`) non esiste un percorso 1/4-res (`480×270`, -93,75% pixel) o piramide Kawase (nonostante `bloom_downsample.comp` / `bloom_upsample.comp` esistano già!). `BackdropBlur`, `DropShadow` e `ShadowNode` restano full-res.
3. **§8.3 BUG CPU per-frame su immagini arrotondate (`image.radius > 0`):** `source_node_native_image.cpp:247-298` **riesegue crop CPU, `apply_rounded_coverage_serial()`, repack float RGBA e `sha256_string()` sull'intero buffer float OGNI FRAME** prima di consultare `gpu_asset_cache`!
4. **§8.3 `DropShadow` = 9 superfici full-res RGBA32F + 13 pass GPU OGNI FRAME anche su card statiche:** `effect_stack_node_native_detail.cpp:605-735` (4 blur full-res incluso ambient `2×radius`); `ShadowNode` = 5 superfici + 10 pass/frame (`shadow_node.cpp:92-196`).
5. **§8.3 Maschera `rounded-rect` & `NodeCache` GPU esclusa:** `node_output_is_persistently_cacheable` (`node_executor.hpp:55-62`) esclude **tutte** le superfici GPU → grid, card plate, border, sottotitoli statici (held per 30–120 frame) e maschera rounded-rect (`mask_node.cpp:102-152`: alloc RGBA32F full-res + clear + `cos/sin` CPU tessellation + `fill_polygon` + `matte` + release) vengono ricostruiti ogni frame; `TextStrokeMode::Vector` (`text_run_draw.cpp:124-145`) salta `gpu_text_prepared_cache`.
6. **§8.4 Post-process non fusi (`pixel_program_pointwise.comp` morto):** `EffectStackNode` (`effect_stack_node.cpp:284-453`) lancia 1 pass full-res RGBA32F (~132 MB bandwidth) + 1 allocazione per ogni effetto (`color + grain + vignette + scanlines` = 4 pass = ~528 MB/frame!). `pixel_program_pointwise.comp` esiste ed è unit-tested ma ha **0 chiamanti** in `VulkanBackend`/`GraphExecutor` e non include `Noise`/`Scanlines`.

---

## 2. Evidenza verificata nel codice

- **§8.1:** `native_video_frame_decoder_decode_at.cpp:192-202` (`if (!native_surface ...)`), `vulkan_cuda_frame_importer.cpp:118-232` (`slots_[next_slot_++ % slots_.size()]`, `slot.compositor->composite(...)`, `prepare_cuda_surface_for_vulkan`).
- **§8.2:** `effect_stack_node_native_filter.cpp:270,310-312,345-429`, `blur.comp:107-142`, `composite_node.cpp:111-113`, `effect_stack_node_native_detail.cpp:703-713`.
- **§8.3:** `node_executor.hpp:55-62`, `source_node_execute.cpp:737-743`, `source_node_native_image.cpp:247-298`, `mask_node.cpp:102-152`, `vulkan_backend_operations_color_private.cpp:781-887`, `effect_stack_node_native_detail.cpp:605-735`, `text_run_draw.cpp:124-145`.
- **§8.4:** `effect_stack_node.cpp:284-453`, `effect_stack_node_native_color.cpp:497-620`, `pixel_program_pointwise.comp:1-137` (solo `CMakeLists.txt` e `test_pixel_program_pointwise_encoder.cpp`).

---

## 3. Causa radice

1. L'estensione della pipeline nativa GPU ha inizialmente disabilitato tutte le cache di framebuffer/surface per semplicità di ownership del ring buffer (`ReturnToScratch` / `kInvalidRenderSurfaceHandle`), trasformando ogni operazione statica o condivisa in lavoro per-frame.
2. Alcuni ottimizzatori (`pixel_program_pointwise.comp`, `bloom_downsample`/`upsample`) sono stati costruiti e testati ma non ancora collegati all'esecutore `EffectStackNode`.

---

## 4. Procedura completa di risoluzione passo per passo

### Fase 0 — Baseline profiling OBBLIGATORIO prima di ogni modifica (regola: *misurare prima di cambiare*)

Eseguire un render reale rappresentativo di `clip.render` con `blur_source` + `rounded_rect` + `DropShadow` + sottotitoli + `grain/vignette/scanlines` (120–240 frame, `1920×1080@24`):
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d
CHRONON3D_DIAG_IMPORT=1 CHRONON3D_DIAG_IMPORT_FRAMES="20-40" \
  build/chronon/linux-video-release/bin/chronon3d_cli render <plan_cliprender_real.json> \
  -o /tmp/chronon-baseline.mp4 --benchmark-all --report
```
Estrarre dal sidecar JSON v2:
- `gpu_device_timing` per singolo `GpuPassKind` (`Blur`, `Matte`, `ColorAdjust`, `Composite`, `AffineTransform`, `TextRun`, ecc.);
- `retained_replays` vs import count in `CHRONON3D_DIAG_IMPORT`;
- tempo CPU per-node su `SourceNode` (immagini con `radius`) e `MaskNode`.
Registrare i numeri esatti nel ticket e applicare le fasi seguenti in ordine di impatto reale misurato.

### Fase 1 — §8.1 Condividere la surface Vulkan importata per `(AVFrame*/CUdeviceptr)` (`blur_source`)

In `src/backends/vulkan/vulkan_cuda_frame_importer.cpp:52-257`:
1. Ogni slot della ring (`slots_`) memorizza già la sua `RenderSurfaceHandle`. Aggiungere metadati per slot: `uint64_t last_frame_key` (derivato da `(av_frame_pts, width, height, cuda_ptr_or_sample_index, color_contract_hash)`) e `uint64_t frame_generation` (monotonic per frame renderizzato).
2. All'inizio di `VulkanCudaFrameImportSession::import(...)`:
   - Cercare tra gli slot attivi uno slot **già convertito in questo frame/window** con identico `last_frame_key` e valido:
     - **HIT:** restituire direttamente la `RenderSurfaceHandle` esistente (con refcount/borrow non distruttivo), **senza** avanzare `next_slot_`, **senza** `wait_for_surface_idle`, **senza** rilanciare `slot.compositor->composite(...)` e **senza** un secondo `prepare_cuda_surface_for_vulkan`!
     - Incrementare un contatore `cuda_import_surface_reuses++` esposto nel timing sidecar.
3. Assicurarsi che il lifecycle del borrow impedisca il riciclo dello slot finché entrambi i nodi (`foreground` e `background`) non hanno completato la sottomissione del command buffer del frame corrente.
4. **Effetto atteso:** -50% kernel CUDA NV12→RGBA32F, -50% sync C2V, profondità effettiva della ring ripristinata da 3,5 a 7 frame!

### Fase 2 — §8.2 Blur background: togliere allocazione sprecata, ottimizzare `blur.comp` e profilare 1/4-res

1. **Quick fix (zero rischio visivo) in `effect_stack_node_native_filter.cpp:270, 310-312, 472-473`:** spostare la creazione della surface full-res `horizontal` **dentro** il ramo `if (!half_res)` così il percorso half-res non alloca/distrugge mai una surface `1920×1080` inutilizzata!
2. **Ottimizzazione `blur.comp:107-121` (`box_kernel == 1`, box blur usato dal full-frame blur):** introdurre tiling in `shared vec4` (come già fatto per `box_kernel == 2` Glow alle righe 34–103) oppure passata sliding-window O(1)/pixel per le righe/colonne, riducendo drasticamente la pressione cache L1/L2 texture.
3. **Quarter-res (`480×270`) o piramide Kawase per `blur_source` con raggio forte (`radius >= 24.0f`):**
   - Limitare strettamente a `EffectType::Blur` full-frame su background con `radius >= 24.0f` (mai sul foreground, mai sui sottotitoli, mai sul video finale!).
   - Riusare i pass esistenti `bloom_downsample.comp` / `bloom_upsample.comp` (o doppio downscale bilineare `1920×1080 → 960×540 → 480×270` + box blur con `quarter_box_radius = box_radius_for(radius * 0.25f)` + doppio upscale bilineare per evitare aliasing) protetto da flag `CHRONON3D_BLUR_QUARTER_RES=1` durante il benchmark.
   - Verificare qualità visiva con PSNR/SSIM contro il riferimento full-res (accettabile solo se nessuna banda/aliasing visibile su sfondi in movimento).
4. Valutare via `VkQueryPool` se `DropShadow` (ambient blur `2×radius`) e `BackdropBlur` meritino il medesimo half-res per `radius >= 8.0f`.

### Fase 3 — §8.3 Eliminare ricostruzioni statiche per frame (guidati dai numeri Fase 0)

1. **BUG immediato `source_node_native_image.cpp:247-298` (`image.radius > 0`):**
   - Calcolare la chiave `rounded_key` dai **soli parametri di input** `(source_image_sha256, crop_rect, target_w, target_h, radius_px)` **PRIMA** di fare il crop CPU e `apply_rounded_coverage_serial()`!
   - Consultare `gpu_asset_cache.try_get(rounded_key)` subito: se HIT, 0 CPU crop, 0 `apply_rounded_coverage_serial()`, 0 float repack, 0 `sha256_string()`! Eseguire il crop/rounding solo su MISS.
2. **Maschera `rounded-rect` (`mask_node.cpp:102-152` + `vulkan_backend_operations_color_private.cpp:781-887`):**
   - **Opzione preferita (da misurare vs cache coverage):** sostituire l'intera sequenza `alloc RGBA32F + clear + CPU cos/sin polygon + fill_polygon + matte + free` con un **unico shader compute analitico `matte_rounded_rect.comp`** (distanza SDF rounded-box inline applicata direttamente al campionamento di `source → destination`): **0 allocazioni di `coverage`, 0 CPU tessellation, 1 solo pass invece di 3!**
   - **Verifica obbligatoria:** confrontare il tempo `VkQueryPool` dello shader SDF analitico contro una `coverage` surface cachata in `GpuAssetCache` per `(w, h, rect, radius)` — tenere quello misuratamente più veloce, mai per assunzione!
3. **Cache GPU job-persistent per sotto-alberi davvero statici (`DropShadow` su card statiche, sottotitoli durante hold cue, grid/border):**
   - Solo per i nodi che in Fase 0 mostrano > 5% del tempo GPU totale:
   - Introdurre una `GpuStaticLayerCache` bounded (es. 128 MB, `LifetimeClass::JobPersistent`, evict LRU) indicizzata da `static_layer_key = hash(node_kind, resolved_geometry, style_params, input_content_digest)` per:
     - **`DropShadow` su card statica** (elimina 9 allocazioni + 13 pass GPU × 50.400 frame → eseguito **1 sola volta** per tutta la durata della card!);
     - **Sottotitolo `TextRunNode` statico** (mantiene la surface renderizzata del cue per tutti i 30–120 frame in cui il cue non anima, azzerando `text_tile_raster` + shadow blur su 97% dei frame!);
     - **Abilitare `gpu_text_prepared_cache` anche per `TextStrokeMode::Vector`** (`text_run_draw.cpp:124-145`) con chiave che includa stroke width/color.
   - Per `Grid` e `RoundedRect` solidi (già shader analitici veloci): cachare solo se il `VkQueryPool` di Fase 0 dimostra che costano più di una copia/composite di texture.

### Fase 4 — §8.4 Cablare shader fusion selettiva (`pixel_program_pointwise.comp`)

1. Solo se il `VkQueryPool` di Fase 0 mostra `ColorAdjust` / `ColorMatrix` > 5% del frame time su stack multi-effetto (`color + grain + vignette + scanlines`):
2. Estendere `pixel_program_pointwise.comp` e `pixel_program_pointwise_encoder.hpp` per aggiungere le 2 op mancanti `Noise/FilmGrain` (deterministic seed per `frame_index`) e `Scanlines` (solo pointwise pura, nessuna dipendenza spaziale).
3. Aggiungere un pass compilatore mirato in `effect_stack_node.cpp:284-453` che fonde **sequenze contigue di effetti puramente pointwise** (preservando l'ordine semantico esatto!) in **1 sola dispatch** su `pixel_program_pointwise.comp` invece di N superfici RGBA32F intermedie.
4. **NON** creare un mega-shader da 22 effetti con branch dinamici per blur/bloom/warp/glow: fondere **solo** le combinazioni pointwise effettivamente usate e semanticamente equivalenti.

---

## 5. Piano di test e comandi di verifica esatti

```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d

# Build & test GPU/video
cmake --preset linux-video-test && cmake --build --preset linux-video-test
ctest --test-dir build/chronon/linux-video-test --output-on-failure \
  -R "vulkan_rounded_mask|pixel_program_pointwise|timing_sidecar|native_av|blur_half_res|effect_stack"

# Benchmark A/B prima e dopo (stesso plan JSON, 120 frame, warmup 10)
build/chronon/linux-video-release/bin/chronon3d_bench bench \
  --plan <plan.json> --assets-root <root> --frames 120 --warmup 10 \
  --json /tmp/bench-after.json --stats-json /tmp/fusion-after.json --node-memory-json /tmp/mem-after.json

# Verifica parità visiva (frame diff PSNR/SSIM vs baseline) e contatori sidecar
CHRONON3D_DIAG_IMPORT=1 CHRONON3D_DIAG_IMPORT_FRAMES="20-40" \
  build/chronon/linux-video-release/bin/chronon3d_cli render <plan.json> \
  -o /tmp/chronon-after.mp4 --benchmark-all --report
```

Verifiche obbligatorie:
- `cuda_import_surface_reuses > 0` su `blur_source` (1 solo kernel CUDA per timestamp).
- Zero allocazione `horizontal` full-res su percorso `half_res`.
- `source_node_native_image`: su 120 frame di immagine con `radius > 0`, `apply_rounded_coverage_serial` eseguito **1 volta** (non 120).
- `mask_native_applied_frames == total_frames`, `mask_cpu_fallback_frames == 0`, `mask_native_failed_frames == 0`.
- Pixel diff `fused pointwise` vs `unfused` ≤ 1e-4 in RGBA32F (0 artefatti visivi).

---

## 6. Criteri di accettazione

- [x] Report `VkQueryPool` prima/dopo allegato al ticket con ms per `GpuPassKind` — piano reale 1920×1080, 60 frame (sintetico, non un `clip.render` di produzione).
- [x] `blur_source` importa/converte la surface CUDA **1 sola volta** per timestamp — misurato: `nv12_to_rgba_frames` 120 → 60, `cuda_import_surface_reuses` 0 → 60.
- [x] Rimossa allocazione `horizontal` sprecata + eliminato CPU re-round/SHA-256 per frame su `image.radius > 0` — implementato e compilato.
- [ ] Ottimizzazioni blur, maschera, static layer cache e pointwise fusion applicate **solo** dove confermate dai timing `VkQueryPool` e con parità visiva verificata — **NOT RUN** (restano aperte; la misura 1080p mostra blur a 0,525 ms/frame).
- [ ] Suite `linux-video-test` 100% verde — **NOT RUN** (verify completa non eseguita; compilati CLI e TU toccati).

---

## 7. Rischi e rollback

- **Rischio:** riuso di uno slot della CUDA import ring mentre il frame precedente lo sta ancora leggendo sul queue Vulkan → tearing/artefatti.  
  **Mitigazione:** tracciare il `submit_serial` per slot e riutilizzare solo finché lo slot è nel medesimo frame/window (senza sovrascriverlo con un nuovo frame prima del completamento fence).
- **Rischio:** cache GPU statica senza limite esaurisce la VRAM su RTX A4000 (16 GB).  
  **Mitigazione:** budget rigido LRU (es. 128 MB) con eviction automatica al cambio job e telemetria VRAM nel sidecar.
- **Rollback:** ogni fase ha un commit autonomo e, per quarter-res blur e pointwise fusion, un env flag di kill-switch (`CHRONON3D_BLUR_QUARTER_RES=0`, `CHRONON3D_FUSE_POINTWISE=0`).

---

## 8. Avanzamento 2026-12-11 (Fasi 1, 2-quick-fix, 3.1)

### Fatto e compilato

1. **§8.1 riuso della surface importata** — `src/backends/vulkan/vulkan_cuda_frame_importer.cpp`:
   - `ImportFrameKey` = `(data[0], data[1], pts, dts, best_effort_timestamp, width, height, format, ColorMetadata)`.
   - Se la chiave coincide con l'ultimo import e lo slot è ancora `pending` e valido, `import()` restituisce la stessa `RenderSurfaceHandle` **senza** avanzare `next_slot_`, **senza** drain, **senza** secondo kernel CUDA e **senza** secondo handoff C2V. Lo slot non viene riscritto, quindi non esiste finestra di tearing; viene riciclato normalmente quando arriva contenuto nuovo.
   - Nuovo contatore `cuda_import_surface_reuses`, esposto da `NativeFrameImportSession::surface_reuse_count()`, sommato per delta dal decoder e propagato a `RenderCounters` → telemetria → sidecar GPU → test schema.
2. **§8.2 quick fix** — `effect_stack_node_native_filter.cpp`: la scratch `horizontal` full-res non viene più creata prima del ramo `half_res`. È allocata l **lazy** solo dal percorso full-res (o dal fallback se il percorso half-res viene rifiutato); il successo half-res non alloca più alcuna surface 1920×1080 inutilizzata.
3. **§8.3 CPU per frame su `image.radius > 0`** — `source_node_native_image.cpp`: la chiave della cache rounded è ora `SHA-256(digest contenuto sorgente + rect crop + radius)`, calcolata **prima** di crop/coverage/repack. Su HIT si salta l'intero lavoro CPU; su MISS il risultato viene memorizzato sotto la stessa chiave. Fallback corretto (hash dei pixel) solo per un `CachedImage` con digest assente.

### Verifica eseguita

```bash
cmake --preset linux-video-test   # exit 0
ninja -C build/chronon/linux-video-test <7 object target dei file toccati>
ninja -C build/chronon/linux-video-test <4 object media + 2 object test dipendenti>
```

Tutti i TU toccati e quelli che includono le intestazioni modificate (`native_frame_importer.hpp`, `native_video_frame_decoder.hpp`, `render_counter_macros.hpp`, `pipe_timing_sidecar.hpp`) compilano: **PASS**. `git diff --check`: **PASS**.

### Profilazione reale `VkQueryPool` (2026-12-11)

Piano reale eseguito con il CLI `linux-video-test` (Debug, `--backend vulkan`, `--gpu-hot-path-mode require_gpu_native`): 60 frame, 1920×1080@30, due layer video sullo stesso sorgente (`assets/images/documentary_paper_alive.mp4`, 1920×1080): plate full-canvas con `gaussian_blur` radius 28 + foreground 1280×720 centrato. Riproduce il lavoro di `blur_source` (stessa sorgente e stesso timestamp su due layer).

```bash
# baseline: riuso disabilitato
CHRONON3D_IMPORT_SURFACE_REUSE=0 chronon3d_cli render --plan blur-source-profile.plan.json \
  --assets-root "$PWD" --backend vulkan --gpu-hot-path-mode require_gpu_native \
  --frames 0-59 -o /tmp/blur-source-profile/baseline.mp4 --benchmark-all --report
# after: riuso attivo (default), stesso comando senza la variabile
```

Piano usato (fixture temporanea, non committata):

```json
{
  "schema": "chronon.render-plan.v3", "version": 3, "job_id": "blur-source-profile",
  "canvas": { "width": 1920, "height": 1080, "fps_num": 30, "fps_den": 1, "duration_frames": 60 },
  "layers": [
    { "id": "blurred_source_plate", "type": "video",
      "source": "assets/images/documentary_paper_alive.mp4", "size": [1920, 1080],
      "fit": "stretch", "start_frame": 0, "duration_frames": 60,
      "effects": [{ "type": "gaussian_blur", "radius": 28 }] },
    { "id": "foreground_source", "type": "video",
      "source": "assets/images/documentary_paper_alive.mp4", "size": [1280, 720],
      "position": [320, 180], "fit": "stretch", "start_frame": 0, "duration_frames": 60 }
  ],
  "output": { "path": "/tmp/blur-source-profile/out.mp4", "format": "mp4", "codec": "h264" }
}
```

| Contatore (`job.gpu`) | Baseline | Reuse ON | Delta |
|---|---:|---:|---:|
| `cuda_import_surface_reuses` | 0 | 60 | +60 |
| `nv12_to_rgba_frames` | 120 | 60 | **-50%** |
| `cuda_composite_frames` | 180 | 120 | -60 |
| `cuda_composite_wall_us` | 8.513 | 6.368 | -2,145 ms |
| `cuda_vulkan_signal_count` | 180 | 120 | -60 |
| `cuda_vulkan_wait_count` | 173 | 113 | -60 |
| `render_ms` (60 frame) | 1266,19 | 1238,12 | -28,07 ms (-2,2%) |
| `summary.mean_frame_ms` | 21,08 | 20,61 | -0,47 ms |
| `summary.render_loop_fps` | 47,39 | 48,46 | +1,07 |

`VkQueryPool` (`job.gpu.pass_breakdown_ms`, 60 frame, 840 passi identici nei due run):

| GpuPassKind | Pass/frame | Baseline ms | Reuse ON ms | ms/pass (ON) |
|---|---:|---:|---:|---:|
| blur | 4 | 31,477 | 31,291 | 0,131 |
| composite | 5 | 39,415 | 39,390 | 0,131 |
| affine_transform | 3 | 27,668 | 27,339 | 0,154 |
| transform | 1 | 3,049 | 3,284 | 0,055 |
| **device span totale** | — | **101,949** | **101,711** | **1,699/frame** |

Lettura misurata:

- Il riuso elimina esattamente una conversione NV12→RGBA e un handoff C2V per frame (60 su 120); i passi Vulkan restano identici (840 in entrambi i run).
- Su questo piano 1080p il blur half-res costa **0,525 ms/frame** (4 passi) su un frame medio di 21 ms (~2,5%): il percorso quarter-res/Kawase **non è giustificato da questi numeri**. La voce «fino a 40 pass/frame» del ticket va rimisurata su un `clip.render` di produzione prima di implementarlo.
- `p95`/`max` sono dominati da compilazione shader e encoder (max 439,8 ms baseline vs 380,7 ms after): non sono un segnale del riuso.

### Non eseguito (limiti dichiarati)

- **Misura su un `clip.render` di produzione**: la profilazione sopra usa un piano reale ma sintetico (60 frame, blur 4 pass/frame); il caso lungo con decine di pass/frame resta da misurare su un job reale.
- **Suite `linux-video-test`**: build completa interrotta su richiesta esplicita; non è stata eseguita.
- **Blur `blur.comp` tiling/shared, quarter-res/Kawase, `DropShadow`/`ShadowNode` static layer cache, maschera SDF vs coverage cachata, fusione pointwise, cache prepared per `TextStrokeMode::Vector`**: non applicati. Il ticket li subordina ai timing `VkQueryPool` e alla parità visiva; applicarli senza misura avrebbe violato il criterio 4.


---

## 9. Nota di stato precedente (superata)


Una verifica precedente aveva rilevato due fix (allocazione `horizontal` lazy e chiave rounded prima del crop) solo come WIP non committato di un'altra sessione. Questa sessione li ha reimplementati e verificati insieme al riuso della surface CUDA; lo stato valido è la sezione 8.

---

## 10. Decisione di chiusura voce #28 — quarter-res/Kawase: WONTFIX (2026-12-11)

La voce #28 ammetteva due esiti: implementare quarter-res/Kawase con parità visiva, oppure un **WONTFIX documentato**. I numeri misurati scelgono il secondo.

**Misura (piano 1920×1080, 60 frame, blur gaussiano radius 28 sul plate full-canvas, §8):**

| Voce | Valore |
|---|---:|
| passi blur | 4 per frame |
| costo blur medio | 0,131 ms/passo → **0,525 ms/frame** |
| frame medio | 20,61 ms (reuse ON) |
| quota blur sul frame | **~2,5%** |
| risparmio teorico quarter-res (−75% pixel sul blur) | ~0,39 ms/frame (~1,9%) |

**Decisione:** quarter-res e piramide Kawase **non vengono implementati**. Il guadagno massimo misurabile è sotto il 2% del frame time, mentre il percorso richiede un secondo ramo di rendering con parità visiva da certificare su sfondi in movimento (rischio di banding/aliasing) e un nuovo kill-switch: costo e rischio superano il beneficio.

**Condizioni per riaprire (una sola):** una misura su un `clip.render` di produzione reale in cui il blur superi il **5% del frame time** (soglia già usata in §4 Fase 3/4 per decidere gli altri lavori GPU). Fino ad allora il percorso half-res resta l'unico blur ridotto, attivo di default (`blur_half_res.hpp`: `CHRONON3D_BLUR_HALF_RES` default ON, ammissione `radius >= 8`, full-frame, origine zero). Nel codice non esiste alcun ramo quarter-res: la voce #28 non lascia lavoro a metà.

**Cosa resta aperto (voce #29, non #28):** `NodeCache` GPU per sotto-alberi statici, cache layer statiche (`DropShadow` su card, sottotitoli in hold), maschera SDF vs coverage cachata e fusione `pixel_program_pointwise` restano subordinati ai timing per-pass su un `clip.render` di produzione; la misura sintetica attuale non li giustifica.
