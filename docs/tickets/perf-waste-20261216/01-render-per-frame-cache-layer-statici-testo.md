# 01 — Render per-frame Chronon: cache di layer statici e testo

**Data:** 2026-12-16
**Priorità:** P0 — è l'80–90% del wall misurato oggi
**Area:** `Chronon3d` (render graph: `text_run`, `effect_stack`, `mask_node`,
`gpu_asset_cache`, `node_executor`); `RenderingGen` (pipeline render);
`refactored` (piani e payload dei render localizzati)
**Spreco:** Sovra-elaborazione GPU per frame
**Stato:** APERTO — la misura per-pass su un `clip.render` reale è il primo
passo obbligatorio
**Collegato:** [ticket 17 del 2026-12-11](../cross-repo-waste-audit-20261211/17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md)
(stesse cause; quel ticket contiene l'evidenza nel codice. Qui ci sono i
numeri del 2026-12-16 e il piano di esecuzione.)

## Sintomo misurato (2026-12-16, fino ~16:20 UTC)

| Voce | Valore |
|---|---:|
| Render RenderingGen | 974 |
| Frame renderizzati | 51.961 |
| Tempo totale di corsia | 42.965 s = **11,93 ore-corsia** |
| Wall stimato su 2 corsie | **~6 h** |
| Tempo medio per render | 44,1 s |
| `mean_frame_ms` | 40–77 ms |
| GPU-Util | ~40% (media) |
| Host | 72% idle |
| Durata `VOICEOVER` di `malanga_02` | 2.341 s su 2.593 s totali (39 min) |
| TTS / `AUDIO_COMPILE` / `remote_final_job` | 22 s / 100 s / 150 s |
| Render per episodio | 83 (40 narrazione + 44 clip − 1) |
| Overlay e testi per clip | 15 overlay + 6 `text_run` di sottotitoli con shadow blur |

Il tempo non è nella coda: la coda è il ticket 02. Qui il tempo è **dentro
il frame**: il render di ogni clip ricostruisce ogni frame testi, ombre,
maschere e layer che non cambiano per 30–120 frame.

## Evidenza nel codice (dal ticket 17, verificata)

- `Chronon3d/src/render_graph/executor/node_executor.hpp:55-62`:
  `node_output_is_persistently_cacheable` esclude tutte le superfici GPU.
- `Chronon3d/src/render_graph/nodes/text_run/text_run_draw.cpp:124-145`:
  `TextStrokeMode::Vector` salta `gpu_text_prepared_cache`.
- `Chronon3d/src/render_graph/nodes/effect_stack_node_native_detail.cpp:605-735`:
  `DropShadow` = 9 superfici full-res + 13 pass GPU per frame.
- `Chronon3d/src/render_graph/nodes/mask_node.cpp:102-152`:
  maschera `rounded-rect` rifatta ogni frame (alloc, clear, cos/sin CPU,
  fill, matte, release).
- `Chronon3d/src/render_graph/nodes/effect_stack_node.cpp:284-453`:
  post-process non fuso; `pixel_program_pointwise.comp` esiste ma ha 0
  chiamanti.
- Già fatto e da NON rifare: riuso della surface CUDA importata
  (`vulkan_cuda_frame_importer.cpp`), blur half-res di default, chiave
  rounded calcolata prima del crop (`source_node_native_image.cpp`).

## Passo 0 — baseline per-pass su un `clip.render` reale (obbligatorio)

Prendere il piano di una clip di oggi con 15 overlay + 6 testi. Il piano è
il `plan.json` sigillato con `plan_sha256` prodotto dal compilatore
localizzato; il render avviene via Chronon CLI. Comandi:

```bash
cd <repo Chronon3d>
# 1) individuare l'ultimo piano di una clip reale e il suo path
ls -t /var/tmp/pipelinegen/localization/*.plan.json 2>/dev/null | head -5
# (in alternativa: grep del plan_sha256 nel log renderinggen per la clip)

# 2) render con timing GPU per-pass
CHRONON3D_DIAG_IMPORT=1 \
  build/chronon/linux-video-release/bin/chronon3d_cli render <plan.json> \
  -o /tmp/chronon-clip-baseline.mp4 --benchmark-all --report
```

Dal sidecar JSON v2 estrarre e scrivere nel ticket:

- `job.gpu.pass_breakdown_ms` per ogni `GpuPassKind` (`blur`, `composite`,
  `affine_transform`, `text_run`, `mask`, `color_adjust`, …);
- numero di passi per frame per tipo;
- tempo CPU per nodo (`SourceNode` con `radius > 0`, `MaskNode`);
- `summary.mean_frame_ms`, `summary.render_ms`.

**Decisione:** si applica il Passo 1 solo ai tipi di nodo che il Passo 0
dimostra > 5% del tempo frame. Se `text_run` + `shadow` + `mask` non
superano il 5% sul piano reale, il ticket si chiude con la misura allegata
e non si scrive codice di cache.

## Passo 1 — cache GPU job-persistent per sotto-alberi statici

In `Chronon3d`, una cache bounded con vincolo di vita del job:

- budget rigido **128 MB**, eviction LRU;
- chiave `static_layer_key = hash(node_kind, resolved_geometry, style_params,
  input_content_digest, frame_range)`;
- invalidazione a fine job e al cambio di `plan_sha256`;
- kill-switch `CHRONON3D_STATIC_LAYER_CACHE=0` (default ON solo dopo la
  verifica di parità).

Ordine di applicazione guidato dal Passo 0:

1. **`TextRunNode` statico** (cue in hold per 30–120 frame): una sola
   superficie renderizzata per tutto l'hold. Abilitare
   `gpu_text_prepared_cache` anche per `TextStrokeMode::Vector`; la chiave
   include font, size, testo, style hash, colore e spessore stroke.
2. **`DropShadow` su card statiche**: 1 esecuzione per card invece di
   13 pass × 50.400 frame; si invalida quando la card esce dalla finestra.
3. **Maschera `rounded-rect`**: due strade, scelta dal `VkQueryPool` del
   Passo 0:
   - A. shader compute analitico SDF (1 pass, 0 allocazioni);
   - B. coverage surface in cache per `(w, h, rect, radius)`.
   Tenere quella misurata più veloce, non quella assunta.
4. **Fusione pointwise** solo se il Passo 0 mostra `ColorAdjust`/post-process
   > 5%: estendere `pixel_program_pointwise.comp` con `Noise` e `Scanlines`
   e fondere sequenze contigue di effetti pointwise in `effect_stack_node.cpp`.
   Non creare un mega-shader con branch dinamici.

Per ogni voce: un commit separato e un flag di rollback.

## Passo 2 — verifica e misura

```bash
cd <repo Chronon3d>
cmake --preset linux-video-test && cmake --build --preset linux-video-test
ctest --test-dir build/chronon/linux-video-test --output-on-failure \
  -R "text_run|shadow|mask|effect_stack|timing_sidecar|pixel_program_pointwise|blur_half_res"
```

- Stesso `plan.json` prima/dopo: `mean_frame_ms` e `render_ms` in diminuzione,
  nessun cambiamento di PSNR/SSIM oltre la soglia di parità concordata
  (nessun artefatto su testo o ombre).
- `cuda_import_surface_reuses` e contatori `VkQueryPool` registrati nel
  ticket.
- Nessun `VK_ERROR_OUT_OF_DEVICE_MEMORY`; VRAM di picco sotto il budget
  hard (`CHRONON_VRAM_HARD_LIMIT_MB=12288`).
- End-to-end: 5 clip reali (o un episodio) con lo stesso payload; confrontare
  `clip.render.localization.completed` (`render_ms` puro, non `total_ms` che
  include la coda) e la durata dello stage `VOICEOVER`.

## Passo 3 — se la cache non basta: decisione sul paradigma

Solo se, dopo il Passo 2, il tempo per frame resta dominato dai sottotitoli
statici:

- spostare il burn dei **soli sottotitoli** in una passata unica sul video
  finale (libass/ffmpeg o il piano unico del ticket 04), lasciando a Chronon
  gli overlay animati;
- prerequisiti: ASS con timestamp assoluti per episodio, stesso style hash,
  parità visiva sul testo, percorso canonico NVENC/remux già certificato
  (ticket 02 del 2026-12-09).
- Questa strada si decide con il ticket 04, non da sola.

## Criteri di accettazione

- [ ] Passo 0 eseguito su un `clip.render` reale e numeri per-pass scritti
      nel ticket.
- [ ] Implementata la cache (o la fusione) per il tipo di nodo che il
      Passo 0 indica come primo spreco.
- [ ] Parità visiva verificata sullo stesso piano; test Chronon verdi.
- [ ] Batch di 5 clip reali: `mean_frame_ms` ridotto ≥ 30% sullo stesso
      piano (oppure chiusura motivata se il Passo 0 non giustifica codice).
- [ ] Nessun OOM, VRAM nel budget, kill-switch documentato e provato.

## Verifica

```bash
# tempo per-frame di una clip reale dal log renderinggen (puro frame time)
journalctl -u renderinggen-worker --since '10 minutes ago' --no-pager -o cat \
 | grep -o 'mean_frame_ms=[0-9.]*\|elapsed_ms=[0-9.]*' | tail -40
```

## Rischi e rollback

- **VRAM**: la cache statica senza limite esaurisce i 16 GB della A4000;
  budget LRU 128 MB e eviction a fine job.
- **Tearing/artefatti**: cachare solo sotto-alberi immutabili con lo stesso
  digest di input; fence per submit serial; mai nodi animati.
- **Chiave incompleta** (manca colore/stroke/finestra) → frame sbagliato;
  hash di tutti i campi di stile e test di determinismo.
- **Rollback**: `CHRONON3D_STATIC_LAYER_CACHE=0` e
  `CHRONON3D_FUSE_POINTWISE=0`; nessun dato viene cancellato.
