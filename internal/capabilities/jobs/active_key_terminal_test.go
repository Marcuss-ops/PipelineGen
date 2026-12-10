package jobs

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	sqljobs "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

// TestActiveKeyReleasedWhenJobIsTerminal is the regression for the live
// 2026-12-10 failure: a texttracks batch with the same content-addressed key
// could not be enqueued after the first batch SUCCEEDED, leaving the parent at
// 95%. active_key must fence only work that is still alive.
func TestActiveKeyReleasedWhenJobIsTerminal(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "jobs", "jobs.db.sqlite")
	if err := runJobsPlaneMigrations(dbPath); err != nil {
		t.Fatalf("apply migrations/sqlite_jobs: %v", err)
	}
	db, err := sql.Open("sqlite3", dbPath+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		t.Fatalf("open migrated jobs DB: %v", err)
	}
	defer func() { _ = db.Close() }()

	store := sqljobs.NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()
	const key = "asset.text.materialize.batch:SOURCE:0:digest"

	now := time.Now().UTC()
	completed := now
	first := &job.Job{
		ID: "job_terminal", Type: "asset.text.materialize", Status: job.StatusSucceeded,
		ActiveKey: key, CreatedAt: now.Add(-time.Hour), UpdatedAt: now, CompletedAt: &completed,
	}
	if err := store.Create(ctx, first); err != nil {
		t.Fatalf("create terminal job: %v", err)
	}

	// A terminal row keeps its active_key for audit, but it no longer owns the
	// key: the same logical batch must be enqueueable again.
	second := &job.Job{
		ID: "job_replay", Type: "asset.text.materialize", Status: job.StatusQueued,
		ActiveKey: key, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.Create(ctx, second); err != nil {
		t.Fatalf("replay after terminal should be admitted, got: %v", err)
	}

	active, err := store.FindActiveByKey(ctx, key)
	if err != nil {
		t.Fatalf("FindActiveByKey: %v", err)
	}
	if active == nil || active.ID != second.ID {
		t.Fatalf("FindActiveByKey = %+v, want the queued replay %s", active, second.ID)
	}

	// Two live jobs still cannot share the key.
	third := &job.Job{
		ID: "job_concurrent", Type: "asset.text.materialize", Status: job.StatusQueued,
		ActiveKey: key, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.Create(ctx, third); err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed: jobs.active_key") {
		t.Fatalf("concurrent duplicate error = %v, want the active_key UNIQUE violation", err)
	}

	if _, err := db.ExecContext(ctx, `UPDATE jobs SET status = 'SUCCEEDED', completed_at = ? WHERE id = ?`, now.Format(time.RFC3339), second.ID); err != nil {
		t.Fatalf("complete replay: %v", err)
	}
	active, err = store.FindActiveByKey(ctx, key)
	if err != nil {
		t.Fatalf("FindActiveByKey after complete: %v", err)
	}
	if active != nil {
		t.Fatalf("FindActiveByKey after complete = %+v, want nil", active)
	}

	fourth := &job.Job{
		ID: "job_second_replay", Type: "asset.text.materialize", Status: job.StatusQueued,
		ActiveKey: key, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.Create(ctx, fourth); err != nil {
		t.Fatalf("second replay after terminal should be admitted, got: %v", err)
	}
}
