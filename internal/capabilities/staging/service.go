// Package staging — service.go (FASE 3 / Push 3.1b, July 2026).
//
// StoreService is the canonical concrete for the staging.Store
// port. It performs the FASE 3 (a) "Stage verified" step:
// write the inbound content to a local path under the staging
// workspace, compute SHA-256 during write (single pass via
// io.MultiWriter), apply the quota/disk pre-flight check, then
// INSERT the artifact_stages row via the artifact.Repository
// port.
//
// godlike/06 SSOT: this is the SINGLE canonical application-layer
// Service for FASE 3 staging. The composition root
// (internal/app/build_bundles_*.go) instantiates exactly one
// instance and exposes it via the application.StagingBundle
// (forward-pointer to Push 3.1c).
//
// godlike/07 fail-closed:
//   - Pre-flight Validate gates bogus inputs (ErrInvalidRequest).
//   - io.Copy error surfaces as ErrSourceRead (typed wrap).
//   - 0-byte write surfaces as ErrSourceEmpty BEFORE the
//     Repository.Insert call (no silent-insert of empty rows).
//   - Repository.Insert failure triggers a deferred os.Remove
//     of the local file (no orphan files on error).
//   - Safe-path check on the computed LocalPath
//     (ErrPathInvalid, defense-in-depth against JobID with
//     traversal characters).
//
// Implementation notes:
//   - Quota/disk enforcement is REAL (2026-12-09): a per-artifact cap
//     (`ErrQuotaExceeded`) and a workspace free-space floor
//     (`ErrDiskSpaceLow`) are checked before the write and re-checked after
//     it. The previous stub was fail-open, so a staging volume could fill up
//     and the failure surfaced later as an unrelated render error. The
//     incoming size is not known in advance (the request carries an
//     io.Reader), so the pre-write gate is the floor and the post-write gate
//     is the cap plus the floor again.
//   - Outbox commit is included: the artifact row and the
//     `artifact.staged.v1` event commit together via
//     Repository.InsertWithOutbox.
package staging

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"

	artifact "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// Compile-time assertion: *StoreService satisfies the Store port.
var _ Store = (*StoreService)(nil)

const (
	// DefaultMaxArtifactBytes is the per-artifact cap. It matches the
	// standalone staging store's default so the two staging paths cannot
	// disagree about what "too large" means.
	DefaultMaxArtifactBytes int64 = 10 * 1024 * 1024 * 1024

	// DefaultMinFreeBytes is the workspace free-space floor. A staging write
	// that would leave the volume below it is refused before it starts.
	DefaultMinFreeBytes int64 = 1 * 1024 * 1024 * 1024
)

// StoreService is the canonical concrete for staging.Store.
type StoreService struct {
	// repo is the artifact.ArtifactStageRepository port (single-writer for the
	// artifact_stages table per Push 3.1a SSOT).
	repo artifact.ArtifactStageRepository

	// workspaceDir is the canonical staging root (e.g.
	// /var/lib/pipelinegen/staging). The composition root reads
	// this from PIPELINEGEN_STAGING_WORKSPACE (env var) or a
	// config value; default is /var/lib/pipelinegen/staging.
	workspaceDir string

	// idGen produces canonical stage IDs. Production uses
	// `art_<unix_nano>_<8hex>`. Tests inject a counter for
	// determinism. The generated ID MUST be non-empty (fail-
	// closed ErrIDGenerator on empty).
	idGen func() string

	// clock returns the current time. Default is time.Now.
	clock func() time.Time

	// maxArtifactBytes caps one staged artifact. A larger write is removed
	// and rejected with artifact.ErrQuotaExceeded.
	maxArtifactBytes int64

	// minFreeBytes is the workspace free-space floor. It is checked before
	// the write and again after it, so a write that consumes the last of the
	// volume is rejected instead of committed.
	minFreeBytes int64

	// freeBytes measures the free space of the workspace filesystem. It is a
	// field so tests can inject a deterministic value; production uses
	// syscall.Statfs (see disk_unix.go).
	freeBytes func(path string) (int64, error)

	// reservations is the per-volume budget ledger. The floor check subtracts
	// the live claims, so two jobs cannot each pass the floor and then saturate
	// the volume together.
	reservations ReservationLedger

	// reserveMu serializes claim+measure so two concurrent reservations cannot
	// both read the same free space and both pass.
	reserveMu sync.Mutex
}

// NewStoreService constructs the canonical FASE 3 staging
// service. Caller MUST supply non-nil repo + non-empty
// workspaceDir (godlike/07 fail-fast at construction).
func NewStoreService(repo artifact.ArtifactStageRepository, workspaceDir string) (*StoreService, error) {
	if repo == nil {
		return nil, fmt.Errorf("staging.NewStoreService: repo is required")
	}
	if strings.TrimSpace(workspaceDir) == "" {
		return nil, fmt.Errorf("staging.NewStoreService: workspaceDir is required")
	}
	return &StoreService{
		repo:             repo,
		workspaceDir:     workspaceDir,
		idGen:            defaultIDGenerator,
		clock:            func() time.Time { return time.Now().UTC() },
		maxArtifactBytes: DefaultMaxArtifactBytes,
		minFreeBytes:     DefaultMinFreeBytes,
		freeBytes:        workspaceFreeBytes,
		reservations:     NewMemoryReservationLedger(),
	}, nil
}

// SetReservationLedger replaces the budget ledger. A nil ledger keeps the
// current one; tests inject a deterministic clock through this seam.
func (s *StoreService) SetReservationLedger(ledger ReservationLedger) {
	if s == nil || ledger == nil {
		return
	}
	s.reservations = ledger
}

// ReserveStaging claims bytes for a job BEFORE they are written. The claim is
// checked against the free space minus the live claims, so concurrent jobs
// cannot both pass the floor and then saturate the volume. An expired claim
// stops counting, which is why a TTL is mandatory.
func (s *StoreService) ReserveStaging(ctx context.Context, req ReservationRequest) (Reservation, error) {
	if s == nil {
		return Reservation{}, fmt.Errorf("%w: staging service is nil", ErrReservationInvalid)
	}
	if s.reservations == nil {
		return Reservation{}, fmt.Errorf("%w: no reservation ledger configured", ErrReservationInvalid)
	}
	s.reserveMu.Lock()
	defer s.reserveMu.Unlock()
	if err := s.ensureBudget(ctx, req.Bytes); err != nil {
		return Reservation{}, err
	}
	return s.reservations.Claim(ctx, req)
}

// ConsumeStaging converts written bytes from a claim into physical usage. The
// claim stays alive (and keeps its expiry) so the job's remaining estimate is
// still protected: only the part already on disk stops being counted twice.
func (s *StoreService) ConsumeStaging(ctx context.Context, jobID string, bytes int64) error {
	if s == nil || s.reservations == nil {
		return nil
	}
	return s.reservations.Consume(ctx, jobID, bytes)
}

// ReleaseStaging drops a job's claim. The finalizer calls it once every
// artifact of the job is published: until then the claim protects the bytes a
// republish may still need.
func (s *StoreService) ReleaseStaging(ctx context.Context, jobID string) error {
	if s == nil || s.reservations == nil {
		return nil
	}
	return s.reservations.Release(ctx, jobID)
}

// AvailableStagingBytes is the budget a new claim can use: free space minus
// the live claims. The floor is not subtracted here; callers that need the
// writable amount subtract it themselves.
func (s *StoreService) AvailableStagingBytes(ctx context.Context) (int64, error) {
	if s == nil {
		return 0, fmt.Errorf("%w: staging service is nil", ErrWorkspacePermission)
	}
	return s.measuredAvailable(ctx)
}

// SetDiskBudget overrides the per-artifact cap and the free-space floor. A
// non-positive value keeps the current default, so a caller can raise only the
// limit it cares about.
func (s *StoreService) SetDiskBudget(maxArtifactBytes, minFreeBytes int64) {
	if s == nil {
		return
	}
	if maxArtifactBytes > 0 {
		s.maxArtifactBytes = maxArtifactBytes
	}
	if minFreeBytes > 0 {
		s.minFreeBytes = minFreeBytes
	}
}

// measuredAvailable is free space on the workspace filesystem minus the live
// reservations. An unmeasurable filesystem is a refusal, not a licence to
// write: the caller asked for a budget check and the service cannot prove it
// holds.
func (s *StoreService) measuredAvailable(ctx context.Context) (int64, error) {
	if s.freeBytes == nil {
		return 0, fmt.Errorf("%w: no free-space probe configured for %q", ErrWorkspacePermission, s.workspaceDir)
	}
	free, err := s.freeBytes(s.workspaceDir)
	if err != nil {
		return 0, fmt.Errorf("%w: measure free space of %q: %v", ErrWorkspacePermission, s.workspaceDir, err)
	}
	var live int64
	if s.reservations != nil {
		now := time.Now()
		live = s.reservations.LiveBytes(ctx, now)
	}
	return free - live, nil
}

// ensureBudget enforces the workspace floor plus the requested extra bytes.
// extra is what the caller is about to consume (a stream of unknown size
// passes 0: the floor alone is the pre-write guarantee).
func (s *StoreService) ensureBudget(ctx context.Context, extra int64) error {
	if extra < 0 {
		extra = 0
	}
	available, err := s.measuredAvailable(ctx)
	if err != nil {
		return err
	}
	if available < s.minFreeBytes+extra {
		return fmt.Errorf("%w: %d bytes available in %q (floor %d, request %d)", artifact.ErrDiskSpaceLow, available, s.workspaceDir, s.minFreeBytes, extra)
	}
	return nil
}

// defaultIDGenerator produces `art_<unix_nano>_<8hex>` IDs.
// The 8hex suffix is from the SHA-256 of a 4-byte nanosecond
// fragment; collisions are astronomically unlikely (Unix nano
// resolution × 32-bit entropy per second).
func defaultIDGenerator() string {
	now := time.Now().UTC().UnixNano()
	h := digest.SHA256Bytes([]byte(fmt.Sprintf("stage-id-%d", now)))
	return fmt.Sprintf("art_%d_%s", now, h[:4])
}

// ── Stage pipeline ──────────────────────────────────────────────────────

// Stage performs the FASE 3 (a) "Stage verified" step. See
// package doc for the 6-step pipeline.
func (s *StoreService) Stage(ctx context.Context, req StageRequest) (*StageReceipt, error) {
	// Step 1: pre-flight Validate.
	if err := req.Validate(); err != nil {
		return nil, err
	}

	// Step 2: idempotent workspace dir creation. The JobID
	// sub-dir is the canonical layout: {workspace}/{job_id}/.
	// SafePath pre-check (defense-in-depth against JobID with
	// traversal characters).
	jobDir := filepath.Join(s.workspaceDir, req.JobID)
	if !isSafeSubpath(s.workspaceDir, jobDir) {
		return nil, fmt.Errorf("%w: jobDir=%q outside workspace=%q", ErrPathInvalid, jobDir, s.workspaceDir)
	}
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		return nil, fmt.Errorf("%w: mkdir %q: %v", ErrWorkspacePermission, jobDir, err)
	}

	// Step 3: generate the canonical stage ID.
	stageID := s.idGen()
	if stageID == "" {
		return nil, fmt.Errorf("%w", ErrIDGenerator)
	}

	// Step 4: write + hash via io.MultiWriter. Open the dst file
	// FIRST (fail-fast on permission errors BEFORE we touch the
	// hasher), then split the source bytes into (file, hasher).
	localPath := filepath.Join(jobDir, stageID)
	if !isSafeSubpath(s.workspaceDir, localPath) {
		return nil, fmt.Errorf("%w: localPath=%q outside workspace=%q", ErrPathInvalid, localPath, s.workspaceDir)
	}
	// Step 3b: budget BEFORE the write. A reader that declares its size is
	// claimed explicitly (so concurrent jobs cannot both pass the floor); an
	// unknown stream gets the floor check only, because the pre-write estimate
	// is exactly zero. Nothing is written more than the claim covers: the
	// per-artifact cap still rejects a surprise oversize after the write.
	declared, sizeKnown := declaredSize(req.Content)
	if sizeKnown {
		if _, err := s.ReserveStaging(ctx, ReservationRequest{
			JobID: req.JobID, Owner: reservationOwner, Bytes: declared, TTL: DefaultReservationTTL,
		}); err != nil {
			return nil, err
		}
	} else if err := s.ensureBudget(ctx, 0); err != nil {
		return nil, err
	}
	dst, err := os.OpenFile(localPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("%w: open %q: %v", ErrWorkspacePermission, localPath, err)
	}
	// Deferred close: always close; the error path also Removes
	// the partial file.
	dstClosed := false
	defer func() {
		if !dstClosed {
			_ = dst.Close()
		}
	}()

	hasher := digest.NewSHA256()
	mw := io.MultiWriter(dst, hasher)
	written, err := io.Copy(mw, req.Content)
	if err != nil {
		// Source read error: typed wrap (ErrSourceRead) so the
		// operator can grep by failure class. The partial file
		// is removed below.
		_ = dst.Close()
		dstClosed = true
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("%w: io.Copy returned %v (wrote %d bytes before failure)", ErrSourceRead, err, written)
	}
	// Force any buffered data to disk before the hash is
	// trusted. fsync-then-close is the canonical durability
	// pattern (FASE 3 (a) "verify after write").
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		dstClosed = true
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("%w: fsync %q: %v", ErrWorkspacePermission, localPath, err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("%w: close %q: %v", ErrWorkspacePermission, localPath, err)
	}
	dstClosed = true

	// Step 4b: 0-byte write check. The canonical "empty artifact"
	// gate (godlike/07 fail-closed: never silently accept an
	// empty file as a successful stage).
	if written == 0 {
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("%w: 0-byte file at %q", ErrSourceEmpty, localPath)
	}

	hashHex := hex.EncodeToString(hasher.Sum(nil))

	// Step 5: quota/disk enforcement. The per-artifact cap is checked on the
	// measured size; the free-space floor is checked again because the write
	// just consumed part of the volume. Both remove the file before returning,
	// so a rejected stage never leaves an orphan.
	if written > s.maxArtifactBytes {
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("%w: staged %d bytes for job %q, cap is %d", artifact.ErrQuotaExceeded, written, req.JobID, s.maxArtifactBytes)
	}
	if err := s.ensureBudget(ctx, 0); err != nil {
		_ = os.Remove(localPath)
		return nil, err
	}
	// The claim has become physical bytes: stop counting it as a future
	// estimate. The claim itself (and its expiry) stays until the job's
	// artifacts are finalized, so a republish still finds its budget.
	if err := s.ConsumeStaging(ctx, req.JobID, written); err != nil {
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("staging: consume reservation for job %q: %w", req.JobID, err)
	}

	// Step 6: TX-aware commit via Repository.InsertWithOutbox.
	// godlike/07 atomicity: the artifact_stages row + the
	// outbox follow-up event commit together or NEITHER commits.
	// Push 3.1c closes the forward-pointer documented at the top
	// of this file: Stage.Stage now emits `artifact.staged.v1`
	// atomically with the row INSERT so a downstream Drive-
	// upload handler can drain the event and proceed.
	now := s.clock()
	stage := &artifact.ArtifactStage{
		ID:           stageID,
		JobID:        req.JobID,
		LocalPath:    localPath,
		Hash:         hashHex,
		Size:         written,
		Mime:         req.Mime,
		Requirement:  req.Requirement,
		Destination:  req.Destination,
		State:        artifact.ArtifactStageStateStaged,
		AttemptCount: 0,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	payload, payloadErr := s.buildStageEventPayload(stage)
	if payloadErr != nil {
		// godlike/07 fail-closed: payload-encoding failure is a
		// programming error (TypedPayload has only stdlib types)
		// — not a recoverable runtime fault. Remove the file
		// (no orphan) + surface the typed error.
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("staging.Stage: build typed payload (id=%s): %w", stageID, payloadErr)
	}
	eventKey, err := s.repo.InsertWithOutbox(ctx, stage, EventTypeArtifactStaged, payload)
	if err != nil {
		_ = os.Remove(localPath)
		return nil, fmt.Errorf("staging.Stage: repo.InsertWithOutbox (id=%s): %w", stageID, err)
	}

	return &StageReceipt{
		ID:        stageID,
		Hash:      hashHex,
		Size:      written,
		LocalPath: localPath,
		EventKey:  eventKey,
		CreatedAt: now,
	}, nil
}

// ── Outbox event payload ────────────────────────────────────────────────

// EventTypeArtifactStaged is the canonical event_type emitted
// by Store.Stage after a successful stage. The canonical name
// convention is `<aggregate>.<action>.<version>`; the
// follow-up consumer is the Drive-upload handler (Push 3.1e
// forward-pointer) which drains `artifact.staged.v1` events.
const EventTypeArtifactStaged = event.ArtifactStagedV1

// TypedStageEventPayload is the canonical event payload emitted
// by Store.Stage. Fields are intentionally narrow: the
// downstream Drive-upload consumer needs only the four pieces
// of identity to resolve the destination + perform a content
// re-read (or trust-stage-by-hash). A future schema evolution
// adds fields backward-compatibly (forward-pointer).
type TypedStageEventPayload struct {
	StageID     string `json:"stage_id"`
	JobID       string `json:"job_id"`
	LocalPath   string `json:"local_path"`
	Hash        string `json:"hash"`
	Size        int64  `json:"size"`
	Mime        string `json:"mime"`
	Requirement string `json:"requirement"`
	Destination string `json:"destination"`
	EmittedAt   string `json:"emitted_at"` // RFC3339Nano — UTC, canonical
}

// buildStageEventPayload constructs the canonical artifact.staged.v1
// payload from a freshly-staged `*artifact.ArtifactStage`. The
// EmittedAt is the same UTC instant the artifact row's
// UpdatedAt was set to (single-clock ordering invariant: the
// outbox event + artifact row share CreatedAt/UpdatedAt).
func (s *StoreService) buildStageEventPayload(stage *artifact.ArtifactStage) ([]byte, error) {
	payload := TypedStageEventPayload{
		StageID:     stage.ID,
		JobID:       stage.JobID,
		LocalPath:   stage.LocalPath,
		Hash:        stage.Hash,
		Size:        stage.Size,
		Mime:        stage.Mime,
		Requirement: string(stage.Requirement),
		Destination: stage.Destination,
		EmittedAt:   stage.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	return json.Marshal(payload)
}

// ── Safe-path helper (defense-in-depth) ───────────────────────────────

// isSafeSubpath returns true when child is a subpath of parent
// AFTER both are cleaned. The check rejects:
//   - child == parent (must be a strict subpath, not equal)
//   - child outside parent (must start with parent + "/")
//   - child containing ".." segments that escape parent
//
// godlike/07 fail-closed: the canonical gate that catches a
// JobID with traversal characters BEFORE the file system is
// touched. The canonical StageID generator SHOULD never produce
// such inputs, but the runtime check is the fail-closed sentinel
// (the JobID is a free-form operator-supplied string).
func isSafeSubpath(parent, child string) bool {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	if child == parent {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if strings.HasPrefix(rel, "..") || strings.HasPrefix(rel, string(filepath.Separator)+"..") {
		return false
	}
	return true
}

// (Compile-time anchor for the Store port is at the top of
// this file: `var _ Store = (*StoreService)(nil)`. Additional
// guards against the stdlib interfaces (io.Writer, io.Reader)
// are intentionally omitted — the compiler already enforces
// them, and a redundant no-op guard only confuses future
// maintainers.)
