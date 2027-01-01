package jobs

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func setupRecentFailedSubmitsDB(t *testing.T) *SQLiteStore {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "failed.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, stmt := range []string{
		`CREATE TABLE jobs (
			id TEXT PRIMARY KEY, type TEXT NOT NULL, payload_json TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL, project TEXT NOT NULL DEFAULT '', correlation_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL, error TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE job_payloads (
			job_id TEXT PRIMARY KEY, codec_id TEXT NOT NULL DEFAULT 'json',
			payload TEXT NOT NULL, payload_hash TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	return &SQLiteStore{db: db}
}

func seedFailedSubmit(t *testing.T, store *SQLiteStore, id, project, status string, created time.Time, payload string) {
	t.Helper()
	ts := created.UTC().Format(time.RFC3339)
	if _, err := store.db.Exec(
		`INSERT INTO jobs (id, type, status, project, correlation_id, created_at) VALUES (?, 'script.generate', ?, ?, ?, ?)`,
		id, status, project, "corr-"+id, ts); err != nil {
		t.Fatalf("seed job: %v", err)
	}
	if _, err := store.db.Exec(
		`INSERT INTO job_payloads (job_id, payload, created_at) VALUES (?, ?, ?)`,
		id, payload, ts); err != nil {
		t.Fatalf("seed payload: %v", err)
	}
}

// TestRecentFailedSubmitsGroupsByCanonicalPayloadSHA pins TP-06: the retry
// budget counts terminal failed/cancelled attempts for the same project and
// the SAME canonical payload bytes, ignoring other projects, other payloads,
// successes and attempts older than the window.
func TestRecentFailedSubmitsGroupsByCanonicalPayloadSHA(t *testing.T) {
	store := setupRecentFailedSubmitsDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	sameA := `{"version":3,"items":[{"project":"whack100","id":"item-1","target_words":141}]}`
	sameAReformatted := `{ "items": [ { "target_words": 1.41e2, "id": "item-1", "project": "whack100" } ], "version": 3 }`
	otherPayload := `{"version":3,"items":[{"project":"whack100","id":"item-1","target_words":142}]}`

	seedFailedSubmit(t, store, "job-f1", "whack100", "FAILED", now.Add(-2*time.Hour), sameA)
	seedFailedSubmit(t, store, "job-f2", "whack100", "CANCELLED", now.Add(-1*time.Hour), sameAReformatted)
	seedFailedSubmit(t, store, "job-ok", "whack100", "SUCCEEDED", now.Add(-90*time.Minute), sameA)
	seedFailedSubmit(t, store, "job-other-project", "garlasco", "FAILED", now.Add(-30*time.Minute), sameA)
	seedFailedSubmit(t, store, "job-other-payload", "whack100", "FAILED", now.Add(-30*time.Minute), otherPayload)
	seedFailedSubmit(t, store, "job-old", "whack100", "FAILED", now.Add(-48*time.Hour), sameA)

	rows, err := store.RecentFailedSubmits(ctx, "whack100", now.Add(-24*time.Hour), 16)
	if err != nil {
		t.Fatalf("RecentFailedSubmits: %v", err)
	}
	wantSHA := scriptpkg.CanonicalPayloadSHA256(map[string]any{
		"version": 3.0,
		"items":   []any{map[string]any{"project": "whack100", "id": "item-1", "target_words": 141.0}},
	})
	countSame := 0
	for _, row := range rows {
		if row.PayloadSHA256 == wantSHA {
			countSame++
		}
	}
	if countSame != 2 {
		t.Fatalf("same-payload failed attempts = %d, want 2 (got %+v, want sha %s)", countSame, rows, wantSHA)
	}
	for _, row := range rows {
		if row.JobID == "job-ok" || row.JobID == "job-other-project" || row.JobID == "job-old" {
			t.Fatalf("row %s must not be in the retry budget: %+v", row.JobID, rows)
		}
	}
}

// TestRecentFailedSubmitsFailsClosedWithoutStore pins the guard's fail-closed
// boundary: an unconfigured store is an error the handler turns into a
// refusal, never an empty list that silently approves a third submit.
func TestRecentFailedSubmitsFailsClosedWithoutStore(t *testing.T) {
	var store *SQLiteStore
	if _, err := store.RecentFailedSubmits(context.Background(), "p", time.Now(), 5); err == nil {
		t.Fatal("nil store must return an error, not an empty success")
	}
}

func TestRecentSubmitsMarksRenderInfrastructureFailures(t *testing.T) {
	store := setupRecentFailedSubmitsDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for _, tc := range []struct {
		id, message string
		want        bool
	}{
		{"endpoint", "run attempt 1/3 code=RENDER_ENDPOINT_UNAVAILABLE message=ipc dial /run/chronon.sock: connection refused", true},
		{"stall", "code=RENDER_PREPARED_STALL message=ipc render prepared stall: remained prepared", true},
		{"ownership", `LOCALIZED_RENDER_ENQUEUE_FAILED: workspace: already owned by another worker`, true},
		{"stale_variant", `publish staged file: destination /var/tmp/pipelinegen/localization/variants/v2/x.mp4 already holds different bytes`, true},
		{"content", "SCRIPT_SCENE_TEXT_INVALID: missing narration", false},
	} {
		seedFailedSubmit(t, store, tc.id, "whack100", "FAILED", now, `{"version":3,"items":[{"project":"whack100"}]}`)
		if _, err := store.db.ExecContext(ctx, `UPDATE jobs SET error=? WHERE id=?`, tc.message, tc.id); err != nil {
			t.Fatalf("update error: %v", err)
		}
	}
	rows, err := store.RecentSubmits(ctx, "whack100", now.Add(-time.Hour), 16)
	if err != nil {
		t.Fatalf("RecentSubmits: %v", err)
	}
	want := map[string]bool{"endpoint": true, "stall": true, "ownership": true, "stale_variant": true, "content": false}
	for _, row := range rows {
		if row.InfrastructureFailure != want[row.JobID] {
			t.Errorf("job %s infrastructure=%t, want %t", row.JobID, row.InfrastructureFailure, want[row.JobID])
		}
	}
}
