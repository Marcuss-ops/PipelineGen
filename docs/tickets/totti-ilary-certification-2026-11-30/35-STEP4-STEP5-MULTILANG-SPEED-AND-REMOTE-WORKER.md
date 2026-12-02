# Step 4–5: Ottimizzazione tempi multilang (~8m → ~3m/lingua) e miglioramenti Master 51 / Worker remoto

**Data:** 2026-12-02
**Priorità:** P1 — prestazioni e scalabilità su 10 lingue
**Stato:** PARZIALE — Split PREPARE attivato su Producer; ottimizzazione cross-lingua e receipt Drive diretto ancora da completare

## Evidenza (baseline misurata sui run 2026-12-01)

Tempi wall-clock osservati sui run riusciti (escludendo `pt-BR r4` da 35m17s):
- `EN R20`: **6m 53s** (`overlay_render 128s`, `remote_final_job 111s`, `generate 84s`, `prepare_join 63s`, `audio_post 31s`, `audio_compile 31s`, + ~85s Drive outbox)
- `ES R2`: **8m 23s** · `IT R1`: **8m 04s** · `FR R1`: **7m 40s** · `DE R1`: **10m 09s** · `pt-BR R5`: **7m 49s**
- Media attuale su 5 scene da 400–700 parole: **~8m 10s / lingua** (~82 minuti per 10 lingue in sequenza).

Colli di bottiglia confermati sia lato Producer (77) sia lato Master 51 / Worker remoto (`host_57_129_132_133`, `v1.4.55`):
1. **Generazione Gemma seriale intra-job**: tutti i payload usano `script_params.concurrency: 1` (5 scene generate una dopo l'altra, ~84s).
2. **Nessun riuso cross-lingua del materiale visivo**: ogni lingua ripete da zero ricerca/verifica immagini contestuali, dedup e render CPU delle mappe (~41s cold per mappa).
3. **Doppio hop di rete sull'MP4 finale (~52s sprecati/lingua)**: `Master 51 → Producer 77` (~39,5s a ~3,7 MB/s, 4 connessioni di default) e poi `Producer 77 → Google Drive` (~12,8s), nonostante il Producer salti già il download quando `artifact_url` è un link Drive (`internal/app/modules/script/remote_final_job_artifact.go:101-116`).
4. **Prefetch/cache worker remoto (`VeloxEditiingg`)**: sui job ispezionati su Master 51, `queue_telemetry` mostra basso `cache_hit` (2–5 su 93–388 asset), centinaia di righe asset vuote, `prefetch_completed_at: null` e `2 × transfer_cancelled` sistematici.
5. **Split PREPARE/FINALIZE**: Master 51 v1.4.55 espone `overlay_projection_finalize`; Producer ha `VELOX_FINAL_JOB_SPLIT_PREPARE=true` attivo. ID R6 (`job_1796210282121182876_503ee55c`) ha usato PREPARE/FINALIZE: PREPARE accettato, FINALIZE remoto `SUCCEEDED`, 76 overlay riusati nel flusso, Drive pubblicato. Il tempo complessivo del job è ancora da misurare come ottimizzazione completa.
6. **Receipt Drive diretto**: ID R6 ha ancora ricevuto `artifact_url` all'endpoint artifact Master; il Producer ha scaricato 247.465.972 byte in ~42,3s e poi pubblicato il video su Drive. Receipt `delivery_status/drive_file_id` diretto non osservato: doppio hop ancora aperto.

## Interventi pianificati

### Lato Producer (`PipelineGen` / `refactored/`)
1. **Parallelismo intra-job Gemma**: abilitare e misurare `script_params.concurrency: 2–3` dopo la risoluzione del ticket 31 (handoff VRAM pulito), riducendo la fase `generate` da ~84s a ~30–40s.
2. **Visual Asset Pack condiviso cross-lingua (cambio di paradigma)**: introdurre un bundle riusabile per progetto/storia (immagini verificate per scena + mappe già renderizzate in cache) che le lingue #2..#10 ereditano dalla lingua #1 senza ripetere scraping/verifica/render mappe.
3. **Quick win download artefatti**: testare `VELOX_ARTIFACT_DOWNLOAD_CONNECTIONS=8` (default 4) finché l'upload diretto Master→Drive non è attivo.

### Lato Master 51 / Worker remoto (`Marcuss-ops/VeloxEditiingg`)
4. **Upload diretto Master/Worker → Google Drive** (eliminando il doppio hop `51 → 77 → Drive`).
5. **Fix prefetch & CAS cache reuse sul worker** (eliminare righe asset vuote e `transfer_cancelled`, aumentare hit rate sugli asset stock/overlay riutilizzati tra lingue).
6. **Esporre `FinalJobOverlayProjectionCapability`** (Split `PREPARE/FINALIZE`) per sovrapporre il prefetch stock su 51 mentre 77 renderizza gli overlay GPU.
7. **Telemetria `worker_timing` completa + propagazione `DELETE` cancel al worker attivo**.

## Criteri di accettazione

- Tempo medio end-to-end per le lingue #2..#10 ridotto da **~8m 10s** a **≤ 3m 30s / lingua** mantenendo `editorial_gate_policy: "strict"` e qualità completa.
- Telemetria prima/dopo documentata su almeno 2 lingue sequenziali (lingua cold + lingua warm con Visual Asset Pack condiviso).
