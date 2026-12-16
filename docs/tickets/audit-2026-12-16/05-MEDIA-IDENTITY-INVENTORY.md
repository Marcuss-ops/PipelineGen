# PG-05 — Inventario residuo media-identity

Misura sul working tree basato su `7bf2ac932b5500a5e88c5bb03d0b677bb1264d50` (audit SHA `74f64b647d25e1fb83c37a51f393abb39f5bfacb`). Il baseline del gate resta 164 sul commit di chiusura `ffc079f1d` (nessuna crescita ammessa).

Comando di misura: `go run ./cmd/archcheck --phase=0` (scanner `percheck_media_identity_no_location_fields`, baseline `mediaIdentityBaselineOffenses = 164`).

## Sintesi

- Campi residui: **164** in **99** struct e **82** file di produzione.
- Classificazione: **91** campi JSON/wire (Ticket 15) e **73** campi untagged/in-process (Ticket 16).
- Campi per location: `LocalPath` 60, `DriveLink` 50, `DriveFileID` 44, `DownloadLink` 10.
- Wave (Ticket 14): W3=37, W4=49, W5=63, W6=15.
- Esito di coordinamento: ogni residuo resta coperto dal ratchet del gate (nessuna crescita ammessa) e assegnato alla wave e al ticket di classe; la migrazione strutturale e i test golden sono tracciati in Ticket 14/15/16.

## Governo del gate e retry verificati

- Esenzioni ristrette da file intero a struct nominata (`mediaIdentityNoLocationExemptStructs`), con test `TestScanMediaIdentity_ExemptionIsPerStructNotPerFile`, `TestScanMediaIdentity_OwnersExempt`, `TestScanMediaIdentity_RealExemptionMapIsStructScoped`.
- `DriveFolderID` non entra ancora nel vocabolario: prima va spostato dalle struct di identità nella wave di competenza (Ticket 17 §B), per non far crescere il ratchet.
- Retry transcript YouTube con clock/sleep iniettabile: transitorio, permanente, limiti tentativi, backoff `1s/3s`, cancellazione durante backoff, context gia cancellato, nessuna richiesta dopo cancel, translated e prefer-original.

## Inventario completo

| Wave | File | Struct | Content address | Location field | Tag | Classe | Ticket |
| --- | --- | --- | --- | --- | --- | --- | --- |
| W3 | `internal/capabilities/scripts/adapters/mediamanifest/mediamanifest.go` | `Entry` | `SHA256` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/adapters/processor/reconciliation/reconciliation_plan.go` | `ReconcileAction` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W3 | `internal/capabilities/scripts/contract/editing_timeline.go` | `EditingAudioRef` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/editing_timeline.go` | `EditingOverlaySpan` | `SHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/final_job.go` | `RemoteFinalJobResult` | `SHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/model_values.go` | `ClipReference` | `SHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/ports_execution.go` | `LocalizedRenderResult` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/ports_execution.go` | `LocalizedRenderResult` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/contract/ports_execution.go` | `LocalizedRenderResult` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/overlaystatus/status.go` | `Background` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/overlaystatus/view.go` | `View` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/ports/asset_search_port.go` | `AssetSearchHit` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/ports/clip_resolver_port.go` | `ClipEvidence` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/capabilities/scripts/ports/exec/ports.go` | `FinalAudioPublishResult` | `AssetID` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W3 | `internal/kernel/audio/render_contract.go` | `FinalAudioReference` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/job/artifact_manifest.go` | `Artifact` | `SHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/job/artifact_manifest.go` | `Artifact` | `SHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/clip_evidence.go` | `SearchResultItem` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/generation_envelope.go` | `OverlayBackgroundSpec` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/generation_result.go` | `RemoteFinalVideoArtifact` | `SHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/generation_result.go` | `FinalAudioArtifact` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/overlay_image_asset.go` | `OverlayImageAsset` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W3 | `internal/kernel/script/renderqueue/analytics.go` | `RenderAttemptAnalytics` | `SHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/renderqueue/analytics.go` | `RenderAttemptAnalytics` | `SHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/renderqueue/contract.go` | `RenderArtifact` | `SHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/renderqueue/contract.go` | `RenderArtifact` | `SHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/scene_bindings.go` | `ResolvedMediaBinding` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/spec/asset_location_verification.go` | `VerifiedLocation` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/spec/asset_location_verification.go` | `VerifiedLocation` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/spec/asset_location_verification.go` | `AssetLocationChange` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W3 | `internal/kernel/script/spec/asset_location_verification.go` | `AssetLocationChange` | `AssetID` | `DriveLink` | `untagged` | untagged | 16 |
| W3 | `internal/kernel/script/spec/media_bindings.go` | `StockBinding` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/specscene.go` | `EntityImageBinding` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/specscene.go` | `EntityImageBinding` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/stock_binding_input.go` | `StockBindingInput` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/vidrush.go` | `SegmentAssetCandidate` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W3 | `internal/kernel/script/vidrush.go` | `SegmentAssetCandidate` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/acquisition/port.go` | `PrepareContext` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/ai/semantic/types.go` | `WriteRequest` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/clips/ingest_upload.go` | `UploadVideoClipResponse` | `ContentSHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/clips/ingest_upload.go` | `UploadVideoClipResponse` | `ContentSHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/clips/ingest_upload.go` | `UploadVideoClipResponse` | `ContentSHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/duplicates/types.go` | `DuplicateMatch` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/duplicates/types.go` | `DuplicateMatch` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/ingest/types.go` | `Result` | `ContentSHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/ingest/types.go` | `Result` | `ContentSHA256` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/ingest/types.go` | `Result` | `ContentSHA256` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/ingest/types.go` | `Result` | `ContentSHA256` | `DownloadLink` | `json:"download_link"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/persistence/committer.go` | `CommitRequest` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/committer.go` | `CommitRequest` | `AssetID` | `DownloadLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `AssetPatch` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `AssetPatch` | `AssetID` | `DriveLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `AssetPatch` | `AssetID` | `DownloadLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `AssetPatch` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `DriveLocationPatch` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/persistence/mutator.go` | `DriveLocationPatch` | `AssetID` | `DriveLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/enrichment/handler.go` | `AssetRow` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/batch_repository.go` | `StockArtifact` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/batch_repository.go` | `StockArtifact` | `SHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/batch_repository.go` | `StockArtifact` | `SHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/finalizer_gates.go` | `ChunkState` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/finalizer_gates.go` | `MetadataState` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/metadata.go` | `ChunkMetadataEntry` | `SHA256` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/metadata.go` | `ChunkMetadataEntry` | `SHA256` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/types_run.go` | `ChunkResult` | `SHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/types_run.go` | `ChunkResult` | `SHA256` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/types_run.go` | `ChunkResult` | `SHA256` | `DownloadLink` | `json:"download_link"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/core/types_run.go` | `ChunkResult` | `SHA256` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/finalize/finalize.go` | `Artifact` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/finalize/finalize.go` | `Metadata` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockpipeline/sourcecacheport/port.go` | `Entry` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/providers/stock/stockplan/youtube_highlights.go` | `SelectedSegment` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/providers/stock/stockplan/youtube_highlights.go` | `SelectedSegment` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W4 | `internal/capabilities/assets/soundeffect/ports.go` | `MetadataWriteRequest` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/ports.go` | `FetchedAsset` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/ports.go` | `ExistingClip` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/ports.go` | `ExistingClip` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/ports.go` | `ExistingClip` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/types.go` | `RegisterClipResult` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/types.go` | `RegisterClipResult` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/types.go` | `RegisterClipResult` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/sourcing/youtube/register_helpers.go` | `buildResultInput` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/texttracks/acquire.go` | `AcquireCommand` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/texttracks/acquire.go` | `AcquireCommand` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/assets/texttracks/ass_materializer.go` | `SubtitleMaterializerOutput` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W4 | `internal/capabilities/indexing/backfill/backfill.go` | `Candidate` | `ContentHash` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/handler_batch.go` | `batchItemResponse` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/cliprender/ports_publish.go` | `RenderPublishResult` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/ports_publish.go` | `RenderPublishResult` | `AssetID` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/ports_publish.go` | `ClipRenderDriveDeliveryRequest` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/cliprender/ports_publish.go` | `ClipRenderSubtitleDelivery` | `SHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W5 | `internal/capabilities/cliprender/ports_publish.go` | `OverlaySegment` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/prepared.go` | `AssetRef` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/prepared.go` | `AssetRef` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/prepared.go` | `MaterializedAsset` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/prepared.go` | `MaterializedAsset` | `AssetID` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/subtitle.go` | `SubtitleArtifact` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/subtitle.go` | `SubtitleArtifact` | `SHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/cliprender/subtitle.go` | `SubtitleArtifact` | `SHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/ports.go` | `ClipMetaWriteRequest` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/ports.go` | `ClipVoiceoverRecordDTO` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/ports.go` | `ClipVoiceoverRecordDTO` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/ports.go` | `ClipVoiceoverRecordDTO` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/ports.go` | `ClipVoiceoverRecordDTO` | `ContentSHA256` | `DownloadLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/reprocess.go` | `ReprocessResult` | `ContentSHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W5 | `internal/capabilities/clips/reprocess.go` | `ReprocessResult` | `ContentSHA256` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W5 | `internal/capabilities/clips/reprocess.go` | `ReprocessResult` | `ContentSHA256` | `DownloadLink` | `json:"download_link"` | wire-json | 15 |
| W5 | `internal/capabilities/clips/reupload_usecase.go` | `ReuploadResult` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/upload/result.go` | `UploadClipResult` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/upload/result.go` | `UploadClipResult` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/clips/upload/result.go` | `UploadClipResult` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/entities/asset_resolver.go` | `EntityAsset` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/finalization/types_published_artifact.go` | `AssetRenditionLocation` | `ContentSHA256` | `DownloadLink` | `json:"download_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/images/contract/types_search.go` | `ImageSearchResult` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/images/delivery_outbox.go` | `ImageDriveDeliveryPayload` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W5 | `internal/capabilities/images/entitycatalog/verified_asset_registry.go` | `verifiedAssetEntry` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/images/entitycatalog/verified_asset_registry.go` | `verifiedAssetEntry` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/images/entitycatalog/verified_asset_registry.go` | `VerifiedAsset` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/images/search/spec_aliases.go` | `RetrievalSearchResult` | `AssetID` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/jobs/handlers/asset_published_envelope.go` | `AssetPublishedRequestV1` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/localization/artifact.go` | `LocalizedClipArtifact` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/localization/artifact.go` | `LocalizedClipArtifact` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/localization/artifact.go` | `LocalizedClipArtifact` | `AssetID` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/localization/compiler.go` | `SourceFacts` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/drive_upload.go` | `DriveUploadInput` | `ContentHash` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/drive_upload.go` | `SubtitleUploadInput` | `ContentHash` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/render_reuse.go` | `ReusedRenderArtifact` | `SHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/render_reuse.go` | `ReusedRenderArtifact` | `SHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/renderer.go` | `RenderFacts` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/localization/subtitle_wire.go` | `SubtitleAsset` | `SHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/overlays/model/render_result.go` | `RenderResult` | `SHA256` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/overlays/planner_input.go` | `ImageCandidate` | `AssetID` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/overlays/semantic_render_bundle.go` | `BoundAsset` | `AssetID` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/overlays/semantic_render_bundle.go` | `BoundAsset` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/voiceover/service/result.go` | `VoiceoverItemResult` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/voiceover/service/result.go` | `VoiceoverItemResult` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/voiceover/service/result.go` | `VoiceoverItemResult` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/voiceover/service/result.go` | `VoiceoverItemResult` | `ContentSHA256` | `DownloadLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/voiceover/service/types.go` | `BatchItem` | `ContentSHA256` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/voiceover/service/types.go` | `BatchItem` | `ContentSHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/voiceover/service/types.go` | `BatchItem` | `ContentSHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/voiceover/service/types.go` | `BatchItem` | `ContentSHA256` | `DownloadLink` | `json:"download_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ExtractItem` | `ContentSHA256` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ExtractItem` | `ContentSHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ExtractItem` | `ContentSHA256` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ExtractItem` | `ContentSHA256` | `DownloadLink` | `json:"download_link,omitempty"` | wire-json | 15 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ProcessSegmentResult` | `ContentSHA256` | `DriveFileID` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ProcessSegmentResult` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W5 | `internal/capabilities/youtube/dto/types.go` | `ClipAsset` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W6 | `cmd/admin/internal/audit/broken_references_report.go` | `brokenLocalRef` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W6 | `cmd/admin/internal/audit/matt_damon_assets.go` | `mattDamonAssetRecord` | `AssetID` | `DriveFileID` | `json:"drive_file_id,omitempty"` | wire-json | 15 |
| W6 | `cmd/admin/internal/soundeffects/index_sound_effects_drive.go` | `sfxIndexEntry` | `AssetID` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W6 | `cmd/admin/internal/soundeffects/index_sound_effects_drive.go` | `sfxIndexEntry` | `AssetID` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W6 | `internal/kernel/asset/detail/clips_core.go` | `ClipManifestItem` | `ContentSHA256` | `LocalPath` | `untagged` | untagged | 16 |
| W6 | `internal/kernel/asset/detail/clips_core.go` | `ClipManifestItem` | `ContentSHA256` | `DriveLink` | `untagged` | untagged | 16 |
| W6 | `internal/kernel/asset/detail/clips_core.go` | `alias` | `ContentSHA256` | `LocalPath` | `json:"local_path,omitempty"` | wire-json | 15 |
| W6 | `internal/kernel/asset/detail/clips_core.go` | `alias` | `ContentSHA256` | `DriveLink` | `json:"drive_link,omitempty"` | wire-json | 15 |
| W6 | `internal/kernel/asset/detail/subtitle_artifact.go` | `SubtitleArtifact` | `AssetID` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W6 | `internal/kernel/asset/detail/subtitle_artifact.go` | `SubtitleArtifact` | `AssetID` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W6 | `internal/kernel/asset/lifecycle_core.go` | `AssetNode` | `AssetID` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W6 | `internal/kernel/asset/lifecycle_core.go` | `AssetNode` | `AssetID` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
| W6 | `internal/platform/acquisition/filesystem_stager_meta.go` | `metaFileEnvelope` | `SHA256` | `LocalPath` | `json:"local_path"` | wire-json | 15 |
| W6 | `internal/platform/sqlite/assets/channels/assettree_repository.go` | `AssetNode` | `AssetID` | `DriveFileID` | `json:"drive_file_id"` | wire-json | 15 |
| W6 | `internal/platform/sqlite/assets/channels/assettree_repository.go` | `AssetNode` | `AssetID` | `DriveLink` | `json:"drive_link"` | wire-json | 15 |
