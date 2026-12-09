# Pipeline Speed Optimization — Indice Ticket (2026-12-02)

**Data:** 2026-12-02  
**Ambito:** Ottimizzazione end-to-end dei job `script.generate` long-form / multilingua (baseline serie Totti–Ilary 1–2 dicembre 2026, video 16–19 min, 5 scene + intro)  
**Repository attivo:** `refactored/` (e `BrainRust/` per i ticket su `semantic-engine` / `pipelinegen-muscles`)  
**Riferimenti correlati:**
- [`../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md`](../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md)
- [`../TICKET-AUGIAS-OVERLAY-GPU-PERFORMANCE-2026-11-24.md`](../TICKET-AUGIAS-OVERLAY-GPU-PERFORMANCE-2026-11-24.md)

---

## 1. Baseline misurata sui job recenti (1–2 dicembre 2026)

Analisi su **25 job `script.generate` SUCCEEDED** e **35 job FAILED/CANCELLED** estratti da `data/jobs/jobs.db.sqlite`, `data/observability/api_requests.db.sqlite`, `data/media/media.db.sqlite` e `data/cache/cache.db.sqlite`.

| Job (esempi rappresentativi) | Lingua | Wall | `generate` | `scene_analysis` | `voiceover` | `prepare_join` | `audio_compile` | `overlay_render` | `remote_final_job` |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `de-r8-final-20261202` (`job_1796214734393528033_5dd1ef99`) | `de` | **612s** | 180.2s | 65.9s | 14.5s | 84.1s | 54.1s | **233.6s** | 87.5s |
| `de-r7-final-20261202` (`job_1796213880585586564_48476c9c`) | `de` | **625s** | 157.4s | 76.2s | 16.7s | 97.0s | 50.7s | **251.3s** | 86.4s |
| `pl-r7-final-20261202` (`job_1796213118825707318_4c99b86c`) | `pl` | **547s** | 208.1s | 194.9s | 0.9s | 2.8s | 46.3s | **251.9s** | 71.3s |
| `de-r6-cert-20261202` (`job_1796212045820788517_12625b0e`) | `de` | **529s** | 117.8s | 60.5s | 11.5s | 82.6s | 46.9s | **191.3s** | 113.0s |
| `id-r6-vram-retry-20261202` (`job_1796210282121182876_503ee55c`) | `id` | **368s** | 134.7s | 127.7s | 0.6s | 2.3s | 38.8s | **160.9s** | 55.1s |
| `tr-cert-final-r4-20261202` (`job_1796205730788582651_42814276`) | `tr` | **484s** | 155.9s | 136.4s | 15.9s | 0.0s | 38.7s | **200.6s** | 98.3s |
| `totti-ilary-ptbr-cert-final-r3` (`job_1796197881882574028_7e371084`) | `pt` | **521s** | 117.9s | 96.6s | 14.6s | **143.8s** | 37.1s | **151.8s** | 81.4s |
| `totti-ilary-it-r1-20261201` (`job_1796154142421087180_5516999c`) | `it` | **484s** | 95.7s | 81.8s | 24.6s | 94.1s | 31.7s | **157.3s** | 103.9s |
| `totti-ilary-en-r20-20261201` (`job_1796152836250865810_26a08e55`) | `en` | **413s** | 84.1s | 74.6s | 17.7s | 63.2s | 30.6s | **128.2s** | 111.0s |

**Media attuale:** ~**490s (8m 10s)** (+ ~85s async di upload Google Drive su `finalize.drive_delivery.requested.v1`).  
**Tasso di fallimento recente:** 35 job `FAILED`/`CANCELLED` su ~60 in 36 ore (**~58%**), molti dopo 3–8 minuti di lavoro già svolto.

---

## 2. Elenco Ticket e Ordine di Esecuzione

### Wave 1 — Eliminazione di bug, duplicazioni e trasferimenti inutili (zero perdita di qualità video)

| # | Ticket | Priorità | Guadagno stimato | Stato |
|---|---|---|---|---|
| 01 | [01-OVERLAY-RENDER-CACHE-TABLE-MISSING.md](./01-OVERLAY-RENDER-CACHE-TABLE-MISSING.md) | **P0** | **-100s / -190s** su rerun e lingue #2..#10 (cache rotta 2.548/2.548) | RISOLTO E ATTIVO — tabella e indici presenti, `/health` `wired: true`; resta la prova live cold→warm con overlay |
| 02 | [02-DOUBLE-SEMANTIC-ENGINE-AND-CPU-E5-EMBEDDINGS.md](./02-DOUBLE-SEMANTIC-ENGINE-AND-CPU-E5-EMBEDDINGS.md) | **P0** | **-100s / -145s** su OGNI run (doppia esecuzione `semantic-engine` + 44s E5 CPU) | RISOLTO NEL CODICE (E5 saltato quando non serve + cache run-scoped delle entità whole-script; verifica live da eseguire) |
| 03 | [03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md](./03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md) | **P0** | **-75s** sul critical path (**-166s** fino a Drive, elimina download 267 MB) | CHIUSO — certificato live il 2026-12-03 (Totti) e riconfermato il 2026-12-09 su 3 consegne `final_job`: `delivery_status=SUCCEEDED`, `drive_file_id` presente, `artifact_download_ms` assente, 0 eventi `drive_delivery` |
| 04 | [04-OLLAMA-PER-SCENE-UNLOAD-AND-BATCH-FALLBACK.md](./04-OLLAMA-PER-SCENE-UNLOAD-AND-BATCH-FALLBACK.md) | **P0** | **-44s / -57s** su streaming (4 cold reload Gemma) + **-15s / -30s** overlap | RISOLTO NEL CODICE (unload a fine fase; streaming/concurrency da verificare live) |
| 05 | [05-GEOCODING-NOMINATIM-CAPITALIZED-NOUNS-STORM.md](./05-GEOCODING-NOMINATIM-CAPITALIZED-NOUNS-STORM.md) | **P1** | **-33s / -100s** (30–100+ chiamate Nominatim 1 req/s, 79.4% `no_result`) | RISOLTO NEL CODICE (gate sui sostantivi tedeschi + budget 5 lookup; verifica live da eseguire) |

### Wave 2 — Snellimento dei processi pesanti e stabilizzazione per la massima velocità

| # | Ticket | Priorità | Guadagno stimato | Stato |
|---|---|---|---|---|
| 06 | [06-DYNAMIC-MAP-CPU-RENDER-AND-JOBID-CACHE-BUST.md](./06-DYNAMIC-MAP-CPU-RENDER-AND-JOBID-CACHE-BUST.md) | **P1** | **-40s / -100s** (seed deterministico per cache mappe + fast/static option) | PASSO 1 NEL CODICE (MotionSeed/ProjectID + label strippate su `label=none`, con test); restano cap durata, profilo fast e verifica live |
| 07 | [07-OVERLAY-GPU-SERIALIZATION-AND-IMAGE-CLIP-OVERHEAD.md](./07-OVERLAY-GPU-SERIALIZATION-AND-IMAGE-CLIP-OVERHEAD.md) | **P1** | **-100s / -180s** (`gpu_lanes: 2`, batching, offload `image_overlay` semplici) | APERTO |
| 08 | [08-AUDIO-COMPILE-VOICEOVER-ONLY-BGM-AND-FIFO-OVERHEAD.md](./08-AUDIO-COMPILE-VOICEOVER-ONLY-BGM-AND-FIFO-OVERHEAD.md) | **P1** | **-13s/−45s** (BGM soppressa su `voiceover_only` + single-pass lineare; `mix_ms = 0`) | COMMITTATO E DISTRIBUITO (Go `22ee66ac2`, BrainRust `1a590d9`; Producer + `pipelinegen-muscles` ricostruiti, 19m10s → **6,9 s** con 16 finestre parallele, 167×; `≤8 s` raggiunto); resta la verifica live su un job Totti |
| 09 | [09-BACKGROUND-JOB-CONTENTION-AND-IDLE-SWEEPERS.md](./09-BACKGROUND-JOB-CONTENTION-AND-IDLE-SWEEPERS.md) | **P2** | Elimina contesa Ollama/CPU da `asset.text.materialize` e sweeper VLM a vuoto | PASSO 3 NEL CODICE (sweeper VLM gated su `vlm.enabled`, con test); restano priorità job e dedup `system.cleanup` |
| 10 | [10-STRICT-EDITORIAL-GATE-LATE-FAILURES-AND-RETRY-WASTE.md](./10-STRICT-EDITORIAL-GATE-LATE-FAILURES-AND-RETRY-WASTE.md) | **P2** | Abbatte il **58% di failure rate** (`max_gap` / `maps` gate dopo 3–8 min) | PARZIALE — `repair_then_warn` committato (`2ef6a2fe5`), cablato end-to-end e documentato nello schema payload; restano first-attempt pass rate e adozione su un batch live |

---

## 3. Traiettoria attesa del tempo di esecuzione (video ~19 min, stile Totti)

```mermaid
flowchart LR
    A["Baseline attuale<br/>~612s (10m 12s) + 85s Drive"] --> B["Dopo Wave 1 (Ticket 01-05)<br/>Cold: ~180-225s (3m-3m45s)<br/>Warm/Rerun: ~90-120s"]
    B --> C["Dopo Wave 2 (Ticket 06-10)<br/>Massima velocità: ~65-110s<br/>(~6x-9x più veloce)"]
```

- **Regola di sequenza critica:** Ticket **04** (handoff VRAM pulito di Ollama a fine `generate`) è prerequisito operativo prima di alzare `gpu_lanes: 2` nel Ticket **07**. Ticket **08** (`audio_compile` da 52s a <5s) diventa immediatamente sul critical path non appena i Ticket **01**, **06** e **07** portano `overlay_render` sotto i 50 secondi.
