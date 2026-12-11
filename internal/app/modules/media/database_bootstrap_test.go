package media

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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
