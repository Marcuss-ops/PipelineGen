# Ticket 01 — Eliminare gli upload sincroni su Google Drive delle immagini entità (`vidrush`) a runtime

**Data:** 2026-12-02  
**Priorità:** P0 — unico upload Google Drive rimasto sul critical path sincrono di `script.generate`  
**Stato:** CHIUSO CONDIZIONATAMENTE (2026-12-02) — implementato e deployato; **corretto il 2026-12-07:** la policy salta Drive solo quando il payload non chiede `entity_images.upload_to_drive: true`, e 128 payload lo chiedono ancora. Misura attuale: 401 `drive_publish`, 806,3 s, 125,7 MB. Residuo tracciato nel ticket [01 della wave Drive → locale](../drive-locale-20261207/01-immagini-entita-upload-drive-sincrono.md).  
**Impatto stimato:** **-100% upload Google Drive a runtime**; risparmio fino a **5–15 minuti** di tempo cumulativo I/O sui job con nuove entità; elimina l'uso inutile di quota Drive per la libreria immagini.

---

## 1. Problema ed Evidenza Reale

Analisi su `data/observability/api_requests.db.sqlite` (finestra `2026-12-01` .. `2026-12-02`):

| Metrica (`script.generate` → `stage=publish`, `op=drive_publish`) | Valore osservato (48h) |
|---|---:|
| Totale chiamate `drive_publish` a runtime | **1.744** |
| Byte totali caricati su Google Drive | **623,8 MB** |
| Tempo cumulativo speso in upload Drive | **4.109,1 s (68,5 minuti)** |
| Picco su singolo job (`job_1796121602295500744_3064f0aa`) | **381 upload** (`95,0 MB`, **880,7 s = 14,7 min**) |
| Secondo picco (`job_1796140893593458085_dc0f42c3`) | **361 upload** (`130,2 MB`, **1.019,2 s = 17,0 min**) |

Le immagini scaricate per gli overlay entità (da DuckDuckGo / Wikimedia / web) vengono già promosse nel **CAS locale** (`data/cas`, gestito da `BuildVidRushCASStore`) e servite al worker GPU locale `RenderingGen` direttamente da disco (`LocalPath` in [`render_queue_submit.go:432`](../../../internal/capabilities/scripts/renderqueue/render_queue_submit.go#L432)). Il Master remoto (`veloxmanager.duckdns.org`) **non legge mai le immagini sorgenti**: riceve solo gli overlay MP4 già renderizzati da Chronon/RenderingGen tramite ObjectStore HTTPS.

Caricare ogni singola immagine entità su Google Drive (`images_root_folder = 1-jaglYikruz_OkXlg_L07ZcU-ii5fiRy`) durante l'esecuzione del job è quindi **puro spreco di latenza e quota API**.

---

## 2. Causa Radice (verificata nel codice)

1. **Upload incondizionato in `vidRushArtifactFinalizer.Finalize`:**
   - In [`internal/app/modules/vidrush/vidrush_materialization.go:166-208`](../../../internal/app/modules/vidrush/vidrush_materialization.go#L166-L208), dopo aver salvato l'immagine nel CAS locale (`f.promoteArtifactToCAS`), viene **sempre** invocato `f.preparation.Prepare(ctx, verified)`, che carica il file su Google Drive sotto `<images_root_folder>/<canonical-entity-slug>/`.
   - Il flag del payload `media_plan.extraction.entity_images.upload_to_drive` ([`internal/capabilities/scripts/runner_overlay_plan_branch.go:152`](../../../internal/capabilities/scripts/runner_overlay_plan_branch.go#L152)) controlla **solo** l'audit (`EntityImagesRequireDrive`), **non** blocca l'upload nel finalizer!
2. **`DrivePolicy` (ELIM-03) implementata ma inattiva:**
   - [`internal/capabilities/finalization/artifact_drive_policy.go:78-102`](../../../internal/capabilities/finalization/artifact_drive_policy.go#L78-L102) espone `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` per saltare Drive sugli artefatti con `artifact_role: "intermediate"`, ma:
     - la variabile non è impostata nei drop-in systemd di `pipelinegen.service` (default `"all"`);
     - **nessun producer nel repository** valorizza `ArtifactMetadata[finalization.MetadataArtifactRole] = string(finalization.RoleIntermediate)`.
3. **Dipendenza residua da `DriveLink != ""` in 6 punti di `vidrush` (trappola da gestire con cura!):**
   Se si salta Drive senza aggiornare questi 6 punti, le immagini salvate solo nel CAS locale non vengono considerate "pronte" né riutilizzate in cache:
   - [`internal/capabilities/scripts/vidrush/vidrush_fanout_plan.go:354,402-405`](../../../internal/capabilities/scripts/vidrush/vidrush_fanout_plan.go#L354) (`readyVidRushCandidateWithMode` / `internetImageCandidateReady`): richiede `strings.TrimSpace(candidate.DriveLink) != ""`.
   - [`internal/capabilities/scripts/vidrush/entity_image_catalog_persist.go:320-324`](../../../internal/capabilities/scripts/vidrush/entity_image_catalog_persist.go#L320-L324) (`applyEntityImageCatalogMaterialization`): scarta le righe di catalogo con `materialization.DriveLink == ""`.
   - [`internal/capabilities/scripts/vidrush/processor_vidrush_image_dedupe.go:51`](../../../internal/capabilities/scripts/vidrush/processor_vidrush_image_dedupe.go#L51): richiede `candidate.DriveLink != ""`.
   - [`internal/capabilities/scripts/vidrush/processor_vidrush_materialize_run.go:450,456`](../../../internal/capabilities/scripts/vidrush/processor_vidrush_materialize_run.go#L450): salva in cache in-memory/persistente solo se `strings.TrimSpace(persisted.DriveLink) != ""`.
   - [`internal/app/modules/vidrush/entity_image_provenance.go:41-48,65`](../../../internal/app/modules/vidrush/entity_image_provenance.go#L41-L48) (`reusePublishedImageByContent`): la query PG filtra `AND (COALESCE(drive_link, '') <> '' OR COALESCE(drive_file_id, '') <> '')`.
   - [`internal/capabilities/scripts/vidrush/media_resolver_entity_matching.go:388-393`](../../../internal/capabilities/scripts/vidrush/media_resolver_entity_matching.go#L388-L393) (`entityImagePreviewURL`): usa Drive o `SourceURL`; con CAS locale deve restare valido `LocalPath` (già usato da [`render_queue_submit.go:432`](../../../internal/capabilities/scripts/renderqueue/render_queue_submit.go#L432)).

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Marcare le immagini entità come `RoleIntermediate` e attivare la policy
1. In [`internal/app/modules/vidrush/vidrush_materialization.go:177-205`](../../../internal/app/modules/vidrush/vidrush_materialization.go#L177-L205):
   - Quando l'artefatto è un'immagine entità (`isPublishedImageCandidate(candidate)`) e il chiamante non ha richiesto esplicitamente Drive (`upload_to_drive: true`), popolare `verified.ArtifactMetadata = map[string]any{finalization.MetadataArtifactRole: string(finalization.RoleIntermediate)}`.
   - In [`internal/capabilities/assets/finalizer/artifact_preparation.go:97-106`](../../../internal/capabilities/assets/finalizer/artifact_preparation.go#L97-L106), `Prepare` salterà automaticamente Drive e restituirà `Location{Provider: "objectstore", FileID: sha256}` (zero chiamate HTTP Google API).
2. Aggiungere il drop-in systemd `/etc/systemd/system/pipelinegen.service.d/artifact-drive-policy.conf`:
   ```ini
   [Service]
   Environment=PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables
   ```
   *(Rollback immediato senza rebuild: `PIPELINE_ARTIFACT_DRIVE_POLICY=all`.)*

### Passo 2 — Rendere i 6 predicati di `vidrush` indipendenti da `DriveLink` (CAS-first)
1. **`vidrush_fanout_plan.go:354,402-405`:** in `internetImageCandidateReady` e `readyVidRushCandidateWithMode`, considerare un candidato persistito valido quando ha `PersistenceStatus == persisted` + `len(ContentSHA256) == 64` + **( `DriveLink != ""` OR `LocalPath != ""` )**.
2. **`entity_image_catalog_persist.go:319-342`:** in `applyEntityImageCatalogMaterialization`, non richiedere `materialization.DriveLink != ""` se `resolveMaterializedImageLocalPath(contentStore, materialization.ContentSHA256)` restituisce un file esistente nel CAS locale.
3. **`processor_vidrush_image_dedupe.go:51`:** accettare `(candidate.DriveLink != "" || candidate.LocalPath != "") && len(candidate.ContentSHA256) == 64`.
4. **`processor_vidrush_materialize_run.go:450,456`:** scrivere nella cache `materialized` quando `PersistenceStatus == persisted` e `(persisted.DriveLink != "" || (persisted.LocalPath != "" && len(persisted.ContentSHA256) == 64))`.
5. **`entity_image_provenance.go:41-67`:** in `reusePublishedImageByContent`, rimuovere il filtro SQL obbligatorio su `drive_link`/`drive_file_id` e verificare invece che il file esista nel CAS locale (`f.cas.LocalPath(contentSHA256)`) o abbia `drive_link`.
6. **`runner_overlay_plan_branch.go:152`:** lasciare `EntityImagesRequireDrive = false` di default quando `entity_images.upload_to_drive` non è `true`, così l'audit entità (`ApplyRequestedEntityImageContract`) accetta immagini risolte da CAS locale (`LocalPath` + `ContentSHA256`).

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/vidrush/...`, `internal/app/modules/vidrush/...`):**
   - Immagine entità nuova con `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`: **0 chiamate** a `PublisherPort.Publish`, promozione in CAS locale, salvataggio in PG e `entity_image_catalog_materializations` con `drive_link=""`.
   - Seconda esecuzione sulla stessa entità: hit immediato dal catalogo/CAS locale senza re-download e senza Drive.
   - `overlayplan` + `render_queue_submit.go`: gli overlay entità renderizzano correttamente su Chronon leggendo `LocalPath` dal CAS.
   - Retrocompatibilità: con `PIPELINE_ARTIFACT_DRIVE_POLICY=all` il vecchio comportamento resta invariato.
2. **Verifica live su un job `script.generate` con nuove entità:**
   - In `run_operation_observations`, per `stage='publish'` e `operation='drive_publish'`: **0 righe**.
   - Metrica Prometheus `artifact_drive_publish_skipped_total{kind="image"}` incrementa correttamente.

---

## Esito implementazione (2026-12-02)

- Le immagini entità vengono registrate con `artifact_role: intermediate`; `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` (`internal/capabilities/finalization`) salta l'upload Drive lasciando i byte nel CAS locale.
- Readiness CAS-first: i 6 check `DriveLink != ""` di `vidrush` accettano `DriveLink` **oppure** `LocalPath` + sha256 esadecimale valido (`internal/kernel/script/verified_artifact.go`, `internal/capabilities/scripts/vidrush/*`).
- Drop-in `scripts/systemd/pipelinegen.service.d/artifact-drive-policy.conf` installato su host e attivo nel processo (`/proc/<pid>/environ` → `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`); rollback = `all`.
- Test: `entity_image_cas_readiness_test.go`, `vidrush_materialization_test.go` (verdi).
- Residuo: certificazione live su un job con entità nuove (`drive_publish` = 0 righe in `run_operation_observations`).
