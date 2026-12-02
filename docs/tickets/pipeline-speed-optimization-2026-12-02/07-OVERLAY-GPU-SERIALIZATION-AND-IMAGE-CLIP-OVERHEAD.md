# Ticket 07 — Serializzazione GPU (`gpu_lanes: 1`) e 49 `image_overlay` renderizzati come 49 clip MP4 separati

**Data:** 2026-12-02  
**Priorità:** P1 — primo collo di bottiglia del critical path (**38.1%** del tempo totale)  
**Stato:** APERTO *(prosecuzione operativa di [`TICKET-AUGIAS-OVERLAY-GPU-PERFORMANCE-2026-11-24.md`](../TICKET-AUGIAS-OVERLAY-GPU-PERFORMANCE-2026-11-24.md))*  
**Impatto stimato:** **-100s / -180s** a cache fredda su `overlay_render` (da **233.6s** a **50–90s** con GPU parallel + riduzione/offload immagini).

---

## 1. Problema ed Evidenza Reale

Su **`de-r8-final-20261202`** (`run_dfb88446-4f42-4e56-ab18-9ede5b8f9761`), `overlay_render` impiega **233.61 secondi** (`280.8s → 514.4s` = **38.1%** dell'intero job).

Breakdown esatto dei **79 item** da `render_attempt_analytics` (escluse le 3 mappe trattate nel Ticket 06):

| Categoria overlay | Item | `render_ms` totale | Media/item | `encode_ms` | `wait_completion` totale | Durata clip | Peso |
|---|---:|---:|---:|---:|---:|---:|---:|
| **`image_overlay`** (`image-fade-reveal` / `image-focus-reveal`) | **49** | **129.1s** | 2.64s | 4.9s | **568.8s** | 245.0s | 54.1 MB |
| `long_phrase` | 11 | 41.4s | 3.77s | 1.1s | 134.6s | 54.4s | 9.5 MB |
| `entity_overlay` | 5 | 13.6s | 2.73s | 0.5s | 52.2s | 22.5s | 2.4 MB |
| `phrase_chain` / `mixed_chain` / `image_chain` | 5 | 29.8s | 5.96s | 0.5s | 71.2s | 43.3s | 6.2 MB |
| `short_phrase` + `explicit_phrase` | 6 | 12.5s | 2.08s | 0.6s | 60.0s | 17.1s | 2.2 MB |
| **Totale Chronon Vulkan** | **76** | **226.4s** | **2.98s** | **7.6s** | **886.8s** | **382.3s** | **74.4 MB** |

Osservazioni critiche:
1. **Somma `render_ms` (226.4s) ≈ durata wall-clock dello stage (233.6s)**: zero parallelismo GPU! I 76 overlay passano **uno alla volta** in fila indiana.
2. **Il 57% di tutto il lavoro GPU (`129.1s` su `226.4s`) è speso su 49 semplici immagini** con animazioni banali (`image-fade-reveal` e `image-focus-reveal`), ciascuna renderizzata come file MP4 completo da 5s a 1920×1080/24fps via Vulkan + NVENC + probe + hash + upload su objectstore!
3. Ogni singolo item paga anche overhead di coda e storage: `submit` (1.43s), `materialize` (2.92s), `probe` (3.50s), `objectstore_upload` (2.34s), `wait_completion` medio **11.4s/item**.

---

## 2. Causa Radice (verificata nella configurazione e nei payload)

1. **`/etc/renderinggen/renderinggen.yaml:17`** limita il worker a **`gpu_lanes: 1`**:
   ```yaml
   worker:
     id: renderinggen-host
     pipeline_workers: 3
     # Augias GPU safety 2026-11-24: one daemon/lane while per-device VRAM
     # admission budgeting is unresolved; restore parallel lanes after certification.
     gpu_lanes: 1
   ```
   Su una **NVIDIA RTX A4000 da 16 GB**, la GPU durante `overlay_render` lavora a singola lane per precauzione VRAM (dovuta soprattutto alla coesistenza con Ollama `gemma4:e4b`, ora risolvibile scaricando Ollama una sola volta a fine `generate` nel Ticket 04).
2. **`render_concurrency: 1` nei payload Totti** (`output.render.render_concurrency: 1`) e `config.yaml:318` (`overlay_render_concurrency: 2`) forzano la serializzazione anche lato client.
3. **Architettura 1-overlay = 1-MP4-render-job:** ogni immagine con semplice fade/zoom (49 immagini in `de-r8-final`!) viene inviata come job video separato a Chronon3D invece di essere:
   - raggruppata in batch IPC verso il daemon Chronon3D, oppure
   - composta direttamente sul worker finale (`host_57_129_132_133`, che già esegue il compositing dell'intero video in soli 12s!) come overlay immagine + filtro fade/scale nativo, senza generare e trasferire 49 file MP4 (54 MB)!

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Ripristinare `gpu_lanes: 2` su `renderinggen-worker` dopo handoff VRAM pulito (prerequisito: Ticket 04)
1. Verificare con `nvidia-smi` la VRAM occupata su RTX A4000 (16.376 MiB) durante `overlay_render` **dopo** che Ticket 04 garantisce lo scarico di `gemma4:e4b` a fine fase `generate` (`chronon3d_cli` + `renderinggen` occupano ~2.3 GB RAM / ~1.5–2.5 GB VRAM per lane).
2. In `/etc/renderinggen/renderinggen.yaml`:
   - Impostare `gpu_lanes: 2` (con 2 socket/daemon `chronon3d_cli` o 2 lane IPC concorrenti sul daemon, verificando la configurazione `socket_paths` supportata da `renderinggen` come indicato al commento riga 37 di `renderinggen.yaml`).
   - Impostare `pipeline_workers: 4` per tenere i 2 slot GPU sempre saturi durante `materialize` / `upload`.
3. Rimuovere `"render_concurrency": 1` dai payload Totti (lasciare ereditare `overlay_render_concurrency: 2` o `4` lato `config.yaml:318`).
4. **Verifica byte-determinism & OOM**: eseguire un test su 2 run consecutivi con `gpu_lanes: 2` controllando 0 OOM CUDA/Vulkan e SHA-256 identici degli overlay.
- **Guadagno atteso (solo Passo 1):** ~1.6×–1.8× su `overlay_render` cold (**da 233s a ~130–145s**).

### Passo 2 — Eliminare il render MP4 separato per i 49 `image_overlay` semplici (`-90s / -129s`)
Due leve complementari (la prima immediata, la seconda strutturale):

1. **Leva immediata (tuning payload / budget):**
   - Ridurre `max_image_overlays` (da `70` a `20–25`) e `images_per_scene` (da `10` a `4–5`) nei job orientati alla velocità, o accorpare immagini consecutive in **`image_chain`** (es. 5 immagini in 1 sola clip chain da 5.4s invece di 5 job separati: nei dati di `de-r8-final`, un `image_chain` impiega ~3.3s totali invece di 5 × 2.64s = **13.2s** + 5× overhead coda/probe/upload!).
   - *Attenzione*: verificare la soglia `min_visual_moments_per_scene` / `max_gap` (Ticket 10) affinché ridurre il numero di immagini non faccia fallire l'editorial gate.
2. **Leva strutturale (Compositing nativo immagini sul Master / Fast-Path senza Chronon3D):**
   - Per gli overlay di tipo `image` con motion standard (`image-fade-reveal`, `image-focus-reveal`, senza shader 3D complessi), invece di renderizzare 49 file MP4 da 1920×1080 via Chronon3D Vulkan e caricarli su objectstore:
     - Passare nel `FinalJobFinalizeV1` direttamente l'`asset_id` / URL dell'immagine sorgente (JPEG/PNG da ~100 KB) + finestra temporale `(start_us, end_us)` + parametri di fade/zoom/crop.
     - Il worker finale (FFmpeg/NVENC su `host_57_129_132_133`) applica il fade/zoom in un singolo passaggio di compositing (costo quasi zero rispetto ai 12s già spesi).
   - Risultato: i 76 item Chronon3D scendono a **27 item** (solo frasi animate, entità e chain) → `overlay_render` cold crolla da **226s** a **~45–60s** (e con `gpu_lanes: 2` a **~25–35s**!).

### Passo 3 — Ridurre l'overhead per-item della `render_queue`
- Profilare perché `completion_wait_ms` medio è **11.4s** su `render_ms = 2.98s` (4× il tempo di lavoro: sono ~3–4 item accodati in attesa della singola GPU lane, più `renderinggen_poll_interval_ms: 250`).
- Verificare se è già disponibile il **batching multi-item** (`batch_id` / `batch_item_ids_json` già presenti nello schema di `render_attempt_analytics`!) per inviare tutti gli overlay di una scena in un unico batch al worker Chronon invece di 76 submit/poll/probe/upload indipendenti.

---

## 4. Test e Criteri di Accettazione

1. **Test su `gpu_lanes: 2`:**
   - 3 run consecutivi di un payload Totti completo con `gpu_lanes: 2`: **0 errori Vulkan/CUDA OOM**, VRAM peak ≤ 12 GB su RTX A4000, `overlay_render` cold ridotto di almeno **35–45%**.
2. **Test su `image_chain` / offload `image_overlay`:**
   - Numero di job Chronon3D per un video da 5 scene scende da **76** a **≤ 30**.
   - `overlay_render` cold scende da **233.6s** a **≤ 60s** (e **≤ 15s** a cache calda dopo Ticket 01).
