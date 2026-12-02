# Ticket 02 — Eliminare l'upload post-job su Google Drive di `final_audio.m4a` (effetto collaterale)

**Data:** 2026-12-02  
**Priorità:** P0 — upload inutile da 37–46 MB su OGNI singolo job `script.generate`  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job.  
**Impatto stimato:** Elimina **100% degli upload Drive di `final_audio.m4a`** (~20–25s di banda Drive + ~40 MB di copia permanente in `data/cas` risparmiati per ogni job).

---

## 1. Problema ed Evidenza Reale

Analisi di `data/jobs/jobs.db.sqlite` (`outbox_events`) e `data/observability/api_requests.db.sqlite` (`2026-12-01` .. `2026-12-02`):

- **46 eventi** `finalize.drive_delivery.requested.v1` completati con `kind: "voiceover"`, `filename: "final_audio.m4a"`.
- Dimensione media per job long-form: **37–46 MB** (es. Gratteri r6 `job_1796227148282603684_b1170d46`: `37,0 MB`; Gratteri r5: `38,4 MB`; Gratteri r4: `45,9 MB`).
- Tempo di trasferimento in background su Google Drive: **~20–25 secondi per job**, preceduti da ~1s di copia sincrona in `data/cas` durante `post_writer_finalize` (copia che **non viene mai cancellata**).

Il Master remoto (`veloxmanager.duckdns.org`) **non usa Google Drive per l'audio finale**: riceve l'audio direttamente via URL HTTPS firmato dall'ObjectStore locale (`PublishFinalJobLocalObject` in [`internal/capabilities/scripts/finaljob/final_job_handoff.go:191-212`](../../../internal/capabilities/scripts/finaljob/final_job_handoff.go#L191-L212)). Nessun utente o servizio consuma `final_audio.m4a` da Google Drive.

---

## 2. Causa Radice (regressione involontaria verificata nel codice)

1. In [`internal/capabilities/scripts/runner_phase_audio_finalize.go:65-70`](../../../internal/capabilities/scripts/runner_phase_audio_finalize.go#L65-L70), il publisher sincrono su Drive dell'audio finale è stato **intenzionalmente spento**:
   ```go
   // Final jobs publish the certified local audio bytes directly to the
   // HTTPS Objectstore during handoff, so they never need this Drive round-trip.
   func publishFinalAudioNeeded(req contract.GenerateRequest, r *Runner) bool {
       return false
   }
   ```
2. Poiché `publishFinalAudio` non gira più, `result.FinalAudio.DriveFileID` resta vuoto (`""`).
3. Alla chiusura del job, [`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go:93-99,193-224`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L93-L99) inserisce comunque `final_audio.m4a` nel manifest **senza** impostare `drive_publication: "disabled"` (non esiste nemmeno un campo `SkipFinalAudioDrivePublication` in `PersistOptions`).
4. In [`internal/capabilities/jobs/worker_artifact_manifest.go:189-191`](../../../internal/capabilities/jobs/worker_artifact_manifest.go#L189-L191), il dedup guard `if a.ReferencesPublishedAudio() { continue }` (che prima saltava l'upload quando `publishFinalAudio` aveva già caricato su Drive) ora restituisce **`false`** perché `drive_file_id` è vuoto!
5. Di conseguenza, [`internal/platform/jobs/local/broker_finalize.go:138-167`](../../../internal/platform/jobs/local/broker_finalize.go#L138-L167) ricopia i 40 MB in `data/cas` e accoda `finalize.drive_delivery.requested.v1`, caricando `final_audio.m4a` su Google Drive su **ogni singolo job**.

---

## 3. Piano di Risoluzione Dettagliato

1. **Disabilitare di default la pubblicazione Drive di `final_audio.m4a` (`artifacts_persistence.go`):**
   - Estendere `PersistOptions` in [`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go:48-50`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L48-L50) con `PublishFinalAudioToDrive bool` (default **`false`** — oppure `SkipFinalAudioDrivePublication` con default **`true`** a livello di `GenerateRequest` / `OutputSpec`).
   - In `persistFinalAudioArtifact` ([`artifacts_persistence.go:193-248`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L193-L248)), quando la pubblicazione su Drive non è esplicitamente richiesta, impostare:
     ```go
     metadata[finalization.DrivePublicationMetadataKey] = finalization.DrivePublicationDisabled
     ```
   - Il broker in [`broker_finalize.go:134-137`](../../../internal/platform/jobs/local/broker_finalize.go#L134-L137) supporta **già nativamente** `drivePublicationDisabled(va)`: salta sia la copia in `data/cas` (`stageDeferredDrivePublication`) sia l'evento `finalize.drive_delivery.requested.v1`, e registra l'artefatto come `delivery_status: "local_only"` mantenendo intatto il manifest certificato e lo SHA-256.
2. **Evitare la copia fisica ridondante su disco quando Drive è disabilitato:**
   - In `persistFinalAudioArtifact` ([`artifacts_persistence.go:204`](../../../internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go#L204)), `copyCertifiedAudio` usa già `os.Link` (hardlink) sullo stesso filesystem; assicurarsi che quando `drive_publication == disabled` non vengano create copie aggiuntive in `data/cas`.
3. **Verificare i 3 chiamanti di `PersistGeneratedArtifactsWithOptions`:**
   - [`internal/capabilities/scripts/jobs/generation_handler.go:359`](../../../internal/capabilities/scripts/jobs/generation_handler.go#L359)
   - [`internal/capabilities/scripts/jobs/generation_single_executor.go:156`](../../../internal/capabilities/scripts/jobs/generation_single_executor.go#L156)
   - [`internal/capabilities/scripts/jobs/generation_final_job_languages.go:105`](../../../internal/capabilities/scripts/jobs/generation_final_job_languages.go#L105)
   Assicurarsi che tutti e tre passino l'opzione esplicita (default: nessun upload Drive per `final_audio.m4a`).
4. **Escludere `final_audio` dalla deferral list implicita (difesa in profondità):**
   - In [`internal/platform/jobs/local/broker_finalize_deferred.go:59-64`](../../../internal/platform/jobs/local/broker_finalize_deferred.go#L59-L64), mantenere il routing differito solo quando un chiamante richiede esplicitamente Drive (mai quando `drive_publication == disabled`).

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/adapters/processor/artifacts/...` e `internal/platform/jobs/local/broker_finalize*_test.go`):**
   - Job `script.generate` con payload standard (nessuna richiesta di Drive per l'audio): `persistFinalAudioArtifact` emette `drive_publication="disabled"`, il broker produce `delivery_status="local_only"`, **0 byte** scritti in `data/cas` e **0 eventi** `finalize.drive_delivery.requested.v1` di `kind="voiceover"`.
   - Job con opt-in esplicito (`publish_final_audio_to_drive: true`): continua a pubblicare `final_audio.m4a` su Drive come prima.
2. **Verifica live:**
   - Su un job `script.generate` (`final_job: true`) completato: nella tabella `outbox_events` di `jobs.db.sqlite` **non compare** nessun evento `finalize.drive_delivery.requested.v1` con `kind="voiceover"`.
   - `post_writer_finalize` non esegue `objectstore_upload` per `final_audio.m4a`.

---

## Esito implementazione (2026-12-02)

- `final_audio.m4a` emette `drive_publication="disabled"` per default; opt-in esplicito via `publish_final_audio_to_drive: true` (`internal/capabilities/scripts/adapters/processor/artifacts/artifacts_persistence.go`).
- Nessun evento outbox `finalize.drive_delivery.requested.v1` di `kind=voiceover` senza richiesta; il broker produce `delivery_status="local_only"` e non scrive in `data/cas`.
- Il master audio resta raggiungibile dal Master 51 via ObjectStore (`VELOX_OBJECTSTORE_URL_TTL` 6h, clamp 30m–48h) e viene rimosso a fine job (`DeleteFinalJobObject`).
- Test: `artifacts_persistence_drive_optin_test.go` (verde).
- Residuo: verifica live su un job `final_job: true` (nessun evento voiceover in `outbox_events`).
