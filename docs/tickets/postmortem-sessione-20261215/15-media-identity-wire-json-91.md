# Ticket 15 — 91 campi location su payload JSON/wire (55 struct)

**Stato:** APERTO — debito residuo misurato il 2026-12-16 dopo Wave 1+2 (baseline 164)
**Priorità:** P1 (payload wire/checkpoint: qui `json:"-"` romperebbe la compatibilità o nasconderebbe il sintomo)
**Area:** Contratti wire / checkpoint / read model (`internal/capabilities/**`, `internal/kernel/**`, `internal/platform/**`, `cmd/admin/**`)

---

## 1. Sintomo ed evidenze

`percheck_media_identity_no_location_fields` segnala **91 campi location** che hanno un tag JSON esplicito (quindi viaggiano su un confine: HTTP/outbox, payload worker, checkpoint su disco o risposta API) e convivono nello stesso struct con un content address (`AssetID`, `SHA256`, `ContentHash`, `ContentSHA256`). Sono distribuiti in **55 struct**. I tag vanno da `json:"local_path"` a `json:"drive_file_id,omitempty"`, `json:"drive_link,omitempty"`, `json:"download_link,omitempty"`.

Casi rappresentativi:

- `renderqueue.RenderArtifact` (`internal/kernel/script/renderqueue/contract.go` L112–113): `SHA256` + `DriveFileID` + `DriveLink` (+ `DriveFolderID`, non nel vocabolario del gate: Ticket 17).
- `scripts/contract.LocalizedRenderResult` (`ports_execution.go` L38–39, L68): `AssetID` + `DriveFileID` + `DriveLink` + `LocalPath`.
- `scripts/contract.RemoteFinalJobResult` (`final_job.go` L18): `SHA256` + `DriveFileID`.
- `assets/ingest.Result` (`ingest/types.go` L43–46): `ContentSHA256` + tutte e quattro le location.
- `kernel/script/overlaystatus.View` (`view.go` L53): `AssetID` + `LocalPath` in una risposta di stato.
- `platform/acquisition.metaFileEnvelope` (`filesystem_stager_meta.go` L26): `SHA256` + `LocalPath` in un checkpoint JSON.

## 2. Causa radice

Il campo location è nato accanto all'identità per comodità del producer (che ha appena creato il file o l'ha pubblicato su Drive) e del consumer (che vuole il path senza risolvere nulla). Il tag JSON esplicito lo rende un fatto serializzato: un secondo processo lo legge come dato autorevole, anche se i byte o il Drive ID possono essere cambiati. Il gate lo rifiuta; marcarlo `json:"-"` farebbe scendere il numero ma romperebbe il wire o trasformerebbe il campo in un valore in memoria senza proprietario dichiarato.

## 3. Elenco completo (91 campi, 55 struct)

Legenda: `identità+location` con tag e riga; ogni voce è una violazione del gate.

### Admin CLI (`cmd/admin`)

| File | Struct | Campi location |
| --- | --- | --- |
| `cmd/admin/internal/audit/broken_references_report.go` | `brokenLocalRef` | `AssetID+LocalPath` (`json:"local_path"`, L54) |
| `cmd/admin/internal/audit/matt_damon_assets.go` | `mattDamonAssetRecord` | `AssetID+DriveFileID` (`json:"drive_file_id,omitempty"`, L72) |
| `cmd/admin/internal/soundeffects/index_sound_effects_drive.go` | `sfxIndexEntry` | `AssetID+DriveFileID` (`json:"drive_file_id"`, L359), `AssetID+DriveLink` (`json:"drive_link"`, L360) |

### Assets / ingest / stock

| File | Struct | Campi location |
| --- | --- | --- |
| `internal/capabilities/assets/clips/ingest_upload.go` | `UploadVideoClipResponse` | `ContentSHA256+DriveLink` (`drive_link,omitempty` L21), `+DriveFileID` (`drive_file_id,omitempty` L22), `+LocalPath` (`local_path` L27) |
| `internal/capabilities/assets/duplicates/types.go` | `DuplicateMatch` | `AssetID+LocalPath` (`local_path` L77), `AssetID+DriveLink` (`drive_link,omitempty` L81) |
| `internal/capabilities/assets/ingest/types.go` | `Result` | `ContentSHA256+LocalPath` (`local_path` L43), `+DriveLink` (`drive_link` L44), `+DriveFileID` (`drive_file_id` L45), `+DownloadLink` (`download_link` L46) |
| `internal/capabilities/assets/providers/stock/stockpipeline/core/metadata.go` | `ChunkMetadataEntry` | `SHA256+DriveFileID` (`drive_file_id` L55), `SHA256+LocalPath` (`local_path,omitempty` L71) |
| `internal/capabilities/assets/providers/stock/stockpipeline/core/types_run.go` | `ChunkResult` | `SHA256+LocalPath` (`local_path` L242), `+DriveLink` (`drive_link` L243), `+DownloadLink` (`download_link` L244), `+DriveFileID` (`drive_file_id` L245) |
| `internal/capabilities/assets/providers/stock/stockplan/youtube_highlights.go` | `SelectedSegment` | `AssetID+LocalPath` (`local_path,omitempty` L233), `AssetID+DriveLink` (`drive_link,omitempty` L236) |

### ClipRender / Clips / Images / Overlays / Localization / Voiceover / YouTube / Jobs / Entities / Finalization

| File | Struct | Campi location |
| --- | --- | --- |
| `internal/capabilities/cliprender/handler_batch.go` | `batchItemResponse` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L134) |
| `internal/capabilities/cliprender/ports_publish.go` | `ClipRenderDriveDeliveryRequest` | `AssetID+LocalPath` (`local_path,omitempty` L109) |
| `internal/capabilities/cliprender/ports_publish.go` | `ClipRenderSubtitleDelivery` | `SHA256+LocalPath` (`local_path` L129) |
| `internal/capabilities/clips/reprocess.go` | `ReprocessResult` | `ContentSHA256+LocalPath` (`local_path` L79), `+DriveLink` (`drive_link` L81), `+DownloadLink` (`download_link` L82) |
| `internal/capabilities/entities/asset_resolver.go` | `EntityAsset` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L38) |
| `internal/capabilities/finalization/types_published_artifact.go` | `AssetRenditionLocation` | `ContentSHA256+DownloadLink` (`download_link,omitempty` L27) |
| `internal/capabilities/images/contract/types_search.go` | `ImageSearchResult` | `AssetID+DriveLink` (`drive_link,omitempty` L48) |
| `internal/capabilities/images/delivery_outbox.go` | `ImageDriveDeliveryPayload` | `AssetID+LocalPath` (`local_path` L29) |
| `internal/capabilities/images/entitycatalog/verified_asset_registry.go` | `verifiedAssetEntry` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L43), `+DriveLink` (`drive_link,omitempty` L44) |
| `internal/capabilities/jobs/handlers/asset_published_envelope.go` | `AssetPublishedRequestV1` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L76) |
| `internal/capabilities/localization/artifact.go` | `LocalizedClipArtifact` | `AssetID+LocalPath` (`local_path,omitempty` L95), `+DriveFileID` (`drive_file_id,omitempty` L145), `+DriveLink` (`drive_link,omitempty` L147) |
| `internal/capabilities/overlays/model/render_result.go` | `RenderResult` | `SHA256+LocalPath` (`local_path,omitempty` L17) |
| `internal/capabilities/overlays/semantic_render_bundle.go` | `BoundAsset` | `AssetID+LocalPath` (`local_path,omitempty` L66), `+DriveFileID` (`drive_file_id,omitempty` L67) |
| `internal/capabilities/voiceover/service/types.go` | `BatchItem` | `ContentSHA256+LocalPath` (`local_path,omitempty` L229), `+DriveLink` (`drive_link,omitempty` L231), `+DriveFileID` (`drive_file_id,omitempty` L232), `+DownloadLink` (`download_link,omitempty` L233) |
| `internal/capabilities/youtube/dto/types.go` | `ExtractItem` | `ContentSHA256+LocalPath` (`local_path,omitempty` L371), `+DriveLink` (`drive_link,omitempty` L372), `+DriveFileID` (`drive_file_id,omitempty` L373), `+DownloadLink` (`download_link,omitempty` L382) |

### Scripts / FinalJob / Renderqueue

| File | Struct | Campi location |
| --- | --- | --- |
| `internal/capabilities/scripts/adapters/mediamanifest/mediamanifest.go` | `Entry` | `SHA256+DriveFileID` (`drive_file_id` L62) |
| `internal/capabilities/scripts/contract/editing_timeline.go` | `EditingAudioRef` | `AssetID+DriveLink` (`drive_link,omitempty` L38) |
| `internal/capabilities/scripts/contract/editing_timeline.go` | `EditingOverlaySpan` | `SHA256+DriveLink` (`drive_link,omitempty` L67) |
| `internal/capabilities/scripts/contract/final_job.go` | `RemoteFinalJobResult` | `SHA256+DriveFileID` (`drive_file_id,omitempty` L18) |
| `internal/capabilities/scripts/contract/model_values.go` | `ClipReference` | `SHA256+DriveLink` (`drive_link,omitempty` L75) |
| `internal/capabilities/scripts/contract/ports_execution.go` | `LocalizedRenderResult` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L38), `+DriveLink` (`drive_link,omitempty` L39), `+LocalPath` (`local_path,omitempty` L68) |
| `internal/capabilities/scripts/overlaystatus/status.go` | `Background` | `AssetID+LocalPath` (`local_path,omitempty` L36) |
| `internal/capabilities/scripts/overlaystatus/view.go` | `View` | `AssetID+LocalPath` (`local_path` L53) |
| `internal/capabilities/scripts/ports/asset_search_port.go` | `AssetSearchHit` | `AssetID+DriveLink` (`drive_link,omitempty` L191) |
| `internal/capabilities/scripts/ports/clip_resolver_port.go` | `ClipEvidence` | `AssetID+DriveLink` (`drive_link,omitempty` L90) |
| `internal/capabilities/scripts/ports/exec/ports.go` | `FinalAudioPublishResult` | `AssetID+DriveLink` (`drive_link` L106) |
| `internal/kernel/audio/render_contract.go` | `FinalAudioReference` | `AssetID+DriveLink` (`drive_link,omitempty` L8) |
| `internal/kernel/job/artifact_manifest.go` | `Artifact` | `SHA256+DriveFileID` (`drive_file_id,omitempty` L167), `+DriveLink` (`drive_link,omitempty` L168) |
| `internal/kernel/script/clip_evidence.go` | `SearchResultItem` | `AssetID+DriveLink` (`drive_link,omitempty` L219) |
| `internal/kernel/script/generation_envelope.go` | `OverlayBackgroundSpec` | `AssetID+LocalPath` (`local_path,omitempty` L524) |
| `internal/kernel/script/generation_result.go` | `FinalAudioArtifact` | `AssetID+DriveLink` (`drive_link,omitempty` L218) |
| `internal/kernel/script/generation_result.go` | `RemoteFinalVideoArtifact` | `SHA256+DriveFileID` (`drive_file_id,omitempty` L194) |
| `internal/kernel/script/overlay_image_asset.go` | `OverlayImageAsset` | `AssetID+LocalPath` (`local_path` L15) |
| `internal/kernel/script/renderqueue/analytics.go` | `RenderAttemptAnalytics` | `SHA256+DriveFileID` (`drive_file_id,omitempty` L95), `+DriveLink` (`drive_link,omitempty` L96) |
| `internal/kernel/script/renderqueue/contract.go` | `RenderArtifact` | `SHA256+DriveFileID` (`drive_file_id,omitempty` L112), `+DriveLink` (`drive_link,omitempty` L113) |
| `internal/kernel/script/scene_bindings.go` | `ResolvedMediaBinding` | `AssetID+DriveLink` (`drive_link,omitempty` L35) |
| `internal/kernel/script/spec/asset_location_verification.go` | `VerifiedLocation` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L79), `+DriveLink` (`drive_link,omitempty` L84) |
| `internal/kernel/script/spec/media_bindings.go` | `StockBinding` | `AssetID+DriveLink` (`drive_link,omitempty` L102) |
| `internal/kernel/script/specscene.go` | `EntityImageBinding` | `AssetID+DriveFileID` (`drive_file_id,omitempty` L318), `+DriveLink` (`drive_link,omitempty` L327) |
| `internal/kernel/script/stock_binding_input.go` | `StockBindingInput` | `AssetID+DriveLink` (`drive_link,omitempty` L26) |
| `internal/kernel/script/vidrush.go` | `SegmentAssetCandidate` | `AssetID+DriveLink` (`drive_link,omitempty` L461), `+LocalPath` (`local_path,omitempty` L478) |

### Kernel asset / Platform / SQLite

| File | Struct | Campi location |
| --- | --- | --- |
| `internal/kernel/asset/detail/clips_core.go` | `alias` | `ContentSHA256+LocalPath` (`local_path,omitempty` L148), `+DriveLink` (`drive_link,omitempty` L149) |
| `internal/kernel/asset/detail/subtitle_artifact.go` | `SubtitleArtifact` | `AssetID+LocalPath` (`local_path` L31), `+DriveFileID` (`drive_file_id` L32) |
| `internal/kernel/asset/lifecycle_core.go` | `AssetNode` | `AssetID+DriveFileID` (`drive_file_id` L77), `+DriveLink` (`drive_link` L78) |
| `internal/platform/acquisition/filesystem_stager_meta.go` | `metaFileEnvelope` | `SHA256+LocalPath` (`local_path` L26) |
| `internal/platform/sqlite/assets/channels/assettree_repository.go` | `AssetNode` | `AssetID+DriveFileID` (`drive_file_id` L24), `+DriveLink` (`drive_link` L25) |

## 4. Risoluzione per classe di contratto (per filo e per segno)

### 4.1 Contratti worker/render/finaljob (`RenderArtifact`, `RemoteFinalJobResult`, `LocalizedRenderResult`, `RemoteFinalVideoArtifact`, `FinalAudioArtifact`, `FinalAudioReference`, `ClipReference`, `EditingAudioRef`, `EditingOverlaySpan`, `LocalizedClipArtifact`, `RenderResult`, `RenderAttemptAnalytics`, `AssetRenditionLocation`)

1. Nel tipo di identità lasciare solo `ContentRef` (`AssetID`, `SHA256`, `SizeBytes`, `ProfileID` + metadati strutturali già presenti).
2. Spostare le location in un campo separato non annidato nell'identità: `Location *RuntimeLocation `json:"location,omitempty"`` (tipo senza content address). Se il contratto RenderingGen è esterno e non accetta un oggetto nuovo, introdurre una versione wire (`schema_version`/nuovo campo) e un DTO legacy di sola decodifica per la vecchia forma piatta.
3. Il producer che pubblica su Drive scrive `Location` solo dopo aver registrato la riga in `asset_locations` e verificato SHA/size; il consumer che deve scaricare preferisce `asset_locations` via `AssetLocator.ResolveDrive(ref)` e usa `Location` solo come hint verificato contro il digest.
4. `RenderArtifact.DriveFolderID` va trattato insieme a `DriveFileID`/`DriveLink` (Ticket 17) perché è comunque una location.
5. Test: golden JSON di un artefatto pubblicato (deve contenere `sha256` e `location.drive_file_id`, non `drive_file_id` al primo livello); round-trip; test che un `Location` con SHA diverso venga rifiutato.

### 4.2 Risposte/read model (`View`, `ExtractItem`, `DuplicateMatch`, `ImageSearchResult`, `AssetSearchHit`, `SearchResultItem`, `EntityAsset`, `BatchItem`, `UploadVideoClipResponse`, `ReprocessResult`, `AssetPublishedRequestV1`, `batchItemResponse`, `verifiedAssetEntry`)

1. Il read model espone l'identità (`asset_id`/`sha256`) e, se serve la posizione, un sotto-oggetto `"location"` con i link; in alternativa un endpoint di risoluzione.
2. Non usare `json:"-"`: il campo è parte della risposta. La separazione strutturale (sotto-oggetto) è la correzione; per i consumer legacy prevedere un campo deprecato in un DTO di risposta separato, non nello struct di identità.
3. Per i test end-to-end aggiornare le asserzioni JSON: la chiave piatta non deve più esistere nello stesso oggetto di `asset_id`/`sha256`/`content_sha256`.

### 4.3 Comandi di delivery/ingest (`ClipRenderDriveDeliveryRequest`, `ClipRenderSubtitleDelivery`, `ImageDriveDeliveryPayload`, `AssetRenditionLocation` lato richiesta)

1. Se il comando è in-process: eliminare il campo dal comando e passare `Located[ContentRef]` o `RuntimeLocation` come parametro separato.
2. Se il comando attraversa un processo (outbox/HTTP): la richiesta porta solo `ContentRef` e la destinazione (es. `folder_id` come configurazione di consegna, fuori dall'identità); il worker risolve il path locale dal CAS e il Drive ID da `asset_locations`.
3. Per `ImageDriveDeliveryPayload` e `ClipRenderSubtitleDelivery` introdurre il campo `location` separato o rimuovere `local_path` e far materializzare al consumer dal CAS.

### 4.4 Checkpoint e manifest (`metaFileEnvelope`, `ChunkMetadataEntry`, `ChunkResult`, `mediamanifest.Entry`, `artifact_manifest.Artifact`, `RenderArtifact` in checkpoint)

1. Il checkpoint serializza `ContentRef`; non serializzare `local_path`/`drive_link`. Al resume, il worker risolve il file con `AssetLocator.ResolveLocal(ref)` (CAS verificato) o lo rimaterializza.
2. Se il vecchio checkpoint contiene `local_path` (Decoder legacy), leggere il campo piattto in un tipo `legacyEnvelope`, validarlo contro `sha256`+`size` e convertirlo in `Located[ContentRef]`; il writer nuovo scrive solo la forma nuova.
3. Test: scrivere il checkpoint nuovo con `json.Marshal` e verificare che non compaiano chiavi location nello stesso oggetto di `sha256`; test di resume da checkpoint legacy con path valido, invalido e digest non corrispondente (deve fallire, non usare il file sbagliato).

### 4.5 Read model amministrativi e stock (`brokenLocalRef`, `mattDamonAssetRecord`, `sfxIndexEntry`, `SelectedSegment`, `StockBinding`, `StockBindingInput`, `EntityImageBinding`, `ResolvedMediaBinding`, `OverlayBackgroundSpec`, `OverlayImageAsset`, `SegmentAssetCandidate`, `AssetNode` (kernel/sqlite))

1. I report admin possono conservare la posizione, ma in un campo separato `Location` o in un record di audit dedicato; l'identità resta `AssetID`/`SHA256`.
2. Per `AssetNode` (vita dell'asset e repository SQLite) la coppia `asset_id` + `drive_file_id`/`drive_link` nel read model va sostituita con `asset_id` + `location` annidata, oppure i link si risolvono al rendering della vista.
3. `VerifiedLocation` è un tipo di verifica di location: se deve portare `AssetID`, spostare `AssetID` nel riferimento (`Ref ContentRef`) e lasciare le location sul tipo esterno, oppure usare `Located[ContentRef]`; non deve restare un unico struct con entrambi.

## 5. Test e verifica

Per ogni gruppo:

```bash
go test ./<package>...
go run ./cmd/archcheck
```

- Test di serializzazione: `json.Marshal` dello struct (o del payload completo) e verifica che un oggetto con `asset_id`/`sha256` non abbia chiavi `local_path`, `drive_file_id`, `drive_link`, `download_link` allo stesso livello; la location è solo sotto `location` o assente.
- Test di decodifica legacy (dove applicabile): payload vecchio → conversione → nuovo payload senza campi piatti.
- Test consumer: risoluzione via locator/CAS e fallimento su SHA/size non corrispondenti.
- Aggiornare `mediaIdentityBaselineOffenses` solo dopo aver misurato il calo reale; nessun `json:"-"` aggiunto sui 91 campi.

## 6. Criteri di accettazione

- [ ] I 91 campi elencati sono rimossi dallo stesso oggetto dell'identità (spostati in `Location`/`RuntimeLocation`, rimossi o spostati in DTO legacy di sola decodifica).
- [ ] Nessuna delle 55 struct compare più nel residuo del gate; `go run ./cmd/archcheck` verde con baseline abbassata nella stessa wave (vedi numeri in [Ticket 14](14-media-identity-residuo-164-indice-e-piano.md)).
- [ ] Test JSON/golden e consumer verdi; nessun consumer usa una location come identità.
- [ ] Per i payload con controparte esterna (RenderingGen/prewarm/Master) esiste una transizione compatibile documentata e testata.
