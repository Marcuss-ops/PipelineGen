package imagesregistry

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

// Regression for the silent no-op measured on 2026-12-16: with the default
// auto_vacuum=0, PRAGMA incremental_vacuum returns nil without reclaiming any
// page, so the cleanup path logged "Incremental vacuum completed" and never
// reached the FullVacuum fallback.
func TestIncrementalVacuumRejectsNonIncrementalAutoVacuum(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo := NewMaintenanceRepository(db, zap.NewNop())
	err = repo.IncrementalVacuum(context.Background(), 10)
	if !errors.Is(err, ErrIncrementalVacuumUnsupported) {
		t.Fatalf("IncrementalVacuum with auto_vacuum=0: got %v, want ErrIncrementalVacuumUnsupported", err)
	}
}

func TestIncrementalVacuumRunsOnIncrementalAutoVacuumDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incremental.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec("PRAGMA auto_vacuum=2"); err != nil {
		t.Fatalf("set auto_vacuum=2: %v", err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY, body TEXT)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t (body) SELECT hex(randomblob(500)) FROM (WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x<200) SELECT x FROM c)"); err != nil {
		t.Fatalf("insert rows: %v", err)
	}
	if _, err := db.Exec("DELETE FROM t WHERE id % 2 = 0"); err != nil {
		t.Fatalf("delete rows: %v", err)
	}

	repo := NewMaintenanceRepository(db, zap.NewNop())
	if err := repo.IncrementalVacuum(context.Background(), 500); err != nil {
		t.Fatalf("IncrementalVacuum with auto_vacuum=2: %v", err)
	}
	var mode int
	if err := db.QueryRow("PRAGMA auto_vacuum").Scan(&mode); err != nil {
		t.Fatalf("read auto_vacuum: %v", err)
	}
	if mode != 2 {
		t.Fatalf("auto_vacuum=%d, want 2", mode)
	}
}

// A PASSIVE checkpoint returns busy=0 even when a reader pins older frames.
func TestWALCheckpointReportsPinnedFramesAndRecovers(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "checkpoint.db")+"?_journal_mode=WAL&_busy_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY); INSERT INTO t VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var id int
	if err := tx.QueryRow("SELECT id FROM t").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO t VALUES (2)"); err != nil {
		t.Fatal(err)
	}
	repo := NewMaintenanceRepository(db, zap.NewNop())
	for _, mode := range []string{"PASSIVE", "TRUNCATE"} {
		err := repo.WALCheckpoint(ctx, mode)
		var incomplete *CheckpointIncompleteError
		if !errors.As(err, &incomplete) {
			t.Fatalf("%s: expected incomplete checkpoint, got %v", mode, err)
		}
		if incomplete.Checkpointed >= incomplete.LogFrames {
			t.Fatalf("expected pinned frames: %+v", incomplete)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := repo.WALCheckpoint(ctx, "TRUNCATE"); err != nil {
		t.Fatal(err)
	}
	if err := repo.WALCheckpoint(ctx, "INVALID"); err == nil {
		t.Fatal("expected invalid mode rejection")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM t").Scan(&count); err != nil || count != 2 {
		t.Fatalf("rows lost: count=%d error=%v", count, err)
	}
}
