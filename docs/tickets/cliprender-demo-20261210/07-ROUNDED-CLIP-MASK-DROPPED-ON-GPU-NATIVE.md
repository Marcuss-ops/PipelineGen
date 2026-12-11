# 07 — Il clip non viene davvero tagliato: `clip_radius_px` perso sul lane GPU native

**Data:** 2026-12-10
**Priorità:** P1 (difetto visivo certificato in produzione; il payload sembra
corretto ma il renderer ignora la maschera)
**Area:** `clip.render` → RenderingGen → Chronon, lane
`full_graph_native` / `surface_handoff_path=direct`
**Stato:** **RISOLTO** il 2026-12-10. Maschera applicata sul device, nessun
readback, nessun post-process. Evidenze in §0.

---

## 0. Risoluzione (2026-12-10)

### 0.1 Causa reale

Il nodo maschera **era** nel grafo e veniva eseguito su ogni frame
(`pass_counts.matte = 386`). Il difetto era dentro `MaskNode::execute`: per
applicare la maschera il nodo scaricava la surface su CPU e, sul lane
`surface_handoff_path=direct`, il download non è disponibile. Il ramo di
fallimento **restituiva l'input non mascherato** senza errore: da qui gli
angoli quadrati, silenziosi, su un job `SUCCEEDED`.

### 0.2 Fix implementato (Chronon)

| File | Modifica |
|---|---|
| `include/chronon3d/render_graph/render_backend_surface_api.hpp` | nuovo op virtuale `mask_rounded_rect_surface(destination, source, coverage, center_x, center_y, half_w, half_h, radius, feather, inverted)` |
| `src/render_graph/render_backend.cpp` | default `UnsupportedCapability` per l'op |
| `include/chronon3d/backends/vulkan/vulkan_backend.hpp` + `src/backends/vulkan/vulkan_backend_surface_api_effects_private.cpp` | override via `run_batched_surface_op` |
| `src/backends/vulkan/vulkan_backend_impl.hpp` + `vulkan_backend_operations_color_private.cpp` | `Impl::mask_rounded_rect`: clear coverage → `fill_polygon` (kind 10 di `fill_rect.comp`, `ramp=feather`) → `matte(..., inverted)`; helper `rounded_box_outline` / `append_corner_arc` |
| `include/chronon3d/render_graph/nodes/mask_node.hpp` + `src/render_graph/nodes/mask_node.cpp` (nuovo) | `execute` out-of-line, `apply_native_mask`, **fail-closed** se il download fallisce; warning una-tantum sul fallback CPU |
| `src/render_graph/CMakeLists.txt` | aggiunto `nodes/mask_node.cpp` |
| `src/compiler/graph_builder/passes/graph_builder_layer_passes.cpp` | log `[mask-pass]` per le maschere video |
| `tests/backends/test_vulkan_rounded_mask.cpp` + `tests/shader_abi_tests.cmake` | test GPU `chronon3d_vulkan_rounded_mask_tests` (4 angoli + centro + inversione, e `stats().readback_calls` invariato) |

La maschera è **analitica e sul device**: la coverage poligonale viene
rasterizzata dal kernel `fill_rect.comp` già esistente (nessun nuovo shader) e
applicata con il `matte` esistente. Nessun readback: `gpu_cpu_pixel_readback_bytes = 0`.

### 0.3 Build e deploy

```
./build-fast.sh video-dev      -> 745/745 target, 0 errori
binario: .tmp/chronon-builds/linux-video-fast-dev/apps/chronon3d_cli/chronon3d_cli
SHA-256 (build 2026-12-10): 4bf0c4620782c9d6eaee996217dee63f18ff5ea0de637076a77e1639ef4b1199
SHA-256 (installato/verificato): dd7a2519fde40e000b145e3c9ec6bd43634ef6f31dab06c5847c3471169e51bc
commit sorgente: 41b605b00 (Chronon3d, pushato su origin/main il 2026-12-11)
backup:  /usr/local/bin/chronon3d_cli.prev-20261210 (SHA beea98a4…)
restart: systemctl restart chronon3d chronon3d-b -> entrambi active
```

### 0.4 Verifica end-to-end (payload demo reale)

Render nuovo (la cache per `plan_sha256` è stata aggirata, vedi ticket 11):

| Campo | Valore |
|---|---|
| Parent job | `job_1796929118200221353_99eca1fd` |
| Child (settle) | `job_1796929119286179803_e167b4c9` |
| `plan_sha256` | `b2b9671bc1db0982f878dff26894e0d84714db7eecd0f418c1f1c515a1d18957` |
| Asset | `cliprender_aa61cefe1482fb56df6bfe8e` |
| Byte | 2.362.418 |
| SHA-256 | `943d63032f08a1e9ab8f627a66af2b81cc8c0caa0bd3ad57a5674fd564fc14a2` |
| Formato | H.264 1920×1080 24 fps, AAC stereo, 8,041667 s |
| `gpu_readback_bytes` | **0** |
| `gpu_upload_bytes` | 17.397.864 |
| `nv12_to_rgba_frames` | 386 (lastra + clip) |

Log del daemon (con diagnostica attiva, per la sola verifica):

```
[mask-native] frame=0 1920x1080 mask=2 radius=35.294 feather=1.176 applied on device
... 193 frame ...
```

`radius=35.294` = 30 px display / 0.85 di `foreground_scale_percent`: la
maschera è in coordinate della surface sorgente, come deve essere.

### 0.5 Misura dei pixel (frame a 1,5 s)

Bordo sharp misurato riga per riga sul lato sinistro della clip (box
`x=144..1776`, `y=81..999`, radius 30, centro arco `(174,111)`):

| y | bordo misurato | arco teorico `174 − √(900 − (111−y)²)` |
|---|---|---|
| 81 | 167 | 174 (inizio arco) |
| 84 | 159 | 159,5 |
| 88 | 153 | 153,4 |
| 92 | 150 | 150,8 |
| 96 | 147 | 148,0 |
| 100 | 145 | 146,1 |
| 104 | 144 | 144,8 |
| 108 | 143 | 144,1 |
| 111 | 143 | 144,0 |
| 112+ | 143 | 144 (bordo rettilineo) |

Scarto ≤ 1 px su tutte le righe: è l'arco da 30 px, non un rettangolo. Il
pixel `(144,81)` è lastra sfocata, `(174,81)` è video, il bordo rettilineo
riprende a `x=143` sotto l'arco. Controllo visivo su ritaglio 6× del corner:
angolo arrotondato e antialiasato, nessun bordo disegnato.

### 0.6 Conseguenze

- Il post-process ffmpeg è **rimosso**: il file consegnato è l'artefatto
  certificato `cliprender_aa61cefe1482fb56df6bfe8e`.
- Il file su Drive è stato sostituito con l'artefatto nativo (vedi §7).
- Due difetti collaterali scoperti durante la verifica hanno un ticket:
  [10](10-MASK-APPLY-LOG-CELATO-DIETRO-DIAG.md) (log di successo dietro la
  diagnostica) e [11](11-CACHE-PLAN-SHA-BLOCCA-RERENDER.md) (la cache per
  piano impedisce il re-render dopo un fix).

---

## 1. Sintomo

Con questo `source_frame`:

```json
"source_frame": { "clip_radius_px": 30 }
```

e `output.foreground_scale_percent: 85`, il video renderizzato ha i quattro
angoli **quadrati**. Non c'è maschera arrotondata: il bordo del clip è un
rettangolo perfetto. Con `background.mode: none` il difetto si mimetizza sul
nero; con `background.mode: blur_source` si vede benissimo: la clip resta un
quadrato netto sopra la lastra sfocata, invece di avere gli angoli tagliati e
trasparenti.

Il vecchio “bordo bianco” non era una vera cornice arrotondata: era una plate
disegnata dietro un video quadrato. Togliendo la plate, il video resta quadrato.
Questo è esattamente ciò che l'utente ha segnalato: “non è davvero tagliato il
bordo del video”.

## 2. Impatto

- `clip_radius_px` è parte del contratto pubblico del payload e viene
  validato, fingerprintato, sigillato e mappato fino al piano Chronon. Oggi
  però non ha effetto sul render di produzione.
- Qualsiasi card che si affidi a `clip_radius_px` senza un `border` ottiene
  angoli quadrati. Un `border` può mascherare il difetto solo illusoriamente,
  perché è la plate arrotondata a disegnare l'angolo, non la clip.
- Il difetto è **silenzioso**: il job finisce `SUCCEEDED`, il contratto
  `VELOX_ASSEMBLY_READY_V1` passa, nessun warning. Serve un test visivo per
  accorgersene.

## 3. Evidenze raccolte

### 3.1 Il payload e il piano sigillato hanno il radius

Job di prova (variante `rounded-black`, solo `clip_radius_px: 30`, nessun
bordo):

- job PipelineGen (child settle): `job_1796920651053825501_2ea676f8`
- job RenderingGen: `job_1796920649920245012_fd36369f`
- asset prodotto: `cliprender_950e75c6b601b71e4b04c2cf`
- `documents/*.json` e `/api/jobs/<child>/full` riportano:

```json
"source_frame": { "clip_radius_px": 30 }
```

### 3.2 RenderingGen riceve il radius

Il job RenderingGen è interrogabile dalla queue:

```bash
curl -sS http://127.0.0.1:8081/jobs/job_1796920649920245012_fd36369f \
  | jq '.render_plan.source_frame, .render_plan.foreground_scale_percent'
# { "clip_radius_px": 30 }
# 85
```

### 3.3 Il piano Chronon compilato ha `radius: 30`

Compilando **lo stesso** `render_plan` con `overlay.CompileSemantic` si ottiene:

```json
{
  "id": "source",
  "type": "video",
  "radius": 30,
  "scale": [0.85, 0.85],
  "position": [-960, -540]
}
```

Quindi il lowering RenderingGen non perde il campo. Il problema è a valle.

### 3.4 Il render di produzione usa il lane native/direct

Dal timing sidecar del job (`artifact.chronon_telemetry.job`):

```
execution_path:                 full_graph_native
execution_reason:               required_gpu_native_full_graph
surface_handoff_path:           direct
video_decode_native_surface_frames: 193
video_decode_software_frames:       0
gpu_upload_video_bytes:             0
pass_counts.matte:                  386
```

La sorgente viene decodificata su una surface GPU native (NVDEC) e composta
direttamente, senza upload RGBA della clip. La maschera arrotondata non arriva
sulla surface visibile.

### 3.5 Misura dei pixel sul frame finale

Frame a 1,5 s di `cliprender_52769cdda131fe0bef8d5328` (blur + radius 30),
1920×1080. Il box clip inizia a `x=144`, `y=81` (85% di 1920×1080, centrato).
Con radius 30 il bordo sharp dovrebbe spostarsi da `x=174` a `y=81` fino a
`x=144` a `y=111`. Misurando il gradiente lungo x per ogni riga:

```
y=85  -> x=143
y=90  -> x=143
y=100 -> x=143
y=110 -> x=143
y=115 -> x=143
```

Il bordo resta a `x=143` per tutte le righe: nessun arco, nessuna maschera.

### 3.6 Controllo di controllo: Chronon da solo arrotonda

Un piano Chronon v2/v3 minimale, 640×360, `scale: [0.85,0.85]`,
`position: [-320,-180]`, `radius: 68`, renderizzato con
`chronon3d_cli --backend software` e con `--backend vulkan` (lane non-native),
produce angoli neri arrotondati:

```
(48,27) -> nero
(60,40) -> nero
(80,60) -> contenuto video
```

Lo stesso piano a 1920×1080 con `--gpu-hot-path-mode require_gpu_native`
fallisce prima del render con:

```
GPU_NATIVE_REQUIRED: decoder returned CPU frame without native GPU surface
```

nel processo CLI. La produzione, che ha il daemon GPU caldo, riesce a usare la
surface native — ed è lì che la maschera sparisce. Questo esclude
decoder/validator/lowering e punta al compositing della surface native.

### 3.7 Secondo sintomo: anche la shadow senza bordo sparisce

Le varianti:

- `cliprender_950e75c6b601b71e4b04c2cf` — “clip flottante”: shadow
  0.75/48/20 + `clip_radius_px: 22`, nessun bordo;
- `cliprender_950e75c6b601b71e4b04c2cf` — “rounded black”: solo
  `clip_radius_px: 30`, nessun bordo.

hanno **lo stesso content hash** (`01007b13…`) e lo stesso asset ID, pur avendo
plan SHA diversi (`87b94f…` vs `848fa2…`). Non è una cache hit: entrambi i job
hanno `phase=rendered`. Significa che né il radius né la shadow attaccata alla
clip sono stati disegnati. La shadow funziona solo quando esiste una plate
(`style.background`) a cui agganciarsi. È lo stesso difetto di fondo: gli
attributi della clip vengono ignorati quando la clip è sulla lane native.

## 4. Cosa NON è la causa

- **Non è il fingerprint/cache.** `fingerprint.go` include `SourceFrame` nel
  blocco `Output`; i due job hanno `phase=rendered`, plan SHA diversi e nessun
  `render_reused`. Il content hash identico è la prova che i pixel sono
  identici, non che la cache ha riusato un artefatto.
- **Non è il mapper PipelineGen.** `clip_plan_mapper.go` proietta
  `source_frame` verbatim e il job RenderingGen lo contiene.
- **Non è `applyFrameTreatment`.** `semantic_frame.go` imposta
  `layer.Radius = clipRadius`; il piano compilato ha `radius: 30`.
- **Non è il prepared package.** `render_plan_preparation.cpp` valida solo
  plan_id, kind, asset e text; non ricostruisce i layer e non tocca `radius`.
- **Non è il decoder Chronon.** Il decoder legge `radius` da
  `render_plan_decoder_layer_fields.cpp`; il test C++ “media background card
  and video radius lower into plate plus corner mask” passa e il render
  software/vulkan non-native arrotonda.

## 5. Causa probabile

`render_plan_compiler_scene_materializers.cpp` crea correttamente un
`MaskType::RoundedRect` e chiama `builder.mask_composite(rounded)` per un layer
video con `radius > 0`. Sul lane **GPU native** la clip non viene campionata
come texture RGBA: viene consegnata come surface YUV nativa
(`surface_handoff_path=direct`, `gpu_upload_video_bytes=0`). Il compositore
native applica la trasformazione e il blending, ma **non applica la maschera**
del layer (o la applica come rettangolo pieno). Il pass `matte` esiste
(`pass_counts.matte=386`, 2 layer × 193 frame), quindi il nodo matte viene
eseguito, ma il suo input non è la maschera arrotondata della clip: è una
matte/plate diversa. Da verificare con un trace GPU, ma tutti gli indizi
convergono su questo punto.

Il commento nel materializer dice già che `mask_enabled` deve far fallire
`DirectYUV` e ripiegare sul “faithful graph lane”. La stessa regola non è
applicata al nuovo handoff **native surface**: il piano viene classificato
`full_graph_native` e la maschera viene persa.

## 6. Fix completo, passo per passo

### Passo 1 — Riprodurre in un test GPU

Aggiungere un test in `Chronon3d/tests/` (C++/doctest) che:

1. usa una sorgente H.264 1920×1080 decodificabile da NVDEC;
2. costruisce un piano con un solo layer video:
   `size [1920,1080]`, `scale [0.85,0.85]`, `position [-960,-540]`,
   `radius 30`;
3. forza `--gpu-hot-path-mode require_gpu_native` e verifica che il render
   arrivi a `execution_path=full_graph_native`;
4. campiona il frame 0:
   - `pixel(144, 81)` deve essere il colore di sfondo (nero/trasparente);
   - `pixel(174, 81)` deve essere contenuto video;
   - il bordo sharp a `y=111` deve trovarsi a `x≈144`;
5. fallisce se il bordo resta a `x=144` a `y=81` (angolo quadrato).

Se il test non può usare NVDEC in CI, aggiungere un test GPU “opt-in” con
`CHRONON_REQUIRE_NVDEC=1` e farlo girare sul runner con GPU. Il test software
già esistente non copre questo lane.

### Passo 2 — Rendere la maschera obbligatoria sul lane native

In `Chronon3d/src/render_plan/render_plan_compiler_scene_materializers.cpp`,
dove viene creato il `Mask rounded` per il video con `radius > 0`:

- esporre sul nodo video un flag `requires_rgba_mask` (o equivalente) quando
  `mask.enabled()`;
- nel selettore del lane (`full_graph_native` vs faithful RGBA), trattare
  `requires_rgba_mask` come `mask_enabled`: la surface native non può essere
  consegnata “direct” se il layer ha una maschera non rettangolare;
- in alternativa, se il compositore native può applicare la maschera, passargli
  `MaskType::RoundedRect`, `size`, `radius`, `feather` e `pos` e applicarla
  nello stesso pass della clip, prima della trasformazione di layer. La maschera
  è già in pixel space della sorgente; non va riscalata due volte.

Il criterio: il pixel shader che campiona la surface YUV deve moltiplicare
l'alpha per la coverage della maschera arrotondata, esattamente come fa il
path RGBA. Se non è possibile senza un readback, il piano deve ripiegare sul
lane RGBA (costo: un upload per frame, ma correttezza prima delle performance).

### Passo 3 — Fail closed, non silenzioso

Aggiungere un flag di capability `video.rounded_mask` e farlo verificare al
preflight. Se il lane scelto non lo supporta:

- `Auto`: ripiega sul lane che lo supporta e registra
  `execution_downgrade_count++` con motivo `video_rounded_mask`;
- `require_gpu_native` / `require_direct_yuv`: fallisce con
  `GPU_NATIVE_REQUIRED: video rounded mask unsupported on native surface`
  invece di produrre angoli quadrati.

Oggi il job sceglie `required_gpu_native_full_graph` e non ha modo di sapere
che la maschera verrà ignorata. Il preflight deve rifiutare la combinazione
prima di consumare GPU.

### Passo 4 — Test di regressione cross-repo in RenderingGen

Dopo `CompileSemantic`, in `processor` o in un test di integrazione:

1. verificare che per ogni layer video con `source_frame.clip_radius_px > 0`
   il layer abbia `Radius == clip_radius_px` (o il valore concentrico
   calcolato con il bordo);
2. dopo il render, campionare i quattro angoli del primo frame e verificare
   che il pixel all'angolo esatto sia il background/plate, non il video;
3. fallire il job con un errore esplicito
   `clip.render: rounded mask requested but corners are square` se il
   campione non corrisponde.

Questo è il guard che avrebbe fermato la demo: il contratto di output non
controlla i pixel degli angoli.

### Passo 5 — Ricostruire e riavviare

```bash
cd Chronon3d
./build-fast.sh                 # o il target canonico del repo
sudo install -m 0755 build/.../chronon3d_cli /usr/local/bin/chronon3d_cli
sudo systemctl restart chronon3d chronon3d-b   # o i nomi reali delle unit
```

Poi ri-renderizzare la demo con il payload aggiornato e verificare:

```bash
# il job deve riportare execution_path=full_graph_native
# e i quattro angoli devono mostrare la plate sfocata
```

### Passo 6 — Rimuovere il workaround

Solo dopo che il render nativo produce gli angoli arrotondati, eliminare il
post-process ffmpeg dalla pipeline della demo e usare direttamente l'artefatto
`cliprender_*` certificato.

## 7. Workaround rimosso (storico)

> **Stato:** rimosso il 2026-12-10. Il file su Drive ora è l'artefatto nativo
> `cliprender_aa61cefe1482fb56df6bfe8e` (SHA-256 `943d6303…`), senza
> post-process. Il comando qui sotto resta come traccia di ciò che è stato
> fatto prima del fix.

Il file consegnato è stato prodotto dall'artefatto
`cliprender_52769cdda131fe0bef8d5328` (blur 28 px, zoom 1.06, radius 30) con
una maschera arrotondata applicata in post-produzione. La maschera copre solo
i quattro triangoli d'angolo del box clip (1632×918 a `x=144, y=81`), con
radius 30 e antialiasing 4×; i triangoli vengono riempiti con una versione
sfocata del frame, così gli angoli mostrano la lastra e non il video.

Comando (estratto):

```bash
# corner_mask.png: bianco solo nei quattro triangoli esterni al rounded-rect
ffmpeg -i cliprender_blur.mp4 -loop 1 -i corner_mask.png \
  -filter_complex "[0:v]format=yuv420p,gblur=sigma=28[blur];\
[0:v]format=yuv420p[orig];[1:v]format=gray[m];\
[orig][blur][m]maskedmerge=planes=1[v]" \
  -map "[v]" -map 0:a -t 8.041667 \
  -c:v libx264 -crf 20 -preset medium -pix_fmt yuv420p \
  -c:a copy -movflags +faststart out.mp4
```

Il workaround non è la soluzione: non corregge il renderer e non è
certificato dal contratto. Serve solo a consegnare la resa richiesta mentre il
fix nativo viene implementato.

## 8. Criteri di accettazione

1. Un render `clip.render` con `source_frame.clip_radius_px: 30`,
   `foreground_scale_percent: 85`, `background.mode: blur_source` produce
   angoli realmente arrotondati, senza bordo disegnato.
2. Il pixel `(144, 81)` del frame è la plate sfocata, non il video;
   il pixel `(174, 81)` è video; il bordo sharp a `y=111` è a `x≈144`.
3. Il job riporta il lane usato e, se la maschera non è supportata, fallisce
   con un errore esplicito invece di produrre un quadrato.
4. Il test GPU di regressione passa sul runner con NVDEC.
5. La demo può essere ri-renderizzata senza il post-process ffmpeg e
   l'artefatto certificato ha gli angoli arrotondati.

### 8.1 Esito dei criteri

| # | Criterio | Esito |
|---|---|---|
| 1 | Angoli arrotondati senza bordo disegnato | **PASS** — arco 30 px misurato, scarto ≤ 1 px |
| 2 | `(144,81)` = plate, `(174,81)` = video, bordo a `x≈144` a `y=111` | **PASS** |
| 3 | Il job dichiara il lane e fallisce se la maschera non è supportata | **PASS** — `[mask-native] applied on device`; il fallimento ora è fail-closed |
| 4 | Test GPU di regressione verde | **PASS** — `ctest -R '^chronon3d_vulkan_rounded_mask_tests$'` → `Test #29 ... Passed 3.41 sec`, 1/1 (vedi §0.7) |
| 5 | Demo ri-renderizzata senza post-process, artefatto certificato arrotondato | **PASS** — `cliprender_aa61cefe1482fb56df6bfe8e`, Drive `1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU` |

### 0.7 Test GPU di regressione

Il build `video-dev` di produzione ha `CHRONON3D_BUILD_TESTS=OFF`, quindi il
test va compilato in una configurazione con i test. Comandi eseguiti:

```bash
cd Chronon3d
cmake --preset linux-video-fast-dev -B .tmp/chronon-builds/linux-video-fast-dev \
  -DCHRONON3D_BUILD_TESTS=ON \
  -DVCPKG_MANIFEST_FEATURES="cli;blend2d;text;vulkan;tests;ipc;native-ffmpeg"
cmake --build .tmp/chronon-builds/linux-video-fast-dev \
  --target chronon3d_vulkan_rounded_mask_tests -j 14
ctest --test-dir .tmp/chronon-builds/linux-video-fast-dev \
  -R '^chronon3d_vulkan_rounded_mask_tests$' --output-on-failure
```

Esito:

```
1/1 Test #29: chronon3d_vulkan_rounded_mask_tests ...   Passed    3.41 sec
100% tests passed, 0 tests failed out of 1
```

Attenzione: aggiungere la feature vcpkg `tests` cambia l'hash della toolchain
e forza un rebuild completo della build dir (625 target, ~25 min su questa
macchina). La build dir della produzione
(`.tmp/chronon-builds/linux-video-fast-dev`, symlink
`build/chronon/linux-video-fast-dev`) è rimasta con `CHRONON3D_BUILD_TESTS=ON`
ma il daemon usa il binario installato in `/usr/local/bin/chronon3d_cli` e gli
shader della stessa dir, quindi non è stato necessario ricostruire. Per
tornare alla configurazione documentata: riconfigurare con
`-DCHRONON3D_BUILD_TESTS=OFF -DVCPKG_MANIFEST_FEATURES="cli;blend2d;text;vulkan;ipc;native-ffmpeg"`
e ricostruire (altro rebuild completo).

## 9. Riferimenti

- Payload demo:
  `refactored/ops/jobs/albano-romina-demo-20261210/albano-romina-sub-bg-grid-demo.json`
- Mapper:
  `refactored/internal/platform/renderinggen/clip_plan_mapper.go`
  (`mapSourceFrame`)
- Lowering card:
  `RenderingGen/renderinggen/internal/overlay/semantic_frame.go`
  (`applyFrameTreatment`)
- Maschera video:
  `Chronon3d/src/render_plan/render_plan_compiler_scene_materializers.cpp`
  (blocco `authored_radius`, `builder.mask_composite`)
- Test contratto card:
  `Chronon3d/tests/c_abi/test_prepared_render_plan.cpp`
  (“media background card and video radius lower into plate plus corner mask”)
- Job di prova:
  `job_1796920649920245012_fd36369f`
  (`http://127.0.0.1:8081/jobs/job_1796920649920245012_fd36369f`)
- Asset blur di partenza:
  `cliprender_52769cdda131fe0bef8d5328`
- Asset finale **nativo** (consegnato): `cliprender_aa61cefe1482fb56df6bfe8e`,
  SHA-256 `943d63032f08a1e9ab8f627a66af2b81cc8c0caa0bd3ad57a5674fd564fc14a2`,
  Drive `1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU`.
- Asset finale post-process (superato, rimosso da Drive):
  SHA-256 `c417d8f1057e57e4ba7ebe016a1cdef34442d08839a7d1f0816d6fe26a1f6e54`,
  Drive `12q4PiYWWcx_-pG7PBWcVAN_cm5Pk6NWR`.
