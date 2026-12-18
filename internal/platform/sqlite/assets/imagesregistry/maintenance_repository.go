package imagesregistry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/ports"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
)

// MaintenanceRepositorySQLite implements the application-layer
// ports.MaintenanceRepository port for SQLite.
type MaintenanceRepositorySQLite struct {
	db  *sql.DB
	log *zap.Logger
}

// Compile-time assertion that the concrete adapter implements the port.
var _ ports.MaintenanceRepository = (*MaintenanceRepositorySQLite)(nil)

// NewMaintenanceRepository creates a new SQLite maintenance repository.
func NewMaintenanceRepository(db *sql.DB, log *zap.Logger) *MaintenanceRepositorySQLite {
	return &MaintenanceRepositorySQLite{db: db, log: log}
}

// DeleteOldAPIRequests removes api_requests rows older than the configured
// retention window and returns the number of rows deleted.
func (r *MaintenanceRepositorySQLite) DeleteOldAPIRequests(ctx context.Context, retentionDays int) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		"DELETE FROM api_requests WHERE ts < datetime('now', ?)",
		fmt.Sprintf("-%d days", retentionDays))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ApplyRetention runs the shared retention plan against this repository's DB.
// It is deliberately not part of ports.MaintenanceRepository: maintenance
// discovers it through a narrow local interface, so the capability port stays
// free of the storage retention types.
func (r *MaintenanceRepositorySQLite) ApplyRetention(ctx context.Context, plan storage.RetentionPlan, dryRun bool) (*storage.RetentionResult, error) {
	return storage.ApplyRetentionPlan(ctx, r.db, plan, dryRun, !dryRun)
}

// WALCheckpoint executes a SQLite WAL checkpoint in the given mode.
// Incomplete checkpoints are errors even when SQLite returns no SQL error.
func (r *MaintenanceRepositorySQLite) WALCheckpoint(ctx context.Context, mode string) error {
	switch mode {
	case "PASSIVE", "FULL", "RESTART", "TRUNCATE":
	default:
		return fmt.Errorf("invalid WAL checkpoint mode %q", mode)
	}
	var busy, logFrames, checkpointed int
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf("PRAGMA wal_checkpoint(%s)", mode)).Scan(&busy, &logFrames, &checkpointed); err != nil {
		return err
	}
	// PASSIVE may return busy=0 while a reader still pins uncheckpointed frames.
	if busy != 0 || checkpointed < logFrames {
		return &CheckpointIncompleteError{Mode: mode, Busy: busy, LogFrames: logFrames, Checkpointed: checkpointed}
	}
	return nil
}

// CheckpointIncompleteError retains SQLite's checkpoint result for diagnosis.
type CheckpointIncompleteError struct {
	Mode                          string
	Busy, LogFrames, Checkpointed int
}

func (e *CheckpointIncompleteError) Error() string {
	return fmt.Sprintf("WAL checkpoint %s incomplete: busy=%d log=%d checkpointed=%d", e.Mode, e.Busy, e.LogFrames, e.Checkpointed)
}

// ErrIncrementalVacuumUnsupported signals that the database was not created
// with PRAGMA auto_vacuum=INCREMENTAL (2). SQLite treats
// PRAGMA incremental_vacuum as a silent no-op in that mode, so returning nil
// would make callers log a vacuum that never reclaimed a single page. The
// caller must fall back to a full VACUUM when it sees this error.
var ErrIncrementalVacuumUnsupported = errors.New("sqlite: incremental_vacuum requires auto_vacuum=INCREMENTAL (2)")

// IncrementalVacuum runs PRAGMA incremental_vacuum(pages) only when the
// database is actually in auto_vacuum=INCREMENTAL mode.
func (r *MaintenanceRepositorySQLite) IncrementalVacuum(ctx context.Context, pages int) error {
	var autoVacuum int
	if err := r.db.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&autoVacuum); err != nil {
		return fmt.Errorf("read auto_vacuum: %w", err)
	}
	if autoVacuum != 2 {
		return fmt.Errorf("%w (auto_vacuum=%d)", ErrIncrementalVacuumUnsupported, autoVacuum)
	}
	if pages < 0 {
		pages = 0
	}
	_, err := r.db.ExecContext(ctx, fmt.Sprintf("PRAGMA incremental_vacuum(%d)", pages))
	return err
}

// FullVacuum runs a full VACUUM.
func (r *MaintenanceRepositorySQLite) FullVacuum(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, "VACUUM")
	return err
}

// ScanLocalOrphans returns up to batch rows that have a local_path and may
// be missing on disk.
func (r *MaintenanceRepositorySQLite) ScanLocalOrphans(ctx context.Context, batch int) ([]ports.LocalOrphanCandidate, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, COALESCE(local_path, '') AS lp,
		       COALESCE(json_extract(metadata_json, '$.orphan_locale'), 0) AS already,
		       COALESCE(json_extract(metadata_json, '$.orphan_detected_at'), '') AS prev
		FROM media_assets
		WHERE deleted_at IS NULL
		  AND COALESCE(local_path, '') != ''
		LIMIT ?`, batch)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var candidates []ports.LocalOrphanCandidate
	for rows.Next() {
		var c ports.LocalOrphanCandidate
		if err := rows.Scan(&c.ID, &c.LocalPath, &c.AlreadyOrphan, &c.PrevDetectedAt); err != nil {
			r.log.Warn("failed to scan local orphan candidate", zap.Error(err))
			continue
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return candidates, err
	}
	return candidates, nil
}

// ScanDriveOrphans returns up to batch rows that have a drive_link and may
// point to a trashed or missing Drive file.
func (r *MaintenanceRepositorySQLite) ScanDriveOrphans(ctx context.Context, batch int) ([]ports.DriveOrphanCandidate, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, COALESCE(drive_link, '') AS dl,
		       COALESCE(json_extract(metadata_json, '$.orphan_drive'), 0) AS already,
		       COALESCE(json_extract(metadata_json, '$.orphan_detected_at'), '') AS prev
		FROM media_assets
		WHERE deleted_at IS NULL
		  AND COALESCE(drive_link, '') != ''
		LIMIT ?`, batch)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var candidates []ports.DriveOrphanCandidate
	for rows.Next() {
		var c ports.DriveOrphanCandidate
		if err := rows.Scan(&c.ID, &c.DriveLink, &c.AlreadyOrphan, &c.PrevDetectedAt); err != nil {
			r.log.Warn("failed to scan drive orphan candidate", zap.Error(err))
			continue
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return candidates, err
	}
	return candidates, nil
}

// MarkLocalOrphan stamps metadata_json with orphan_locale=1.
func (r *MaintenanceRepositorySQLite) MarkLocalOrphan(ctx context.Context, id string, detectedAt time.Time) error {
	return UpdateMediaAssetOrphanMetadata(ctx, r.db, id, detectedAt, "local")
}

// MarkDriveOrphan stamps metadata_json with orphan_drive=1.
func (r *MaintenanceRepositorySQLite) MarkDriveOrphan(ctx context.Context, id string, detectedAt time.Time) error {
	return UpdateMediaAssetOrphanMetadata(ctx, r.db, id, detectedAt, "drive")
}
