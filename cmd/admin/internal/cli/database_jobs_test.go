package cli

import (
	"database/sql"
	"path/filepath"
	"testing"

	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"

	_ "github.com/mattn/go-sqlite3"
)

// TestJobsDBForReportPrefersTheJobsPlane pins the bug behind ticket 07: the
// performance source resolves the job type from the `jobs` table, so a caller
// that hands it the primary (media) database fails with `no job for id` even
// when the job exists. The resolver must return the jobs plane whenever the
// split opened one.
func TestJobsDBForReportPrefersTheJobsPlane(t *testing.T) {
	dir := t.TempDir()
	primary := openTestDB(t, filepath.Join(dir, "media.db.sqlite"))
	jobs := openTestDB(t, filepath.Join(dir, "jobs.db.sqlite"))
	if _, err := jobs.Exec(`CREATE TABLE jobs (id TEXT PRIMARY KEY, type TEXT NOT NULL)`); err != nil {
		t.Fatalf("create jobs table: %v", err)
	}
	if _, err := jobs.Exec(`INSERT INTO jobs (id, type) VALUES ('job_1', 'script.generate')`); err != nil {
		t.Fatalf("insert job: %v", err)
	}

	set := &storage.DatabaseSet{Primary: &storage.SQLiteDB{DB: primary}, Jobs: &storage.SQLiteDB{DB: jobs}}
	got := JobsDBForReport(set)
	if got != jobs {
		t.Fatalf("JobsDBForReport returned the primary handle, want the jobs handle")
	}
	var jobType string
	if err := got.QueryRow(`SELECT type FROM jobs WHERE id='job_1'`).Scan(&jobType); err != nil {
		t.Fatalf("query through the resolved handle: %v", err)
	}
	if jobType != "script.generate" {
		t.Fatalf("type = %q, want script.generate", jobType)
	}
}

// TestJobsDBForReportFallsBackToPrimary covers the single-database topology:
// with the split disabled there is no jobs plane and the primary owns `jobs`.
func TestJobsDBForReportFallsBackToPrimary(t *testing.T) {
	dir := t.TempDir()
	primary := openTestDB(t, filepath.Join(dir, "media.db.sqlite"))
	set := &storage.DatabaseSet{Primary: &storage.SQLiteDB{DB: primary}}
	if got := JobsDBForReport(set); got != primary {
		t.Fatalf("JobsDBForReport = %p, want the primary handle %p", got, primary)
	}
	if got := JobsDBForReport(nil); got != nil {
		t.Fatalf("JobsDBForReport(nil) = %v, want nil", got)
	}
}

func openTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
