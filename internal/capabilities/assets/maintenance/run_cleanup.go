package maintenance

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
)

// RunCleanup performs a full system cleanup.
//
// Phase order is significant:
//  1. Orphan files (local) — quick, deletes files on disk that no DB row references.
//  2. Deep consistency check — scans DB rows for orphans (only when deep=true).
//  3. Stale temp files — files older than 7 days in the temp directory.
//  4. DB optimisation — if not dryRun and at least one DB is configured: retention
//     delete, WAL checkpoint, then incremental-or-full VACUUM.
//
// We split each phase into its own file (run_cleanup.go, deep_cleanup.go,
// db_maintenance.go, temp_cleanup.go) so this function stays a thin
// orchestrator that reads top-to-bottom like a runbook.
func (s *Service) RunCleanup(ctx context.Context, deep bool, dryRun bool) (map[string]any, error) {
	s.log.Info("Starting system-wide cleanup", zap.Bool("deep", deep), zap.Bool("dry_run", dryRun))

	results := make(map[string]any)

	if s.deletionSvc == nil {
		s.log.Error("Deletion service not available for cleanup")
		return nil, fmt.Errorf("deletion service not initialized")
	}

	// 1. Orphan file cleanup
	assetsDir := s.cfg.Storage.AssetsPath()
	deleted, err := s.deletionSvc.CleanupOrphanFiles(ctx, assetsDir, dryRun)
	if err != nil {
		s.log.Error("Orphan file cleanup failed", zap.Error(err))
		results["orphan_cleanup_error"] = err.Error()
	} else {
		results["orphan_files_deleted"] = deleted
	}

	// 2. Asset Tree / Index consistency check
	if deep {
		s.log.Info("Deep consistency check started")
		deepResults, deepErr := s.runDeepCleanup(ctx, dryRun)
		if deepErr != nil {
			s.log.Error("deep_cleanup failed", zap.Error(deepErr))
			results["deep_cleanup_error"] = deepErr.Error()
		} else {
			for k, v := range deepResults {
				results["deep_cleanup_"+k] = v
			}
			results["deep_cleanup"] = "ok"
		}
	}

	// 3. Stale temp files cleanup (files older than 7 days)
	tempDir := s.cfg.Storage.TempPath()
	if _, err := os.Stat(tempDir); err == nil {
		deleted, err := s.cleanupStaleTempFiles(ctx, tempDir, 7*24*time.Hour, dryRun)
		if err != nil {
			s.log.Warn("temp file cleanup warning", zap.Error(err))
			results["temp_cleanup_error"] = err.Error()
		} else {
			results["temp_files_deleted"] = deleted
			s.log.Info("temp files cleanup completed", zap.Int("files_deleted", deleted))
		}
	} else {
		s.log.Debug("temp dir does not exist, skipping", zap.String("temp_dir", tempDir))
	}

	// 4. Shared retention plan: dead letters, completed outbox, progress
	// events, job results/steps, run observability, media telemetry and the
	// semantic cache. It runs on dry-run too, because counting is the point
	// of a dry-run.
	if len(s.repos) > 0 {
		s.runRetention(ctx, dryRun, results)
	}

	// 5. WAL checkpoint / VACUUM (and the historical api_requests path).
	if len(s.repos) > 0 && !dryRun {
		s.log.Info("Running database optimization and cleanup tasks")
		for i, repo := range s.repos {
			if repo == nil {
				continue
			}
			s.runDBOptimize(ctx, i, repo, results)
		}
	}

	return results, nil
}

// retentionApplier is the narrow capability-side view of the SQLite adapter.
// Keeping it local avoids putting storage retention types in the asset port.
type retentionApplier interface {
	ApplyRetention(ctx context.Context, plan storage.RetentionPlan, dryRun bool) (*storage.RetentionResult, error)
}

// runRetention applies the shared plan to every repository/plane. A missing
// table is reported as skipped by the plan, never as a failed cleanup.
func (s *Service) runRetention(ctx context.Context, dryRun bool, results map[string]any) {
	plan := storage.RetentionPlan{
		Name: "system.cleanup",
		Ops:  storage.DefaultRetentionOps(time.Now().UTC()),
	}
	for i, repo := range s.repos {
		applier, ok := repo.(retentionApplier)
		if !ok {
			continue
		}
		res, err := applier.ApplyRetention(ctx, plan, dryRun)
		if err != nil {
			s.log.Warn("retention plan failed", zap.Int("db_index", i), zap.Error(err))
			results[fmt.Sprintf("retention_db_%d_error", i)] = err.Error()
			continue
		}
		results[fmt.Sprintf("retention_db_%d", i)] = res
		if res != nil && res.CheckpointBusy {
			s.log.Warn("retention WAL checkpoint incomplete",
				zap.Int("db_index", i),
				zap.String("db", plan.Name),
				zap.Int("log_frames", res.CheckpointLogFrames),
				zap.Int("checkpointed_frames", res.CheckpointedFrames),
				zap.Int64("wal_bytes", res.WALBytes))
		} else if res != nil && !res.DryRun {
			s.log.Info("retention WAL checkpoint completed",
				zap.Int("db_index", i),
				zap.Int("log_frames", res.CheckpointLogFrames),
				zap.Int("checkpointed_frames", res.CheckpointedFrames),
				zap.Int64("wal_bytes", res.WALBytes),
				zap.Bool("vacuumed", res.Vacuumed))
		}
	}
}

// runDBOptimize runs retention + WAL checkpoint + VACUUM for a single repository.
// Pulled out of RunCleanup to keep that function a phase-by-phase runbook.
const maxCleanupDBBytes = int64(2 * 1024 * 1024 * 1024)

func dbSizeOverLimit(sizeBytes int64) bool { return sizeBytes > maxCleanupDBBytes }

// recordDBSizeAfter adds the post-checkpoint/VACUUM file size to the cleanup
// report. The concrete SQLite repository owns the measurement; a repository
// that cannot report its size is left unmeasured rather than guessed.
func (s *Service) recordDBSizeAfter(ctx context.Context, i int, repo assets.MaintenanceRepository, results map[string]any) {
	sizer, ok := repo.(interface {
		DatabaseSizeBytes(context.Context) (int64, error)
	})
	if !ok {
		return
	}
	size, err := sizer.DatabaseSizeBytes(ctx)
	key := fmt.Sprintf("db_bytes_after_db_%d", i)
	if err != nil {
		results[key+"_error"] = err.Error()
		return
	}
	results[key] = size
	results[fmt.Sprintf("db_bytes_over_2gb_db_%d", i)] = dbSizeOverLimit(size)
	if i == 0 {
		results["db_bytes_after"] = size
	}
}

func (s *Service) runDBOptimize(ctx context.Context, i int, repo assets.MaintenanceRepository, results map[string]any) {
	defer s.recordDBSizeAfter(ctx, i, repo, results)
	s.log.Info("Optimizing database", zap.Int("db_index", i))
	// Ticket 09 (risoluzione-20261216): ApplyRetentionPlan already VACUUMs a
	// database when it deleted rows. Running a second full VACUUM here doubled
	// the maintenance window and hit the job context deadline on the three
	// non-jobs databases. Skip it unless retention left new pages on the freelist.
	alreadyVacuumed := false
	if res, ok := results[fmt.Sprintf("retention_db_%d", i)].(*storage.RetentionResult); ok && res != nil && res.Vacuumed {
		alreadyVacuumed = true
	}

	// Run logs retention deletion (only succeeds on the DB containing api_requests).
	rowsAffected, err := repo.DeleteOldAPIRequests(ctx, s.cfg.Jobs.RetentionDays)
	if err == nil {
		s.log.Info("API request logs retention cleanup completed", zap.Int("db_index", i), zap.Int64("rows_deleted", rowsAffected))
		if i == 0 {
			results["api_requests_deleted"] = rowsAffected
		} else {
			results[fmt.Sprintf("api_requests_deleted_db_%d", i)] = rowsAffected
		}
	}

	// Execute WAL checkpoint with PASSIVE option (per Fase 1 recommendation):
	// doesn't require an exclusive lock and produces a gradual WAL shrink
	// without an I/O spike — safer for production load. Operators wanting
	// a forced truncate can override via WAL_CHECKPOINT_MODE env var
	// (allowed values: PASSIVE, FULL, RESTART, TRUNCATE).
	checkpointMode := validateCheckpointMode(os.Getenv("WAL_CHECKPOINT_MODE"))
	s.log.Info("Executing WAL checkpoint", zap.Int("db_index", i), zap.String("mode", checkpointMode))
	if err := repo.WALCheckpoint(ctx, checkpointMode); err != nil {
		s.log.Warn("WAL checkpoint failed", zap.Int("db_index", i), zap.Error(err))
	} else {
		s.log.Info("WAL checkpoint completed", zap.Int("db_index", i), zap.String("mode", checkpointMode))
	}

	if alreadyVacuumed && rowsAffected == 0 {
		s.log.Info("Skipping second VACUUM: retention plan already vacuumed this database", zap.Int("db_index", i))
		return
	}

	// Reclaim unused space (VACUUM)
	s.log.Info("Executing database VACUUM", zap.Int("db_index", i))
	if err := repo.IncrementalVacuum(ctx, 500); err != nil {
		s.log.Debug("Incremental vacuum skipped/failed, falling back to full VACUUM", zap.Int("db_index", i), zap.Error(err))
		if err := repo.FullVacuum(ctx); err != nil {
			s.log.Warn("Full VACUUM failed", zap.Int("db_index", i), zap.Error(err))
		} else {
			s.log.Info("Full VACUUM completed", zap.Int("db_index", i))
		}
	} else {
		s.log.Info("Incremental vacuum completed", zap.Int("db_index", i))
	}
}
