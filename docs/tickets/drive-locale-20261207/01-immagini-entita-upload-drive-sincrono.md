# 01 — Le immagini entità tornano su Drive: upload sincrono da 806 s

**Data:** 2026-12-07
**Priorità:** P1 (fino a 233 s su una run a freddo; 125,7 MB di quota per
byte che RenderingGen legge già da disco)
**Area:** `vidrush` materialization → `finalization.ArtifactDrivePolicy`
**Impatto:** 401 upload sincroni / 806,3 s / 125,7 MB nella finestra
2026-12-05 12:59 → 2026-12-07 10:00.
**Stato:** RISOLTO — `cbd857251`, verificato live nella run `9c79a502`
(2026-12-07 14:44–14:54Z): 324 `acquire` / 314 `verify` / 307 `finalize` di
immagini entità, **0** righe `drive_publish` su 1.709 osservazioni, 43 overlay
saliti sull'Objectstore in 4.215 ms.
**Evidenza:** `go test ./internal/app/modules/vidrush/ -run 'ArtifactRequireDrive|IntermediateArtifactMetadata' -count=1` → `ok`; `go build ./...` pulito
**Relazione:** riapre di fatto la condizione dichiarata chiusa nel
[ticket 01 del 2026-12-02](../drive-and-objectstore-cleanup-2026-12-02/01-VIDRUSH-ENTITY-IMAGES-RUNTIME-DRIVE-UPLOADS.md);
non è una regressione del codice di allora, è il payload che chiede ancora
Drive.

## Sintomo misurato

```
operation=drive_publish   stage=publish   component=finalize
  401 operazioni   806,3 s   125,7 MB   2026-12-05T12:59:48Z → 2026-12-07T10:00:41Z
```

Le run più costose:

| Run | Upload | Tempo | Byte |
|---|---:|---:|---:|
| `run_179647969653535750` | 83 | 233,0 s | 32,1 MB |
| `run_179648123885934021` | 77 | 176,2 s | 19,7 MB |
| `run_179648108604234220` | 50 | 123,1 s | 17,8 MB |
| `run_179657277410662204` | 55 | 63,2 s | 14,0 MB |
| `run_179657372899627976` | 22 | 55,1 s | 6,3 MB |

Ogni upload costa quattro round-trip API: `lookupExisting`
(`internal/platform/drive/uploader_put.go:163`), upload dei byte, `Verify`
GET (`uploader_put.go:415-442`), `Permissions.List/Create` su
`anyone/reader` (`uploader_put.go:340-370`).

In più il result del job si gonfia: in r17b e `0e9c9ef5` ci sono ~450
riferimenti Drive (`candidates[].drive_link`, URL `drive.google.com/uc`),
contro 10 totali nella run `012a213c` che non ha pubblicato immagini.

## Causa

1. **Il payload chiede Drive.** 128 payload in `ops/jobs/` contengono
   `media_plan.extraction.entity_images.upload_to_drive: true`
   (verifica: `rg -U -l '"entity_images": \{[^}]*"upload_to_drive": true'`).
   Il `v31` dei Gratteri non lo chiede ma chiede
   `materialization.upload_to_drive: true`, che per le immagini non è letto
   da nessun call site: resta un flag morto e fuorviante.
2. **Il flag decide la classificazione.** In
   `internal/capabilities/scripts/vidrush/processor_vidrush_materialize_run.go:413-415`:
   `verified.RequireDrivePublication = r.plan.MediaPlan.Extraction.EntityImages.UploadToDrive`.
   Con `true`, `entityImageArtifactMetadata`
   (`internal/app/modules/vidrush/vidrush_materialization.go:207-211,273-280`)
   non mette `artifact_role=intermediate`, quindi
   `DrivePolicy.RequiresDrive` (`internal/capabilities/finalization/artifact_drive_policy.go:88-100`)
   pubblica. La policy `deliverables` è attiva
   (`/proc/<pid>/environ` → `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`):
   viene semplicemente bypassata dall'intento esplicito.
3. **Nessun lettore remoto delle singole JPEG.** RenderingGen e Chronon3d
   girano sull'host 77 e leggono il CAS locale:
   `render_queue_submit.go:432` (`asset.LocalPath = ref.LocalPath`),
   `overlayplan.SceneImageCandidateReady` (un candidato persistito per hash
   è pronto senza richiedere un link Drive), e
   `RenderingGen/renderinggen/internal/processor/materialize.go:132`
   (`p.store.LocalPath(ctx, hash)` come prima scelta). Al Worker 57 arrivano
   solo gli overlay `.mp4` già renderizzati, via Objectstore.

## Fix

1. **Payload e template (nessun codice):** mettere
   `entity_images.upload_to_drive: false` nei 128 payload e nel template
   `ops/jobs/_templates/payload.template.json`; rimuovere
   `materialization.upload_to_drive`, che non ha lettori.
2. **Self-heal senza Drive:** quando un candidato non ha `DriveFileID`, i
   punti che oggi ripiegano sull'URL del sito sorgente devono usare
   l'Objectstore/CAS locale
   (`$RENDERINGGEN_STORE_URL/objects/<sha256>` oppure `LocalPath`):
   `overlayplan/overlay_entity_cards.go:334-351`,
   `overlayplan/overlay_scene_images.go:155-167`,
   `entity_bundle_media.go:166`, `entity_annotations.go:264`,
   `media_resolver_entity_matching.go:390`. Oggi l'URL sorgente instabile
   produce 422.
3. **Backup libreria entità (opzionale, fuori dal job):** se serve una copia
   su Drive della libreria, accodarla in un outbox asincrono dopo il
   completamento, mai nel path sincrono.

## Criteri di accettazione

1. Una run a freddo con ≥50 immagini entità produce **0** righe
   `operation='drive_publish'` in `run_operation_observations`.
2. Gli overlay entità si renderizzano da `LocalPath`/Objectstore senza
   chiamate Drive e senza 422 sull'URL sorgente.
3. Il catalogo PostgreSQL continua a riusare i candidati per SHA-256
   (warm run: 0 nuovo download, 0 upload).
4. Con `PIPELINE_ARTIFACT_DRIVE_POLICY=all` il comportamento storico resta
   disponibile come rollback.

## Rollback

Payload: rimettere `upload_to_drive: true` **con policy `all`**. Codice: la
policy resta a due modalità, nessuna migrazione di schema.

## Aggiornamento 2026-12-07 — la policy non è più aggirabile dal payload

Il fix scelto non riscrive i 128 payload registrati (sono la storia dei job,
non un template: modificarli falsificherebbe le run passate) e non tocca il
template, che `entity_images.upload_to_drive` non lo dichiara affatto e quindi
lascia il default `false`.

La decisione ora sta in un punto solo:

| File | Modifica |
|---|---|
| `internal/capabilities/assets/finalizer/artifact_preparation.go` | `(*ArtifactPreparation).DrivePolicy()` espone la policy già letta da `PIPELINE_ARTIFACT_DRIVE_POLICY` |
| `internal/app/modules/vidrush/vidrush_materialization.go` | `artifactRequireDrive(...)`: con policy `deliverables` un'immagine entità resta `intermediate` **anche** con `upload_to_drive: true`; con policy `all` (o policy sconosciuta) il flag conserva il significato storico |

Quindi: la richiesta esplicita del payload non può più riarmare l'upload
sincrono quando il deployment ha già deciso che gli intermedi restano nel CAS.
Il rollback è `PIPELINE_ARTIFACT_DRIVE_POLICY=all`, che è anche il criterio di
accettazione 4.

Cosa coprono i test e cosa no:

| Criterio | Stato |
|---|---|
| 1. 0 `drive_publish` su run a freddo | **da misurare live**: richiede una run `script.generate` con ≥50 immagini entità |
| 2. overlay da `LocalPath`/Objectstore, niente 422 | il plumbing local-first esiste già (`overlay_entity_cards.go:137`, `EntityAssetLocalPaths`, `RenderQueueAsset.LocalPath`); il fix non lo cambia. Riprova live ancora necessaria |
| 3. warm run senza download/upload | invariato: reuse per SHA nel catalogo; da confermare live |
| 4. `PIPELINE_ARTIFACT_DRIVE_POLICY=all` = comportamento storico | coperto da `TestArtifactRequireDriveHonoursFamilyAndDeploymentPolicy` |

Nota residua: finché la run live non è fatta, il ticket resta implementato e
non `RISOLTO` (regola di chiusura dell'indice).

## Aggiornamento 2026-12-07 (seconda chiusura) — l'archivio asincrono esiste

**Stato: RIAPERTO e completato nel codice — manca solo la run live.**

L'eliminazione dell'upload sincrono da sola non soddisfa il requisito di
prodotto: senza archivio, la copia permanente di un'immagine acquisita è il CAS
locale, cioè scratch rigenerabile. Questo aggiornamento aggiunge il pezzo
mancante **senza rimettere Drive nel critical path di `script.generate`**.

### Contratto implementato

```
BEGIN  (stessa transazione della riga canonica)
  UPSERT media_assets                -> identità = CAS (sha256), nessun drive_file_id
  INSERT outbox_events               -> image.drive_delivery.requested
COMMIT
        |
        v
media outbox worker (PostgreSQL)     -> upload Drive + projection drive_file_id
```

- **Outbox persistente e idempotente.** L'intento è un evento
  `image.drive_delivery.requested` scritto nella stessa transazione dell'asset.
  La chiave è `image-drive-archive:<sha256>:<entity-slug>`: un retry, un
  replay o una seconda run sugli stessi byte collassano sulla riga esistente
  (`ON CONFLICT(event_key) DO NOTHING`), non su un secondo file Drive.
- **Persistenza del Drive file id.** Il worker scrive `drive_file_id`,
  `drive_link`, `download_link` e `metadata_json.delivery_status` sulla riga
  immagine già esistente; nessuna nuova autorità di catalogo.
- **Stato separato.** L'avanzamento dell'archivio vive sulla riga
  immagine; lo stato del job video non lo legge e non lo attende.
- **Ripartenza.** L'evento sopravvive al restart del Producer: è il worker
  (lease + backoff + dead-letter) a drenarlo, non un goroutine.
- **Deduplicazione SHA-256.** Il finalizer continua a riusare per content
  address PRIMA dell'archivio; l'evento deduplica per (sha256, cartella).
- **Compatibilità.** Un'immagine già su Drive (riga legacy o policy `all`)
  non accoda nulla: `published.Location.Provider == "drive"` e il riuso per
  content address la fermano prima.
- **Rollback.** `PIPELINE_ARTIFACT_DRIVE_POLICY=all` riporta l'upload nel path
  sincrono; nessuna migrazione di schema.

### File

| File | Ruolo |
|---|---|
| `internal/app/modules/vidrush/drive_archive.go` | intento d'archivio, porta outbox, adattatore PostgreSQL, chiave di dedup |
| `internal/app/modules/vidrush/vidrush_materialization.go` | enqueue nella transazione di finalize; CAS condiviso con il provider |
| `internal/app/modules/vidrush/image_recovery.go` | risoluzione local-first CAS → Drive → Internet |
| `internal/capabilities/images/delivery_outbox.go` | `destination_subpath` nel payload; `ImageDriveArchiveEventKey` |
| `internal/platform/postgres/media/image_reader.go` | riuso immagine per `media_type` + (drive_link OR local_path) |
| `internal/platform/postgres/media/mutations.go` | projection Drive per righe `source=<provider>` (media_type = image) |
| `internal/platform/postgres/media/committer.go` | `drive_file_id` solo da una location Drive (mai dal content hash) |
| `internal/platform/postgres/mediaops/archive_protection.go` | indirizzi di contenuto non archiviati (lettura operativa, accanto alla retention) |
| `internal/kernel/asset/commit_types.go` | `LocationCommit.IsDrive()`: solo una location Drive possiede `drive_file_id` |
| `internal/kernel/event/identities.go` | letterale canonico `image.drive_delivery.requested` (SSOT, re-export nei consumer) |
| `cmd/velox/gc.go`, `cmd/velox/gc_cas_protection.go` | `--include-cas` salta ciò che non è archiviato e si ferma se non può saperlo |

### Due difetti trovati mentre si implementava

1. **`drive_file_id` conteneva lo SHA-256.** Dalla riga 01 dell'eliminazione
   sincrona, `finalization.ObjectStoreLocation` mette il content address in
   `AssetLocation.FileID` (corretto per un manifest) e
   `primaryDriveFileID` proiettava *qualunque* `ExternalID` nella colonna
   Drive. Ogni immagine intermedia risultava quindi "già su Drive" pur non
   essendolo. Ora la colonna accetta solo una location con provider `drive`.
2. **Il riuso non poteva vedere le immagini entità.** `ListImagesBySubject`
   filtrava `source = 'image'` (che è il *provider* di ingestione, non il tipo
   media) e richiedeva un `drive_link`: proprio le righe prodotte da questa
   wave erano invisibili, quindi una run calda riscaricava dalla rete. Ora il
   filtro è `media_type = 'image'` e basta un locator locale **o** remoto.

### Criteri di accettazione — stato

| # | Criterio | Stato |
|---|---|---|
| 1 | 0 `drive_publish` su run a freddo | **provato live** nella run `9c79a502` (307 finalizzazioni, 0 upload) |
| 2 | overlay da `LocalPath`/Objectstore, niente 422 | invariato nel codice; live già osservato |
| 3 | riuso per SHA-256 nel catalogo | **corretto** in questa chiusura (il filtro `source` lo rendeva impossibile per le immagini entità); unit test sul lettore solo con PostgreSQL |
| 4 | policy `all` = comportamento storico | coperto da `TestArtifactRequireDriveHonoursFamilyAndDeploymentPolicy` |
| 5 | archivio Drive asincrono persistente e idempotente | **implementato**: `TestBuildImageArchiveEventQueuesOneIntentPerContentAddress` (80 immagini → 60 intenti), `TestImageDriveArchiveEventKeyIsStableAcrossRetries` |
| 6 | `drive_file_id` persistito dopo conferma upload | **implementato**: handler esistente + projection corretta per `media_type='image'` |
| 7 | GC non cancella immagini non archiviate | **implementato**: `TestSweepGCFilesKeepsProtectedContentAddresses`, `TestCmdGCRefusesToSweepCASWithoutArchiveProtection` |
| 8 | recupero CAS svuotato senza nuova ricerca Internet | **implementato** CAS → Drive → Internet: `TestAcquireRecoversArchivedBytesFromDriveBeforeTheInternet`; manca la prova live con CAS svuotato |

### Prova live ancora necessaria (regola di chiusura dell'indice)

1. run `script.generate` con **≥80 immagini entità** e `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`:
   `run_operation_observations` resta a **0** `drive_publish` **e** il worker
   media porta a `completed` N eventi `image.drive_delivery.requested`;
2. rerun identico: **0** nuovi eventi (chiavi già presenti) e **0** download;
3. test controllato con CAS svuotato: le immagini si recuperano da Drive, il
   journal non mostra ricerche Internet né nuovi acquire di rete.

Nessun ticket dichiara chiuso questo intervento sulla sola base del codice.
