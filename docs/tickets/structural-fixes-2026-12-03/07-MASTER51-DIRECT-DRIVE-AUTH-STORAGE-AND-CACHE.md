# Ticket 07 — Integrazione completa Producer 77 ↔ Master 51 (`v1.4.55`): consegna diretta Drive per-job, auth `HEAD`/`Range`, bonifica 9.041 righe DB e cache CAS

**Data:** 2026-12-03
**Priorità:** **P0** — elimina `-75s / -166s` di doppio hop a video e ripristina integrità/cache sul cluster Master 51
**Stato:** PARZIALE — Passi 1–2 certificati live il 2026-12-03; patch reconciler `0001` committata e deployata il 2026-12-09 (probe read-only attivo; 7 asset mancanti rilevati senza mutazioni); patch placement `0002` committata e deployata il 2026-12-09 (metriche live su tre longform ancora aperte). Scope M2M Producer aggiornato e verificato il 2026-12-09. Fase A del ticket 03 ha ora un test di contratto verde su Master; il gate di versione Worker per rimuovere il remux Producer non è ancora certificato. Aggiornamento operativo dettagliato in fondo al ticket. *(consolida e aggiorna al deploy `ceaa674d` del 2026-12-03 [`../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md`](../pipeline-speed-optimization-2026-12-02/03-REMOTE-FINAL-JOB-LOCAL-DOWNLOAD-DOUBLE-HOP.md), [`../totti-ilary-certification-2026-11-30/26-REMOTE-DRIVE-ASSET-REDIRECT-TO-LOGIN.md`](../totti-ilary-certification-2026-11-30/26-REMOTE-DRIVE-ASSET-REDIRECT-TO-LOGIN.md), [`../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md`](../totti-ilary-certification-2026-11-30/35-STEP4-STEP5-MULTILANG-SPEED-AND-REMOTE-WORKER.md) e GitHub `#46` / `#40`)*
**Repository coinvolti:** `refactored/` (Producer 77) e `Marcuss-ops/VeloxEditiingg` (Master 51 + worker `host_57_129_132_133`)

---

## 1. Stato Live Verificato (2026-12-03) e Problemi Aperti

Il 2026-12-03 Master 51 è stato aggiornato a **`v1.4.55` (`ceaa674d`)** con lo streaming relay verso Google Drive (`folder_id`, `subfolder_name`, `filename` nel `delivery_plan`), il supporto `HEAD`/`Range 206` su `/api/v1/jobs/{id}/artifact` e il fix worker sugli stale-fence ACK (`e088b73c`).

Nonostante il deploy su Master 51, **cinque problemi impediscono ancora di incassare il beneficio in produzione**:

1. **Consegna diretta Master 51 → Drive ancora inattiva (`artifact_download_ms = 42s–102s` + `85s` ri-upload):**
   - Su Producer 77 manca la configurazione `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` nei drop-in systemd (`/etc/systemd/system/pipelinegen.service.d/`).
   - In `internal/app/modules/script/remote_final_job_config.go:69-83`, `attachFinalJobDriveDeliveryPlan` popola solo `DestinationID` globale e **non invia `folder_id`, `subfolder_name` e `filename`** richiesti dal singolo payload (`req.Render.DriveFolderID`, `req.Render.DriveSubfolderName`), che `ceaa674d` (`DataServer/internal/deliveries/providers/drive_routing.go`) ora accetta e valida.
2. **Disallineamento autenticazione su `HEAD`/`GET /api/v1/jobs/{id}/artifact` (`401 m2m_token_rejected`):**
   - Su Master 51 `ceaa674d`, la route `/api/v1/jobs/{id}/artifact` richiede una credenziale **M2M con scope `jobs.submit`** e rifiuta il bearer admin con `401 m2m_token_rejected`.
   - Ma Producer 77 in `internal/app/modules/script/remote_final_job_artifact.go:187-260` chiama `probeArtifact` e `downloadFinalArtifact` usando `a.artifactToken` (il bearer admin separato da `client.Token` M2M!): se `probeArtifact` riceve `401`, ignora silenziosamente l'errore (`size, ranges = 0, false`, riga `188-192`) disattivando le 8 connessioni parallele, oppure fallisce il download!
3. **Catalogo locale Master 51 desincronizzato (`9.041` righe `READY/local` con `0` file su disco):**
   - Dall'audit del DB di produzione Master 51 (`95df0d3de`): tutte le `9.041` righe asset `READY` con `storage_provider=local` (`~19,8 GB` registrati: `8.362` `video_segment`, `557` prepared-window, `231` `drive_deferred`, `269` `creator_upload`, ecc.) puntano a path inesistenti (`.velox/data/storage/assets` è vuota).
4. **CAS hit rate `0%` sul worker remoto (`0/78` e `0/71` hit):**
   - I job di produzione ispezionati mostrano zero riuso CAS e zero future-task reservation perché manca il placement cache-aware sullo stesso worker tra `PREPARE → FINALIZE` e tra lingue sequenziali dello stesso progetto.
5. **Lacune operative residue su Master 51 / Worker:**
   - Asset Drive passati per riferimento che restituiscono redirect `accounts.google.com/ServiceLogin` solo a runtime sul worker (Totti `#26`);
   - `worker_timing` con `decode_ms`/`compose_ms`/`encode_ms`/`mux_ms`/`upload_ms` a `0`;
   - `DELETE /api/v1/jobs/{id}` non propagato via gRPC per interrompere subito un task già in esecuzione sul worker.

---

## 2. Piano di Risoluzione Strutturale Completo

### Passo 1 — Cablare end-to-end la consegna diretta per-job Master 51 → Google Drive
1. **Su Master 51 (`VeloxEditiingg`):**
   - Registrare/verificare nel DB/OpenBao di produzione la destination Google Drive canonica (annotando il relativo `destination_id`).
2. **Su Producer 77 (`refactored/`):**
   - Estendere `FinalJobDeliveryPlanEntryV1` (`internal/capabilities/scripts` + `internal/app/modules/script/remote_final_job_config.go:69-83`) per passare i metadati tipizzati attesi da `ceaa674d`:
     - `folder_id`: `req.Render.DriveFolderID` (se specificato nel payload);
     - `subfolder_name`: `req.Render.DriveSubfolderName`;
     - `filename`: nome deterministico del master MP4 per progetto/lingua.
   - Configurare `/etc/systemd/system/pipelinegen.service.d/final-job-drive-delivery.conf` con `Environment=VELOX_FINAL_JOB_DRIVE_DESTINATION_ID=<id>`.
   - Verificare in `internal/capabilities/scripts/final_job_source.go` e nel finalizer post-writer che quando `receipt.DeliveryStatus == "SUCCEEDED"` e `receipt.DriveFileID != ""` (`receipt.ArtifactPath == ""`):
     - `withDownloadedArtifact` faccia **0 download HTTP** (`artifact_download_ms == 0`);
     - `post_writer_finalize` **non** ricarichi l'MP4 su ObjectStore locale né accodi `finalize.drive_delivery.requested.v1`, ma persista direttamente `drive_file_id`, `artifact_url`, `sha256` e `size_bytes` certificati dal Master.

### Passo 2 — Unificare il contratto Auth su `/api/v1/jobs/{id}/artifact`
1. **Su Producer 77 (`remote_final_job_config.go` + `remote_final_job_artifact.go`):**
   - Usare per `probeArtifact` (`HEAD` / `Range: bytes=0-0`) e `downloadFinalArtifact` la credenziale M2M `client.Token` (`jobs.submit`) proprietaria del job (mantenendo fallback esplicito su `artifactToken` solo per tool legacy di operatore se supportato, e **loggando esplicitamente** un `401/403` in `probeArtifact` invece di degradare silenziosamente a `ranges=false`).
2. **Su Master 51 (`VeloxEditiingg`):**
   - Se `velox download-final` da CLI operatore deve continuare a funzionare con admin token, ammettere su `GET/HEAD /api/v1/jobs/{id}/artifact` sia l'owner M2M (`jobs.submit`) sia lo scope admin `jobs.read`, mantenendo il fail-closed per chiunque altro.

### Passo 3 — Reconciler auditabile del DB `storage_provider=local` su Master 51
In `Marcuss-ops/VeloxEditiingg` (`DataServer/cmd/` o comando admin dedicato):
1. Aggiungere un comando idempotente `reconcile-local-storage` (`--dry-run` di default, `--apply` esplicito con report JSON auditabile):
   - per le righe `READY` + `storage_provider=local` prive di file fisico che sono artefatti effimeri (`video_segment`, `prepared-window`), transizionare lo stato a `EXPIRED` / `PURGED` così il planner non le considera in cache;
   - per le righe con `source_record` esterno (`drive_*`, `https`, `creator_upload`), riportare lo stato a `REMOTE_ONLY` / `DEFERRED` (o quarantena esplicita per le 2 righe prive di source) così un eventuale job futuro le ri-materializza dalla sorgente autentica invece di fallire su file mancante.
2. Eseguire una verifica leggera al boot/periodica che impedisca nuove divergenze silenziose tra stato `READY/local` e filesystem.

**Esito — Passo 3 implementato e certificato live (2026-12-03):**

- **Codice (Master `VeloxEditiingg`, base `3daffa8e`):** nuovo package `DataServer/internal/assetreconcile` (`Scan` read-only, `Reconcile` con `--apply`, `Probe` leggera) + comando `velox-admin reconcile-local-storage --db PATH (--dry-run|--apply) [--assets-dir DIR] [--limit N] [--output PATH] [--actor ID]` (dry-run di default, `--apply` esplicito, DB aperto in modalità forward-only senza migrazioni) + probe read-only periodica registrata nel supervisor (`asset-storage-reconciler`, campione delle 200 righe più recenti) e costruita nel bootstrap asset. Patch pronta: [`patches/0001-master51-asset-storage-reconciler.patch`](./patches/0001-master51-asset-storage-reconciler.patch) (`git apply -p1` dalla radice del repo Master).
- **Classificazione:** riga `READY` + `storage_provider=local` + file assente → se tutte le `source_type` sono effimere (`video_segment`, `video.prepare.window.v1`) la riga passa a `DELETED` con `deleted_at`; se esiste una sorgente esterna (`drive_deferred`, `drive_public`, `https`, `creator_upload`, `file`) passa a `QUARANTINED`. `storage_key` fuori dalla directory asset → sempre `QUARANTINED`. File presente ma `size_bytes` diverso → `size_mismatch` → `QUARANTINED`.
- **Vincolo di schema:** la `CHECK` live su `assets.status` ammette solo `STAGING|READY|QUARANTINED|DELETED`; `EXPIRED`/`PURGED`/`REMOTE_ONLY`/`DEFERRED` del ticket sono mappati su `DELETED`/`QUARANTINED` per non ricostruire in produzione una tabella da 8,4 GB. I consumatori filtrano già `status='READY'` (`internal/assets/service.go`, `preflight.go`, `prepared_window_cache.go`, `store_assets_read.go`), quindi la transizione è fail-closed.
- **Dry-run live (copia del DB):** 9.041 righe scansionate, 9.041 finding: 8.362 `ephemeral_missing_file` → `DELETED`, 679 `external_missing_file` → `QUARANTINED`, 0 `path_outside_root`, 0 `size_mismatch`.
- **Apply produzione Master 51 (`19:44Z`, actor `operator-20261203-local-storage`):** 9.041 applicate, 0 saltate; stato finale `DELETED=8.362`, `QUARANTINED=679`, **0 righe `READY`+`local`**; 9.041 righe `audit_events` con `action=ASSET_STORAGE_RECONCILED` (ID deterministico, `INSERT OR IGNORE`); seconda esecuzione → `scanned=0`, `findings=0` (idempotente). Al momento dell'apply: 0 job attivi e 0 asset drift referenziati da job attivi. Dump pre-stato sul Master: `/tmp/asset-dump.sql` (rollback con `UPDATE assets SET status='READY', deleted_at=NULL`).
- **Test:** `go test ./internal/assetreconcile/` (8 casi: delete/quarantine/size/path/dry-run/idempotenza/probe), `go vet ./internal/assetreconcile/ ./cmd/velox-admin/ ./cmd/server/`, `go build ./...` e `go test ./cmd/velox-admin/` verdi.
- **Residuo:** il codice non è committato in `Marcuss-ops/VeloxEditiingg` (repo assente dal workspace e non raggiungibile via `gh`: nessuna auth); il binario usato in produzione è compilato dallo snapshot in `/tmp/velox-master-src`. Il probe di boot/periodico entra in vigore solo con un deploy dell'immagine Master dal repo.

### Passo 4 — Placement cache-aware, zero URL Drive diretti al worker, `worker_timing` e cancel attivo
1. **Zero URL Drive diretti per asset non-stock (chiude Totti `#26`):** lato Producer 77, assicurarsi che sfondi/immagini/clip passati a `final_job` siano sempre pubblicati su ObjectStore HTTPS firmato (verificato con `HEAD` locale) prima di `PREPARE`, lasciando a Drive solo lo stock gestito da `stockpipeline` con credenziali service-account verificate dal worker.
2. **Placement cache-aware su Master 51:** nello scheduler di Master 51, vincolare `FINALIZE` al worker che ha eseguito `PREPARE` e dare affinità (sticky project/asset-hash scoring) al worker che possiede già in CAS locale la maggior frazione di `sha256` richiesti dal piano (portando le lingue `#2..#10` a `CAS reuse ≥ 95%`).
3. **Telemetria & Cancellazione (`VeloxEditiingg`):** popolare tutti i campi di `worker_timing` nel report del worker e inviare un segnale gRPC `CancelTask` immediato al worker attivo quando arriva `DELETE /api/v1/jobs/{id}`.

**Baseline misurata prima del fix (2026-12-03):** su Master 51 (ultimi 7 giorni, 1.010 attempt con `task_attempt_cache_stats`) il rapporto aggregato era 9.422 hit / 5.214 miss = **64,4%**, ma sulle run sequenziali della stessa storia Totti/Ilary il riuso restava **0–21%** (`job_79695c8d…` 0/4, `job_897ea0f…` 2/4 il 2026-12-03; 5/53, 7/53, 9/48, 11/61, 9/73, 11/74 il 2026-12-01). Un solo worker connesso (`host_57_129_132_133`) e nessun executor FINALIZE/overlay negli ultimi 7 giorni (`video.source.certify.v1` 671, `video.prepare.window.v1` 321 fino al 26/11, `video.assemble.copy.v1` 160 / `@1` 34).

**Esito storico Passo 4 (2026-12-03) — implementato in codice, non ancora deployato a quella data:**

- **Causa radice del mancato warm hit:** il worker pubblica il CAS come `sha256:<hex>` (`workercache.ReadyKeys` → `cached_assets.asset_key`), mentre il piano dichiara l'asset come digest nudo o come `drive_file_id`. Il vecchio `cachedAssetCount` confrontava le stringhe grezze, quindi il bonus non scattava mai. Ora `placement.NormalizeAssetIdentity` normalizza entrambi i lati (lowercase; rimozione di `sha256:`, `content:`, `velox-asset://`, `velox-drive://`) e `TaskCandidate.RequiredAssetHashes` porta il digest verificato del contratto executor: un asset indirizzato da Drive id matcha comunque sul suo `sha256`.
- **Scoring per worker:** `WarmAffinityScore` calcola la frazione (ppm) degli input già presenti nel CAS del worker; l'ordinamento per worker resta `priority DESC`, ma dentro la stessa priorità usa frazione → numero di hit → FIFO. Il dispatcher confronta lo score del worker corrente con quello degli altri worker vivi ed eleggibili (`eligibleWarmPeers`, occupazione presa dal lease store) e lascia il task READY se un peer ha uno score strettamente maggiore. Nessun deferral su score 0, su task con `placement_pin`, con pin master-wide o con reservation di preparazione; nuovo motivo `velox_placement_rejections_total{reason="warm_affinity_deferred"}`.
- **Pin automatico `PREPARE → FINALIZE`:** quando il DAG di source certification completa, `RuntimeFinalizationProcessor.completeWorkerSourceCertifications` ricostruisce il worker che ha eseguito i task dal nuovo `task_attempts.worker_id` esposto da `ListSuccessfulSegmentTimings` (plurality; nessun pin in caso di parità o evidenza conflittuale). Il pin viene scritto atomicamente nel patch FINALIZE come `_placement_pin_worker_id` + `_placement_pin_origin=prepare_finalize`. Un pin esplicito dell'operatore (origine assente) non viene mai sovrascritto; un pin automatico precedente viene aggiornato.
- **Fallback fail-open del pin automatico:** `Handler.resolveAutoPlacementPin` ignora il pin solo per il pass corrente (senza riscrivere il DB) se il worker pinnato non ha sessione viva, non è ready, è draining, non annuncia l'executor finale o non ha slot dichiarati; il pin resta persistito e torna attivo se il worker si riconnette. Un pin operatore resta invece hard.
- **File/patch:** 13 file tra `shared/contract/placement_pin.go` (nuovo), `shared/dispatchable`, `DataServer/internal/placement`, `internal/store`, `internal/handlers/server/pipeline/runtime_finalize_source_certificates.go` e `internal/grpcserver/handler_placement.go`; patch [`patches/0002-master51-cache-aware-placement.patch`](./patches/0002-master51-cache-aware-placement.patch) (1002 righe, `patch -p1` e `go build ./...` verificati su un estratto pulito della base `3daffa8e`).
- **Test:** `go test ./internal/placement/` (warm score su `sha256:` e hash del piano, selezione del worker più caldo), `go test ./internal/store/ -run 'TestSQLiteTaskRepository_(ListReadyCandidates|FutureTaskCandidateByJobID)'` (parsing `_placement_pin_origin`), `go test ./internal/handlers/server/pipeline/ -run 'TestSourceCertification|TestApplyAutomaticPreparationPin|TestRuntimeFinalization|TestBindSource|TestRuntimeSource'`, `go test ./internal/grpcserver/` (fallback del pin, ammissibilità dei peer caldi, pin master-wide), `go vet` sui package toccati e `go build ./...`: tutti verdi.
- **Non verificato live al 2026-12-03:** con un solo worker connesso non era misurabile la scelta cross-worker né il pin su una run reale; immagine e certificazione live restavano pendenti allora.

---

## 3. Test e Criteri di Accettazione

1. **Consegna diretta Drive live:** su un job `final_job: true` con `drive_folder_id` e `drive_subfolder_name`, Master 51 carica direttamente nella sottocartella richiesta, il receipt riporta `delivery_status: "SUCCEEDED"` e `drive_file_id` valido, `artifact_download_ms == 0` sul Producer 77 e `0` eventi outbox `finalize.drive_delivery` vengono creati sul 77.
2. **Range HTTP verificato:** una chiamata `HEAD` e `GET` con `Range: bytes=0-0` autenticata M2M su `/api/v1/jobs/{id}/artifact` risponde `206 Partial Content` con `Accept-Ranges: bytes` e `Content-Range`.
3. **DB Master 51 pulito:** `0` righe `READY` con `storage_provider=local` che puntino a file inesistenti su disco. → **soddisfatto il 2026-12-03**: 0 righe `READY/local` (8.362 `DELETED`, 679 `QUARANTINED`, 9.041 eventi `ASSET_STORAGE_RECONCILED`).
4. **Cache CAS multi-lingua:** su 2 run sequenziali dello stesso progetto (lingua #1 → lingua #2), la seconda lingua registra `CAS reuse ≥ 95%` e `prefetch_completed_at != null`. → **non soddisfatto live**: baseline 0–21% sulle run sequenziali Totti/Ilary; il fix di placement (pin automatico + scoring) è implementato e testato ma non deployato, quindi la misura ≥ 95% resta pendente.

---

## Esito certificazione live — Passo 1 e Passo 2 (2026-12-03)

Run Totti/Ilary `totti-ilary-cert-final-direct-drive-20261203-r3`:

- **Producer job:** `job_1796324394005524403_7517bf3a` (SUCCEEDED).
- **Master job:** `job_897ea0fbb01d7210` (SUCCEEDED); receipt `delivery_status: "SUCCEEDED"`, `drive_file_id: 18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh`, `artifact_url` Drive, `artifact_size_bytes: 9222829`, `sha256: 6eb85d236aa4f712f7a0f98ca6f87e345184679df960a237b9d463839e9cb164`, `artifact_path` assente.
- **Sottocartella:** confermata via API Drive (`admin drive-ls`): folder `1YlbtiRbgyLG4kdPO_dcb6vJtoflavaFz` (`totti-ilary-cert-final-direct-drive-20261203-r3`) sotto `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`; il file `18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh` (9.222.829 byte, `video/mp4`) è elencato lì con il nome `Totti e Ilary - Due percorsi, una storia pubblica.mp4`. Il piano per-job inviato al Master conteneva `folder_id=1J_x...` e `subfolder_name=...`; nessun upload del Producer.
- **Zero doppio hop:** `artifact_download_ms=0`, `artifact_download_bytes=0` nel log `remote final job completed`; `drive_deliveries` assente nel risultato; `0` eventi outbox `finalize.drive_delivery.*` per il job (restano solo `script.generate.queued` e `job.completed`).
- **Visibilità:** `/full` riporta `render_status=rendered`, `drive_publication=published`, `drive_file_id=18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh`, `final_video_delivered=true`.
- **Range:** `HEAD` autenticato M2M su `/api/v1/jobs/{id}/artifact` → `200` con `Accept-Ranges: bytes`; `Range: bytes=0-0` → `206` con `Content-Range: bytes 0-0/515178619`.
- **Commit certificati** (branch `cert/finalize-direct-drive-20261203`, base `413000e3b`): `d5568917c` piano per-job + credenziale M2M, `e630a7f31` `render_only=false` con piano, `28bf24eee` envelope esplicito, `0ec6336d0` visibilità della consegna diretta dal manifest.
- **Deploy:** binario `ae393c5b27c8b47073e5045fc106bf49b1235a191dcf32f5f8fab20443013d6e`; `/health` `git_commit=0ec6336d0`, `git_dirty=false`; `/ready` 200.
- **Residuo:** i commit non sono ancora su `main` (push non autorizzata). Passo 3 chiuso il 2026-12-03 (patch pronta, apply eseguito sul DB live); Passo 4 implementato in codice il 2026-12-03 (patch `0002` pronta, test verdi), deploy e certificazione live pendenti.

---

## Aggiornamento operativo — 2026-12-09

### Master 51: placement cache-aware e reconciler

- Patch `0002` applicata e committata in Velox `main`: `34fa37ed9e9960f581422d149fa8aadbc4ee75c3` (`fix(placement): reuse prepared worker for finalization`). Prima immagine live: `ghcr.io/marcuss-ops/velox-server@sha256:784fc04528a10e7fa753e7691b26d97825211dd1a50d51418abc7c4627f03170`. Il successivo deploy `0001` include `0002`; identità live attuale verificata via loopback Master: `/health.commit=2ca9c6ec8aaae5d4f8651d813ca7c29ac8293d03`, digest `sha256:5db51b9d91f41bddbf0ba29dc33488b3d6571839dbce0e05d3cda3185ea3b9c1`, healthy; `/health/ready` ready con 11 check. L'endpoint non espone `git_dirty`; CI ha costruito entrambi i commit da checkout puliti. Build e test placement/store/pipeline/grpc verdi, inclusa CI con race shards.
- Patch `0001` committata e deployata: `2ca9c6ec8aaae5d4f8651d813ca7c29ac8293d03` (`feat(assetreconcile): run read-only storage probe`). Immagine live: `ghcr.io/marcuss-ops/velox-server@sha256:5db51b9d91f41bddbf0ba29dc33488b3d6571839dbce0e05d3cda3185ea3b9c1`; startup probe e runner `asset-storage-reconciler` sono attivi.
- **Non è stato rieseguito `reconcile --apply` né modificato il DB.** Il probe read-only sul Master identificato come `vps-334f342f` (`51.91.11.36`) ha rilevato `ready_local=7 sampled=7 missing=7 size_mismatch=0`. Il DB attuale mostra 7 righe `READY/local` con file assente; questa osservazione differisce dal risultato riportato nel 2026-12-03 (`0` righe READY/local, replay `scanned=0`). La discrepanza resta da analizzare; nessuna riga `DELETED` o `QUARANTINED` è stata toccata.
- Un solo worker è connesso (`host_57_129_132_133`, `57.129.132.133`), quindi lo scoring fra worker non è misurabile. Due tentativi longform del 9 dicembre sono falliti nel Producer prima dell'handoff: Totti per componente colore overlay fuori range; Garlasco v10 per generazione testo sotto il minimo parole. Non esistono ancora campioni post-deploy per il placement. Restano aperti: 3 longform completati, ≥90% pin sul worker PREPARE, `remote_execution_ms` p50 ≤30s e test live di perdita del worker dopo PREPARE.
- Worker live: immagine `ghcr.io/marcuss-ops/velox-worker@sha256:ab1ca4ee6374bb4bfd6fcaaf7e85586cdc4409acbf4654bc78e4ab6b0bdca13e`, revision `9fe523188c24b3613f98c9148700afd4db2d7370`. Non è stato possibile provare l'ascendenza da `cf565186` con la storia disponibile localmente; il remux Producer rimane intatto.

### Scope M2M e catalogo canali

- Sostituita sul Producer la credenziale globale non workspace-bound `creator-77-master-01` con `creator-77-master-04`, workspace 5, scope `jobs.submit` + `social.channels.read`; la chiave è stata emessa via endpoint admin supportato e PipelineGen è stato riavviato. La chiave temporanea `creator-77-master-03`, emessa durante un tentativo di installazione interrotto, è stata subito disattivata.
- La stessa credenziale configurata sul Producer legge `GET /api/v1/social/channels?workspace_id=5&platform=youtube` con HTTP 200: 59 canali, `Gossipando` (`UCtF-I6j1nv49g9w56ltGJmA`) attivo e `can_publish=true`.
- `VELOX_PREFLIGHT_ONLY=1` sul payload reale Gossipando termina con exit 0 e `ok=true`; un payload con `ChannelDoesNotExist_20261209` termina con exit 1 e messaggio esplicito che il canale non è nel catalogo Master. Per questa verifica è stato usato `VELOX_SKIP_LOCAL_PREFLIGHT=1` perché il check locale segnala drift tra il checkout Producer `6de2cc38953d` e il server `9d8a08f1f612`; la route `/api/script/preflight` è stata comunque chiamata in entrambe le prove.

### Fase A del ticket 03 — materializzazione prepared fragment

- Aggiunto e committato su Master `9000ee49` il test `TestPreparedFragmentCanBeMaterializedAtMultipleTimelinePlacements` in `shared/contract/compiled_render_plan_v2_validation_test.go`. Compila un piano con dieci riferimenti allo stesso asset, converte `PreparedVideoFragmentManifestV1` in `AssetRefV2`, fa materializzare il piano via JSON canonico e decode. `manifest.timeline_start_frame` coincide con la posizione del quarto segmento; la validazione accetta e preserva asset, binding e tutte le posizioni.
- Verifica: `go test ./shared/contract -count=1` verde.
- Il worker gate `cf565186` non è ancora provato come antenato della revision live `9fe523188c24…`; nessun codice `derivePlacement` / `remuxTaggedFragment` / `PlacementTag` è stato rimosso.
