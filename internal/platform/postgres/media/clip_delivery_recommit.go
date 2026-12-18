package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
)

const (
	clipDeliveryMetadataDeliveryStatus = "delivery_status"
	clipDeliveryMetadataDriveFileID    = "drive_file_id"
	clipDeliveryMetadataDriveLink      = "drive_link"
)

// clipDeliveryState is the durable delivery projection already stored on the
// media_assets row (and its Drive location) before a clip re-commit.
type clipDeliveryState struct {
	contentHash  string
	driveFileID  string
	driveLink    string
	downloadURL  string
	driveMime    string
	driveSize    int64
	driveSHA     string
	drivePrimary bool
	metadata     map[string]any
}

// deliveredFor reports whether this row already carries a usable Drive
// identity for the exact bytes being re-committed. A drive location whose
// recorded content hash differs from the incoming bytes is never treated as
// delivered: preserving it would point the row at a stale object.
func (s *clipDeliveryState) deliveredFor(contentHash string) bool {
	contentHash = strings.TrimSpace(contentHash)
	if s == nil || contentHash == "" {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(s.contentHash), contentHash) {
		return false
	}
	if strings.TrimSpace(s.driveFileID) == "" {
		return false
	}
	if sha := strings.TrimSpace(s.driveSHA); sha != "" && !strings.EqualFold(sha, contentHash) {
		return false
	}
	return true
}

type clipDeliveryRecommitDecision struct {
	Preserve bool
	Rekey    bool
}

// decideClipDeliveryRecommit keeps the two cases apart:
//
//   - same bytes + a durable Drive identity: preserve the delivery projection
//     and let the canonical completed/superseded outbox row collapse the
//     idempotent re-emit (no error, no lost drive_file_id);
//   - missing/invalid durable identity while the canonical event key is already
//     terminal: the old row must not suppress a fresh delivery attempt, so the
//     caller re-keys it. This recovers rows left undelivered by older writers
//     that cleared drive_file_id on re-commit.
func decideClipDeliveryRecommit(state *clipDeliveryState, reqContentHash, incomingDriveFileID, existingEventStatus string) clipDeliveryRecommitDecision {
	if strings.TrimSpace(incomingDriveFileID) != "" {
		// A synchronous upload already supplies this commit's Drive identity;
		// the generic upsert path records it directly.
		return clipDeliveryRecommitDecision{}
	}
	if state.deliveredFor(reqContentHash) {
		return clipDeliveryRecommitDecision{Preserve: true}
	}
	if existingEventStatus != "" && isTerminalOutboxStatus(existingEventStatus) {
		return clipDeliveryRecommitDecision{Rekey: true}
	}
	return clipDeliveryRecommitDecision{}
}

// applyClipDeliveryPreservation restores the Drive location and delivery
// metadata onto the commit request before the canonical upsert runs. The
// upsert replaces media_assets.drive_file_id from req.Locations and
// metadata_json from req.Metadata, so both must carry the preserved values.
func applyClipDeliveryPreservation(req *persistence.CommitRequest, state *clipDeliveryState, existingEventStatus string) {
	if req == nil || state == nil {
		return
	}
	if primaryDriveFileID(req.Locations) == "" && strings.TrimSpace(state.driveFileID) != "" {
		req.Locations = append(req.Locations, state.locationCommit(req))
	}
	if req.Metadata.Extra == nil {
		req.Metadata.Extra = make(map[string]any)
	}
	for _, key := range []string{
		clipDeliveryMetadataDeliveryStatus,
		clipDeliveryMetadataDriveFileID,
		clipDeliveryMetadataDriveLink,
	} {
		if v, ok := state.metadata[key]; ok && v != nil {
			if _, exists := req.Metadata.Extra[key]; !exists {
				req.Metadata.Extra[key] = v
			}
		}
	}
	if _, ok := req.Metadata.Extra[clipDeliveryMetadataDeliveryStatus]; !ok && isSuccessfulOutboxStatus(existingEventStatus) {
		req.Metadata.Extra[clipDeliveryMetadataDeliveryStatus] = youtubetypes.DeliveryStatusCompleted
	}
	if strings.TrimSpace(state.driveFileID) != "" {
		req.Metadata.Extra[clipDeliveryMetadataDriveFileID] = state.driveFileID
	}
	if strings.TrimSpace(state.driveLink) != "" {
		req.Metadata.Extra[clipDeliveryMetadataDriveLink] = state.driveLink
	}
}

func (s *clipDeliveryState) locationCommit(req *persistence.CommitRequest) persistence.LocationCommit {
	size := s.driveSize
	if size <= 0 {
		for _, loc := range req.Locations {
			if loc.Kind == "local" && loc.FileSizeBytes > 0 {
				size = loc.FileSizeBytes
				break
			}
		}
	}
	sha := strings.TrimSpace(s.driveSHA)
	if sha == "" {
		sha = req.ContentHash
	}
	mime := strings.TrimSpace(s.driveMime)
	if mime == "" {
		mime = clipDriveMimeType
	}
	return persistence.LocationCommit{
		Kind:          "drive",
		Provider:      "drive",
		URI:           "drive://" + s.driveFileID,
		ExternalID:    s.driveFileID,
		WebViewLink:   s.driveLink,
		DownloadURL:   s.downloadURL,
		MimeType:      mime,
		FileSizeBytes: size,
		ContentSHA256: sha,
		IsPrimary:     s.drivePrimary,
	}
}

// prepareClipDeliveryRecommitTx runs inside the commit transaction before the
// canonical media_assets upsert. It returns the outbox key the caller must
// attach to the deferred Drive delivery event (the canonical key unless a
// terminal row would suppress a needed upload).
func prepareClipDeliveryRecommitTx(ctx context.Context, tx *sql.Tx, req *persistence.CommitRequest, assetID, canonicalEventKey string) (string, error) {
	if req == nil {
		return canonicalEventKey, nil
	}
	state, err := loadClipDeliveryStateTx(ctx, tx, assetID)
	if err != nil {
		return "", err
	}
	var status string
	if canonicalEventKey != "" {
		status, err = lookupOutboxStatusTx(ctx, tx, canonicalEventKey)
		if err != nil {
			return "", err
		}
	}
	decision := decideClipDeliveryRecommit(state, req.ContentHash, primaryDriveFileID(req.Locations), status)
	if decision.Preserve {
		applyClipDeliveryPreservation(req, state, status)
	}
	if canonicalEventKey != "" && decision.Rekey {
		return freshClipDeliveryEventKey(canonicalEventKey), nil
	}
	return canonicalEventKey, nil
}

func loadClipDeliveryStateTx(ctx context.Context, tx *sql.Tx, assetID string) (*clipDeliveryState, error) {
	state := &clipDeliveryState{metadata: map[string]any{}}
	var metaJSON string
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(content_sha256, ''), COALESCE(drive_file_id, ''),
		       COALESCE(drive_link, ''), COALESCE(download_link, ''),
		       COALESCE(metadata_json, '')
		FROM media_assets WHERE id = $1 FOR UPDATE
	`, assetID).Scan(
		&state.contentHash,
		&state.driveFileID,
		&state.driveLink,
		&state.downloadURL,
		&metaJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clip delivery recommit: load asset %s: %w", assetID, err)
	}
	if strings.TrimSpace(metaJSON) != "" {
		var meta map[string]any
		if json.Unmarshal([]byte(metaJSON), &meta) == nil && meta != nil {
			state.metadata = meta
		}
	}
	if state.contentHash == "" {
		state.contentHash = metadataString(state.metadata, "content_hash")
	}
	if state.driveFileID == "" {
		state.driveFileID = metadataString(state.metadata, clipDeliveryMetadataDriveFileID)
	}
	if state.driveLink == "" {
		state.driveLink = metadataString(state.metadata, clipDeliveryMetadataDriveLink)
	}

	var locationFileID, locationLink, locationDownload, locationMime, locationSHA string
	var locationSize int64
	var locationPrimary int
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(external_id, ''), COALESCE(web_view_link, ''),
		       COALESCE(download_url, ''), COALESCE(mime_type, ''),
		       COALESCE(file_size_bytes, 0), COALESCE(content_sha256, ''),
		       COALESCE(is_primary, 0)
		FROM asset_locations
		WHERE asset_id = $1 AND location_kind = 'drive'
	`, assetID).Scan(
		&locationFileID,
		&locationLink,
		&locationDownload,
		&locationMime,
		&locationSize,
		&locationSHA,
		&locationPrimary,
	)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("clip delivery recommit: load drive location %s: %w", assetID, err)
	}
	if err == nil {
		if state.driveFileID == "" {
			state.driveFileID = locationFileID
		}
		if state.driveLink == "" {
			state.driveLink = locationLink
		}
		if state.downloadURL == "" {
			state.downloadURL = locationDownload
		}
		state.driveMime = locationMime
		state.driveSize = locationSize
		state.driveSHA = locationSHA
		state.drivePrimary = locationPrimary != 0
	}
	return state, nil
}

func lookupOutboxStatusTx(ctx context.Context, tx *sql.Tx, eventKey string) (string, error) {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM outbox_events WHERE event_key = $1`, eventKey).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("clip delivery recommit: lookup event %q: %w", eventKey, err)
	}
	return status, nil
}

func freshClipDeliveryEventKey(eventKey string) string {
	return eventKey + ":redeliver:" + uuid.NewString()
}

func isSuccessfulOutboxStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case event.OutboxStatusCompleted, event.OutboxStatusSuperseded:
		return true
	default:
		return false
	}
}

func metadataString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	if value, ok := meta[key]; ok {
		if text, ok := value.(string); ok {
			return strings.TrimSpace(text)
		}
	}
	return ""
}
