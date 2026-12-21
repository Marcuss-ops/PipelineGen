package clipswiring

// youtube_drive_outbox.go owns the composition-root consumer for the deferred
// YouTube clip Drive delivery. The extraction job commits the clip row and this
// event in ONE PostgreSQL transaction; this consumer performs the slow external
// upload afterwards and reconciles the canonical Drive location onto that row.
//
// Why it exists (Dec 2026): the extraction used to upload the clip video and
// its transcript sidecar BEFORE the commit, which put two Drive
// create+upload+verify round-trips (≈5.5 s of a ≈15 s one-clip job) on the
// critical path. Moving the upload after the commit removes that cost without
// making delivery best-effort: the intent is durable and transactional with the
// row, so a committed clip can never be silently missing from Drive.

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// errClipDriveDelivery is the terminal classification for a malformed or
// unsatisfiable delivery intent (bad payload, vanished local bytes).
var errClipDriveDelivery = fmt.Errorf("youtube clip drive delivery")

// youtubeClipDriveDeliveryHandler publishes one extracted clip (video +
// optional transcript sidecar) and reconciles the clip row.
type youtubeClipDriveDeliveryHandler struct {
	publisher delivery.Publisher
	mutator   persistence.AssetMutator
	log       *zap.Logger
}

// NewYouTubeClipDriveDeliveryHandler wires the deferred clip delivery
// consumer. Fail-closed at construction: a half-wired handler would dead-letter
// every intent on its first delivery, which is worse than a clean boot error.
func NewYouTubeClipDriveDeliveryHandler(publisher delivery.Publisher, mutator persistence.AssetMutator, log *zap.Logger) (pgmedia.OutboxHandler, error) {
	if publisher == nil {
		return nil, fmt.Errorf("%w: publisher is required", errClipDriveDelivery)
	}
	if mutator == nil {
		return nil, fmt.Errorf("%w: asset mutator is required", errClipDriveDelivery)
	}
	if log == nil {
		return nil, fmt.Errorf("%w: logger is required", errClipDriveDelivery)
	}
	return &youtubeClipDriveDeliveryHandler{publisher: publisher, mutator: mutator, log: log}, nil
}

func (h *youtubeClipDriveDeliveryHandler) EventType() string {
	return pgmedia.EventClipDriveDeliveryRequested
}

func (h *youtubeClipDriveDeliveryHandler) IdempotencyKey() string {
	return pgmedia.EventClipDriveDeliveryRequested
}

func (h *youtubeClipDriveDeliveryHandler) Handle(ctx context.Context, claim *pgmedia.OutboxClaim) error {
	if claim == nil {
		return fmt.Errorf("%w: nil outbox claim", errClipDriveDelivery)
	}
	var req youtubetypes.ClipDriveDeliveryRequest
	if err := json.Unmarshal([]byte(claim.Event.PayloadJSON), &req); err != nil {
		return fmt.Errorf("%w: json: %v", errClipDriveDelivery, err)
	}
	if err := req.Validate(); err != nil {
		return fmt.Errorf("%w: %v", errClipDriveDelivery, err)
	}

	// The intent declares the byte identity the committed row carries. Verifying
	// the size here catches a clip replaced between commit and delivery; the
	// publisher then verifies the uploaded object against ContentSHA256, so the
	// archived bytes are the ones the row promises.
	if err := verifyClipBytes(req.Source.LocalPath, req.Bytes.SizeBytes); err != nil {
		return fmt.Errorf("%w: %s: %v", errClipDriveDelivery, req.ClipID, err)
	}

	// The transcript sidecar is an independent Drive object: uploading it in
	// sequence after the video paid a second create+upload+verify round-trip
	// (~1.4 s/clip) on a path that already dominates the delivery tail. Both
	// publishes start together and BOTH must succeed before the row is
	// reconciled; the event then retries the whole intent on failure, and
	// ConflictSkip + ContentHash keep the already-uploaded object idempotent.
	var sidecar sync.WaitGroup
	var sidecarErr error
	if req.Subtitle != nil {
		sidecar.Add(1)
		go func() {
			defer sidecar.Done()
			sidecarErr = h.deliverSidecar(ctx, req)
		}()
	}

	publishReq := delivery.PublishRequest{
		Destination:         delivery.DestinationYouTubeClip,
		DestinationFolderID: req.FolderID,
		LocalPath:           req.Source.LocalPath,
		Filename:            req.Filename,
		AssetID:             req.ClipID,
		Group:               req.Group,
		Subject:             req.Subject,
		SizeBytes:           req.Bytes.SizeBytes,
		ContentHash:         req.Bytes.SHA256,
		// ConflictSkip is the SAME policy the synchronous Step 8 used through
		// YouTubePublisherDriveAdapter: identical content is deduped.
		ConflictPolicy: delivery.ConflictSkip,
	}
	// RJ-02: StrategyReplace commits new bytes under the SAME clipID. Without
	// an explicit target, a changed topic slug produces a second Drive file and
	// leaves the superseded one in the delivery folder. The intent carries the
	// pre-replace Drive identity, so overwrite that exact object in place and
	// stamp the clipID as its idempotency key for all subsequent replaces.
	if target := strings.TrimSpace(req.PreviousDriveFileID); target != "" {
		publishReq.TargetFileID = target
		publishReq.ConflictPolicy = delivery.ConflictOverwrite
		publishReq.IdempotencyKey = req.ClipID
	}
	result, err := h.publisher.Publish(ctx, publishReq)
	sidecar.Wait()
	if err != nil {
		return fmt.Errorf("%w: publish clip %s: %v", errClipDriveDelivery, req.ClipID, err)
	}
	if result == nil || result.FileID == "" {
		return fmt.Errorf("%w: Drive returned no file id for %s", errClipDriveDelivery, req.ClipID)
	}
	if sidecarErr != nil {
		return sidecarErr
	}

	deliveredMime := mime.TypeByExtension(filepath.Ext(req.Filename))
	if deliveredMime == "" {
		deliveredMime = "video/mp4"
	}
	if err := h.mutator.ReconcileDriveLocations(ctx, []persistence.DriveLocationPatch{{
		AssetID:       req.ClipID,
		DriveFileID:   result.FileID,
		DriveLink:     result.WebViewLink,
		DownloadURL:   result.DownloadLink,
		ContentSHA256: req.Bytes.SHA256,
		FileSizeBytes: req.Bytes.SizeBytes,
		MimeType:      deliveredMime,
	}}); err != nil {
		return fmt.Errorf("%w: reconcile drive location %s: %v", errClipDriveDelivery, req.ClipID, err)
	}
	if err := h.markDeliveryCompleted(ctx, req, result); err != nil {
		return err
	}

	h.log.Info("youtube clip Drive delivery completed",
		zap.String("clip_id", req.ClipID),
		zap.String("drive_file_id", result.FileID),
		zap.String("event_key", claim.Event.EventKey),
		zap.Int64("size_bytes", req.Bytes.SizeBytes),
		zap.Bool("sidecar_delivered", req.Subtitle != nil))
	return nil
}

// deliverSidecar uploads the transcript .txt that belongs to the clip. It is
// optional (no transcript acquired / no subtitle destination configured) and
// never blocks the clip reconciliation: a sidecar failure fails the EVENT, which
// retries the whole intent, and the video publish is idempotent through
// ConflictSkip + ContentHash.
func (h *youtubeClipDriveDeliveryHandler) deliverSidecar(ctx context.Context, req youtubetypes.ClipDriveDeliveryRequest) error {
	sidecar := req.Subtitle
	if sidecar == nil {
		return nil
	}
	info, err := os.Stat(sidecar.LocalPath)
	if err != nil {
		return fmt.Errorf("%w: transcript sidecar %s unavailable: %v", errClipDriveDelivery, req.ClipID, err)
	}
	if info.Size() <= 0 {
		return fmt.Errorf("%w: transcript sidecar %s is empty", errClipDriveDelivery, req.ClipID)
	}
	result, err := h.publisher.Publish(ctx, delivery.PublishRequest{
		Destination:         delivery.DestinationYouTubeClip,
		DestinationFolderID: sidecar.FolderID,
		LocalPath:           sidecar.LocalPath,
		Filename:            sidecar.Filename,
		AssetID:             req.ClipID,
		Group:               sidecar.Group,
		Subject:             sidecar.Subject,
		SizeBytes:           info.Size(),
		ConflictPolicy:      delivery.ConflictSkip,
	})
	if err != nil {
		return fmt.Errorf("%w: publish transcript sidecar %s: %v", errClipDriveDelivery, req.ClipID, err)
	}
	if result == nil || result.FileID == "" {
		return fmt.Errorf("%w: Drive returned no file id for the transcript sidecar of %s", errClipDriveDelivery, req.ClipID)
	}
	h.log.Info("youtube clip transcript sidecar delivered",
		zap.String("clip_id", req.ClipID),
		zap.String("drive_file_id", result.FileID))
	return nil
}

// markDeliveryCompleted flips the clip's delivery status from the committed
// "pending" to "completed" and records the resolved Drive identity. The JSON
// merge patch preserves every other metadata key (video facts, enrichment).
func (h *youtubeClipDriveDeliveryHandler) markDeliveryCompleted(ctx context.Context, req youtubetypes.ClipDriveDeliveryRequest, result *delivery.PublishResult) error {
	patch, err := json.Marshal(map[string]any{
		"delivery_status": youtubetypes.DeliveryStatusCompleted,
		"drive_file_id":   result.FileID,
		"drive_link":      result.WebViewLink,
	})
	if err != nil {
		return fmt.Errorf("%w: encode delivery patch: %v", errClipDriveDelivery, err)
	}
	patchJSON := string(patch)
	if err := h.mutator.PatchAsset(ctx, persistence.AssetPatch{AssetID: req.ClipID, MetadataPatchJSON: &patchJSON}); err != nil {
		return fmt.Errorf("%w: mark delivery completed %s: %v", errClipDriveDelivery, req.ClipID, err)
	}
	return nil
}

// verifyClipBytes fails closed when the declared artifact is gone or its size
// no longer matches the committed row.
func verifyClipBytes(path string, sizeBytes int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("clip bytes unavailable: %w", err)
	}
	if info.Size() != sizeBytes {
		return fmt.Errorf("clip size on disk %d != intent %d", info.Size(), sizeBytes)
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("clip path is empty")
	}
	return nil
}
