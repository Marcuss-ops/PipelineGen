package finalizedrive

// finalize_drive_outbox.go owns the composition-root consumer for the
// deferred post_writer_finalize Drive publication (L10). The finalize spine
// commits the artifact asset and this event atomically; this consumer performs
// the slow external upload later — off the user's critical path — and then
// reconciles the canonical Drive location, exactly like the clip.render and
// overlay Drive consumers.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	infraartifacts "github.com/Marcuss-ops/PipelineGen/internal/platform/artifactstaging"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/cas"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	obsmetrics "github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	sqljobs "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
	outboxevents "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
)

// finalizeDriveDeliveryHandler drains finalize.drive_delivery.requested.v1.
// The publication itself goes through the SAME ArtifactPreparation the
// synchronous path uses, so folder resolution, destination routing and the
// per-artifact IdempotencyKey are byte-identical — only the timing changes.
type finalizeDriveDeliveryHandler struct {
	preparation finalization.ArtifactPreparationService
	mutator     persistence.AssetMutator
	objects     *cas.Store
	// legacyObjects is the pre-isolation staging root (<data>/cas). It is read
	// only, so a delivery intent enqueued before the split still resolves.
	legacyObjects *cas.Store
	// stagingRoot is the managed ephemeral root. Only files under it are ever
	// deleted after delivery: <data>/cas also stores the durable entity images
	// and must never lose bytes to a staging cleanup.
	stagingRoot string
	// pendingEvents reads the same outbox plane that drains this handler, so a
	// staged copy shared by another still-pending intent is kept until the last
	// delivery completes.
	pendingEvents *outboxevents.Repository
	// deliveries is the job-result projection the confirmed Drive identity is
	// written back to, so /full can report drive_publication=published and the
	// real drive_file_id. Nil degrades to the asset-only reconcile: the
	// publication still succeeds, only the job-view projection is absent.
	deliveries *sqljobs.SQLiteStore
	// observer binds a delivery run so the real Drive upload lands in
	// run_operation_observations (the overlay/clip outbox precedent). Nil
	// degrades to the unmeasured pass-through: instrumentation must never
	// block a publication.
	observer *kernobs.RunObserver
	log      *zap.Logger

	// SL-20: an outbox lease can be lost after the upload but before the event
	// is marked completed. A replay must not upload twice or write a second
	// audit sidecar. The durable guard is the event key in the outbox and the
	// idempotent job projection; this in-process set closes the narrow crash
	// window in the same worker without adding a new flag.
	mu        sync.Mutex
	published map[string]struct{}
}

// ProcessingTimeout gives large staged artifacts enough time for Drive upload
// plus remote verification. The outbox pool renews the lease while this
// handler runs, so another worker cannot publish the same file at the same
// time when the ordinary short event timeout elapses.
func (*finalizeDriveDeliveryHandler) ProcessingTimeout() time.Duration {
	return 15 * time.Minute
}

func newFinalizeDriveDeliveryHandler(
	preparation finalization.ArtifactPreparationService,
	mutator persistence.AssetMutator,
	objects *cas.Store,
	legacyObjects *cas.Store,
	stagingRoot string,
	deliveries *sqljobs.SQLiteStore,
	pendingEvents *outboxevents.Repository,
	observer *kernobs.RunObserver,
	log *zap.Logger,
) (*finalizeDriveDeliveryHandler, error) {
	if preparation == nil {
		return nil, fmt.Errorf("finalize Drive delivery: artifact preparation is required")
	}
	if mutator == nil {
		return nil, fmt.Errorf("finalize Drive delivery: asset mutator is required")
	}
	if objects == nil {
		return nil, fmt.Errorf("finalize Drive delivery: object store is required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &finalizeDriveDeliveryHandler{
		preparation: preparation, mutator: mutator, objects: objects,
		legacyObjects: legacyObjects, stagingRoot: stagingRoot,
		deliveries: deliveries, pendingEvents: pendingEvents, observer: observer, log: log,
		published: make(map[string]struct{}),
	}, nil
}

func (h *finalizeDriveDeliveryHandler) EventType() string {
	return finalization.EventFinalizeDriveDeliveryRequested
}

func (h *finalizeDriveDeliveryHandler) IdempotencyKey() string {
	return finalization.EventFinalizeDriveDeliveryRequested
}

func (h *finalizeDriveDeliveryHandler) Handle(ctx context.Context, evt outboxevents.Event) error {
	if h == nil || h.preparation == nil || h.mutator == nil || h.objects == nil {
		return fmt.Errorf("finalize Drive delivery: handler is not configured")
	}
	var req finalization.FinalizeDriveDeliveryRequest
	if err := json.Unmarshal([]byte(evt.PayloadJSON), &req); err != nil {
		return fmt.Errorf("finalize Drive delivery: decode payload: %w", err)
	}
	if err := req.Validate(); err != nil {
		return err
	}
	eventKey := strings.TrimSpace(evt.EventKey)
	if eventKey == "" {
		eventKey = strings.TrimSpace(req.IdempotencyKey)
	}
	h.mu.Lock()
	_, replay := h.published[eventKey]
	h.mu.Unlock()
	if replay {
		// The first pass already reconciled the asset, projected the Drive
		// identity and wrote the audit sidecar. Re-applying them would produce
		// a second patch with the same bytes and a second upload.
		h.log.Info("finalize artifact Drive delivery replay skipped",
			zap.String("job_id", req.JobID),
			zap.String("event_key", eventKey))
		return nil
	}
	// The certified object-store copy is the artifact: the completion already
	// hashed it against the manifest digest, and ArtifactPreparation re-verifies
	// size + SHA-256 before a single byte leaves for Drive.
	objectPath, err := h.objects.LocalPath(req.StorageKey)
	if err != nil {
		return fmt.Errorf("finalize Drive delivery %s: resolve storage key %s: %w", req.ArtifactID, req.StorageKey, err)
	}
	if info, statErr := os.Stat(objectPath); statErr != nil {
		// Transparent read migration: an intent enqueued before the staging
		// root moved still points at the old <data>/cas copy.
		if legacyPath := h.legacyObjectPath(req.StorageKey); legacyPath != "" {
			if legacyInfo, legacyErr := os.Stat(legacyPath); legacyErr == nil && !legacyInfo.IsDir() {
				objectPath, info = legacyPath, legacyInfo
			}
		}
		if info == nil {
			return fmt.Errorf("finalize Drive delivery %s: staged object %s is missing", req.ArtifactID, req.StorageKey)
		}
	}
	verified := req.ToVerifiedArtifact()
	verified.LocalPath = objectPath

	// Measurement parity with the overlay outbox publisher: when the dispatch
	// context carries no run (the normal outbox case) bind a delivery run so
	// the real upload cost is observable per job.
	publishCtx := ctx
	if kernobs.FromContext(ctx) == nil && h.observer != nil {
		delivery := h.observer.StartRun(ctx, kernobs.RunInfo{
			JobID:     req.JobID,
			JobType:   finalization.EventFinalizeDriveDeliveryRequested,
			AttemptID: kernobs.NewAttemptID(),
		})
		publishCtx = kernobs.WithRun(ctx, delivery)
		defer delivery.Finish()
	}
	// A 410-460 MB master spends minutes uploading after the render is already
	// SUCCEEDED. Log the start so an operator polling /full knows the transfer
	// is in flight instead of concluding it stalled (2026-11-28).
	h.log.Info("finalize artifact Drive delivery started",
		zap.String("job_id", req.JobID),
		zap.String("artifact_id", req.ArtifactID),
		zap.String("storage_key", req.StorageKey),
		zap.Int64("size_bytes", req.SizeBytes))
	metadataJSON, err := json.Marshal(map[string]any{
		"path":          "outbox",
		"job_id":        req.JobID,
		"artifact_id":   req.ArtifactID,
		"storage_key":   req.StorageKey,
		"event_id":      evt.ID,
		"artifact_sha":  req.SHA256,
		"artifact_size": req.SizeBytes,
	})
	if err != nil {
		return fmt.Errorf("finalize Drive delivery %s: encode measurement metadata: %w", req.ArtifactID, err)
	}
	var published finalization.PublishedArtifact
	if err := kernobs.MeasureOperation(publishCtx, kernobs.OperationInfo{
		Stage:        kernobs.StagePostWriterFinalize,
		Component:    kernobs.ComponentDrive,
		Operation:    kernobs.OperationDrivePublish,
		Provider:     "drive",
		Items:        1,
		Bytes:        req.SizeBytes,
		MetadataJSON: string(metadataJSON),
	}, func(measureCtx context.Context) error {
		var publishErr error
		published, publishErr = h.preparation.Prepare(measureCtx, verified)
		return publishErr
	}); err != nil {
		return fmt.Errorf("finalize Drive delivery %s: %w", req.ArtifactID, err)
	}
	if published.Location.FileID == "" {
		return fmt.Errorf("finalize Drive delivery %s: Drive returned no file id", req.ArtifactID)
	}
	// Reconcile with the byte identity this delivery proved (the clip.render
	// lesson: reconciling only the Drive id forced the writer to default
	// mime/size columns).
	deliveredMime := strings.TrimSpace(published.MIMEType)
	if deliveredMime == "" {
		deliveredMime = mime.TypeByExtension(filepath.Ext(req.Filename))
	}
	if deliveredMime == "" {
		deliveredMime = "application/octet-stream"
	}
	if err := h.mutator.ReconcileDriveLocations(ctx, []persistence.DriveLocationPatch{{
		AssetID:       req.AssetID,
		DriveFileID:   published.Location.FileID,
		DriveLink:     published.Location.WebViewLink,
		DownloadURL:   published.Location.DownloadLink,
		FileSizeBytes: req.SizeBytes,
		MimeType:      deliveredMime,
	}}); err != nil {
		return fmt.Errorf("finalize Drive delivery %s: reconcile Drive location: %w", req.ArtifactID, err)
	}
	patch, err := json.Marshal(map[string]any{
		"delivery_status": "completed",
		"drive_file_id":   published.Location.FileID,
		"drive_link":      published.Location.WebViewLink,
	})
	if err != nil {
		return fmt.Errorf("finalize Drive delivery %s: encode metadata patch: %w", req.ArtifactID, err)
	}
	patchJSON := string(patch)
	if err := h.mutator.PatchAsset(ctx, persistence.AssetPatch{AssetID: req.AssetID, MetadataPatchJSON: &patchJSON}); err != nil {
		return fmt.Errorf("finalize Drive delivery %s: mark delivery complete: %w", req.ArtifactID, err)
	}
	// Project the confirmed identity onto the job result as well. The render is
	// already COMPLETED at this point; this receipt is what flips /full from
	// drive_publication=pending to published. A failure here retries the
	// idempotent delivery instead of silently leaving the view pending.
	if h.deliveries != nil {
		if err := h.deliveries.RecordArtifactDriveDelivery(ctx, req.JobID, sqljobs.DriveDelivery{
			ArtifactID:  req.ArtifactID,
			Kind:        string(req.Kind),
			DriveFileID: published.Location.FileID,
			DriveLink:   published.Location.WebViewLink,
			Status:      "completed",
		}); err != nil {
			return fmt.Errorf("finalize Drive delivery %s: project delivery into job result: %w", req.ArtifactID, err)
		}
	}
	// The staged copy exists only for this upload. Remove it now that Drive has
	// the bytes, unless another pending intent shares the same storage key.
	h.releaseStagedCopy(ctx, evt, req, objectPath)
	h.log.Info("finalize artifact Drive delivery completed",
		zap.String("job_id", req.JobID),
		zap.String("artifact_id", req.ArtifactID),
		zap.String("drive_file_id", published.Location.FileID),
		zap.Int64("size_bytes", req.SizeBytes))
	if eventKey != "" {
		h.mu.Lock()
		h.published[eventKey] = struct{}{}
		h.mu.Unlock()
	}
	return nil
}

// legacyObjectPath resolves the pre-split <data>/cas address, or "" when no
// legacy store is wired.
func (h *finalizeDriveDeliveryHandler) legacyObjectPath(storageKey string) string {
	if h == nil || h.legacyObjects == nil {
		return ""
	}
	path, err := h.legacyObjects.LocalPath(storageKey)
	if err != nil {
		return ""
	}
	return path
}

// storageKeyStillPending reports whether another pending delivery intent still
// references the same storage key. The current event is ignored: it is being
// processed, so its own row must not keep its bytes alive forever.
func storageKeyStillPending(pending []outboxevents.Event, currentID int64, storageKey string) bool {
	storageKey = strings.TrimSpace(storageKey)
	if storageKey == "" {
		return false
	}
	for _, other := range pending {
		if other.ID == currentID {
			continue
		}
		var payload struct {
			StorageKey string `json:"storage_key"`
		}
		if err := json.Unmarshal([]byte(other.PayloadJSON), &payload); err == nil && strings.TrimSpace(payload.StorageKey) == storageKey {
			return true
		}
	}
	return false
}

// releaseStagedCopy deletes the ephemeral staged copy after a successful Drive
// delivery. Three guards keep it safe:
//
//   - only files under the managed staging root are deleted (the legacy
//     <data>/cas root also holds the durable entity-image cache);
//   - a file another pending intent still references is kept until that
//     delivery completes (two languages can share one artifact);
//   - a lookup failure keeps the file: the next GC pass owns it.
func (h *finalizeDriveDeliveryHandler) releaseStagedCopy(ctx context.Context, evt outboxevents.Event, req finalization.FinalizeDriveDeliveryRequest, objectPath string) {
	if h == nil || strings.TrimSpace(h.stagingRoot) == "" || !strings.HasPrefix(objectPath, h.stagingRoot) {
		return
	}
	if h.pendingEvents != nil {
		pending, err := h.pendingEvents.ListPending(ctx)
		if err != nil {
			h.log.Warn("finalize Drive delivery: pending-event lookup failed; keeping the staged copy for the scratch GC",
				zap.String("artifact_id", req.ArtifactID), zap.Error(err))
			return
		}
		if storageKeyStillPending(pending, evt.ID, req.StorageKey) {
			return
		}
	}
	if err := os.Remove(objectPath); err != nil && !os.IsNotExist(err) {
		h.log.Warn("finalize Drive delivery: staged-copy cleanup failed; the scratch GC will retry",
			zap.String("artifact_id", req.ArtifactID), zap.String("path", objectPath), zap.Error(err))
		return
	}
	h.log.Info("finalize Drive delivery: staged copy released",
		zap.String("artifact_id", req.ArtifactID), zap.String("path", objectPath))
}

// RegisterFinalizeDriveDeliveryHandler wires the consumer onto the SQLite
// outbox worker pool and returns nothing on success. Registration is
// fail-closed at composition time: a half-wired consumer would dead-letter
// every delivery intent on first emission.
func RegisterFinalizeDriveDeliveryHandler(
	registry *outboxevents.HandlerRegistry,
	preparation finalization.ArtifactPreparationService,
	mutator persistence.AssetMutator,
	objects *cas.Store,
	legacyObjects *cas.Store,
	stagingRoot string,
	deliveries *sqljobs.SQLiteStore,
	pendingEvents *outboxevents.Repository,
	observer *kernobs.RunObserver,
	log *zap.Logger,
) error {
	if registry == nil {
		return fmt.Errorf("register finalize Drive delivery handler: outbox registry is required")
	}
	handler, err := newFinalizeDriveDeliveryHandler(preparation, mutator, objects, legacyObjects, stagingRoot, deliveries, pendingEvents, observer, log)
	if err != nil {
		return err
	}
	if err := registry.Register(handler); err != nil {
		return fmt.Errorf("register finalize Drive delivery handler: %w", err)
	}
	return nil
}

// FinalizeDriveOutboxRegistry selects the registry that DRAINS the outbox
// plane the job finalizer enqueues its delivery intents into. The split jobs
// plane (jobs.db) owns its own handler registry and pool, separate from the
// media outbox registry: registering the consumer on the media registry while
// the intent lands in the jobs outbox dead-letters every intent with
// "no handler registered" (observed on the first L10 verification run,
// 2026-10-26). splitJobsPlane mirrors the finalizer's own enqueue-plane
// selection (root.Jobs present → jobs.db outbox).
func FinalizeDriveOutboxRegistry(eventsRegistry, jobsRegistry *outboxevents.HandlerRegistry, splitJobsPlane bool) *outboxevents.HandlerRegistry {
	if splitJobsPlane && jobsRegistry != nil {
		return jobsRegistry
	}
	return eventsRegistry
}

// FinalizeDriveStagingDir is the DEDICATED ephemeral root for the deferred
// Drive staging copies. It is deliberately NOT <data>/cas: that root holds the
// durable entity-image cache too, and sharing it meant a 200–452 MB video copy
// sat next to (and was indistinguishable from) reusable image bytes.
func FinalizeDriveStagingDir(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	return filepath.Join(cfg.Storage.AbsDataDir(), "finalize-staging")
}

// BuildFinalizeDriveObjectStore opens the dedicated ephemeral staging store.
func BuildFinalizeDriveObjectStore(cfg *config.Config) (*cas.Store, error) {
	if cfg == nil {
		return nil, fmt.Errorf("finalize Drive delivery: config is required")
	}
	return buildFinalizeCASStore(FinalizeDriveStagingDir(cfg))
}

// BuildLegacyFinalizeDriveObjectStore opens the historical <data>/cas root
// READ-ONLY, so an intent enqueued before the split still resolves. Nothing is
// ever deleted from it by this handler (the entity-image cache lives there).
func BuildLegacyFinalizeDriveObjectStore(cfg *config.Config) (*cas.Store, error) {
	if cfg == nil {
		return nil, fmt.Errorf("finalize Drive delivery: config is required")
	}
	return buildFinalizeCASStore(filepath.Join(cfg.Storage.AbsDataDir(), "cas"))
}

func buildFinalizeCASStore(root string) (*cas.Store, error) {
	stager, err := infraartifacts.NewLocalStore(infraartifacts.Config{Workspace: filepath.Join(root, ".staging"), TrustedRoot: root})
	if err != nil {
		return nil, fmt.Errorf("finalize Drive delivery: local store: %w", err)
	}
	store, err := cas.NewStore(cas.Config{Root: root, Stager: stager})
	if err != nil {
		return nil, fmt.Errorf("finalize Drive delivery: cas store: %w", err)
	}
	return store, nil
}

// FinalizeDriveDeliveryObserver builds the delivery-run observer that makes
// the real Drive upload measurable (mirrors wireDurableOverlayPublisher). Nil
// when the observability database is unavailable — publication never depends
// on instrumentation.
func FinalizeDriveDeliveryObserver(observabilityDB *sql.DB) *kernobs.RunObserver {
	if observabilityDB == nil {
		return nil
	}
	return kernobs.NewRunObserverWithCollector(
		obsmetrics.NewSQLiteRecorder(observabilityDB),
		obsmetrics.NewRunReportsCollector(),
	)
}
