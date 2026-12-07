// Package vidrush — drive_archive.go owns the DURABLE, ASYNCHRONOUS Google
// Drive archive of a reusable entity image.
//
// Ticket 01 (2026-12-07) removed the synchronous upload from script.generate:
// the renderer reads the local CAS, so waiting for Drive cost 401 uploads /
// 806 s / 125,7 MB. That was only half the requirement. The library image has
// to end up on Drive ANYWAY — a permanent archive that survives cache
// eviction, a lost host and a new deployment — otherwise the only copy of an
// acquired image is regenerable scratch and the next run repeats the Internet
// search.
//
// The archive therefore runs through the SAME PostgreSQL outbox the canonical
// media committer writes, in the SAME transaction as the media_assets row:
//
//	BEGIN
//	  UPSERT media_assets (CAS identity, no Drive locator yet)
//	  INSERT outbox_events (image.drive_delivery.requested, event_key = sha)
//	COMMIT
//
// and the media outbox worker (internal/platform/postgres/media +
// capabilities/images.ImageDriveDeliveryHandler) uploads the bytes and writes
// drive_file_id back onto the image row. Nothing in that path is new: this
// file only makes the VidRush finalizer emit the intent.
//
// Properties the producer relies on:
//   - idempotent: the event key is the SHA-256 content address (+ destination
//     child path), so a retry, a replay or a second run over identical bytes
//     collapses onto the existing row instead of a second Drive file;
//   - restart-safe: the intent is committed with the asset, so a crash before
//     the upload leaves a pending event the worker drains on the next start;
//   - retryable: the worker owns backoff, lease fencing and dead-lettering;
//   - separate state: archive progress lives on the IMAGE row
//     (metadata_json.delivery_status / drive_file_id), never on the video job
//     or the run status;
//   - non-blocking: script.generate never waits for the upload.
//
// This is deliberately NOT the pgvector index outbox: asset.index.requested
// says "make these bytes semantically searchable". This event says "put these
// bytes on Drive permanently". Different reader, different failure semantics.
package vidrush

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	imagesapp "github.com/Marcuss-ops/PipelineGen/internal/capabilities/images"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"go.uber.org/zap"
)

// imageArchiveAggregateType is the outbox aggregate family of a media asset.
const imageArchiveAggregateType = "media_asset"

// imageArchiveEvent is one durable archive intent, expressed in the terms the
// outbox repository needs so the producer does not depend on an engine.
type imageArchiveEvent struct {
	EventType     string
	AggregateID   string
	AggregateType string
	PayloadJSON   string
	EventKey      string
}

// imageArchiveEnqueuer is the narrow transactional outbox port. The finalizer
// commits the asset and the archive intent in ONE transaction: a crash between
// them must not be able to leave an image without an archive request (or an
// archive request for an image that was never committed).
type imageArchiveEnqueuer interface {
	EnqueueImageArchive(ctx context.Context, tx *sql.Tx, event imageArchiveEvent) error
}

// postgresImageArchiveEnqueuer adapts the canonical PostgreSQL outbox
// repository onto the narrow port above.
type postgresImageArchiveEnqueuer struct {
	repo *pgmedia.Repository
}

// newPostgresImageArchiveEnqueuer builds the adapter. Nil database or nil
// repository yields nil: the composition root then logs one degraded warning
// instead of panicking at the first image.
func newPostgresImageArchiveEnqueuer(db *sql.DB) *postgresImageArchiveEnqueuer {
	if db == nil {
		return nil
	}
	return &postgresImageArchiveEnqueuer{repo: pgmedia.NewOutboxRepository(db)}
}

func (e *postgresImageArchiveEnqueuer) EnqueueImageArchive(ctx context.Context, tx *sql.Tx, event imageArchiveEvent) error {
	if e == nil || e.repo == nil {
		return fmt.Errorf("vidrush drive archive: outbox is not wired")
	}
	if tx == nil {
		return fmt.Errorf("vidrush drive archive: transactional outbox requires a caller-owned transaction")
	}
	_, err := e.repo.Enqueue(ctx, tx, event.EventType, event.AggregateID, event.AggregateType, event.PayloadJSON, event.EventKey)
	if err != nil {
		return fmt.Errorf("vidrush drive archive: enqueue archive intent for %s: %w", event.AggregateID, err)
	}
	return nil
}

// imageArchiveInput is the explicit projection of a finalized entity image the
// archive decision needs. Keeping it a plain value makes the decision testable
// without a database, a Drive client or a filesystem.
type imageArchiveInput struct {
	// Candidate carries the canonical identity, including the content address
	// (any accepted spelling, resolved through the canonical rule).
	Candidate scriptpkg.SegmentAssetCandidate
	// LocalPath is the CAS object path the bytes were promoted to.
	LocalPath string
	// Filename is the name the synchronous publisher would have used.
	Filename string
	// PublishedTo is published.Location.Provider. "drive" means the
	// synchronous path already uploaded the bytes, so no intent is needed.
	PublishedTo string
	// ImagesRoot is the canonical image-library root folder id.
	ImagesRoot string
}

// buildImageArchiveEvent returns the durable archive intent for one entity
// image, or ok=false when this artifact must not be archived asynchronously.
//
// It declines in exactly four cases, each with its own reason:
//   - the artifact is not an entity image family (its publication contract is
//     owned elsewhere);
//   - the bytes already went to Drive synchronously (historical policy, or an
//     explicit deliverable request under PIPELINE_ARTIFACT_DRIVE_POLICY=all);
//   - the digest is not a canonical sha256, so it cannot be the dedup identity;
//   - the library destination is unresolvable (no images root configured, or
//     no canonical entity identity), because archiving into an arbitrary
//     folder would fragment the library the layout guarantees.
func buildImageArchiveEvent(in imageArchiveInput) (imageArchiveEvent, bool, error) {
	if !isPublishedImageCandidate(in.Candidate) {
		return imageArchiveEvent{}, false, nil
	}
	if strings.EqualFold(strings.TrimSpace(in.PublishedTo), "drive") {
		return imageArchiveEvent{}, false, nil
	}
	contentSHA256 := asset.ResolveContentAddress(in.Candidate.ContentSHA256)
	if contentSHA256 == "" {
		return imageArchiveEvent{}, false, nil
	}
	localPath := strings.TrimSpace(in.LocalPath)
	if localPath == "" {
		return imageArchiveEvent{}, false, nil
	}
	root, subpath, ok := entityImageLibraryDestination(in.Candidate, in.ImagesRoot)
	if !ok {
		return imageArchiveEvent{}, false, nil
	}
	filename := strings.TrimSpace(in.Filename)
	if filename == "" {
		filename = filepath.Base(localPath)
	}
	subject := strings.TrimSpace(in.Candidate.Entity)
	payload := imagesapp.ImageDriveDeliveryPayload{
		AssetID:             strings.TrimSpace(in.Candidate.AssetID),
		ContentHash:         contentSHA256,
		LocalPath:           localPath,
		Filename:            filename,
		DestinationFolderID: root,
		DestinationSubpath:  append([]string(nil), subpath...),
		Subject:             subject,
		Group:               subpath[0],
		SourceVersion:       1,
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return imageArchiveEvent{}, false, fmt.Errorf("vidrush drive archive: encode archive intent: %w", err)
	}
	return imageArchiveEvent{
		EventType:     imagesapp.EventTypeImageDriveDeliveryRequested,
		AggregateID:   payload.AssetID,
		AggregateType: imageArchiveAggregateType,
		PayloadJSON:   string(payloadJSON),
		EventKey:      imagesapp.ImageDriveArchiveEventKey(contentSHA256, subpath),
	}, true, nil
}

// archiveIntentFor is the finalizer-facing wrapper: it projects a finalized
// artifact onto imageArchiveInput and delegates the decision to the pure
// builder above.
func (f *vidRushArtifactFinalizer) archiveIntentFor(
	candidate scriptpkg.SegmentAssetCandidate,
	contentSHA256, localPath, filename string,
	published finalization.PublishedArtifact,
) (imageArchiveEvent, bool, error) {
	// The verified digest is authoritative; stamp it onto the copy so the
	// intent builder reads ONE content address, never two candidate fields.
	candidate.ContentSHA256 = contentSHA256
	return buildImageArchiveEvent(imageArchiveInput{
		Candidate:   candidate,
		LocalPath:   localPath,
		Filename:    filename,
		PublishedTo: published.Location.Provider,
		ImagesRoot:  f.imagesRootFolderID,
	})
}

// enqueueArchiveIntent writes the intent inside the caller's transaction. A
// failure fails the finalization: an image whose archive request was silently
// dropped is bytes with no permanent home, which is the very gap this ticket
// closes.
func (f *vidRushArtifactFinalizer) enqueueArchiveIntent(ctx context.Context, tx *sql.Tx, event imageArchiveEvent) error {
	if f.archiveOutbox == nil {
		return fmt.Errorf("vidrush drive archive: archive outbox is not wired for %s", event.AggregateID)
	}
	if err := f.archiveOutbox.EnqueueImageArchive(ctx, tx, event); err != nil {
		return err
	}
	if f.log != nil {
		f.log.Info("vidrush finalizer: queued asynchronous Drive archive",
			zap.String("asset_id", event.AggregateID),
			zap.String("event_key", event.EventKey),
		)
	}
	return nil
}

// Compile-time assertion: the PostgreSQL adapter satisfies the port.
var _ imageArchiveEnqueuer = (*postgresImageArchiveEnqueuer)(nil)

// persistence.Transaction is the outbox repository's transaction contract.
// Assert the caller-owned *sql.Tx still satisfies it (the finalizer passes the
// raw tx to both FinalizeAsset and Enqueue).
var _ persistence.Transaction = (*sql.Tx)(nil)
