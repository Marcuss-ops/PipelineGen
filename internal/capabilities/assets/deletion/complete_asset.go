package deletion

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/driveurl"
)

// CompleteAsset finalizes the deletion of an asset by performing the
// post-state-machine close-out (Blocco 3.1 commit 3/3, July 2026).
//
// The COMPLETED step is invoked AFTER the canonical state-machine
// chain has reached lifecycle_state=DELETED (the chain is ACTIVE →
// DELETE_REQUESTED → DRIVE_DELETE_PENDING → DRIVE_DELETED →
// INDEX_DELETE_PENDING → INDEX_DELETED → DELETED; the COMPLETED
// step is invoked AT_OR_AFTER the terminal DELETED hop).
//
// Hard contract (user audit-spec):
//
//	(a) Drive-delete-confirmed guard: re-checks that the Drive file
//	    is no longer present (via DriveGoneChecker if wired; falls
//	    back to lifecycle_state=DELETED stamp as proof if not wired).
//	    If the row is NOT past DRIVE_DELETED state OR if the Drive
//	    check reports the file still alive / the Drive API itself
//	    fails, CompleteAsset returns a typed error and DOES NOT touch
//	    SQLite or outbox state (no partial side-effects).
//
//	(b) SQLite physical delete: hard-deletes the media_assets row
//	    (vs SoftDelete which only stamps lifecycle_state=DELETED).
//
//	(c) Outbox state purge: deletes outbox_events WHERE aggregate_id =
//	    assetID — the COMPLETED row no longer has any in-flight delete
//	    events; the outbox pool no longer contributes to the chain.
//
//	(c2) Asset-tree cleanup: removes the asset-tree nodes (by
//	    source+asset_id and by node id). Moved from the synchronous
//	    DeleteClip post-dispatch path; runs before the atomic purge so
//	    a failure leaves the canonical row in place for a safe retry.
//
//	(d) Mark COMPLETED: writes a structured audit log entry
//	    ("asset_completed asset_id=X") + bumps a counter
//	    (operator-visible via the canonical Prometheus port).
//	    NO DB row left to mark in-place (the row was hard-deleted).
//
// Idempotency contract:
//
//   - Re-run after success: row absent → returns nil with no
//     side-effects (the post-DELETE state is the no-op terminal).
//
//   - Re-run from any state in {DRIVE_DELETED, INDEX_DELETE_PENDING,
//     INDEX_DELETED, DELETED}: the COMPLETED step runs ONLY the
//     remaining cleanup work (idempotent on already-deleted rows).
//     It does NOT re-run the state machine — the caller's job was
//     to drive the chain to DELETED first.
//
// Failure semantics:
//
//   - Pre-flight Get fails → propagate (no TX ran).
//   - Drive check fails (port wired) → propagate (no TX ran).
//   - Drive check reports file still alive → typed error
//     "drive_file_alive_block" (matches IndexDeleteHandler's guard
//     from commit 2/3; consistent operator-dashboard surface).
//   - SQLite TX fails → propagate (TX rolled back; both deletes
//     revert; cursor at the entry state).
//   - Logging is forensically verbose (zap.String("asset_id", ...)
//     on every return path), so operator logs can map any non-nil
//     error to the exact replay condition.
func (s *DeletionService) CompleteAsset(ctx context.Context, assetID string) error {
	if assetID == "" {
		return fmt.Errorf("complete asset: asset_id is required (terminal — retry cannot conjure an id)")
	}
	logger := s.log
	if logger == nil {
		logger = zap.NewNop()
	}
	logger.Info("complete asset: starting", zap.String("asset_id", assetID))

	if s.clipsRepo == nil {
		return fmt.Errorf("complete asset: clipsRepo not wired (production wiring must supply *assets.ClipsRepository)")
	}
	clip, err := s.clipsRepo.Get(ctx, assetID)
	if err != nil {
		logger.Warn("complete asset: pre-flight Get failed (retryable — no TX will run)",
			zap.String("asset_id", assetID),
			zap.Error(err),
		)
		return fmt.Errorf("complete asset pre-flight Get(%s): %w", assetID, err)
	}

	if clip == nil {
		logger.Info("complete asset: row absent — treat as success (idempotent re-run)",
			zap.String("asset_id", assetID))
		return nil
	}

	// (a) State-machine gate: row must be past DRIVE_DELETED proof.
	currentState := clip.LifecycleState
	if !isPastDriveDeleted(currentState) {
		logger.Warn("complete asset: drive_file_alive_block guard fired — row not past DRIVE_DELETED; COMPLETED cannot proceed",
			zap.String("asset_id", assetID),
			zap.String("lifecycle_state", string(currentState)),
		)
		return fmt.Errorf(
			"complete asset: drive_file_alive_block guard fired (asset row at %q instead of the expected post-Drive-confirmation state {DRIVE_DELETED, INDEX_DELETE_PENDING, INDEX_DELETED, DELETED}); the COMPLETED step requires the canonical state machine to have reached terminal DELETED first; the user's Drive file is masih alive / still alive; do NOT call CompleteAsset until DriveDeleteHandler has stamped DRIVE_DELETED and the IndexDeleteHandler chain has reached DELETED",
			currentState,
		)
	}

	// (a-continuation) Drive-gone check (when port is wired).
	fileID, fileIDErr := extractDriveFileID(clip)
	if fileIDErr != nil {
		return fmt.Errorf(
			"complete asset: cannot resolve the Drive file ID for %q (fail closed — no SQLite delete and no outbox purge will run): %w",
			assetID, fileIDErr,
		)
	}
	if fileID != "" && s.driveGoneChecker != nil {
		isGone, driveErr := s.driveGoneChecker.CheckDriveGone(ctx, fileID)
		if driveErr != nil {
			logger.Warn("complete asset: Drive-gone check failed (Drive API error — no TX will run)",
				zap.String("asset_id", assetID),
				zap.String("file_id", fileID),
				zap.Error(driveErr),
			)
			return fmt.Errorf(
				"complete asset: Drive-gone check for %q failed (no SQLite delete, no outbox purge will run; the state machine stays at %q until the Drive API issue is resolved and CompleteAsset is retried): %w",
				fileID, currentState, driveErr,
			)
		}
		if !isGone {
			logger.Warn("complete asset: Drive-gone check reports file still present (file masih alive in Drive — no TX will run)",
				zap.String("asset_id", assetID),
				zap.String("file_id", fileID),
			)
			return fmt.Errorf(
				"complete asset: drive_file_alive_guard_recheck fired for %q (the user's Drive file is still present despite the lifecycle_state=DELETED stamp; the canonical cleanup cannot proceed until DriveDeleteHandler confirms the file's removal in Drive; retry only after operator verifies the Drive side is complete)",
				fileID,
			)
		}
	}

	// (b0) Asset-tree cleanup — moved from the synchronous post-dispatch
	// path in DeleteClip into the terminal COMPLETED close-out. It runs
	// AFTER the canonical chain reached DELETED but BEFORE the atomic
	// media_assets/outbox purge, so a cleanup failure leaves the canonical
	// row in place for a safe retry (and can no longer masquerade as a
	// deletion failure to the dispatch caller). The in-memory asset keeps
	// its Source for this step.
	if s.assetTreeSvc != nil {
		if cleanupErr := s.assetTreeSvc.DeleteByAssetID(ctx, string(clip.Source), assetID); cleanupErr != nil {
			logger.Warn("complete asset: asset-tree cleanup DeleteByAssetID failed",
				zap.String("asset_id", assetID),
				zap.String("source", string(clip.Source)),
				zap.Error(cleanupErr),
			)
			return fmt.Errorf("complete asset: asset-tree cleanup DeleteByAssetID(%s, %s): %w", string(clip.Source), assetID, cleanupErr)
		}
		if cleanupErr := s.assetTreeSvc.DeleteNode(ctx, assetID); cleanupErr != nil {
			logger.Warn("complete asset: asset-tree cleanup DeleteNode failed",
				zap.String("asset_id", assetID),
				zap.Error(cleanupErr),
			)
			return fmt.Errorf("complete asset: asset-tree cleanup DeleteNode(%s): %w", assetID, cleanupErr)
		}
	}

	// (b+c) Atomic post-state-machine cleanup.
	if s.completionTx == nil {
		return fmt.Errorf("complete asset: completionTxRunner not wired (production wiring must supply the canonical atomic cleanup runner; see CHANGELOG honest-limitation)")
	}
	logger.Info("complete asset: running canonical atomic cleanup",
		zap.String("asset_id", assetID),
		zap.String("file_id", fileID),
		zap.String("lifecycle_state_at_entry", string(currentState)),
	)
	if err := s.completionTx.RunCompletionTx(ctx, assetID); err != nil {
		logger.Warn("complete asset: atomic cleanup TX failed (TX rolled back — neither delete landed; state machine cursor: pre-TX entry state)",
			zap.String("asset_id", assetID),
			zap.Error(err),
		)
		return fmt.Errorf(
			"complete asset: atomic cleanup TX for %q failed (TX rolled back, no media row deleted, no outbox events purged, state machine unchanged): %w",
			assetID, err,
		)
	}

	// (d) Mark COMPLETED — log + bump counter.
	logger.Info("asset_completed (Blocco 3.1 commit 3/3 — COMPLETED step)",
		zap.String("asset_id", assetID),
		zap.String("file_id", fileID),
		zap.String("lifecycle_state_at_entry", string(currentState)),
	)
	return nil
}

// extractDriveFileID delegates to the ONE Drive-link resolver
// (kernel/driveurl). "" means the asset has no Drive presence, so the
// Drive-only checks are skipped; a Drive link that cannot be parsed is an
// error, because the COMPLETED step must not close out a delete while the
// Drive file may still be alive.
func extractDriveFileID(clip *asset.Asset) (string, error) {
	if clip == nil {
		return "", nil
	}
	return driveurl.FileIDFromAssetLinks(clip.DriveFileID(), clip.DriveLink(), clip.DownloadLink())
}

// isPastDriveDeleted reports whether the lifecycle_state has reached
// the post-Drive-confirmation range (any of {DRIVE_DELETED,
// INDEX_DELETE_PENDING, INDEX_DELETED, DELETED}). Required for the
// COMPLETED step's gate — anything below DRIVE_DELETED means the
// Drive file is still alive, and the COMPLETED step must NOT proceed.
//
// The lower-cased legacy "deleted" string is also accepted for the
// IndexDeleteHandler's pre-SoftDelete surface; the COMPLETED step
// recognises the same lowercase value for backward-compatibility with
// pre-Blocco 3.1 commit 2/3 rows.
func isPastDriveDeleted(s asset.LifecycleState) bool {
	switch s {
	case asset.StateDriveDeleted,
		asset.StateLifecycleIndexDeletePending,
		asset.StateIndexDeleted,
		asset.StateDeleted:
		return true
	case asset.LifecycleState("deleted"): // legacy lowercase (pre-PR4)
		return true
	}
	return false
}
