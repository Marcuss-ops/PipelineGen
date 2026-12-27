package performance

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	capperformance "github.com/Marcuss-ops/PipelineGen/internal/capabilities/performance"
)

func TestResourceStoreDropsOnlySamplesBeforeDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "perf.sqlite")
	dsn := "file:" + path + "?_busy_timeout=0&_journal_mode=WAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(resourceDDL); err != nil {
		t.Fatal(err)
	}
	blocker, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Close() }()
	tx, err := blocker.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO resource_observations (observation_id, run_id, job_id, observed_at) VALUES ('blocker','r','j','now')`); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	store, err := NewResourceStore(db)
	if err != nil {
		t.Fatal(err)
	}
	beforeRetries, beforeDropped := ResourceSamplingCounters()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	err = store.RecordResourceObservation(ctx, capperformance.ResourceObservation{
		ObservationID: "obs-busy", RunID: "r", JobID: "j", ObservedAt: "now",
	})
	var busy *BusyRetryError
	if !errors.As(err, &busy) {
		t.Fatalf("expected typed busy refusal, got %v", err)
	}
	retries, dropped := ResourceSamplingCounters()
	if retries <= beforeRetries || dropped != beforeDropped+1 {
		t.Fatalf("counters retries=%d/%d dropped=%d/%d", beforeRetries, retries, beforeDropped, dropped)
	}

	_ = tx.Rollback()
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := store.RecordResourceObservation(ctx2, capperformance.ResourceObservation{
		ObservationID: "obs-ok", RunID: "r", JobID: "j", ObservedAt: "now",
	}); err != nil {
		t.Fatalf("writer release must let later samples through: %v", err)
	}
}
