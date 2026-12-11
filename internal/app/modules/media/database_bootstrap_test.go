package media

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/pgtest"
	pgmigration "github.com/Marcuss-ops/PipelineGen/migrations/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func withFastBootstrapRetry(t *testing.T) {
	t.Helper()
	previous := bootstrapRetryDelay
	bootstrapRetryDelay = time.Millisecond
	t.Cleanup(func() { bootstrapRetryDelay = previous })
}

func TestRunWithDeadlockRetryRetriesDeadlockAndSerialization(t *testing.T) {
	withFastBootstrapRetry(t)
	for _, code := range []string{"40P01", "40001"} {
		t.Run(code, func(t *testing.T) {
			attempts := 0
			err := runWithDeadlockRetry(context.Background(), func() error {
				attempts++
				if attempts < 3 {
					// Wrapped like a driver error so errors.As must see through it.
					return fmt.Errorf("ensure schema: %w", &pgconn.PgError{Code: code, Message: "transient"})
				}
				return nil
			})
			if err != nil {
				t.Fatalf("runWithDeadlockRetry = %v, want nil", err)
			}
			if attempts != 3 {
				t.Fatalf("attempts = %d, want 3", attempts)
			}
		})
	}
}

func TestRunWithDeadlockRetryDoesNotRetrySchemaErrors(t *testing.T) {
	withFastBootstrapRetry(t)
	attempts := 0
	err := runWithDeadlockRetry(context.Background(), func() error {
		attempts++
		return &pgconn.PgError{Code: "42P07", Message: "relation already exists with incompatible definition"}
	})
	if err == nil {
		t.Fatal("a schema error must surface")
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (non-transient errors are not retried)", attempts)
	}
}

func TestRunWithDeadlockRetryGivesUpAfterTheBudget(t *testing.T) {
	withFastBootstrapRetry(t)
	attempts := 0
	err := runWithDeadlockRetry(context.Background(), func() error {
		attempts++
		return &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
	})
	if err == nil || !strings.Contains(err.Error(), "after 5 attempts") {
		t.Fatalf("err = %v, want the exhausted-retry error", err)
	}
	if attempts != bootstrapRetryAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, bootstrapRetryAttempts)
	}
}

func TestRunWithDeadlockRetryStopsWhenTheContextIsCancelled(t *testing.T) {
	withFastBootstrapRetry(t)
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	err := runWithDeadlockRetry(ctx, func() error {
		attempts++
		cancel()
		return &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// This is the original failure mode: several admin processes concurrently
// enter the same idempotent bootstrap DDL. The test is opt-in because it needs
// a real PostgreSQL database; pgtest enforces a *_test database name before
// truncating any surfaces. Run with `make test-postgres` for the live case.
func TestConcurrentMediaBootstrapSerializesAcrossConnections(t *testing.T) {
	db := pgtest.NewTruncatedDB(t)
	const workers = 4
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- ensureMediaClipFoldersSchema(ctx, db, pgmigration.MediaClipFoldersDDL)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent bootstrap failed: %v", err)
		}
	}
}
