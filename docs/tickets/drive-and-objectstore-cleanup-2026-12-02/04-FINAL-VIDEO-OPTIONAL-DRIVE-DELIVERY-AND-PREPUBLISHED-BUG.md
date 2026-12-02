# Ticket 04 — Rendere opzionale l'upload su Drive di `final_video.mp4` e correggere il bug `ref.Path == ""` per consegna diretta Master 51

**Data:** 2026-12-02  
**Priorità:** P0 — allinea l'unica consegna Drive consentita ("solo il video finale se richiesto") e sblocca la consegna diretta senza doppio hop  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job. *(complementare a [`../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md`](../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md))*  
**Impatto stimato:** Elimina upload non richiesti da **200–452 MB** su Drive (e fallback indesiderato in cartella `youtube_clip`); sblocca il bypass da **-75s/-166s** quando il Master 51 carica direttamente su Drive.

---

## 1. Problema ed Evidenza Reale

Oggi `final_video.mp4` presenta **tre comportamenti errati** rispetto al contratto desiderato (*"su Drive ci va SOLO il video finale SE richiesto, mai a sproposito e senza doppio hop"*):

1. **Upload sempre forzato, anche quando non richiesto:**
   - Nei soli giorni `2026-12-01..02` sono stati eseguiti **45 upload Drive** di `final_video.mp4` (`200–452 MB`, `85–160s` l'uno).
   - Non esiste alcun modo nel payload per dire "non caricare il video finale su Drive" (es. test, certificazioni intermedie, o consegne consumate direttamente dall'URL del Master).
2. **Fallback silenzioso nella cartella sbagliata (`youtube_clip`) quando `drive_folder_id` è assente:**
   - In [`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go:344-360`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L344-L360) e [`internal/capabilities/jobs/worker_artifact_manifest.go:225-229`](../../../internal/capabilities/jobs/worker_artifact_manifest.go#L225-L229): se `remote.DriveFolderID` è vuoto, l'artefatto `final_video` viene comunque marcato `drive_publication: "deferred"` e spedito nella destinazione di fallback `youtube_clip` (`clips_root_folder` su Drive!).
   - Idem per il video locale in [`artifacts_persistence.go:272-290`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L272-L290) (`persistLocalFinalVideoArtifact`), che forza sempre `drive_publication: "deferred"`.
3. **Bug latente che rompe la consegna diretta Master 51 → Drive (`ref.Path == ""`):**
   - Quando il Master 51 consegna direttamente su Drive (`DeliveryStatus == "SUCCEEDED"` e `DriveFileID != ""`), [`withDownloadedArtifact`](../../../internal/app/modules/script/remote_final_job_artifact.go#L114-L118) salta correttamente il download locale (quindi `remote.Path == ""`).
   - [`persistRemoteFinalVideoArtifact`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L300-L324) emette quindi un `job.Artifact` con `Path: ""`, `DriveFileID: remote.DriveFileID` e `ArtifactMetadata["drive_publication"] = "published"`.
   - **MA** [`extractStagedArtifacts`](../../../internal/capabilities/jobs/worker_artifact_manifest.go#L166-L205) **non filtra** questo artefatto già pubblicato e lo inoltra come `StagedArtifactReference{Path: ""}` al broker, dove [`verifiedFromStagedRef`](../../../internal/platform/jobs/local/broker_finalize.go#L299-L301) **fallisce hard**:
     ```go
     if strings.TrimSpace(ref.Path) == "" {
         return finalization.VerifiedArtifact{}, fmt.Errorf("broker: staged artifact %q has no local path for canonical publication", ref.ArtifactID)
     }
     ```
   - Risultato: appena si abilita `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` sul Master 51, la finalizzazione locale su Producer 77 **va in errore** se questo bug non è prima risolto!

---

## 2. Piano di Risoluzione Dettagliato

### Passo 1 — Rendere la pubblicazione Drive del `final_video` strettamente condizionale (opt-in)
1. Definire in `OutputSpec` / `RenderSpec` la regola esplicita "quando caricare `final_video` su Drive":
   - Upload su Drive **abilitato** solo se `render.drive_folder_id != ""` (oppure flag esplicito `output.publish_final_video_to_drive: true`).
   - Se `drive_folder_id == ""` e `publish_final_video_to_drive == false`:
     - in [`persistRemoteFinalVideoArtifact`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L344-L360) e [`persistLocalFinalVideoArtifact`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L272-L290), impostare `ArtifactMetadata[finalization.DrivePublicationMetadataKey] = finalization.DrivePublicationDisabled`.
     - **Rimuovere il fallback silenzioso** verso `youtube_clip`: un video finale senza richiesta di consegna Drive non deve mai finire nella cartella delle clip YouTube!
     - In [`withDownloadedArtifact`](../../../internal/app/modules/script/remote_final_job_artifact.go), se anche il download locale non è richiesto (`skip_local_final_download` / consegna solo via `artifact_url`), consentire di chiudere il job conservando `remote_final_video.artifact_url` + `sha256` senza scaricare i 300 MB sul 77.

### Passo 2 — Correggere il bug `ref.Path == ""` per i video già pubblicati dal Master 51
1. In [`internal/platform/jobs/local/broker_finalize.go:287-305`](../../../internal/platform/jobs/local/broker_finalize.go#L287-L305) e [`broker_finalize.go:129-175`](../../../internal/platform/jobs/local/broker_finalize.go#L129-L175):
   - Riconoscere gli artefatti già pubblicati a monte (`ArtifactMetadata["drive_publication"] == "published"` con `drive_file_id != ""` e `sha256` valido di 64 char).
   - Non pretendere `ref.Path != ""` e **non** staging/caricare nulla in `data/cas` né accodare `finalize.drive_delivery.requested.v1`; costruire direttamente il `finalization.PublishedArtifact` con `Location{Provider: "drive", FileID: driveFileID, WebViewLink: driveLink, Action: PublishReused}` e registrare la delivery completata in `job_results`.
2. In [`internal/app/modules/script/remote_final_job_config.go:60-74`](../../../internal/app/modules/script/remote_final_job_config.go#L60-L74):
   - Allegare `prepare.DeliveryPlan` **solo** quando il job ha richiesto consegna su Drive (non sui run di test/solo-URL), passando eventualmente `folder_id` / `filename` dal payload se il contratto Master 51 lo supporta (vedi Ticket 03 della serie Speed Optimization).

---

## 3. Test e Criteri di Accettazione

1. **Unit & Integration test (`artifacts_persistence_test.go`, `broker_finalize_test.go`, `remote_final_job_download_test.go`):**
   - `final_video` senza `drive_folder_id` e senza `publish_final_video_to_drive`: `drive_publication="disabled"`, **0 eventi** `finalize.drive_delivery.requested.v1`, **0 byte** scritti in `data/cas`.
   - `final_video` con `drive_folder_id="1J_xUGo..."` e Master senza delivery diretta: pubblicato solo in quel folder (mai in `youtube_clip`).
   - `final_video` con `DeliveryStatus="SUCCEEDED"`, `DriveFileID="1abc..."` e `Path=""`: `CompleteWithArtifacts` termina `SUCCEEDED` in `< 500ms` senza errori di `no local path`, registra `drive_file_id` in DB e `/full`, con **0 download** e **0 upload** dal Producer 77.
2. **Verifica live:**
   - Run di certificazione senza `drive_folder_id`: **0 file** creati su Google Drive.
   - Run di produzione con `drive_folder_id` + `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID`: unico file su Drive = `<titolo>.mp4` consegnato direttamente dal Master 51.

---

## Esito implementazione (2026-12-02)

- `final_video.mp4` è pubblicato su Drive solo con `render.drive_folder_id` o `publish_final_video_to_drive: true`; il fallback sulla cartella catalogo `youtube_clip` è stato rimosso.
- Il broker accetta artefatti già pubblicati dal Master 51 (`prepublishedStagedArtifact`, `PublishReused`, `DrivePublicationPublished`): `Ref.Path == ""` non blocca più `CompleteWithArtifacts` e non avvengono download/upload dal Producer 77.
- Il piano di delivery viene costruito solo se `finalJobDriveDeliveryRequested`.
- Test: `remote_final_job_delivery_test.go`, `zero_runtime_drive_budget_test.go` (verdi).
- Residuo: certificazione live (run senza folder → 0 file Drive; run con folder → unico file consegnato dal Master 51).
