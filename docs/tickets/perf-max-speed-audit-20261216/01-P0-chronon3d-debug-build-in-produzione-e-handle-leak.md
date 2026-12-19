# 01 — [P0] `chronon3d_cli` in produzione è una build `Debug` (`-O0`, 2,71 GB) + leak `+9 handle/frame` + timing sidecar sempre attivo

**Data:** 2026-12-16
**Stato:** CHIUSO OPERATIVAMENTE (2026-12-16 20:00Z): compilato `chronon3d_cli` con preset `linux-video-release` (173 MB vs 2,71 GB, `-O3`, SHA `9bf7f796…`), installato in `/usr/local/bin/chronon3d_cli` (backup Debug in `/usr/local/bin/chronon3d_cli.debug.bak`), aggiornati `chronon.home` (+`VERSION` 0.1.0) e `CHRONON3D_BUILD_SHA256`; riavviati `chronon3d`, `chronon3d-b`, `renderinggen-worker`. Verificato live: `chronon=0.1.0`, `NVENC avcC recertification: 1`, `chronon report telemetry: false` (fix `RenderingGen/renderinggen/internal/config/config.go`: `applyDefaults` forzava `true`). Non fatto: fix leak `registry_live_handles` + test CTest, guard di boot contro binari Debug, verifica A/B PSNR su plan.json. Nota: la directory `Chronon3d/vcpkg_installed` è stata rimossa da una pulizia disco esterna, quindi la build incrementale Release richiede di reinstallare le dipendenze vcpkg prima di ricompilare. **Aggiornamento 19:20Z:** verifica live — servizi riavviati 18:44Z, `chronon3d_cli` 173.611.968 B, `chronon report telemetry: false` sul worker 18:46:41Z (dopo il riavvio con il nuovo `renderinggen`), VRAM a riposo 447 MiB (chronon 121+121, Whisper 160, Ollama non residente). Nessun render dopo il deploy: A/B, leak e PSNR ancora da misurare (dettaglio in [10](10-stato-live-e-analisi-job-garlasco-malanga-20261216.md)).
**Aggiornamento 20:00Z — chiusura:** deployato nuovo `chronon3d_cli` Release con fix leak e `build_type`: `173.235.136 B`, SHA-256 `2c5624fe2b87468bdc1c485475299328d495008267be4fd63b7bb274b29a4104`, `--version` → `build=Release`, `doctor --json` → `build_type=Release`; `CHRONON3D_BUILD_SHA256` aggiornato e `chronon3d`/`chronon3d-b`/`chronon3d-c`/`renderinggen-worker`/`pipelinegen` riavviati (tutti `active`). Build essenziale dei soli 3 oggetti modificati + link (il primo link falliva perché la cache CMake puntava a `libfmt.so.8` di sistema mentre gli oggetti usano fmt v12: risolto collegando `vcpkg_installed/.../lib/libfmt.a`). Nuovo `renderinggen` (`41.229.772 B`) installato con guard fail-closed `RequireReleaseBuild` in `bootstrap.go`; test Go focalizzati verdi (`internal/chronon`). Fix leak in `video_export_native.cpp` (`release_frame_transient_registry_entries` dopo `release_frame_transient_surfaces`) + test `tests/cli/test_surface_registry_zero_leak.cpp` (corretto a `LifetimeClass::`); logica verificata con programma standalone (50 frame × 9 handle transient: delta 0), test CTest non compilato perché il preset Release ha `CHRONON3D_BUILD_TESTS=OFF`. Benchmark 48 frame `vram-calibration-1080p-overlay.plan.json` (vulkan+nvenc+native): vecchio Release `mean_frame_ms=17.07`, `render_ms=819.77`, `wall=3601.75 ms`; nuovo Release `mean_frame_ms=11.02` (-35,4%), `render_ms=528.97` (-35,5%), `wall=2047.64 ms` (-43,2%); output bit-identico (SHA-256 `113416e3…`, `cmp=0`, PSNR `inf`, `extradata_size=60`). Baseline Debug non più disponibile per A/B diretto (backup rimosso); i log di produzione Debug davano `p50=75,5 ms`. Job reale `RENDER_JOB` sul daemon `chronon3d` con piano 120 frame: `status=ok`, output 120 frame. `chronon.report: false` confermato in `/etc/renderinggen/renderinggen.yaml` e log worker (`chronon report telemetry: false`).
**Priorità:** P0 — MASSIMA URGENZA (singolo intervento con il miglior rapporto guadagno/sforzo dell'intero ecosistema)
**Area:** `Chronon3d` (`cmake/presets/linux-video-fast-dev.json`, `src/render_graph/`, `apps/chronon3d_cli/`), `/usr/local/bin/chronon3d_cli`, `/etc/renderinggen/renderinggen.yaml`, `/etc/systemd/system/pipelinegen.service.d/chronon-renderer-epoch.conf`
**Verdetto rispetto a `perf-waste-20261216/01`:** **CAUSA #1 COMPLETAMENTE OMESSA** dal ticket 01 + **errore di 10× sui frame** (`51.961` dichiarati vs **`552.274`** reali) + **sottostima di `mean_frame_ms`** (`40–77 ms` dichiarati vs **`p50=75,5 ms, p90=108,0 ms, max=356,7 ms`** reali).

---

## 1. Evidenza forense verificata sul server live (2026-12-16)

### 1.1 Il binario live è `CMAKE_BUILD_TYPE=Debug` (`-O0`) da 2,71 GB
1. Dimensione e tipo di `/usr/local/bin/chronon3d_cli`:
   - `2.711.837.824 byte` (**2,71 GB**), `ELF 64-bit ... with debug_info, not stripped`.
   - SHA-256 live: `a789c50edec4bc4ac93ae8a6c5164d1e6b82a6ffe93d318f3b184d57fa3565a2` (corrisponde a `CHRONON3D_BUILD_SHA256` in `/etc/systemd/system/pipelinegen.service.d/chronon-renderer-epoch.conf`).
2. `readelf --debug-dump=info` e `.debug_str` estratti direttamente da `/usr/local/bin/chronon3d_cli`:
   - `DW_AT_comp_dir`: `/home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d/.tmp/chronon-builds/linux-video-fast-dev`
   - `.dwo` paths: `.../.tmp/chronon-builds/linux-video-fast-dev/src/media/...`
   - `DW_AT_producer`: `GNU C++17 11.4.0 -mtune=generic -march=x86-64 -g -fPIC ...` (**ZERO `-O2`, ZERO `-O3`, ZERO `-DNDEBUG`!**)
3. `Chronon3d/cmake/presets/linux-video-fast-dev.json:12`:
   - Il preset `linux-video-fast-dev` imposta `"CMAKE_BUILD_TYPE": "Debug"` e `"CHRONON3D_DEV_SPLIT_DWARF": "ON"`.
   - Inoltre `Chronon3d/cmake/Chronon3DVcpkgToolchain.cmake:42,98` seleziona automaticamente le librerie `vcpkg` nella sottocartella `debug/lib/` quando `CMAKE_BUILD_TYPE=Debug` → anche Blend2D, HarfBuzz, FreeType, libass, ecc. stanno girando **in modalità Debug non ottimizzata**!
4. `/etc/renderinggen/renderinggen.yaml:47`:
   - `chronon.home: /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d/build/chronon/linux-video-fast-dev`.
5. Effetto diretto misurato in produzione oggi (`2026-12-16`):
   - **1.013** render completati, **552.274** frame totali (media 545 frame/render), **44.646,9 s = 12,40 ore-corsia** di render.
   - `mean_frame_ms`: `min=24,7 ms`, **`p50=75,5 ms`**, `avg=75,3 ms`, **`p90=108,0 ms`**, **`max=356,7 ms`** (< 3 FPS su una RTX A4000!).
   - `ps aux`: `chronon3d` al **90,9% CPU** e `chronon3d-b` all'**82,3% CPU** (**173% CPU totale**) mentre la RTX A4000 è al **~40% GPU-Util**! La CPU `-O0` sta affamando la GPU su ogni singolo frame (rasterizzazione Blend2D, text shaping, registrazione command buffer Vulkan, assert, iteratori STL non ottimizzati).

### 1.2 Memory/Handle leak `+9 registry_live_handles/frame` in `chronon3d`
Dai log live `journalctl -u chronon3d` (stampati ogni 25 frame da `Chronon3d/apps/chronon3d_cli/commands/video/common/pipe_export_render_loop.cpp:298`):
```text
frame=25   vram_bytes=1028911104 live_surfaces=36 registry_live_handles=974723 surfaces_created=1942160 surfaces_released=1942124
frame=50   vram_bytes=1028911104 live_surfaces=36 registry_live_handles=974948 surfaces_created=1942735 surfaces_released=1942699
frame=75   vram_bytes=1028911104 live_surfaces=36 registry_live_handles=975173 surfaces_created=1943310 surfaces_released=1943274
frame=100  vram_bytes=1028911104 live_surfaces=36 registry_live_handles=975398 surfaces_created=1943885 surfaces_released=1943849
```
- Ogni 25 frame: `+575` `surfaces_created` e `+575` `surfaces_released` (23 superfici Vulkan create e distrutte per frame, riciclate fisicamente: `physical_images=36`), **MA `registry_live_handles` cresce di esattamente `+225` ogni 25 frame = `+9` handle persi PER FRAME, senza mai calare**!
- Dopo sole 2 ore e 40 minuti dal riavvio delle 14:03, il daemon accumula **976.298 handle morti** in `ctx.sw_renderer->execution_context().images.surfaces`, portando la RSS a **765 MB** per daemon e rallentando lookup/rehash delle mappe interne.

### 1.3 `chronon.report: true` spreca 231,8 ms/clip in produzione
Dai log live `journalctl -u chronon3d-b`:
```text
job-lifecycle: sidecar_write_ms=231.8 session_teardown_ms=70.7
Wrote exact per-frame timing sidecar: /tmp/renderinggen/jobs/.../output/result.mp4.timing.json
```
Su 1.013 clip oggi = **~235 secondi** sprecati solo per serializzare JSON giganti frame-per-frame che vengono poi cancellati col workspace `/tmp/renderinggen/jobs/`.

---

## 2. Piano di risoluzione completo (per filo e per segno)

### Passo 0 — Baseline esatta prima del cambio (stesso `plan.json` reale)
1. Catturare un `plan.json` reale di una clip Malanga (es. 800–960 frame con 15 overlay + 6 `text_run`) dal workspace `/tmp/renderinggen/jobs/` o da `/var/tmp/pipelinegen/localization/`.
2. Misurare la baseline **con il binario attuale** `/usr/local/bin/chronon3d_cli`:
   ```bash
   /usr/local/bin/chronon3d_cli render /tmp/bench-plan.json \
     -o /tmp/bench-debug.mp4 --benchmark-all --report
   ```
3. Registrare `summary.mean_frame_ms`, `summary.render_ms`, `wall_ms`, `job.gpu.pass_breakdown_ms` e `sha256sum /tmp/bench-debug.mp4` (o PSNR/SSIM dei frame decodificati).

### Passo 1 — Compilare e certificare `chronon3d_cli` con preset `linux-video-release`
1. In `Chronon3d/`, verificare che il preset `linux-video-release` (`cmake/presets/linux-video-fast-dev.json:52-64`) imposti:
   - `"CMAKE_BUILD_TYPE": "Release"` (`-O3 -DNDEBUG`)
   - `"CHRONON3D_DEV_SPLIT_DWARF": "OFF"`
   - `"CHRONON3D_ENABLE_VULKAN": "ON"`, `"CHRONON3D_ENABLE_CUDA_INTEROP": "ON"`, `"CHRONON3D_ENABLE_NATIVE_FFMPEG": "ON"`, `"CHRONON3D_ENABLE_VERIFICATION": "ON"`.
2. Configurare e compilare:
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d
   cmake --preset linux-video-release
   cmake --build --preset linux-video-release -j 8
   ```
3. **Verificare i flag di compilazione e la dimensione del binario risultante** (deve essere ~50–150 MB, NON 2,7 GB, e senza simboli debug o con `-O3 -DNDEBUG`):
   ```bash
   ls -lh build/chronon/linux-video-release/bin/chronon3d_cli
   file build/chronon/linux-video-release/bin/chronon3d_cli
   grep -E '^CMAKE_BUILD_TYPE|^CMAKE_CXX_FLAGS_RELEASE' build/chronon/linux-video-release/CMakeCache.txt
   ```
4. Eseguire lo **stesso** `plan.json` del Passo 0 con il binario `Release`:
   ```bash
   build/chronon/linux-video-release/bin/chronon3d_cli render /tmp/bench-plan.json \
     -o /tmp/bench-release.mp4 --benchmark-all --report
   ```
5. Confrontare `mean_frame_ms` (atteso calo drastico **–40% ÷ –70%**) e verificare parità visiva (PSNR ≥ 45 dB / SSIM ≥ 0.999 tra `/tmp/bench-debug.mp4` e `/tmp/bench-release.mp4`) e stessa identità `avcC` via `ffprobe`.

### Passo 2 — Aggiungere un guard fail-closed contro deploy di binari `Debug` in produzione
1. In `Chronon3d/apps/chronon3d_cli/main.cpp` (e nel comando `doctor` / `--version`):
   - Esporre il build type a compile-time:
     ```cpp
     #ifdef NDEBUG
     constexpr const char* kChrononBuildType = "Release";
     #else
     constexpr const char* kChrononBuildType = "Debug";
     #endif
     ```
   - Includere `"build_type": kChrononBuildType` nell'output di `chronon3d_cli doctor --json` e `chronon3d_cli --version`.
2. In `RenderingGen/renderinggen/internal/chronon/` (al boot del worker nel capability handshake `doctor`):
   - Se `doctor.build_type != "Release"` e non è impostato `RENDERINGGEN_ALLOW_DEBUG_CHRONON=1`, **fallire chiuso al boot** con errore esplicito:
     `refusing to start production worker with non-Release chronon3d_cli (build_type=Debug); rebuild with --preset linux-video-release`.
3. In `Chronon3d` / `refactored/scripts/deploy/`:
   - Aggiornare lo script di installazione in modo che installi **esclusivamente** da `build/chronon/linux-video-release/bin/chronon3d_cli` (opzionalmente `strip --strip-debug` su una copia separata, salvando i simboli in `.debug` se servono per crash dump).

### Passo 3 — Trovare e chiudere il leak `+9 registry_live_handles/frame`
1. Il numero `+9` per frame coincide esattamente con i 9 scratch handle in `try_native_full_frame_drop_shadow` (`effect_stack_node_native_detail.cpp:655-731`) o con i nodi che chiamano `ctx.surface_registry->create(...)` senza chiamare `ctx.surface_registry->release(...)` su tutti i percorsi (incluso il surface di output consegnato al `Framebuffer` il cui deleter rilascia la Vulkan physical image nel backend ma **dimentica** `ctx.surface_registry->release(handle)`!).
2. Audit sistematico di ogni chiamata a `surface_registry->create` (tutti i 25 siti in `Chronon3d/src/render_graph/`):
   - Verificare in `node_runner_single_node_detail.hpp:439`, `scene_native_output.cpp:322`, `transform_node_execution.cpp:83,487`, `native_surface.hpp:207,322`, `effect_stack_node_native_*.cpp`.
   - **Soluzione strutturale (RAII + reset per job):**
     a) Ogni `Framebuffer` che possiede un `RenderSurfaceHandle` registrato nel `surface_registry` deve avere un deleter che chiama **sia** `backend->release_surface(h)` **sia** `surface_registry->release(h)` (non solo `backend->release_surface`).
     b) In `pipe_export_render_loop.cpp` / `daemon_service.cpp`, al termine di ogni job (dopo `full_graph_reset`), asserire in test che `registry_live_handles` torni al baseline (delta = 0 tra inizio e fine job) e loggare un `WARN` se `delta > 0`.
3. Aggiungere un test di regressione CTest (`test_surface_registry_zero_leak`) che esegue 50 frame con `DropShadow` + `MaskNode` + `TextRunNode` e verifica `registry_after == registry_before`.

### Passo 4 — Disattivare il timing sidecar JSON per-frame in produzione
1. In `/etc/renderinggen/renderinggen.yaml` (e `RenderingGen/renderinggen/config.yaml`):
   - Cambiare `chronon.report: true` → **`chronon.report: false`** (o aggiungere `chronon.report_mode: summary`, scrivendo solo il riepilogo di 1 KB in memoria/IPC senza 231 ms di I/O su disco per ogni singolo frame).
   - Verificare che `RenderingGen` legga `mean_frame_ms` e `render_ms` dal payload IPC/receipt leggero (non dal file `.timing.json` completo da MB su disco). Se `item_metrics` legge oggi dal file `.timing.json`, spostare `mean_frame_ms` nel messaggio IPC di risposta `RENDER_JOB_DONE` (costo: 0 ms).

### Passo 5 — Deploy pulito e allineamento configurazioni
1. Installare il binario Release:
   ```bash
   sudo install -m 0755 build/chronon/linux-video-release/bin/chronon3d_cli /usr/local/bin/chronon3d_cli.new
   sudo mv /usr/local/bin/chronon3d_cli.new /usr/local/bin/chronon3d_cli
   NEW_SHA=$(sha256sum /usr/local/bin/chronon3d_cli | awk '{print $1}')
   echo "NEW_SHA=$NEW_SHA"
   ```
2. Aggiornare `/etc/renderinggen/renderinggen.yaml`:
   - `chronon.home: /home/pierone/src/go-master/projects/Pyt/VeloxEditing/Chronon3d/build/chronon/linux-video-release`
3. Aggiornare `/etc/systemd/system/pipelinegen.service.d/chronon-renderer-epoch.conf` con `CHRONON3D_BUILD_SHA256=$NEW_SHA` (in finestra di manutenzione / dopo drain).
4. Riavviare nell'ordine: `chronon3d`, `chronon3d-b`, `renderinggen-worker`, `pipelinegen`.

---

## 3. Criteri di accettazione e verifica

- [x] `file /usr/local/bin/chronon3d_cli` e `chronon3d_cli --version` confermano `Release` (`--version` → `build=Release`, `doctor --json` → `build_type=Release`), dimensione `173.235.136 B` < 250 MB, SHA-256 `2c5624fe…`.
- [x] Guard al boot di `renderinggen-worker` rifiuta binari `Debug` senza `RENDERINGGEN_ALLOW_DEBUG_CHRONON=1`; test Go focalizzati verdi e worker attivo con chronon Release.
- [x] Stesso `plan.json` vecchio/nuovo Release: `mean_frame_ms` 17,07 → 11,02 ms (-35,4%), output bit-identico (PSNR `inf`) e stesso `avcC` (`extradata_size=60`). Confronto diretto col Debug non possibile (backup rimosso); baseline live Debug `p50=75,5 ms`.
- [ ] `journalctl -u chronon3d` su 200+ frame consecutivi: `registry_live_handles` **costante**; fix e test sorgente presenti, logica verificata standalone (delta 0 su 50 frame), job reale 120 frame ok; `test_surface_registry_zero_leak` **compilato e verde il 2026-12-19** nel tree `linux-video-test` (`chronon3d_cli_tests` 274/274 casi, ctest 100% passed; il preset Release resta `CHRONON3D_BUILD_TESTS=OFF` per scelta). Resta solo la verifica live su 200+ frame.
- [x] `sidecar_write_ms` disattivato in prod (`chronon.report: false`).
- [ ] Verifica live su batch di 10 clip reali: `mean_frame_ms` p50 sotto 35–40 ms e CPU ridotta; coda vuota al 20:00Z, da misurare al primo job reale.

---

## 4. Rischi e rollback

- **Invalidazione cache render:** aggiornare `CHRONON3D_BUILD_SHA256` cambia la chiave cache (voluto se cambia il binario; verificare prima se l'output bitstream è identico). Se i frame sono bit-compatibili e si vuole evitare un cold-cache totale durante una serie in corso, programmare il cambio tra due serie.
- **Rollback immediato:** conservare la copia precedente `/usr/local/bin/chronon3d_cli.bak`, ripristinarla con `mv`, rimettere il vecchio SHA nel drop-in e riavviare i 4 servizi.
