package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// TestApplyRetentionPlanReportsPinnedCheckpointTriple pins #136 acceptance:
// when a long reader pins WAL frames the result must expose busy/log/checkpointed
// and must not claim the WAL was truncated.
func TestApplyRetentionPlanReportsPinnedCheckpointTriple(t *testing.T) {
	oldDelay := retentionCheckpointRetryDelay
	retentionCheckpointRetryDelay = time.Millisecond
	t.Cleanup(func() { retentionCheckpointRetryDelay = oldDelay })

	path := filepath.Join(t.TempDir(), "pinned.db.sqlite")
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE events (id INTEGER PRIMARY KEY, created_at TEXT);
		INSERT INTO events (created_at) VALUES ('2020-01-01T00:00:00Z'), ('2026-12-17T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	reader, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	var id int
	if err := reader.QueryRow("SELECT id FROM events LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	// A writer after the reader starts adds WAL frames the reader pins.
	if _, err := db.Exec("INSERT INTO events (created_at) VALUES ('2026-12-18T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	plan := RetentionPlan{Name: "jobs", Path: path, Ops: []RetentionOp{{
		Table: "events", TimeColumn: "created_at", Cutoff: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
	}}}
	res, err := ApplyRetentionPlan(ctx, db, plan, false, false)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	if !res.CheckpointBusy {
		t.Fatalf("CheckpointBusy=false, want true while reader pins frames: %+v", res)
	}
	if res.CheckpointLogFrames == 0 || res.CheckpointedFrames >= res.CheckpointLogFrames {
		t.Fatalf("checkpoint triple log=%d checkpointed=%d, want pinned frames", res.CheckpointLogFrames, res.CheckpointedFrames)
	}
	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}
	res, err = ApplyRetentionPlan(ctx, db, plan, false, false)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if res.CheckpointBusy {
		t.Fatalf("CheckpointBusy=true after reader released: %+v", res)
	}
}
