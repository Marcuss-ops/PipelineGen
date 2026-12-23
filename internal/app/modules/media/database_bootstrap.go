package media

// database_bootstrap.go — one serialized media bootstrap.
//
// Ticket 2026-12-11-saucedat-stock/07: four concurrent `admin` processes each
// ran the idempotent clip_folders DDL at startup and one died with
// `deadlock detected (SQLSTATE 40P01)`. The DDL itself is safe; the
// contention is not. Every process now takes the same database-scoped
// advisory lock around it, and a transient serialization failure is retried
// instead of failing the command.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// mediaBootstrapLockKey is the advisory-lock key. hashtext() is stable for the
// same string within a database, which is exactly the scope the DDL needs.
const mediaBootstrapLockKey = "pipelinegen:media:bootstrap"

// bootstrapRetryDelay is a variable so tests can compress the backoff.
var bootstrapRetryDelay = 200 * time.Millisecond

// bootstrapRetryAttempts is the number of DDL attempts before giving up.
const bootstrapRetryAttempts = 5

// ensureMediaClipFoldersSchema runs the folder projection DDL behind the
// bootstrap advisory lock, on a dedicated connection so the lock and the
// statements share one session.
func ensureMediaClipFoldersSchema(ctx context.Context, db *sql.DB, ddl string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire bootstrap connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(hashtext($1))`, mediaBootstrapLockKey); err != nil {
		return fmt.Errorf("take bootstrap advisory lock: %w", err)
	}
	defer func() {
		// Release even when the context is already cancelled: a leaked session
		// lock would block every later bootstrap until the connection dies.
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, mediaBootstrapLockKey)
	}()

	// Ticket 07 / migration 026 dropped the legacy TEXT timestamps from
	// clip_folders. The historical 007 DDL still backfills created_at/updated_at
	// from those columns, so re-running it after the contract migration fails.
	// When the table already carries the typed schema, the ledgered migrations
	// are the owner and this bootstrap is a no-op.
	var tableExists, hasLegacyText bool
	if err := conn.QueryRowContext(ctx, `
		SELECT to_regclass('public.clip_folders') IS NOT NULL,
		       EXISTS (
		           SELECT 1 FROM information_schema.columns
		           WHERE table_schema='public' AND table_name='clip_folders'
		             AND column_name='created_at' AND data_type='text'
		       )`).Scan(&tableExists, &hasLegacyText); err != nil {
		return fmt.Errorf("inspect clip_folders schema: %w", err)
	}
	if tableExists && !hasLegacyText {
		return nil
	}

	return runWithDeadlockRetry(ctx, func() error {
		_, execErr := conn.ExecContext(ctx, ddl)
		return execErr
	})
}

// runWithDeadlockRetry retries ONLY transient serialization failures
// (40P01 deadlock_detected, 40001 serialization_failure). A real schema error
// (permissions, syntax, missing extension) is returned on the first attempt.
func runWithDeadlockRetry(ctx context.Context, exec func() error) error {
	var lastErr error
	for attempt := 0; attempt < bootstrapRetryAttempts; attempt++ {
		if lastErr = exec(); lastErr == nil {
			return nil
		}
		if !isRetryableBootstrapError(lastErr) {
			return lastErr
		}
		if attempt == bootstrapRetryAttempts-1 {
			break
		}
		delay := time.Duration(attempt+1)*bootstrapRetryDelay +
			time.Duration(rand.Int63n(int64(bootstrapRetryDelay))) // jitter
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return fmt.Errorf("after %d attempts: %w", bootstrapRetryAttempts, lastErr)
}

// isRetryableBootstrapError classifies a PostgreSQL SQLSTATE. Anything that is
// not a driver-level SQLSTATE is not retried: a transport error or a schema
// defect must surface immediately.
func isRetryableBootstrapError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "40P01" || pgErr.Code == "40001"
}
