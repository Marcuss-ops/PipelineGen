package jobs

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

func driveClaimTestStore(t *testing.T) (*SQLiteStore, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`
		CREATE TABLE jobs (id TEXT PRIMARY KEY, status TEXT NOT NULL, created_at TEXT NOT NULL);
		CREATE TABLE job_payloads (
			job_id TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			created_at TEXT NOT NULL
		);
		CREATE TABLE job_results (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id TEXT NOT NULL,
			result_payload TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`); err != nil {
		t.Fatalf("schema: %v", err)
	}
	return NewSQLiteStore(db, zap.NewNop()), db
}

// r5 was at 85% when r6 started writing into its folder, and r5 had no result
// row yet: a ledger that only reads job_results cannot see the writer that is
// still running, which is the one collision the gate must stop. The payload is
// written at submit, so it is the only record of a job in flight.
func TestClaimedDriveSubfolderSeesTheRunningJob(t *testing.T) {
	store, db := driveClaimTestStore(t)
	ctx := context.Background()
	if _, err := db.Exec(`
		INSERT INTO jobs (id, status, created_at) VALUES ('job_r5', 'RUNNING', '2026-12-04T10:00:00Z');
		INSERT INTO job_payloads (job_id, payload, created_at) VALUES
			('job_r5', '{"output":{"render":{"drive_subfolder_name":"de-gennaro-r5"}}}', '2026-12-04T10:00:00Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	claim, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r5")
	if err != nil {
		t.Fatalf("ClaimedDriveSubfolder: %v", err)
	}
	if !found || claim.JobID != "job_r5" || claim.Status != "RUNNING" {
		t.Fatalf("claim = %+v found=%v, want the running job_r5", claim, found)
	}
}

// When both a live writer and an older delivery hold the name, the live writer
// is the one that has to be reported: waiting for it removes the collision,
// whereas the delivered folder only needs a decision about overwriting.
func TestClaimedDriveSubfolderPrefersTheRunningJob(t *testing.T) {
	store, db := driveClaimTestStore(t)
	ctx := context.Background()
	if _, err := db.Exec(`
		INSERT INTO jobs (id, status, created_at) VALUES
			('job_old', 'SUCCEEDED', '2026-12-01T10:00:00Z'),
			('job_now', 'RUNNING',   '2026-12-04T10:00:00Z');
		INSERT INTO job_results (job_id, result_payload, created_at) VALUES
			('job_old', '{"output":{"render":{"drive_subfolder_name":"de-gennaro-r5"}}}', '2026-12-01T10:00:00Z');
		INSERT INTO job_payloads (job_id, payload, created_at) VALUES
			('job_now', '{"output":{"render":{"drive_subfolder_name":"de-gennaro-r5"}}}', '2026-12-04T10:00:00Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	claim, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r5")
	if err != nil {
		t.Fatalf("ClaimedDriveSubfolder: %v", err)
	}
	if !found || claim.JobID != "job_now" || claim.Status != "RUNNING" {
		t.Fatalf("claim = %+v found=%v, want the in-flight job_now, not the delivered job_old", claim, found)
	}
}

// A finished job whose payload retention already dropped must still be found
// through its result row: the two windows cover each other.
func TestClaimedDriveSubfolderFallsBackToTheDeliveredResult(t *testing.T) {
	store, db := driveClaimTestStore(t)
	ctx := context.Background()
	if _, err := db.Exec(`
		INSERT INTO jobs (id, status, created_at) VALUES ('job_r17b', 'SUCCEEDED', '2026-12-06T19:22:26Z');
		INSERT INTO job_results (job_id, result_payload, created_at) VALUES
			('job_r17b', '{"output":{"render":{"drive_subfolder_name":"albano-romina-20261206"}}}', '2026-12-06T19:22:26Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	claim, found, err := store.ClaimedDriveSubfolder(ctx, "albano-romina-20261206")
	if err != nil {
		t.Fatalf("ClaimedDriveSubfolder: %v", err)
	}
	if !found || claim.JobID != "job_r17b" || claim.Status != "SUCCEEDED" {
		t.Fatalf("claim = %+v found=%v, want the delivered job_r17b", claim, found)
	}
}

// The result payload is the delivery ledger: it records the folder a finished
// run wrote into, so a second payload naming that folder is a collision the
// preflight can prove without reading Drive.
func TestClaimedDriveSubfolderFindsThePreviousJob(t *testing.T) {
	store, db := driveClaimTestStore(t)
	ctx := context.Background()
	if _, err := db.Exec(`
		INSERT INTO jobs (id, status, created_at) VALUES
			('job_r5', 'SUCCEEDED', '2026-12-04T10:00:00Z'),
			('job_r6', 'FAILED', '2026-12-05T10:00:00Z');
		INSERT INTO job_results (job_id, result_payload, created_at) VALUES
			('job_r5', '{"run_id":"run5","payload":{"output":{"render":{"drive_subfolder_name":"de-gennaro-r5"}}}}', '2026-12-04T10:00:00Z'),
			('job_r6', '{"run_id":"run6","payload":{"output":{"render":{"drive_subfolder_name":"de-gennaro-r6_copy"}}}}', '2026-12-05T10:00:00Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	claim, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r5")
	if err != nil {
		t.Fatalf("ClaimedDriveSubfolder: %v", err)
	}
	if !found || claim.JobID != "job_r5" || claim.Status != "SUCCEEDED" || claim.CreatedAt == "" {
		t.Fatalf("claim = %+v found=%v, want job_r5 with its status", claim, found)
	}

	if _, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r18"); err != nil || found {
		t.Fatalf("fresh name: found=%v err=%v, want no claim", found, err)
	}
}

// An underscore is a legal Drive character and a LIKE wildcard: without escaping,
// "de-gennaro-r6_copy" would also claim "de-gennaro-r6Xcopy".
func TestClaimedDriveSubfolderEscapesLikeMetacharacters(t *testing.T) {
	store, db := driveClaimTestStore(t)
	ctx := context.Background()
	if _, err := db.Exec(`
		INSERT INTO jobs (id, status, created_at) VALUES ('job_r6', 'FAILED', '2026-12-05T10:00:00Z');
		INSERT INTO job_results (job_id, result_payload, created_at) VALUES
			('job_r6', '{"payload":{"output":{"render":{"drive_subfolder_name":"de-gennaro-r6_copy"}}}}', '2026-12-05T10:00:00Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r6Xcopy"); err != nil || found {
		t.Fatalf("underscore must not match any character: found=%v err=%v", found, err)
	}
	if _, found, err := store.ClaimedDriveSubfolder(ctx, "de-gennaro-r6_copy"); err != nil || !found {
		t.Fatalf("exact name must match: found=%v err=%v", found, err)
	}
}

func TestClaimedDriveSubfolderEmptyNameIsNotAClaim(t *testing.T) {
	store, _ := driveClaimTestStore(t)
	claim, found, err := store.ClaimedDriveSubfolder(context.Background(), "   ")
	if err != nil || found {
		t.Fatalf("empty name: found=%v err=%v, want no claim", found, err)
	}
	if claim.JobID != "" {
		t.Fatalf("claim = %+v, want zero value", claim)
	}
}
