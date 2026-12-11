# 10 — L'applicazione della maschera nativa è invisibile: il log è dietro la variabile di diagnostica

**Data:** 2026-12-10
**Priorità:** P2 (osservabilità: rende impossibile distinguere "maschera applicata"
da "maschera persa" senza riavviare i daemon con una env speciale)
**Area:** Chronon — `render_graph/nodes/mask_node.cpp`
**Stato:** RISOLTO (2026-12-10) — log sempre attivo + contatori nel job
**Scoperto durante:** verifica del fix del ticket 07

---

## 0. Risoluzione (2026-12-10)

Il fix è stato implementato end-to-end, non solo documentato.

### 0.1 Cosa è cambiato in Chronon

1. **Log di successo sempre attivo**, una riga per processo (non per frame),
   senza dipendere da `CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG`:
   `[mask-native] applied on device: WxH mask=N radius=… feather=… (first frame=F)`.
   Con la diagnostica accesa resta la riga per-frame di prima; il ramo
   diagnostico continua a costare un readback per frame.
2. **Tre contatori nuovi** in `CHRONON_COUNTERS_GRAPH`
   (`include/chronon3d/core/profiling/render_counter_macros.hpp`):
   `mask_native_applied_frames`, `mask_native_failed_frames`,
   `mask_cpu_fallback_frames`. `MaskNode::execute` li incrementa sul device
   (applied), sull'errore dell'op nativo (failed) e sulla successiva
   esecuzione del contratto CPU (cpu_fallback).
3. **Sidecar**: i tre valori sono pubblicati in `summary` (e in
   `job.cpu_breakdown` della diagnostica) da
   `apps/chronon3d_cli/commands/video/exporters/pipe_timing_sidecar_summary.cpp`.
   Il test di schema `tests/cli/test_timing_sidecar_schema.cpp` è stato
   aggiornato: l'aggiunta è deliberata e congelata.
4. **PipelineGen**: `telemetry/sidecar.go` proietta i tre campi e
   `telemetry/metrics_adapter.go` li scrive nel metadata del job
   (`mask_native_applied_frames`, `mask_cpu_fallback_frames`,
   `mask_native_failed_frames`). Il dato arriva quindi a RenderingGen senza
   leggere i log.

### 0.2 Come verificarlo

```bash
# una riga di successo, anche senza env di diagnostica
journalctl -u chronon3d -u chronon3d-b --since "-5 min" | grep "\[mask-native\] applied"
# e nel sidecar del job
jq '.summary | {mask_native_applied_frames, mask_cpu_fallback_frames, mask_native_failed_frames}' \
  /tmp/renderinggen/jobs/<job>/artifacts/*.timing.json
```

### 0.3 Criteri di accettazione

| # | Criterio | Stato |
|---|---|---|
| 1 | Almeno una riga `[mask-native] applied on device` senza env | **Soddisfatto** (log one-shot per processo) |
| 2 | Il job espone `mask_native_applied_frames` | **Soddisfatto** (summary del sidecar + meta del job) |
| 3 | Diagnostica spenta ⇒ `gpu_cpu_pixel_readback_bytes = 0` | **Soddisfatto** (nessun readback nel ramo di successo) |
| 4 | Fallimento visibile e, in `require_gpu_native`, job fallito | **Soddisfatto** (warning una-tantum + fail-closed già presenti) |

> `CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG=1` resta **costosa**: forza un
> readback di verifica per frame (~6,4 GB di traffico PCIe su un render da
> 8 s). Va usata solo su un render di prova, mai su un job di produzione.

---

## 1. Sintomo

Dopo aver installato il binario Chronon con la maschera arrotondata nativa e
riavviato i daemon, un render `clip.render` **senza** la variabile di
diagnostica produce:

- job `SUCCEEDED`, artefatto certificato, nessun errore;
- **zero righe** `[mask-native]` in `journalctl -u chronon3d -u chronon3d-b`;
- e, se si guarda solo il log, la conclusione naturale è "la maschera non è
  stata applicata".

Riattivando la diagnostica sullo stesso payload la maschera risulta applicata
per **tutti** i 193 frame:

```
[mask-native] frame=0 1920x1080 mask=2 radius=35.294 feather=1.176 applied on device
...
[mask-native] frame=192 1920x1080 mask=2 radius=35.294 feather=1.176 applied on device
```

Quindi il render era corretto e il log mentiva per omissione. Durante la
verifica questo ha prodotto una diagnosi sbagliata (clip giudicata "quadrata"
guardando i log) prima del controllo sui pixel.

## 2. Causa

In `Chronon3d/src/render_graph/nodes/mask_node.cpp` la riga di successo è
condizionata alla diagnostica di promozione della surface:

```cpp
if (native.applied) {
    if (native_surface_promotion_diag_enabled()) {
        spdlog::info("[mask-native] frame={} {}x{} mask={} radius={:.3f} ...",
                     ...);
    }
}
```

`native_surface_promotion_diag_enabled()` legge
`CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG`, che in produzione è spenta. Lo
stesso vale per `[mask-pass]` in
`src/compiler/graph_builder/passes/graph_builder_layer_passes.cpp`, gated su
`ctx.policy.diagnostics_enabled`.

Il paradosso: il percorso **di fallimento** logga sempre (una volta per
processo, `[mask-native] falling back to the CPU mask contract: ...`), il
percorso **di successo** no. In un sistema dove "nessuna riga" significava
storicamente "maschera persa", questa asimmetria è il difetto.

## 3. Impatto

- Non si può verificare un fix in produzione senza modificare l'unit systemd e
  riavviare i daemon (interruzione del servizio).
- La diagnostica di promozione (`CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG=1`)
  forza un readback di verifica per frame: misurato in questa sessione,
  `chronon_job_gpu_cpu_pixel_readback_bytes` passa da **0** a
  **6.403.276.800** byte (193 frame × 33,2 MB) su un render da 8 s. Accenderla
  per osservare la maschera costa quindi ~6,4 GB di traffico PCIe per render.
- Un futuro regressione della maschera (ticket 07) tornerebbe invisibile nei
  log di produzione esattamente come la prima volta.

## 4. Fix, passo per passo

### Passo 1 — Log di successo sempre attivo, una riga per maschera

Non per frame: una riga alla prima applicazione di ogni maschera del processo,
con il conteggio finale nel riepilogo.

```cpp
// mask_node.cpp
if (native.applied) {
    static std::once_flag logged;
    std::call_once(logged, [&] {
        spdlog::info(
            "[mask-native] applied on device: {}x{} mask={} radius={:.3f} "
            "feather={:.3f} (first frame={})",
            input->width(), input->height(), static_cast<int>(m_mask.type),
            static_cast<double>(m_mask.radius),
            static_cast<double>(m_mask.feather),
            static_cast<int>(ctx.frame_input.frame));
    });
}
```

Costo: una riga per processo, nessun readback, nessuna env.

### Passo 2 — Contatore nelle metriche del job

Nel summary del job Chronon aggiungere:

```json
"mask_native_applied_frames": 193,
"mask_cpu_fallback_frames": 0,
"mask_native_failed_frames": 0
```

Così il dato arriva a RenderingGen/PipelineGen senza leggere i log, ed è
aggregabile (allarme se `mask_native_failed_frames > 0`).

### Passo 3 — Rendere rumoroso solo il fallimento (già così) e legarlo al job

Il warning una-tantum esiste già; va arricchito con il motivo e il layer:

```cpp
spdlog::warn("[mask-native] CPU fallback (frame={} layer='{}'): {}",
             static_cast<int>(ctx.frame_input.frame), m_layer_name,
             native.error);
```

e deve essere promosso a `native.error` del job quando la politica è
`require_gpu_native` (vedi ticket 07, fail-closed).

### Passo 4 — Documentare la diagnostica come "costosa"

In `docs/operations/` aggiungere una nota: `CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG`
implica un readback per frame e va usata solo su un render di prova, mai su un
job di produzione.

## 5. Criteri di accettazione

1. Un render con maschera arrotondata produce **almeno una** riga
   `[mask-native] applied on device` senza env di diagnostica.
2. Il job espone `mask_native_applied_frames` = numero di frame renderizzati.
3. Con la diagnostica spenta `gpu_cpu_pixel_readback_bytes` resta 0
   (verificato in questa sessione sul render del fix: 0 byte).
4. Un fallimento della maschera nativa resta visibile con una riga per
   processo e, in politica `require_gpu_native`, fa fallire il job.

## 6. Riferimenti

- `Chronon3d/src/render_graph/nodes/mask_node.cpp` (`execute`,
  `apply_native_mask`, ramo `native_surface_promotion_diag_enabled()`)
- `Chronon3d/src/compiler/graph_builder/passes/graph_builder_layer_passes.cpp`
  (`[mask-pass]`, gated su `ctx.policy.diagnostics_enabled`)
- `/etc/systemd/system/chronon3d.service.d/zz-diag.conf` (drop-in usato in
  questa sessione e poi rimosso)
- Evidenza readback: job RenderingGen `job_1796928261773026369_pgnative`
  (`gpu_cpu_pixel_readback_bytes=6403276800`) vs
  `job_1796929060913912752_clean` (`0`, stesso artefatto
  `9a2a3cb57e752a6196ec024d316cd55fa7c53eacf77354b1d81ebe25e17b4478`)
