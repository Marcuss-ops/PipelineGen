package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
	"github.com/google/uuid"
)

// EnrichClipMetadataRequest is the canonical administrative metadata
// enrichment for a delivered clip. Metadata keys are merged into
// metadata_json (top-level JSONB merge); Tags, when non-nil, replaces the
// canonical tags array. The committer recomposes media_assets.search_text
// through the canonical YouTube strategy (metadata + READY transcript
// tracks), stamps a new semantic document hash + index revision and emits
// one asset.index.requested outbox event in the SAME transaction.
//
// The index revision is a pure function of the byte identity, the
// non-volatile metadata and the composed search_text, so re-applying the
// same enrichment is a no-op (status=unchanged).
type EnrichClipMetadataRequest struct {
	ClipID   string         `json:"asset_id"`
	Metadata map[string]any `json:"metadata"`
	Tags     []string       `json:"tags,omitempty"`
	DryRun   bool           `json:"dry_run,omitempty"`
}

// EnrichClipMetadataResult is the resumable per-asset report.
type EnrichClipMetadataResult struct {
	ClipID            string `json:"asset_id"`
	Status            string `json:"status"` // applied | unchanged | dry_run
	OldIndexRevision  string `json:"old_index_revision,omitempty"`
	NewIndexRevision  string `json:"new_index_revision,omitempty"`
	OldSemanticHash   string `json:"old_semantic_hash,omitempty"`
	NewSemanticHash   string `json:"new_semantic_hash,omitempty"`
	OldSearchTextHash string `json:"old_search_text_hash,omitempty"`
	NewSearchTextHash string `json:"new_search_text_hash,omitempty"`
	ContentHash       string `json:"content_hash,omitempty"`
	EventKey          string `json:"event_key,omitempty"`
	IndexState        string `json:"index_state,omitempty"`
}

// ErrEnrichReservedKey is returned when the manifest tries to overwrite a
// canonical identity/embedding key that the committer owns.
var ErrEnrichReservedKey = errors.New("clip enrichment: reserved metadata key")

// enrichReservedMetadataKeys are owned by the canonical writer / indexer and
// must never be supplied by an enrichment manifest.
var enrichReservedMetadataKeys = map[string]struct{}{
	"content_hash":            {},
	"copyright_receipt":       {},
	semanticDocumentHashField: {},
	"index_revision":          {},
	"indexed_content_hash":    {},
	"indexed_at":              {},
	"embedding_model":         {},
	"embedding_model_version": {},
	"embedding_contract_hash": {},
	"start_sec":               {},
	"end_sec":                 {},
	"start_ms":                {},
	"end_ms":                  {},
	"source_video_id":         {},
	"source_provider":         {},
	"index_state":             {},
}

// enrichVolatileMetadataKeys are excluded from the revision fingerprint so a
// re-run of the same enrichment derives the same revision.
var enrichVolatileMetadataKeys = map[string]struct{}{
	semanticDocumentHashField: {},
	"index_revision":          {},
	"indexed_content_hash":    {},
	"indexed_at":              {},
	"embedding_model":         {},
	"embedding_model_version": {},
	"embedding_contract_hash": {},
}

// ValidateEnrichClipMetadataRequest checks the request shape without touching
// the database.
func ValidateEnrichClipMetadataRequest(req EnrichClipMetadataRequest) error {
	if strings.TrimSpace(req.ClipID) == "" {
		return fmt.Errorf("clip enrichment: asset_id is required")
	}
	if len(req.Metadata) == 0 && req.Tags == nil {
		return fmt.Errorf("clip enrichment: metadata or tags is required")
	}
	for key := range req.Metadata {
		if _, reserved := enrichReservedMetadataKeys[key]; reserved {
			return fmt.Errorf("%w: %s", ErrEnrichReservedKey, key)
		}
	}
	return nil
}

// EnrichClipMetadata applies a metadata enrichment atomically: metadata patch
// + recomposed search_text + new semantic identity/revision + canonical
// asset.index.requested outbox event. content_hash (byte identity) is
// preserved.
func (c *PostgresMediaCommitter) EnrichClipMetadata(ctx context.Context, req EnrichClipMetadataRequest) (EnrichClipMetadataResult, error) {
	if c == nil || c.db == nil || c.assets == nil {
		return EnrichClipMetadataResult{}, fmt.Errorf("clip enrichment: committer not wired")
	}
	if err := ValidateEnrichClipMetadataRequest(req); err != nil {
		return EnrichClipMetadataResult{}, err
	}
	clipID := strings.TrimSpace(req.ClipID)

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return EnrichClipMetadataResult{}, fmt.Errorf("clip enrichment: begin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var row rebuildAssetRow
	var indexState, contentColumnHash string
	err = tx.QueryRowContext(ctx, `
		SELECT id, source, COALESCE(media_type, ''), COALESCE(name, ''), COALESCE(title, ''),
		       COALESCE(category, ''), COALESCE(tags, ''), COALESCE(source_url, ''),
		       COALESCE(metadata_json, '{}'), COALESCE(search_text, ''),
		       COALESCE(index_state, ''), COALESCE(content_sha256, '')
		FROM media_assets WHERE id = $1 FOR UPDATE
	`, clipID).Scan(
		&row.id, &row.source, &row.mediaType, &row.name, &row.title,
		&row.category, &row.tags, &row.sourceURL,
		&row.metadataRaw, &row.searchText, &indexState, &contentColumnHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return EnrichClipMetadataResult{}, fmt.Errorf("%w: %s", ErrMediaAssetNotFound, clipID)
	}
	if err != nil {
		return EnrichClipMetadataResult{}, fmt.Errorf("clip enrichment: load asset %q: %w", clipID, err)
	}

	oldMeta := decodeMetadataObject(row.metadataRaw)
	meta := make(map[string]any, len(oldMeta)+len(req.Metadata))
	for k, v := range oldMeta {
		meta[k] = v
	}
	contentHash := metaString(meta, "content_hash")
	if contentHash == "" {
		contentHash = contentColumnHash
	}
	oldRevision := metaString(meta, "index_revision")
	oldSemanticHash := metaString(meta, semanticDocumentHashField)

	res := EnrichClipMetadataResult{
		ClipID:            clipID,
		OldIndexRevision:  oldRevision,
		OldSemanticHash:   oldSemanticHash,
		OldSearchTextHash: digest.SHA256String(row.searchText),
		ContentHash:       contentHash,
		IndexState:        indexState,
	}

	changedKeys := make([]string, 0, len(req.Metadata))
	for key, value := range req.Metadata {
		if valuesEquivalent(oldMeta[key], value) {
			continue
		}
		meta[key] = value
		changedKeys = append(changedKeys, key)
	}

	tagsChanged := false
	tagsJSON := ""
	tagsNorm := ""
	if req.Tags != nil {
		normalized := make([]string, 0, len(req.Tags))
		seen := make(map[string]struct{}, len(req.Tags))
		for _, tag := range req.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if _, dup := seen[strings.ToLower(tag)]; dup {
				continue
			}
			seen[strings.ToLower(tag)] = struct{}{}
			normalized = append(normalized, tag)
		}
		raw, err := json.Marshal(normalized)
		if err != nil {
			return res, fmt.Errorf("clip enrichment: marshal tags: %w", err)
		}
		tagsJSON = string(raw)
		tagsNorm = tagsNormFromJSON(tagsJSON)
		tagsChanged = !valuesEquivalent(decodeTagsJSON(row.tags), normalized)
		// The canonical search_text strategy embeds the top-level tags array:
		// project the new tags onto the row copy before composing search_text.
		row.tags = tagsJSON
	}

	metaRaw, err := json.Marshal(meta)
	if err != nil {
		return res, fmt.Errorf("clip enrichment: marshal metadata: %w", err)
	}
	row.metadataRaw = string(metaRaw)

	tracks, err := loadReadyTranscriptsTx(ctx, tx, clipID)
	if err != nil {
		return res, err
	}
	rebuilder := NewSearchTextRebuilder(c.db, "")
	newSearchText, err := rebuilder.builder.Build(ctx, rebuilder.buildInput(&row, tracks))
	if err != nil {
		return res, fmt.Errorf("clip enrichment: compose search text: %w", err)
	}
	newSearchText = strings.TrimSpace(newSearchText)
	if newSearchText == "" {
		newSearchText = row.searchText
	}
	searchTextChanged := newSearchText != strings.TrimSpace(row.searchText)
	newRevision := computeEnrichmentRevision(contentHash, meta, newSearchText)
	newSemanticHash := ComputeSemanticDocumentHash(newSearchText, firstNonEmpty(row.title, row.name),
		embedding.CanonicalText.ModelID, embedding.CanonicalText.ModelRevision, newRevision)
	res.NewIndexRevision = newRevision
	res.NewSemanticHash = newSemanticHash
	res.NewSearchTextHash = digest.SHA256String(newSearchText)

	if len(changedKeys) == 0 && !tagsChanged && !searchTextChanged && newRevision == oldRevision {
		res.Status = "unchanged"
		return res, nil
	}
	if req.DryRun {
		res.Status = "dry_run"
		return res, nil
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	patch := make(map[string]any, len(changedKeys)+2)
	for _, key := range changedKeys {
		patch[key] = meta[key]
	}
	patch[semanticDocumentHashField] = newSemanticHash
	patch["index_revision"] = newRevision
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return res, fmt.Errorf("clip enrichment: marshal metadata patch: %w", err)
	}
	if err := c.assets.PatchMetadataJSONTx(ctx, tx, clipID, string(patchJSON), nowStr); err != nil {
		return res, fmt.Errorf("clip enrichment: patch metadata: %w", err)
	}
	if tagsChanged {
		if err := execAssetUpdate(ctx, tx, clipID, "clip enrichment tags", `
			UPDATE media_assets
			SET tags = $1, tags_norm = $2, updated_at = $3, updated_at_ts = NULLIF($3, '')::timestamptz
			WHERE id = $4`, tagsJSON, tagsNorm, nowStr, clipID); err != nil {
			return res, fmt.Errorf("clip enrichment: update tags: %w", err)
		}
	}
	if err := UpdateMediaAssetSearchText(ctx, tx, clipID, newSearchText, nowStr); err != nil {
		return res, fmt.Errorf("clip enrichment: update search_text: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_assets SET index_state = 'PENDING', updated_at = $1, updated_at_ts = NULLIF($1, '')::timestamptz WHERE id = $2`, nowStr, clipID); err != nil {
		return res, fmt.Errorf("clip enrichment: set index_state: %w", err)
	}

	payloadMap := map[string]any{
		"schema_version":     ReindexEnvelopeV1Schema,
		"event_id":           uuid.NewString(),
		"clip_id":            clipID,
		"asset_id":           clipID,
		"source_version":     newRevision,
		"index_revision":     newRevision,
		"summary":            metaString(meta, "summary"),
		"topics":             metaStringSlice(meta, "topics"),
		"speakers":           metaStringSlice(meta, "speakers"),
		"mentioned_people":   metaStringSlice(meta, "mentioned_people"),
		"description":        metaString(meta, "description"),
		"vector_description": metaString(meta, "vector_description"),
		"transcript_path":    metaString(meta, "transcript_path"),
		"source_url":         row.sourceURL,
		"requested_at":       nowStr,
		"idempotency_key":    BuildMetadataEventKey(clipID, newRevision),
	}
	payloadJSON, err := json.Marshal(payloadMap)
	if err != nil {
		return res, fmt.Errorf("clip enrichment: marshal outbox payload: %w", err)
	}
	eventKey := BuildMetadataEventKey(clipID, newRevision)
	enqResult, err := c.box.Enqueue(ctx, tx, EventAssetIndexRequested, clipID, "media_asset", string(payloadJSON), eventKey)
	if err != nil {
		return res, fmt.Errorf("clip enrichment: outbox enqueue: %w", err)
	}
	if enqResult != nil && !enqResult.Inserted && isTerminalOutboxStatus(enqResult.ExistingStatus) {
		return res, fmt.Errorf("clip enrichment: reindex event %s already terminal", eventKey)
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("clip enrichment: commit: %w", err)
	}
	committed = true
	res.Status = "applied"
	res.EventKey = eventKey
	res.IndexState = "PENDING"
	return res, nil
}

// computeEnrichmentRevision derives the deterministic index revision from the
// byte identity, the non-volatile metadata and the composed search_text.
func computeEnrichmentRevision(contentHash string, meta map[string]any, searchText string) string {
	filtered := make(map[string]any, len(meta))
	for k, v := range meta {
		if _, volatile := enrichVolatileMetadataKeys[k]; volatile {
			continue
		}
		filtered[k] = v
	}
	canonicalMeta, _ := json.Marshal(filtered)
	return digest.SHA256String(contentHash + "|" + string(canonicalMeta) + "|" + searchText + "|clip-enrichment-v1")
}

// valuesEquivalent compares two JSON-shaped values by their canonical JSON
// encoding (nil-safe; []any vs []string compare equal when the content matches).
func valuesEquivalent(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	ra, errA := json.Marshal(a)
	rb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	if string(ra) == string(rb) {
		return true
	}
	// JSON arrays of scalar strings decode as []any vs []string; normalize
	// through an unmarshalled tree before giving up.
	var na, nb any
	if json.Unmarshal(ra, &na) == nil && json.Unmarshal(rb, &nb) == nil {
		a2, _ := json.Marshal(na)
		b2, _ := json.Marshal(nb)
		return string(a2) == string(b2)
	}
	return false
}
