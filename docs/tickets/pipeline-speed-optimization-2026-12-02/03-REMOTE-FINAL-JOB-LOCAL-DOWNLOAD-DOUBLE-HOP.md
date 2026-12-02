# Ticket 03 — Doppio hop dell'MP4 finale: 74.5s di download locale + 92s di ri-upload (render remoto dura solo 12.4s)

**Data:** 2026-12-02  
**Priorità:** P0 — puro tempo morto di rete sul critical path  
**Stato:** APERTO *(collega e completa il punto 4 del ticket [`35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md`](../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md))*  
**Impatto stimato:** **-75s** (picchi **-102s**) sul wall-time del job; **-166s** sul tempo totale fino al link Google Drive.

---

## 1. Problema ed Evidenza Reale

Su tutti gli ultimi 25 job Totti analizzati (1–2 dicembre 2026), il worker remoto (`host_57_129_132_133` via Master `veloxmanager.duckdns.org`) assembla l'intero MP4 finale da 160–287 MB in **8–16 secondi**, ma il job rimane bloccato per altri **35–102 secondi** solo a scaricarlo in locale, per poi ricaricarlo di nuovo:

| Job | Dimensione MP4 | Render remoto (`execution_ms`) | Download `51 → 77` (`artifact_download_ms`) | Banda osservata | `post_writer` + Drive upload |
|---|---:|---:|---:|---:|---:|
| `de-r8-final-20261202` | 267.1 MB | **12.4s** | **74.5s** | 3.6 MB/s | 6.6s + **85.4s** |
| `de-r7-final-20261202` | 257.1 MB | **13.6s** | **72.1s** | 3.6 MB/s | 6.6s + ~80s |
| `de-r6-cert-20261202` | 287.0 MB | **14.8s** | **97.7s** | 2.9 MB/s | 7.4s + ~90s |
| `pl-r7-final-20261202` | 220.8 MB | **11.3s** | **59.0s** | 3.7 MB/s | 6.3s + ~70s |
| `totti-ilary-de-r1` | 243.1 MB | **15.9s** | **102.1s** | 2.4 MB/s | 6.4s + ~85s |
| `20261201-totti-ilary-es-r2` | 200.2 MB | **11.8s** | **76.6s** | 2.6 MB/s | 5.5s + ~70s |

Su `de-r8-final-20261202`, l'85% della fase `remote_final_job` (`74.45s` su `87.48s`) è puro trasferimento HTTP di un file che l'host locale **non elabora più** (viene solo hashato, caricato su objectstore locale in `6.6s`, e ricaricato su Google Drive in `85.4s`!). Inoltre, i file scaricati restano accumulati in `/var/tmp/pipelinegen/pipelinegen-final-*.mp4` (~7.5 GB presenti).

---

## 2. Causa Radice (verificata nel codice e nella configurazione)

Il bypass lato Producer **è già implementato**, ma **disattivato in produzione**:

1. In [`internal/app/modules/script/remote_final_job_config.go:60-74`](../../../internal/app/modules/script/remote_final_job_config.go):
   ```go
   func attachFinalJobDriveDeliveryPlan(prepare *scriptgen.FinalJobPrepareV1) {
       destinationID := strings.TrimSpace(knobs.String("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID"))
       if destinationID == "" {
           return
       }
       ...
       prepare.DeliveryPlan = []scriptgen.FinalJobDeliveryPlanEntryV1{{
           DestinationID: destinationID, Priority: 0, RetryBudget: &retryBudget,
       }}
   }
   ```
   Nei drop-in systemd (`/etc/systemd/system/pipelinegen.service.d/*`) e in `refactored/.env`, **`VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` non è impostato**! Quindi `prepare.DeliveryPlan` viene inviato vuoto al Master 51.
2. Di conseguenza, la receipt del Master torna senza `delivery_status: "SUCCEEDED"` e senza `drive_file_id`, quindi [`withDownloadedArtifact`](../../../internal/app/modules/script/remote_final_job_artifact.go) (`remote_final_job_artifact.go:114-118`) **non scatta** il bypass:
   ```go
   if strings.EqualFold(strings.TrimSpace(receipt.DeliveryStatus), "SUCCEEDED") &&
       strings.TrimSpace(receipt.DriveFileID) != "" &&
       strings.HasPrefix(lower, "https://") {
       // The Master has verified and published this exact artifact. Preserve
       // its immutable Drive identity and avoid a redundant Producer download.
       return receipt, nil
   }
   ```
3. In aggiunta, sul path di fallback (quando il download avviene comunque), la banda effettiva verso `veloxmanager.duckdns.org` è solo **2.4–6.5 MB/s** anche con `defaultArtifactDownloadConnections = 8` (`remote_final_job_artifact.go:52`), perché:
   - va verificato se l'endpoint `GET /api/v1/jobs/{id}/artifact` del Master 51 espone realmente `Accept-Ranges: bytes` (altrimenti `downloadFinalArtifact` cade su `downloadArtifactSequential` a 1 singola connessione TCP, vedi riga `209-229`!);
   - dopo il download, `post_writer_finalize` ri-carica 267 MB sull'objectstore locale (`6.6s`) e accoda l'outbox `finalize.drive_delivery.requested.v1` (`85.4s`).

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Attivare la consegna diretta Master 51 → Google Drive (`-75s` wall + `-92s` post-job)
1. **Lato Master 51 (`Marcuss-ops/VeloxEditiingg`):**
   - Verificare/registrare la destination Google Drive sul Master 51 (ottenendo il `destination_id` associato al folder `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS` o al folder per-job `drive_folder_id` passato nel payload).
   - Assicurarsi che il worker/Master esegua l'upload diretto a Google Drive al termine del mux (`execution_ms` ~12s + upload diretto dal datacenter ad alta banda del worker) e popoli nella receipt `/api/v1/jobs/{id}`:
     - `delivery_status: "SUCCEEDED"`
     - `drive_file_id: "<id>"`
     - `artifact_url: "https://drive.google.com/file/d/<id>/view"` (o HTTPS origin + `drive_file_id`)
     - `sha256` e `artifact_size_bytes` certificati.
2. **Lato Producer 77 (`refactored/`):**
   - Aggiungere il drop-in systemd `/etc/systemd/system/pipelinegen.service.d/final-job-drive-delivery.conf`:
     ```ini
     [Service]
     Environment=VELOX_FINAL_JOB_DRIVE_DESTINATION_ID=<destination_id_master_51>
     ```
   - **Attenzione al folder dinamico per-payload:** oggi `attachFinalJobDriveDeliveryPlan` invia un unico `destinationID` globale da env, ignorando `req.Render.DriveFolderID` / `req.Render.DriveSubfolderName`. Estendere `FinalJobDeliveryPlanEntryV1` (se supportato dal Master) per passare `folder_id` / `subfolder_name` / `filename` dal payload, così il Master deposita direttamente nella cartella Drive del progetto.
   - Verificare in `internal/capabilities/scripts/final_job_source.go` e `post_writer_finalize` che quando `receipt.DeliveryStatus == "SUCCEEDED"` e `receipt.DriveFileID != ""` (quindi `receipt.ArtifactPath == ""`), il finalizer:
     - **non** fallisca per assenza del file locale;
     - **non** accodi `finalize.drive_delivery.requested.v1` per il `final_video` (evitando il doppio upload da 85s);
     - **non** ri-carichi i 267 MB su objectstore locale in `post_writer_finalize` (risparmiando `6.6s` + spazio disco), ma registri direttamente il `drive_file_id` + `sha256` nella receipt del job.

### Passo 2 — Ottimizzare il fallback download quando la consegna diretta non è attiva (quick win)
1. Verificare con `curl -I` / `Range: bytes=0-0` se `https://veloxmanager.duckdns.org/api/v1/jobs/<id>/artifact` risponde `206 Partial Content` e `Accept-Ranges: bytes`.
   - Se risponde `200 OK` senza range support, abilitare `http.ServeContent` / `Accept-Ranges` sul Master 51 così le 8 connessioni parallele di `downloadArtifactParallel` (`remote_final_job_artifact.go:209`) si attivano davvero.
2. Rendere il download **opzionale** (`skip_local_final_download: true` o download asincrono in background) per i run in cui serve solo l'`artifact_url` remoto o il link Drive, eliminando comunque i 74.5s dal critical path sincrono del job `script.generate`.
3. Eliminare la copia ridondante su objectstore locale del `final_video` da 267 MB quando la destinazione è Drive (o fare upload streaming diretto verso Drive senza scrivere su disco + ri-hashare + ri-leggere).

---

## 4. Test e Criteri di Accettazione

1. **Unit & Integration Tests (`internal/app/modules/script/remote_final_job_download_test.go`):**
   - Verificare che con `DeliveryStatus="SUCCEEDED"` e `DriveFileID="1abc..."`, `withDownloadedArtifact` effettui **0 richieste HTTP** di download e che `post_writer_finalize` completi il job in **< 500ms** con `drive_file_id` valorizzato e senza accodare `finalize.drive_delivery` per il video finale.
2. **Verifica live:**
   - Su un job Totti (`final_job: true`):
     - `remote_final_job` passa da **87.5s** (`12.4s exec + 74.5s download`) a **≤ 20–25s** (solo render + upload datacenter Master→Drive).
     - `artifact_download_ms == 0` in `run_observability.report_json.final_job.receipt.timing`.
     - `post_writer_finalize` scende da **6.6s** a **< 1s**, e nessun job `finalize.drive_delivery` da 85s viene eseguito per il video finale.
