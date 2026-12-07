# Drive & ObjectStore Cleanup — Indice Ticket (2026-12-02)

**Data:** 2026-12-02  
**Obiettivo architetturale:**
1. **Zero upload su Google Drive a runtime** durante i job `script.generate`.
2. **Su Google Drive deve finire SOLO `final_video.mp4` e SOLO se richiesto** (e preferibilmente consegnato direttamente dal Master 51 senza doppio hop sul 77).
3. **ObjectStore locale (`docker-objectstore-1`) effimero:** trattiene gli asset intermedi giusto il tempo che il Master remoto li scarichi (+ breve finestra di retry/riuso), poi si ripulisce automaticamente.
4. **Staging/scratch locali puliti in automatico**, preservando il CAS locale delle immagini entità.

**Repository coinvolti:** `refactored/` (PipelineGen) e `RenderingGen/objectstore/`  
**Riferimenti correlati:**
- [`../pipeline-speed-optimization-2026-12-02/00-INDEX.md`](../pipeline-speed-optimization-2026-12-02/00-INDEX.md)
- [`../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md`](../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md)

---

## 0. Esito (2026-12-02) — superato in parte il 2026-12-07

Tutti i 7 ticket sono **CHIUSI**: implementati, testati, deployati sul Producer 77 e verificati con misure reali.

**Correzione del 2026-12-07.** La riga «0 upload salvo consegna richiesta»
non descrive più il comportamento reale: la policy
`PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` è attiva, ma 128 payload in
`ops/jobs/` chiedono `entity_images.upload_to_drive: true` e il finalizer
pubblica. Misura: **401 `drive_publish`, 806,3 s, 125,7 MB** tra il 5/12
12:59 e il 7/12 10:00. La condizione chiusa dal ticket 01 vale solo per i
payload che non chiedono Drive. Il residuo è tracciato in
[`../drive-locale-20261207/`](../drive-locale-20261207/00-INDEX.md)
(ticket 01 per le immagini; 02–05 per gli altri passaggi Drive evitabili).

| Evidenza | Prima | Dopo |
|---|---:|---:|
| Upload Drive a runtime (immagini entità, `script.json`, `final_audio`, `final_video`) | 1.815+ chiamate/48h | **0** salvo consegna richiesta |
| Volume `docker_objectstore-data` | 24,37 GB | **6,95 GB** (TTL 24h, cap 8 GiB, sweep 15m) |
| Scratch locale (`final-audio` + `/var/tmp/pipelinegen`) | ~10,8 GB | **-3,13 GiB** al primo `velox gc`; poi pulizia ogni 6h |
| URL ObjectStore firmati | 7 giorni | **6h** (clamp 30m–48h) |

Deploy host: drop-in `artifact-drive-policy.conf` attivo (`PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`), `pipelinegen-scratch-gc.timer` abilitato, `docker-objectstore-1` ricreato con l'immagine aggiornata, drop-in obsoleto `zz-localized-render-drive-reuse.conf` rimosso, `pipelinegen.service` riavviato.

Restano solo le certificazioni **live per-job** (descritte nei §Test e Criteri di Accettazione di ogni ticket): un job `script.generate` con entità nuove senza upload (`drive_publish` = 0 righe), un job `final_job` senza eventi outbox `voiceover`/`script`, e un run con/senza `drive_folder_id` con unico file consegnato dal Master 51. `go run ./cmd/archcheck` è **verde** dal 2026-12-03 (`exit 0`, `has_hard_gate_hits: false`; restano solo residui non fatali `bare-key-residue` / `comment-only`): le sei violazioni citate in questo indice erano di `verify-main` e sono state chiuse da `c3299240c`, non da questi ticket. Sul lato codice, `RenderingGen/objectstore/` (TTL/LRU sweeper e `DELETE` oggetto) è **committato** in `e899708`, non più nel working tree. Il 2026-12-03 il sweeper ha ricevuto il set `Pinned` (`OBJECTSTORE_PINNED_KEYS`/`OBJECTSTORE_PINNED_FILE`): gli asset condivisi come i font Inter non possono più essere rimossi da TTL o cap LRU (vedi il ticket De Gennaro, § “Workspace/ObjectStore e font condivisi”).

---

## 1. Stato attuale misurato (1–2 dicembre 2026)

### A. Cosa è già pulito (0 upload Drive nei job `script.generate` `final_job=true`)
- **Voiceover per scena (MP3 TTS):** solo locale (`drive_link: ""`).
- **Overlay render (Chronon/RenderingGen):** solo ObjectStore (`RequireObjectStoreBeforeReturn = true`).
- **Clip localizzate (`localized_renders`):** solo ObjectStore (`SkipDrivePublication = true`).
- **Audio master sincrono (`publishFinalAudio`):** già spento (il Master 51 scarica da ObjectStore HTTPS).

### B. Cosa va ancora su Drive / si accumula su disco inutilmente

| Superficie | Stato attuale misurato (1–2 dic 2026) | Ticket |
|---|---|---|
| Immagini entità (`vidrush`) | **1.744 upload Drive sincroni a runtime** (`623,8 MB`, **68,5 min**; picchi di 15–17 min/job) | [01](./01-VIDRUSH-ENTITY-IMAGES-RUNTIME-DRIVE-UPLOADS.md) |
| `final_audio.m4a` (37–46 MB) | **46 upload Drive post-job** (effetto collaterale + copia permanente in `data/cas`) | [02](./02-FINAL-AUDIO-ACCIDENTAL-POSTJOB-DRIVE-UPLOAD.md) |
| `script.json` (~240 KB) | **26 upload Drive post-job** (flag `skip_script_json_drive_publication` opt-out anziché opt-in) | [03](./03-SCRIPT-JSON-DEFAULT-DRIVE-UPLOAD.md) |
| `final_video.mp4` (200–452 MB) | **45 upload Drive** sempre obbligatori (fallback in `youtube_clip` se manca folder) + bug `ref.Path == ""` che blocca consegna diretta Master 51 | [04](./04-FINAL-VIDEO-OPTIONAL-DRIVE-DELIVERY-AND-PREPUBLISHED-BUG.md) |
| `docker-objectstore-1` (`:9000`) | **24,37 GB** su `docker_objectstore-data`, URL firmati 7 giorni, nessun TTL sweeper né `DELETE` | [05](./05-EPHEMERAL-OBJECTSTORE-TTL-AND-POST-JOB-CLEANUP.md) |
| CAS / Scratch locali (`77`) | **~17,0 GB** non gestiti (`data/cas` 4,2 GB misto immagini+staging, `final-audio` 3,3 GB, `final-job-fragments` 2,0 GB, `/var/tmp/pipelinegen` ~7,5 GB) | [06](./06-LOCAL-CAS-ISOLATION-AND-SCRATCH-GC-AUTOMATION.md) |
| Default legacy & dead code | `clip_render_delivery_mode` default `"drive"`, dead code `publishFinalAudio`, config Drive ambigua | [07](./07-LEGACY-DRIVE-DEFAULTS-AND-UNUSED-POLICY-CLEANUP.md) |

*(I job separati di ingest catalogo `youtube_clip.extract` e `media.stock` restano volutamente fuori ambito: continuano a popolare le cartelle catalogo di Drive.)*

---

## 2. Elenco Ticket e Ordine Sicuro di Esecuzione

| # | Ticket | Priorità | Cosa elimina | Prerequisiti / Note |
|---|---|---|---|---|
| 01 | [01-VIDRUSH-ENTITY-IMAGES-RUNTIME-DRIVE-UPLOADS.md](./01-VIDRUSH-ENTITY-IMAGES-RUNTIME-DRIVE-UPLOADS.md) | **P0** | 100% upload Drive immagini a runtime (fino a -15 min/job) | Aggiornare tutti i 6 check `DriveLink != ""` in `vidrush` prima di attivare `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` |
| 02 | [02-FINAL-AUDIO-ACCIDENTAL-POSTJOB-DRIVE-UPLOAD.md](./02-FINAL-AUDIO-ACCIDENTAL-POSTJOB-DRIVE-UPLOAD.md) | **P0** | Upload Drive `final_audio.m4a` + copia 40 MB in `data/cas` | Indipendente, modifica minima (`artifacts_persistence.go`) |
| 03 | [03-SCRIPT-JSON-DEFAULT-DRIVE-UPLOAD.md](./03-SCRIPT-JSON-DEFAULT-DRIVE-UPLOAD.md) | **P1** | Upload Drive di default di `script.json` | Indipendente, mantiene retrocompatibilità payload |
| 04 | [04-FINAL-VIDEO-OPTIONAL-DRIVE-DELIVERY-AND-PREPUBLISHED-BUG.md](./04-FINAL-VIDEO-OPTIONAL-DRIVE-DELIVERY-AND-PREPUBLISHED-BUG.md) | **P0** | Upload Drive non richiesto di `final_video.mp4` + sblocca consegna diretta Master 51 | Prerequisito per attivare `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` (Speed Ticket 03) |
| 05 | [05-EPHEMERAL-OBJECTSTORE-TTL-AND-POST-JOB-CLEANUP.md](./05-EPHEMERAL-OBJECTSTORE-TTL-AND-POST-JOB-CLEANUP.md) | **P0** | Accumulo infinito su `docker-objectstore-1` (da 24,4 GB a < 8 GB) | Tocca `RenderingGen/objectstore/` + `final_job_objectstore.go` |
| 06 | [06-LOCAL-CAS-ISOLATION-AND-SCRATCH-GC-AUTOMATION.md](./06-LOCAL-CAS-ISOLATION-AND-SCRATCH-GC-AUTOMATION.md) | **P1** | ~17 GB di scratch/staging locali senza GC | Da fare **insieme o prima** della bonifica `data/cas` così le immagini del Ticket 01 non vengono mai toccate |
| 07 | [07-LEGACY-DRIVE-DEFAULTS-AND-UNUSED-POLICY-CLEANUP.md](./07-LEGACY-DRIVE-DEFAULTS-AND-UNUSED-POLICY-CLEANUP.md) | **P2** | Default `"drive"` residui, dead code, guardia anti-regressione | Eseguire dopo i Ticket 01–04 |

---

## 3. Flusso Target dopo i Ticket 01–07

```mermaid
flowchart LR
    A["Producer 77<br/>script + TTS + vidrush (CAS locale)<br/>+ overlay GPU"] -->|"Solo asset del job<br/>TTL 6-24h"| B["ObjectStore locale (:9000)<br/>https://77.93.152.122/objects/"]
    B -->|"Download HTTPS firmato<br/>(6h)"| C["Master 51 + Worker Remoto<br/>mux finale (~12s)"]
    C -->|"Solo se richiesto<br/>(drive_folder_id)"| D["Google Drive<br/>SOLO final_video.mp4"]
    C -.->|"Job SUCCEEDED:<br/>DELETE / TTL sweep"| B
```
