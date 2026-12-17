package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
	"github.com/google/uuid"
)

// RepairSpeakersRequest is the canonical administrative metadata repair for
// clip speaker attribution. ExpectedSpeakers is the full value captured in
// the reviewed baseline; the update fails closed when another writer changed
// it (or when the row is already at NewSpeakers for idempotent resume).
type RepairSpeakersRequest struct {
	ClipID           string   `json:"asset_id"`
	ExpectedSpeakers []string `json:"expected_speakers"`
	NewSpeakers      []string `json:"new_speakers"`
	DryRun           bool     `json:"dry_run"`
}

// RepairSpeakersResult is the resumable per-asset report.
type RepairSpeakersResult struct {
	ClipID            string   `json:"asset_id"`
	Status            string   `json:"status"` // dry_run | applied | unchanged
	OldSpeakers       []string `json:"old_speakers"`
	NewSpeakers       []string `json:"new_speakers"`
	OldIndexRevision  string   `json:"old_index_revision,omitempty"`
	NewIndexRevision  string   `json:"new_index_revision,omitempty"`
	OldSemanticHash   string   `json:"old_semantic_hash,omitempty"`
	NewSemanticHash   string   `json:"new_semantic_hash,omitempty"`
	OldSearchTextHash string   `json:"old_search_text_hash,omitempty"`
	NewSearchTextHash string   `json:"new_search_text_hash,omitempty"`
	ContentHash       string   `json:"content_hash,omitempty"`
	EventKey          string   `json:"event_key,omitempty"`
	IndexState        string   `json:"index_state,omitempty"`
}

var ErrSpeakerRepairConflict = errors.New("speaker repair: current speakers do not match expected baseline")

// RepairClipSpeakers applies a reviewed speakers correction atomically:
// metadata patch + recomposed search_text + new semantic identity/revision +
// canonical asset.index.requested outbox event. content_hash (byte identity)
// is preserved; the index revision changes with the text revision.
func (c *PostgresMediaCommitter) RepairClipSpeakers(ctx context.Context, req RepairSpeakersRequest) (RepairSpeakersResult, error) {
	if c == nil || c.db == nil || c.assets == nil {
		return RepairSpeakersResult{}, fmt.Errorf("speaker repair: committer not wired")
	}
	clipID := strings.TrimSpace(req.ClipID)
	if clipID == "" {
		return RepairSpeakersResult{}, fmt.Errorf("speaker repair: asset_id is required")
	}
	newSpeakers := append([]string{}, req.NewSpeakers...)
	for _, s := range newSpeakers {
		if strings.TrimSpace(s) == "" {
			return RepairSpeakersResult{}, fmt.Errorf("speaker repair: empty speaker in new_speakers")
		}
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return RepairSpeakersResult{}, fmt.Errorf("speaker repair: begin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var row rebuildAssetRow
	var indexState string
	err = tx.QueryRowContext(ctx, `
		SELECT id, source, COALESCE(media_type, ''), COALESCE(name, ''), COALESCE(title, ''),
		       COALESCE(category, ''), COALESCE(tags, ''), COALESCE(source_url, ''),
		       COALESCE(metadata_json, ''), COALESCE(search_text, ''),
		       COALESCE(index_state, '')
		FROM media_assets WHERE id = $1 FOR UPDATE
	`, clipID).Scan(
		&row.id, &row.source, &row.mediaType, &row.name, &row.title,
		&row.category, &row.tags, &row.sourceURL,
		&row.metadataRaw, &row.searchText, &indexState,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return RepairSpeakersResult{}, fmt.Errorf("%w: %s", ErrMediaAssetNotFound, clipID)
	}
	if err != nil {
		return RepairSpeakersResult{}, fmt.Errorf("speaker repair: load asset %q: %w", clipID, err)
	}

	meta := decodeMetadataObject(row.metadataRaw)
	contentHash := metaString(meta, "content_hash")
	oldSpeakers := metaStringSlice(meta, "speakers")
	oldRevision := metaString(meta, "index_revision")
	oldSemanticHash := metaString(meta, semanticDocumentHashField)
	res := RepairSpeakersResult{
		ClipID: clipID, OldSpeakers: oldSpeakers, NewSpeakers: newSpeakers,
		OldIndexRevision: oldRevision, OldSemanticHash: oldSemanticHash,
		OldSearchTextHash: digest.SHA256String(row.searchText), ContentHash: contentHash, IndexState: indexState,
	}
	if stringSlicesEqual(oldSpeakers, newSpeakers) {
		res.Status = "unchanged"
		return res, nil
	}
	if !stringSlicesEqual(oldSpeakers, req.ExpectedSpeakers) {
		return res, fmt.Errorf("%w: %s current=%v expected=%v", ErrSpeakerRepairConflict, clipID, oldSpeakers, req.ExpectedSpeakers)
	}

	// Update speakers in the metadata copy and recompose search_text through
	// the canonical strategy (one vocabulary, same producer as rebuild).
	meta["speakers"] = newSpeakers
	if _, ok := meta["people"]; ok {
		meta["people"] = newSpeakers
	}
	meta["speakers_reviewed_at"] = time.Now().UTC().Format(time.RFC3339)
	metaRaw, err := json.Marshal(meta)
	if err != nil {
		return res, fmt.Errorf("speaker repair: marshal metadata: %w", err)
	}
	row.metadataRaw = string(metaRaw)

	tracks, err := loadReadyTranscriptsTx(ctx, tx, clipID)
	if err != nil {
		return res, err
	}
	rebuilder := NewSearchTextRebuilder(c.db, "")
	newSearchText, err := rebuilder.builder.Build(ctx, rebuilder.buildInput(&row, tracks))
	if err != nil {
		return res, fmt.Errorf("speaker repair: compose search text: %w", err)
	}
	newSearchText = strings.TrimSpace(newSearchText)
	if newSearchText == "" {
		newSearchText = row.searchText
	}
	newRevision := digest.SHA256String(contentHash + "|" + string(metaRaw) + "|" + newSearchText + "|speaker-repair-v1")
	newSemanticHash := ComputeSemanticDocumentHash(newSearchText, firstNonEmpty(row.title, row.name), embedding.CanonicalText.ModelID, embedding.CanonicalText.ModelRevision, newRevision)
	res.NewIndexRevision = newRevision
	res.NewSemanticHash = newSemanticHash
	res.NewSearchTextHash = digest.SHA256String(newSearchText)
	if req.DryRun {
		res.Status = "dry_run"
		return res, nil
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	patch := map[string]any{
		"speakers":                newSpeakers,
		semanticDocumentHashField: newSemanticHash,
		"index_revision":          newRevision,
		"speakers_reviewed_at":    meta["speakers_reviewed_at"],
	}
	if _, ok := meta["people"]; ok {
		patch["people"] = newSpeakers
	}
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return res, fmt.Errorf("speaker repair: marshal patch: %w", err)
	}
	if err := c.assets.PatchMetadataJSONTx(ctx, tx, clipID, string(patchJSON), nowStr); err != nil {
		return res, fmt.Errorf("speaker repair: patch metadata: %w", err)
	}
	if err := UpdateMediaAssetSearchText(ctx, tx, clipID, newSearchText, nowStr); err != nil {
		return res, fmt.Errorf("speaker repair: update search_text: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_assets SET index_state = 'PENDING', updated_at = $1, updated_at_ts = NULLIF($1, '')::timestamptz WHERE id = $2`, nowStr, clipID); err != nil {
		return res, fmt.Errorf("speaker repair: set index_state: %w", err)
	}

	payloadMap := map[string]any{
		"schema_version":   ReindexEnvelopeV1Schema,
		"event_id":         uuid.NewString(),
		"clip_id":          clipID,
		"asset_id":         clipID,
		"source_version":   newRevision,
		"index_revision":   newRevision,
		"summary":          metaString(meta, "summary"),
		"topics":           metaStringSlice(meta, "topics"),
		"speakers":         newSpeakers,
		"mentioned_people": metaStringSlice(meta, "mentioned_people"),
		"transcript_path":  metaString(meta, "transcript_path"),
		"source_url":       row.sourceURL,
		"requested_at":     nowStr,
		"idempotency_key":  BuildMetadataEventKey(clipID, newRevision),
	}
	payloadJSON, err := json.Marshal(payloadMap)
	if err != nil {
		return res, fmt.Errorf("speaker repair: marshal outbox payload: %w", err)
	}
	eventKey := BuildMetadataEventKey(clipID, newRevision)
	enqResult, err := c.box.Enqueue(ctx, tx, EventAssetIndexRequested, clipID, "media_asset", string(payloadJSON), eventKey)
	if err != nil {
		return res, fmt.Errorf("speaker repair: outbox enqueue: %w", err)
	}
	if enqResult != nil && !enqResult.Inserted && isTerminalOutboxStatus(enqResult.ExistingStatus) {
		return res, fmt.Errorf("speaker repair: reindex event %s already terminal", eventKey)
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("speaker repair: commit: %w", err)
	}
	committed = true
	res.Status = "applied"
	res.EventKey = eventKey
	return res, nil
}

func loadReadyTranscriptsTx(ctx context.Context, tx persistenceTxQueryer, assetID string) ([]readyTranscript, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT language_code, text_content, is_original
		FROM asset_text_tracks
		WHERE asset_id = $1 AND text_kind = 'transcript' AND status = 'READY' AND is_current = 1
		ORDER BY is_original DESC, language_code
	`, assetID)
	if err != nil {
		return nil, fmt.Errorf("speaker repair: load tracks for %q: %w", assetID, err)
	}
	defer func() { _ = rows.Close() }()
	var out []readyTranscript
	for rows.Next() {
		var t readyTranscript
		if err := rows.Scan(&t.languageCode, &t.text, &t.isOriginal); err != nil {
			return nil, fmt.Errorf("speaker repair: scan track: %w", err)
		}
		if strings.TrimSpace(t.text) != "" {
			out = append(out, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("speaker repair: iterate tracks: %w", err)
	}
	return out, nil
}

type persistenceTxQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
