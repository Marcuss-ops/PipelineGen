# Ticket 03 — Doppio hop dell'MP4 finale: 74.5s di download locale + 92s di ri-upload (render remoto dura solo 12.4s)

**Data:** 2026-12-02  
**Priorità:** P0 — puro tempo morto di rete sul critical path  
**Stato:** CHIUSO — certificato live il 2026-12-03: consegna diretta Master 51→Drive, zero download/ri-upload sul Producer *(collega e completa il punto 4 del ticket [`35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md`](../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md))*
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

---

## Esito implementazione lato Producer (2026-12-03)

- **Piano di consegna per-job:** `FinalJobDeliveryPlanEntryV1` trasporta ora `folder_id` e `filename` oltre a `destination_id`/`priority`/`retry_budget`. Il Producer li popola da `render.drive_folder_id` e dal nome certificato del composito (`FinalVideoFilename`, unico owner del nome condiviso con il manifest degli artefatti). Vale sia per il PREPARE seriale sia per lo split, incluso il replay del PREPARE dopo un crash: il Master riceve la stessa destinazione per-job invece della sola destination globale.
- **Finalize diretto robusto:** un receipt `delivery_status="SUCCEEDED"` con `drive_file_id` + `sha256` + `size_bytes` registra ora l'artefatto pubblicato **anche senza un `artifact_url` HTTPS** (prima veniva scartato e il run finalizzava senza il video). Il `drive_link` viene derivato da `drive_file_id` quando il locator non è HTTP. Una delivery claim incompleta resta scartata (fail-closed).
- **Nessun byte sul Producer:** `withDownloadedArtifact` salta il download e `prepublishedStagedArtifact` registra l'identità Drive (`PublishReused`) senza staging in CAS e senza accodare `finalize.drive_delivery`.
- Test: `internal/app/modules/script/remote_final_job_delivery_test.go`, `internal/kernel/script/finaljob/final_video_filename_test.go`, `internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence_final_video_test.go`.
- **Residuo:** il Master 51 deve onorare `folder_id`/`filename` e popolare `delivery_status`/`drive_file_id`/`sha256`/`size_bytes` nella receipt; l'attivazione resta la `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` sul Producer. Manca solo la certificazione live (run senza folder → 0 file Drive; run con folder → unico file consegnato dal Master).

---

## Esito certificazione live (2026-12-03)

- Run Totti/Ilary r3: Producer `job_1796324394005524403_7517bf3a` → Master `job_897ea0fbb01d7210`, entrambi SUCCEEDED.
- Receipt: `delivery_status=SUCCEEDED`, `drive_file_id=18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh`, `artifact_path` assente, `artifact_size_bytes=9222829`, `sha256=6eb85d236aa4f712f7a0f98ca6f87e345184679df960a237b9d463839e9cb164`.
- `artifact_download_ms=0` e `artifact_download_bytes=0` (log `remote final job completed`); `drive_deliveries` assente; `0` eventi outbox `finalize.drive_delivery` per il video.
- Consegna diretta confermata via `admin drive-ls`: file `18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh` (9.222.829 byte, `video/mp4`) nella folder `totti-ilary-cert-final-direct-drive-20261203-r3` (`1YlbtiRbgyLG4kdPO_dcb6vJtoflavaFz`) sotto `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`.
- `handoff_ms=8318`, `finalize_ms=206`, `execution_ms=7000`: il critical path del final job scende da ~87.5s a ~8.3s; `post_writer_finalize` < 1s.
- `/full`: `drive_publication=published`, `final_video_delivered=true`, `render_status=rendered`.
- Diagnosi dei run precedenti: r1 (`d5568917c`/`e630a7f31`) ha prodotto un upload locale perché il Master scartava il piano con `render_only=true`; r2 è fallito sull'envelope (`final_job PREPARE must declare video.render.v2 render_only`). `28bf24eee` ammette `render_only=false` solo con piano esplicito e r3 certifica; `0ec6336d0` proietta la consegna diretta dal manifest.
- Commit e deploy: branch `cert/finalize-direct-drive-20261203`, binario `ae393c5b27c8b47073e5045fc106bf49b1235a191dcf32f5f8fab20443013d6e`; `/health` `git_commit=0ec6336d0`, `git_dirty=false`. Push su `main` non ancora eseguita.

---

## Conferma in produzione (2026-12-09)

Il salto diretto non è più un esito isolato: tutte e tre le consegne long-form concluse il 2026-12-09 (`project=garlasco_saviano_longform_v9e`, `final_job: true`) hanno ricevuto il composito **direttamente dal Master**, senza download né re-upload sul Producer.

| Job Producer | `delivery_status` | `drive_file_id` | `artifact_download_ms` | `post_writer_finalize` | eventi `drive_delivery` |
|---|---|---|---:|---:|---:|
| `job_1796829836999724802_bc321ef9` | `SUCCEEDED` | `1-F08aDNR6Z4-RC0nXX3TXlSUKW3XMJV_` | assente (skip) | 5 ms | 0 |
| `job_1796827544742674573_006ac8a2` | `SUCCEEDED` | `1hN71Tn-U4a8Ju5k1MBOSkCRDWA-5s0lw` | assente (skip) | — | 0 |
| `job_1796827547816125926_264f5cc8` | `SUCCEEDED` | `1EDMIQCW1kTLtluTNsH8Jl84Xb1-Y-4pn` | assente (skip) | — | 0 |

Evidenza: `data/jobs/jobs.db.sqlite` → `job_results.result_payload.result.remote_final_job`. Su `bc321ef9` l'`artifact_url` è `https://drive.google.com/file/d/1-F08aDNR6Z4-RC0nXX3TXlSUKW3XMJV_/view`, `execution_ms=45000`, `handoff_ms=36630`, `queue_ms=49000`, nessuna chiave `artifact_download_ms`/`artifact_download_bytes`/`artifact_download_reused` nel timing (il percorso di download non è mai stato eseguito).

**Correzione al Passo 1 di questo ticket:** `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` **non è impostata** su questo host (`systemctl show pipelinegen -p Environment` non la riporta, e non compare in `/etc/pipelinegen/pipelinegen.env`). Quindi `attachFinalJobDeliveryPlan` non aggiunge alcuna voce Drive al piano. Il salto resta comunque attivo perché la decisione non dipende dall'env: `materializeArtifact`/`withDownloadedArtifact` (`internal/app/modules/script/remote_final_job_artifact.go`, ~riga 225) salta il download quando la **receipt** dichiara `delivery_status=SUCCEEDED` + `drive_file_id` + URL HTTPS. La destination globale serve solo al ramo `optional` (`finalJobMasterOwnsCompositeDelivery`), non alla certificazione del doppio hop.

**Limite dell'evidenza:** questi tre run sono `garlasco_saviano_longform_v9e`, non Totti; il criterio §4.2 «su un job Totti» resta coperto dalla certificazione del 2026-12-03 qui sopra, e il 2026-12-09 ne conferma la tenuta su un secondo progetto. Il residuo di wall-time (`remote_final_job` 131 s su `bc321ef9`) **non** è download: è coda e attesa del worker (`queue_ms=49 s`, `wait_ms=93 s`), cioè il tema di #46(c), non di questo ticket.
