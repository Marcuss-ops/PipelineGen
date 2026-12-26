package jobs

import (
	"context"
	"database/sql"
	"testing"
	"time"

	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

// SL-07: cancellation now records wall time from started_at to the same
// transaction's now, without changing the historical active-time semantics of
// the other terminal transitions.
func TestCancelWritesElapsedDurationMS(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(jobsTestSchema); err != nil {
		t.Fatal(err)
	}
	started := time.Now().UTC().Add(-30 * time.Second)
	_, err = db.Exec(`INSERT INTO jobs
		(id,type,status,project,video_name,active_key,correlation_id,payload_json,result_json,
		 created_at,updated_at,started_at,revision)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		"cancel-elapsed", "script.generate", "RUNNING", "p", "v", "", "c", "{}", "{}",
		timeutil.FormatRFC3339(started), timeutil.FormatRFC3339(started), timeutil.FormatRFC3339(started), 1)
	if err != nil {
		t.Fatal(err)
	}
	store := NewSQLiteStore(db, zap.NewNop())
	if err := store.Cancel(context.Background(), "cancel-elapsed"); err != nil {
		t.Fatal(err)
	}
	var durationMS int64
	if err := db.QueryRow(`SELECT duration_ms FROM jobs WHERE id='cancel-elapsed'`).Scan(&durationMS); err != nil {
		t.Fatal(err)
	}
	if durationMS < 29_000 || durationMS > 31_000 {
		t.Fatalf("duration_ms=%d, want ~30000", durationMS)
	}
	got, err := store.Get(context.Background(), "cancel-elapsed")
	if err != nil || got == nil {
		t.Fatalf("Get: %v %v", got, err)
	}
	elapsed, ok := got.ElapsedMS()
	if !ok || elapsed < 29_000 {
		t.Fatalf("derived ElapsedMS=%d ok=%v, want ~30000", elapsed, ok)
	}
}

// A job cancelled before execution has no wall clock to report; zero remains
// the explicit "started" unknown value rather than a fabricated duration.
func TestCancelKeepsZeroWhenNeverStarted(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(jobsTestSchema); err != nil {
		t.Fatal(err)
	}
	now := timeutil.FormatRFC3339(time.Now().UTC())
	_, err = db.Exec(`INSERT INTO jobs
		(id,type,status,project,video_name,active_key,correlation_id,payload_json,result_json,
		 created_at,updated_at,revision)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		"cancel-unstarted", "script.generate", "QUEUED", "p", "v", "", "c", "{}", "{}", now, now, 1)
	if err != nil {
		t.Fatal(err)
	}
	store := NewSQLiteStore(db, zap.NewNop())
	if err := store.Cancel(context.Background(), "cancel-unstarted"); err != nil {
		t.Fatal(err)
	}
	var durationMS int64
	if err := db.QueryRow(`SELECT duration_ms FROM jobs WHERE id='cancel-unstarted'`).Scan(&durationMS); err != nil {
		t.Fatal(err)
	}
	if durationMS != 0 {
		t.Fatalf("duration_ms=%d, want 0 for a job that never started", durationMS)
	}
}
