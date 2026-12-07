package images

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
	"go.uber.org/zap"
)

// EventTypeImageDriveDeliveryRequested is emitted atomically with the
// canonical media_assets ownership row. The worker is the only code path
// allowed to call Drive for this event.
//
// The literal is OWNED by internal/kernel/event (percheck_identity_ssot): this
// is a compile-time re-export so the SQLite/PostgreSQL adapters and the
// operational readers (mediaops) cannot drift from the producer.
const EventTypeImageDriveDeliveryRequested = event.ImageDriveDeliveryRequested

// ImageDriveDeliveryPayload is the stable outbox payload for image delivery.
type ImageDriveDeliveryPayload struct {
	AssetID             string `json:"asset_id"`
	ContentHash         string `json:"content_hash"`
	LocalPath           string `json:"local_path"`
	Filename            string `json:"filename"`
	DestinationFolderID string `json:"destination_folder_id"`
	// DestinationSubpath is an optional child path below
	// DestinationFolderID. VidRush entity images are archived into
	// <images root>/<canonical entity slug>, so the asynchronous library
	// archive keeps the exact layout the synchronous publisher produced.
	DestinationSubpath []string `json:"destination_subpath,omitempty"`
	Style              string   `json:"style,omitempty"`
	Subject            string   `json:"subject,omitempty"`
	Group              string   `json:"group,omitempty"`
	SourceVersion      int      `json:"source_version"`
}

// ImageDriveArchiveEventKey is the idempotency key of one library archive: the
// content address plus the destination child path. The same SHA-256 archived
// into the same folder is ONE Drive file, so a retried, restarted or replayed
// enqueue collapses onto the existing outbox row instead of uploading the same
// bytes again.
func ImageDriveArchiveEventKey(contentHash string, subpath []string) string {
	hash := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(contentHash)), "sha256:")
	segments := make([]string, 0, len(subpath))
	for _, segment := range subpath {
		if segment = strings.TrimSpace(segment); segment != "" {
			segments = append(segments, segment)
		}
	}
	return "image-drive-archive:" + hash + ":" + strings.Join(segments, "/")
}

// ImageDeliveryRepository is the worker's narrow post-publish projection port.
// It must not be used by the ingest request before the canonical commit.
type ImageDeliveryRepository interface {
	UpdateDriveDelivery(ctx context.Context, assetID, driveFileID, driveLink, downloadLink, status string) error
}

// ImageDriveDeliveryHandler performs Drive delivery after the ownership
// transaction has committed. A failed projection or publish is returned to
// the outbox pool so the event remains retryable.
type ImageDriveDeliveryHandler struct {
	repo      ImageDeliveryRepository
	publisher delivery.Publisher
	log       *zap.Logger
}

func NewImageDriveDeliveryHandler(repo ImageDeliveryRepository, publisher delivery.Publisher, log *zap.Logger) (*ImageDriveDeliveryHandler, error) {
	if repo == nil {
		return nil, errors.New("images.NewImageDriveDeliveryHandler: repository is required")
	}
	if publisher == nil {
		return nil, errors.New("images.NewImageDriveDeliveryHandler: publisher is required")
	}
	if log == nil {
		return nil, errors.New("images.NewImageDriveDeliveryHandler: logger is required")
	}
	return &ImageDriveDeliveryHandler{repo: repo, publisher: publisher, log: log}, nil
}

func (h *ImageDriveDeliveryHandler) EventType() string { return EventTypeImageDriveDeliveryRequested }
func (h *ImageDriveDeliveryHandler) IdempotencyKey() string {
	return EventTypeImageDriveDeliveryRequested + ".v1"
}

// HandlePayload consumes the JSON payload from a committed outbox event.
// The SQLite outbox envelope is adapted at the composition boundary so this
// capability package does not depend on a concrete outbox implementation.
func (h *ImageDriveDeliveryHandler) HandlePayload(ctx context.Context, payloadJSON string) error {
	var payload ImageDriveDeliveryPayload
	if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
		return fmt.Errorf("image drive delivery: decode payload: %w", err)
	}
	if strings.TrimSpace(payload.AssetID) == "" || strings.TrimSpace(payload.ContentHash) == "" || strings.TrimSpace(payload.LocalPath) == "" {
		return fmt.Errorf("image drive delivery: asset_id, content_hash and local_path are required")
	}
	// An empty folder override is intentional: retrieved images use the
	// registry's canonical image destination. AI-generated images may carry
	// a style-specific override, but the worker never requires callers to
	// resolve a root folder synchronously.

	result, err := h.publisher.Publish(ctx, delivery.PublishRequest{
		Destination:         delivery.DestinationImage,
		DestinationFolderID: payload.DestinationFolderID,
		DestinationSubpath:  append([]string(nil), payload.DestinationSubpath...),
		LocalPath:           payload.LocalPath,
		Filename:            payload.Filename,
		AssetID:             payload.AssetID,
		ContentHash:         payload.ContentHash,
		IdempotencyKey:      delivery.DeriveIdempotencyKey(delivery.DestinationImage, payload.AssetID, payload.ContentHash, int64(payload.SourceVersion)),
		SourceVersion:       int64(payload.SourceVersion),
		Style:               payload.Style,
		Subject:             payload.Subject,
		Group:               payload.Group,
		ConflictPolicy:      delivery.ConflictSkip,
	})
	if err != nil {
		if projectionErr := h.markFailed(ctx, payload.AssetID, err.Error()); projectionErr != nil {
			return fmt.Errorf("image drive delivery: publish: %w (record failure: %v)", err, projectionErr)
		}
		return fmt.Errorf("image drive delivery: publish: %w", err)
	}
	if result == nil || (strings.TrimSpace(result.FileID) == "" && strings.TrimSpace(result.WebViewLink) == "") {
		err := errors.New("publisher returned no Drive identity")
		if projectionErr := h.markFailed(ctx, payload.AssetID, err.Error()); projectionErr != nil {
			return fmt.Errorf("image drive delivery: publish: %w (record failure: %v)", err, projectionErr)
		}
		return fmt.Errorf("image drive delivery: publish: %w", err)
	}

	driveLink := result.WebViewLink
	if driveLink == "" && result.FileID != "" {
		driveLink = urlutil.DriveFileURL(result.FileID)
	}
	downloadLink := result.DownloadLink
	if downloadLink == "" && result.FileID != "" {
		downloadLink = "https://drive.google.com/uc?id=" + result.FileID
	}
	if err := h.repo.UpdateDriveDelivery(ctx, payload.AssetID, result.FileID, driveLink, downloadLink, "ready"); err != nil {
		return fmt.Errorf("image drive delivery: persist success: %w", err)
	}
	h.log.Info("image Drive delivery completed", zap.String("asset_id", payload.AssetID), zap.String("drive_file_id", result.FileID))
	return nil
}

func (h *ImageDriveDeliveryHandler) markFailed(ctx context.Context, assetID, message string) error {
	if err := h.repo.UpdateDriveDelivery(ctx, assetID, "", "", "", "delivery_failed: "+message); err != nil {
		h.log.Warn("image Drive delivery failure projection failed", zap.Error(err), zap.String("asset_id", assetID))
		return err
	}
	return nil
}
