package finalizer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	capregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
)

// finalizeWithCommitter uses persistence.AssetCommitter for the canonical
// asset commit, then writes asset_versions and asset_renditions on top.
func (s *AssetTxFinalizer) finalizeWithCommitter(
	ctx context.Context,
	tx finalization.Transaction,
	artifact finalization.PublishedArtifact,
	nowStr string,
) (finalization.ArtifactRef, []finalization.OutboxEvent, error) {
	req := s.buildCommitRequest(artifact)

	res, err := s.committer.CommitTx(ctx, tx, req)
	if err != nil {
		return finalization.ArtifactRef{}, nil, fmt.Errorf("asset finalizer: commit asset: %w", err)
	}
	_ = res
	var events []finalization.OutboxEvent
	if res.OutboxEventKey != "" {
		var eventType, aggregateID, payload string
		if err := tx.QueryRowContext(ctx, `
			SELECT event_type, aggregate_id, payload_json
			FROM outbox_events WHERE event_key = $1`, res.OutboxEventKey).
			Scan(&eventType, &aggregateID, &payload); err != nil {
			return finalization.ArtifactRef{}, nil, fmt.Errorf("asset finalizer: read committed outbox event: %w", err)
		}
		events = append(events, finalization.OutboxEvent{
			EventType:   eventType,
			AggregateID: aggregateID,
			EventKey:    res.OutboxEventKey,
			Payload:     json.RawMessage(payload),
		})
	}

	versionNum, err := s.insertAssetVersion(ctx, tx, &artifact, nowStr)
	if err != nil {
		return finalization.ArtifactRef{}, nil, err
	}
	for i := range artifact.Renditions {
		if err := s.upsertRenditionLocation(ctx, tx, &artifact, &artifact.Renditions[i], nowStr); err != nil {
			return finalization.ArtifactRef{}, nil, err
		}
	}

	ref := finalization.ArtifactRef{
		ArtifactID:    artifact.ArtifactID,
		AssetID:       artifact.ArtifactID,
		Kind:          artifact.Kind,
		SourceVersion: int64(versionNum),
		ContentHash:   artifact.SHA256,
		Location:      artifact.Location,
	}

	s.log.Debug("asset finalised in tx (via AssetCommitter)",
		zap.String("artifact_id", artifact.ArtifactID),
		zap.Int("version", versionNum),
		zap.String("media_type", kindToMediaType(artifact.Kind)),
	)
	return ref, events, nil
}

func artifactLocalPath(artifact finalization.PublishedArtifact) string {
	for i := range artifact.Renditions {
		kind := strings.ToLower(artifact.Renditions[i].Kind)
		if strings.Contains(kind, "mezzanine") || strings.Contains(kind, "master") {
			if artifact.Renditions[i].URI != "" {
				return artifact.Renditions[i].URI
			}
		}
	}
	if value, ok := artifact.ArtifactMetadata["local_path"].(string); ok {
		return value
	}
	return ""
}

func metadataInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case int32:
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	default:
		return 0
	}
}

// buildCommitRequest translates a PublishedArtifact into the canonical
// persistence.CommitRequest.
func (s *AssetTxFinalizer) buildCommitRequest(artifact finalization.PublishedArtifact) persistence.CommitRequest {
	source := artifact.Source
	if source == "" {
		source = string(artifact.Location.Action)
	}
	mediaType := kindToMediaType(artifact.Kind)

	metadata := persistence.TypedMetadata{
		Description:   artifact.Description,
		PublishAction: string(artifact.Location.Action),
		SizeBytes:     artifact.SizeBytes,
	}
	if value, ok := artifact.ArtifactMetadata["source_provider"].(string); ok {
		metadata.SourceProvider = value
	}
	if value, ok := artifact.ArtifactMetadata["source_video_id"].(string); ok {
		metadata.SourceVideoID = value
	}
	var sourceURL string
	if value, ok := artifact.ArtifactMetadata["source_url"].(string); ok {
		sourceURL = value
		metadata.Extra = ensureMetadataExtra(metadata.Extra)
		metadata.Extra["source_url"] = value
	}
	if value, ok := artifact.ArtifactMetadata["category"].(string); ok {
		metadata.Category = value
	}
	if value, ok := artifact.ArtifactMetadata["start_sec"].(float64); ok {
		metadata.StartSec = value
	}
	if value, ok := artifact.ArtifactMetadata["end_sec"].(float64); ok {
		metadata.EndSec = value
	}
	if len(artifact.ArtifactMetadata) > 0 {
		metadata.Extra = make(map[string]any, len(artifact.ArtifactMetadata))
		for k, v := range artifact.ArtifactMetadata {
			metadata.Extra[k] = v
		}
	}

	// An artifact that carries a real remote location contributes one
	// asset_locations row. An artifact deliberately kept local (for example
	// the Stock metadata.json when RuntimeConfig.SkipMetadataUpload is set)
	// has an empty FileID/WebViewLink and MUST NOT insert an empty location
	// row: media_assets would end up pointing at a non-existent remote file.
	var locations []persistence.LocationCommit
	if artifact.Location.FileID != "" || artifact.Location.WebViewLink != "" {
		// The provider is provenance ("objectstore", "filesystem",
		// "google_drive"); the location kind is the physical category the
		// media schema accepts (local|drive|object_storage). Copying the
		// provider into the kind made every intermediate artifact image fail
		// the asset_locations CHECK and vanish from the catalogue. An
		// unknown provider is left unmapped so CommitRequest.Validate fails
		// closed with a typed error instead of a SQL constraint violation.
		kind, kindErr := asset.CanonicalLocationKind(artifact.Location.Provider)
		if kindErr != nil {
			kind = asset.LocationKind(strings.TrimSpace(artifact.Location.Provider))
		}
		locations = append(locations, persistence.LocationCommit{
			Kind:          string(kind),
			Provider:      artifact.Location.Provider,
			ExternalID:    artifact.Location.FileID,
			URI:           primaryURI(artifact.Location),
			WebViewLink:   artifact.Location.WebViewLink,
			DownloadURL:   artifact.Location.DownloadLink,
			MimeType:      artifact.MIMEType,
			FileSizeBytes: artifact.SizeBytes,
			ContentSHA256: artifact.SHA256,
			IsPrimary:     true,
		})
	}

	var durationMs int64
	if raw, ok := artifact.ArtifactMetadata["duration_ms"]; ok {
		durationMs = int64(metadataInt(raw))
	}
	if durationMs <= 0 {
		if raw, ok := artifact.ArtifactMetadata["chunk_duration_sec"]; ok {
			if sec, conv := raw.(float64); conv && sec > 0 {
				durationMs = int64(sec * 1000)
			}
		}
	}
	if durationMs <= 0 && artifact.SizeBytes > 0 && artifact.MIMEType != "" {
		durationMs = artifact.SizeBytes / 250000
	}

	_, initIndex := asset.NewIndexableAssetState()
	searchIndexable := mediaType == "video" || mediaType == "image"
	if !searchIndexable {
		initIndex = ""
	}
	lifecycleState := string(asset.StatePublished)
	if source == "youtube" {
		lifecycleState = string(asset.StateActive)
	}
	localPath := artifactLocalPath(artifact)
	sourceProvider := metadata.SourceProvider
	if sourceProvider == "" {
		sourceProvider = source
	}
	sourceVersion := metadata.SourceVersion
	if sourceVersion == "" {
		sourceVersion = artifact.SHA256
	}
	metadata.SourceVersion = sourceVersion
	metadata.SourceProvider = sourceProvider
	// The artifact's own searchable surface: title, description, tags,
	// source URL and category. Falling back straight to the filename
	// (the pre-fix behaviour) published anonymous rows — a Stock clip
	// acquired from a query such as "mike tyson" committed
	// search_text="clip_001.mp4", so no term search could ever return
	// it even though the clip was fully indexed. The filename stays as
	// the last-resort fallback when every metadata field is empty.
	title := artifactMetadataString(artifact.ArtifactMetadata, "title")
	searchText := composeArtifactSearchText(title, artifact.Description, artifact.ArtifactMetadata)
	if searchText == "" {
		searchText = strings.TrimSpace(artifact.Filename)
	}
	// A repaired/changed search surface needs a fresh index event even when
	// the bytes and asset identity are unchanged. The suffix is deterministic
	// for the search text, so retries remain idempotent.
	searchRevision := digest.SHA256String(searchText)
	// Producer-declared taxonomy. A stock clip declares
	// asset_kind="stock_video" / semantic_role="stock" while its `source` is
	// the acquisition provider; without honouring the declaration the
	// canonical resolver derives semantic_role from the provider default
	// ("discovery") and, because the media upsert writes taxonomy
	// insert-wins, silently restamps the row that the stock pipeline's own
	// post-publication commit persisted. ResolveDeclaredTaxonomy returns the
	// zero taxonomy when the producer declares nothing, which keeps every
	// legacy finalizer caller byte-identical.
	//
	// The declared kind is ALSO the correct high-priority trigger: what
	// unblocks script generation is the stock acquisition, not one particular
	// acquisition provider. Keying priority off the provider list (the former
	// `source == "youtube" || source == "stock"`) stopped matching as soon as
	// the provider became explicit provenance.
	taxonomy, _, _ := capregistry.ResolveDeclaredTaxonomy(capregistry.TaxonomyInput{
		AssetID:      artifact.ArtifactID,
		Provider:     source,
		MediaType:    capregistry.MediaType(mediaType),
		AssetKind:    capregistry.AssetKind(artifactMetadataString(artifact.ArtifactMetadata, "asset_kind")),
		SemanticRole: artifactMetadataString(artifact.ArtifactMetadata, "semantic_role"),
	})
	// Image provenance columns. An image published by a retrieval provider is an
	// origin=retrieved row whose provider is the concrete backend; leaving these
	// empty made the canonical image-read filters (origin='retrieved') unable to
	// see the row at all, so a finished image could never be found by the reuse
	// lookup. Non-image artifacts keep the historical empty values: origin /
	// provider are image-specific dimensions.
	origin, provider := "", ""
	if mediaType == "image" {
		origin = artifactMetadataString(artifact.ArtifactMetadata, "origin")
		provider = artifactMetadataString(artifact.ArtifactMetadata, "provider")
	}
	// Script-required acquisition: the stock pipeline finalizer emits
	// asset.index.requested events whose assets unblock script
	// generation. Stamp the outbox event with the high priority so
	// ClaimNext claims it before a bulk-folder-sync backlog (migration
	// 186 / outboxevents.PriorityHigh).
	indexPriority := 0
	if source == "youtube" || source == "stock" || taxonomy.AssetKind == capregistry.AssetStockVideo {
		indexPriority = persistence.IndexPriorityHigh
	}
	return persistence.CommitRequest{
		AssetID:             artifact.ArtifactID,
		Source:              source,
		Name:                artifact.Filename,
		Filename:            artifact.Filename,
		MediaType:           mediaType,
		Category:            metadata.Category,
		ContentHash:         artifact.SHA256,
		Description:         artifact.Description,
		Title:               title,
		SearchText:          searchText,
		DurationMs:          durationMs,
		LifecycleState:      lifecycleState,
		IndexState:          string(initIndex),
		LocalPath:           localPath,
		FolderID:            artifact.Location.FolderID,
		FolderPath:          artifact.Location.FolderPath,
		SourceURL:           sourceURL,
		SourceProvider:      sourceProvider,
		SourceVideoID:       metadata.SourceVideoID,
		StartMs:             int64(metadata.StartSec * 1000),
		EndMs:               int64(metadata.EndSec * 1000),
		Metadata:            metadata,
		Locations:           locations,
		Taxonomy:            taxonomy,
		EmitIndexEvent:      searchIndexable,
		RequestedAt:         time.Now(),
		IndexPriority:       indexPriority,
		IndexEventKeySuffix: ":search:" + searchRevision[:16],
		Origin:              origin,
		Provider:            provider,
	}
}

// composeArtifactSearchText builds the committed media_assets.search_text
// from the artifact's searchable metadata, de-duplicating repeated values
// while preserving the canonical order (title, description, tags, source
// URL, category). Returns "" when nothing searchable is present so the
// caller can fall back to the filename.
func composeArtifactSearchText(title, description string, metadata map[string]any) string {
	parts := make([]string, 0, 5+4)
	seen := make(map[string]struct{}, 8)
	appendPart := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		parts = append(parts, value)
	}
	appendPart(title)
	appendPart(description)
	for _, tag := range artifactMetadataTags(metadata) {
		appendPart(tag)
	}
	appendPart(artifactMetadataString(metadata, "source_url"))
	appendPart(artifactMetadataString(metadata, "category"))
	return strings.Join(parts, " ")
}

// artifactMetadataString reads a trimmed string from an artifact metadata
// map, tolerating the non-string values a JSON round-trip can produce.
func artifactMetadataString(metadata map[string]any, key string) string {
	if len(metadata) == 0 {
		return ""
	}
	value, ok := metadata[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// artifactMetadataTags reads the "tags" list from an artifact metadata map,
// accepting the []string and []any shapes produced by in-process and
// JSON round-tripped artifacts respectively.
func artifactMetadataTags(metadata map[string]any) []string {
	if len(metadata) == 0 {
		return nil
	}
	switch value := metadata["tags"].(type) {
	case []string:
		return value
	case []any:
		tags := make([]string, 0, len(value))
		for _, raw := range value {
			if tag, ok := raw.(string); ok && strings.TrimSpace(tag) != "" {
				tags = append(tags, tag)
			}
		}
		return tags
	default:
		return nil
	}
}

func ensureMetadataExtra(extra map[string]any) map[string]any {
	if extra == nil {
		return make(map[string]any)
	}
	return extra
}

func primaryURI(loc finalization.AssetLocation) string {
	if loc.WebViewLink != "" {
		return loc.WebViewLink
	}
	return loc.DownloadLink
}
