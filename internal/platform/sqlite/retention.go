// Package storage — retention.go (October 2026 disk-retention):
//
// Age-based retention for the SQLite telemetry/history tables.
//
// rotation.go already bounds the legacy observability `api_requests`
// table. The same unbounded-growth problem exists in three more places:
//
//   - jobs DB:          job_registry_metrics, job_registry_events, job_events,
//     job_payloads (terminal jobs only)
//   - observability DB:  run_observability (+ cascaded run_*_observations),
//     run_report_snapshots, replay_bundles, api_requests
//   - media DB:          (telemetry moved to observability/cache; ticket 03)
//
// ApplyRetentionPlan generalises the rotation idea: DELETE the rows
// older than a cutoff, checkpoint the WAL, then VACUUM so the freed
// pages are returned to the filesystem instead of lingering in the
// freelist. Each op carries its own cutoff/format because not every
// table stores timestamps in RFC3339 (`api_requests.ts` uses SQLite's
// `CURRENT_TIMESTAMP` format).
//
// The command that drives this helper is `admin db retention`
// (cmd/admin/internal/database/db_retention.go), mirroring the existing
// `admin db rotate` contract: operators schedule it on a daily cron.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"time"
)

// DefaultRetentionTimeFormat is the canonical timestamp layout used by the
// operational SQLite tables (job_registry_*, run_observability,
// resource_observations). api_requests uses SQLiteTimestampFormat.
const (
	DefaultRetentionTimeFormat = time.RFC3339Nano
	SQLiteTimestampFormat      = "2006-01-02 15:04:05"
)

var retentionIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// RetentionOp describes one table to prune.
type RetentionOp struct {
	// Table is the table name (validated as a SQL identifier).
	Table string `json:"table"`
	// TimeColumn is the timestamp column the cutoff is compared against.
	TimeColumn string `json:"time_column"`
	// Cutoff is the retention boundary: rows strictly older are deleted.
	Cutoff time.Time `json:"-"`
	// TimeFormat is the layout used to render Cutoff as a string. Empty
	// means DefaultRetentionTimeFormat.
	TimeFormat string `json:"-"`
	// TerminalJobOnly is set for job_payloads: an old payload must not be
	// deleted while its job is still queued/running. The predicate is a
	// fixed SQL fragment, not caller/user input.
	TerminalJobOnly bool `json:"-"`
	// Predicate is an additional fixed SQL fragment appended to the age
	// predicate (e.g. outbox_events.status = 'completed'). It is written by
	// the code, never by an operator or a request.
	Predicate string `json:"-"`
	// KeepLatestPerJob preserves the newest row per job_id even when it is
	// older than the cutoff. Used by job_results so a terminal job keeps one
	// result for audit/debug.
	KeepLatestPerJob bool `json:"-"`
}

// RetentionPlan is the full set of ops to apply to one database file.
type RetentionPlan struct {
	// Name is a short label used in the JSON report (jobs, observability, media).
	Name string `json:"name"`
	// Path is the database file the plan applies to.
	Path string `json:"path"`
	// Ops are applied in order.
	Ops []RetentionOp `json:"-"`
}

// TableRetentionResult reports the outcome for a single table.
type TableRetentionResult struct {
	Table       string `json:"table"`
	TimeColumn  string `json:"time_column"`
	Cutoff      string `json:"cutoff"`
	DeletedRows int64  `json:"deleted_rows"`
	// Skipped marks a table absent from this database (or a TerminalJobOnly
	// op whose jobs table is absent). The union plan can then run unchanged
	// against every plane; a missing table is not an error.
	Skipped    bool   `json:"skipped,omitempty"`
	SkipReason string `json:"skip_reason,omitempty"`
}

// RetentionResult reports the outcome for a single database.
type RetentionResult struct {
	Name   string                 `json:"name"`
	Path   string                 `json:"path"`
	DryRun bool                   `json:"dry_run"`
	Tables []TableRetentionResult `json:"tables"`
	// PreSizeBytes/PostSizeBytes measure the MAIN database file only.
	// BytesReclaimed is their delta: it stays meaningful even when the
	// final checkpoint cannot truncate the WAL on a live service.
	PreSizeBytes   int64 `json:"pre_size_bytes"`
	PreWALBytes    int64 `json:"pre_wal_bytes"`
	PostSizeBytes  int64 `json:"post_size_bytes"`
	BytesReclaimed int64 `json:"bytes_reclaimed"`
	// WALBytes is the -wal file size after the run. VACUUM rewrites the
	// whole DB through the WAL, so a non-zero value right after a busy
	// checkpoint is pending pages, not leaked space: SQLite checkpoints
	// them on the next write (or the next retention run).
	WALBytes int64 `json:"wal_bytes"`
	Vacuumed bool  `json:"vacuumed"`
	// CheckpointBusy reports that wal_checkpoint(TRUNCATE) could not
	// complete because the runtime kept a read transaction open.
	CheckpointBusy      bool  `json:"checkpoint_busy"`
	CheckpointLogFrames int   `json:"checkpoint_log_frames"`
	CheckpointedFrames  int   `json:"checkpointed_frames"`
	DurationMs          int64 `json:"duration_ms"`
}

// ApplyRetentionPlan executes plan against db.
//
// dryRun counts the matching rows without deleting anything (and never
// vacuums). vacuum=false skips the final VACUUM, which means the DB file
// keeps its size but the pages land on the freelist and are reused by
// later writes.
//
// The caller must open the DB with foreign keys enabled (OpenWritable
// does): deleting from run_observability relies on ON DELETE CASCADE for
// run_operation_observations/run_stage_observations.
func ApplyRetentionPlan(ctx context.Context, db *sql.DB, plan RetentionPlan, dryRun, vacuum bool) (*RetentionResult, error) {
	if len(plan.Ops) == 0 {
		return nil, fmt.Errorf("retention: plan %q has no ops", plan.Name)
	}
	start := time.Now()
	result := &RetentionResult{Name: plan.Name, Path: plan.Path, DryRun: dryRun}
	result.PreSizeBytes = fileBytes(plan.Path)
	result.PreWALBytes = walSize(plan.Path)
	var deletedTotal int64

	for _, op := range plan.Ops {
		if err := validateRetentionOp(op); err != nil {
			return nil, fmt.Errorf("retention: %s: %w", plan.Name, err)
		}
		cutoff := retentionCutoffLiteral(op)
		table := TableRetentionResult{Table: op.Table, TimeColumn: op.TimeColumn, Cutoff: cutoff}

		exists, err := tableExists(ctx, db, op.Table)
		if err != nil {
			return nil, fmt.Errorf("retention: inspect %s.%s: %w", plan.Name, op.Table, err)
		}
		if !exists {
			table.Skipped = true
			table.SkipReason = "table not present"
			result.Tables = append(result.Tables, table)
			continue
		}
		if op.TerminalJobOnly {
			jobsExists, err := tableExists(ctx, db, "jobs")
			if err != nil {
				return nil, fmt.Errorf("retention: inspect %s.jobs: %w", plan.Name, err)
			}
			if !jobsExists {
				table.Skipped = true
				table.SkipReason = "terminal-job guard requires jobs table"
				result.Tables = append(result.Tables, table)
				continue
			}
		}

		where := retentionWhereClause(op)
		if dryRun {
			n, err := countRetentionRows(ctx, db, op, where, cutoff)
			if err != nil {
				return nil, fmt.Errorf("retention: count %s.%s: %w", plan.Name, op.Table, err)
			}
			table.DeletedRows = n
			result.Tables = append(result.Tables, table)
			continue
		}

		res, err := execRetentionWithRetry(ctx, db,
			fmt.Sprintf(`DELETE FROM "%s" WHERE %s`, op.Table, where),
			cutoff,
		)
		if err != nil {
			return nil, fmt.Errorf("retention: delete %s.%s: %w", plan.Name, op.Table, err)
		}
		deleted, _ := res.RowsAffected()
		table.DeletedRows = deleted
		deletedTotal += deleted
		result.Tables = append(result.Tables, table)
	}

	if !dryRun {
		ck, err := checkpointWALWithRetry(ctx, db)
		if err != nil {
			return nil, fmt.Errorf("retention: checkpoint %s: %w", plan.Name, err)
		}
		result.CheckpointBusy = ck.Busy != 0
		result.CheckpointLogFrames = ck.LogFrames
		result.CheckpointedFrames = ck.Checkpointed
		// VACUUM only pays for itself when the deletes freed pages.
		if vacuum && deletedTotal > 0 {
			if _, err := execRetentionWithRetry(ctx, db, "VACUUM"); err != nil {
				return nil, fmt.Errorf("retention: vacuum %s: %w", plan.Name, err)
			}
			ck, err = checkpointWALWithRetry(ctx, db)
			if err != nil {
				return nil, fmt.Errorf("retention: post-vacuum checkpoint %s: %w", plan.Name, err)
			}
			result.CheckpointBusy = ck.Busy != 0
			result.CheckpointLogFrames = ck.LogFrames
			result.CheckpointedFrames = ck.Checkpointed
			result.Vacuumed = true
		}
	}

	result.PostSizeBytes = fileBytes(plan.Path)
	result.WALBytes = walSize(plan.Path)
	result.BytesReclaimed = result.PreSizeBytes - result.PostSizeBytes
	result.DurationMs = time.Since(start).Milliseconds()
	return result, nil
}

func validateRetentionOp(op RetentionOp) error {
	for _, ident := range []string{op.Table, op.TimeColumn} {
		if !retentionIdentifierPattern.MatchString(ident) {
			return fmt.Errorf("invalid SQL identifier %q", ident)
		}
	}
	if op.Cutoff.IsZero() {
		return fmt.Errorf("cutoff for %s.%s must not be zero", op.Table, op.TimeColumn)
	}
	return nil
}

func retentionCutoffLiteral(op RetentionOp) string {
	format := op.TimeFormat
	if format == "" {
		format = DefaultRetentionTimeFormat
	}
	return op.Cutoff.UTC().Format(format)
}

func countRetentionRows(ctx context.Context, db *sql.DB, op RetentionOp, where, cutoff string) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE %s`, op.Table, where),
		cutoff,
	).Scan(&n)
	return n, err
}

// retentionWhereClause is the single predicate used by both COUNT and
// DELETE, so a dry-run can never report a different row set than the real run.
func retentionWhereClause(op RetentionOp) string {
	// datetime() normalises RFC3339Nano and SQLite CURRENT_TIMESTAMP values;
	// the maintenance path sees both formats across planes.
	where := fmt.Sprintf(`datetime("%s") < datetime(?)`, op.TimeColumn)
	if op.TerminalJobOnly {
		where += ` AND "job_id" IN (SELECT "id" FROM "jobs" WHERE "status" IN ('SUCCEEDED','FAILED','CANCELLED'))`
	}
	if op.Predicate != "" {
		where += ` AND (` + op.Predicate + `)`
	}
	if op.KeepLatestPerJob {
		where += fmt.Sprintf(` AND "id" NOT IN (
			SELECT "id" FROM (
				SELECT "id", ROW_NUMBER() OVER (
					PARTITION BY "job_id" ORDER BY datetime("%s") DESC, "id" DESC
				) AS rn FROM "%s"
			) WHERE rn = 1
		)`, op.TimeColumn, op.Table)
	}
	return where
}

// tableExists lets one union retention plan run against every SQLite plane:
// tables owned by another plane are skipped, not treated as a failure.
func tableExists(ctx context.Context, db *sql.DB, table string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count)
	return count > 0, err
}

// execRetentionWithRetry retries on SQLITE_BUSY: the runtime keeps these
// databases open, so a maintenance DELETE/VACUUM can lose the lock race.
func execRetentionWithRetry(ctx context.Context, db *sql.DB, query string, args ...any) (sql.Result, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		res, err := db.ExecContext(ctx, query, args...)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if !isRetentionBusy(err) {
			return nil, err
		}
		// No backoff after the final attempt: the caller is about to receive
		// the error, and sleeping first only delays it.
		if attempt == 2 {
			break
		}
		if !sleepCtx(ctx, time.Duration(attempt+1)*2*time.Second) {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func isRetentionBusy(err error) bool {
	return IsBusy(err)
}

// checkpointOutcome is SQLite's wal_checkpoint triple: busy flag plus
// log/checkpointed frame counts. A PASSIVE checkpoint can report busy=0 while
// a reader still pins frames, so callers must inspect the frame delta too.
type checkpointOutcome struct {
	Busy         int
	LogFrames    int
	Checkpointed int
}

// checkpointWAL truncates the WAL and returns SQLite's full checkpoint
// triple; a non-zero Busy or Checkpointed < LogFrames means the WAL was not
// fully truncated and must not be reported as completed.
func checkpointWAL(ctx context.Context, db *sql.DB) (checkpointOutcome, error) {
	var out checkpointOutcome
	err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&out.Busy, &out.LogFrames, &out.Checkpointed)
	return out, err
}

// retentionCheckpointRetryDelay is a variable so unit tests can exercise the
// busy path without waiting the production ~60s budget.
var retentionCheckpointRetryDelay = 3 * time.Second

// checkpointWALWithRetry gives the runtime's short-lived readers time to
// release the DB; a busy checkpoint right after VACUUM is common on a
// live service. Budget: ~60s.
func checkpointWALWithRetry(ctx context.Context, db *sql.DB) (checkpointOutcome, error) {
	const maxAttempts = 20
	for attempt := 0; attempt < maxAttempts; attempt++ {
		out, err := checkpointWAL(ctx, db)
		if err != nil {
			return out, err
		}
		if out.Busy == 0 && (out.LogFrames == 0 || out.Checkpointed >= out.LogFrames) {
			return out, nil
		}
		// The final attempt reports the pinned triple instead of sleeping.
		if attempt == maxAttempts-1 {
			return out, nil
		}
		if !sleepCtx(ctx, retentionCheckpointRetryDelay) {
			return out, ctx.Err()
		}
	}
	return checkpointOutcome{}, nil
}

// sqliteFootprint is the on-disk footprint of a SQLite database,
// WAL included. A plain stat on the main file misses rows still sitting
// in the -wal file (exactly the state right after a large DELETE).
func walSize(path string) int64 { return fileBytes(path + "-wal") }

// sleepCtx waits for d or ctx cancellation with a stoppable timer: unlike
// time.After, the timer is released immediately when the wait ends early on
// ctx cancellation.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func fileBytes(path string) int64 {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return info.Size()
	}
	return 0
}

// CheckpointWAL runs a PASSIVE (default) or TRUNCATE WAL checkpoint and
// returns the SQLite busytriple: busy, log frames, checkpointed frames.
// PASSIVE never blocks writers; TRUNCATE is reserved for the nightly
// retention window when all readers are expected to be idle.
func CheckpointWAL(ctx context.Context, db *sql.DB, truncate bool) (busy, logFrames, done int64, err error) {
	stmt := "PRAGMA wal_checkpoint(PASSIVE)"
	if truncate {
		stmt = "PRAGMA wal_checkpoint(TRUNCATE)"
	}
	err = db.QueryRowContext(ctx, stmt).Scan(&busy, &logFrames, &done)
	return busy, logFrames, done, err
}
