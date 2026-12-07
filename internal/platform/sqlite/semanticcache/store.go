// Package semanticcache persists the pure scene_analysis cache (NER entities
// and phrase selections) in the cache plane. It is a rebuildable cache: every
// error is a miss, never a failed run.
package semanticcache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrSchemaMissing is returned by New when migration 310 has not been applied.
// The caller keeps the in-process cache and logs the degraded state; it must
// not fail the run.
var ErrSchemaMissing = errors.New("semantic cache sqlite adapter: missing table semantic_cache_entries")

// Store is the SQLite implementation of vidrush.SemanticCacheStore. It is safe
// for concurrent use because it holds only *sql.DB.
type Store struct{ db *sql.DB }

// New verifies the table exists, so a missing migration is reported at startup
// instead of silently degrading every lookup.
func New(db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, errors.New("semantic cache sqlite adapter: nil database")
	}
	var name string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'semantic_cache_entries'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSchemaMissing
	}
	if err != nil {
		return nil, fmt.Errorf("semantic cache sqlite adapter: verify schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Load returns the payload and its observation time. ok=false means "no usable
// row" (missing, unparsable timestamp); an infrastructure error is returned so
// the caller can count it, but the caller still treats it as a miss.
func (s *Store) Load(ctx context.Context, key string) ([]byte, time.Time, bool, error) {
	if s == nil || s.db == nil {
		return nil, time.Time{}, false, errors.New("semantic cache sqlite adapter: not wired")
	}
	var payload []byte
	var storedAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT payload, stored_at FROM semantic_cache_entries WHERE cache_key = ?`, key).
		Scan(&payload, &storedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, time.Time{}, false, nil
	}
	if err != nil {
		return nil, time.Time{}, false, fmt.Errorf("semantic cache load: %w", err)
	}
	parsed, err := time.Parse(time.RFC3339Nano, storedAt)
	if err != nil {
		return nil, time.Time{}, false, fmt.Errorf("semantic cache load: invalid stored_at %q: %w", storedAt, err)
	}
	return payload, parsed, true, nil
}

// Save upserts one entry. Re-saving the same key converges on one row.
func (s *Store) Save(ctx context.Context, key, kind string, payload []byte, storedAt time.Time) error {
	if s == nil || s.db == nil {
		return errors.New("semantic cache sqlite adapter: not wired")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO semantic_cache_entries (cache_key, kind, payload, schema_version, stored_at)
		 VALUES (?,?,?,?,?)
		 ON CONFLICT(cache_key) DO UPDATE SET
			kind = excluded.kind,
			payload = excluded.payload,
			schema_version = excluded.schema_version,
			stored_at = excluded.stored_at`,
		key, kind, payload, schemaVersion, storedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("semantic cache save: %w", err)
	}
	return nil
}

// DeleteExpired removes rows observed before the cutoff. Retention owns the
// cutoff; this method does not choose a policy.
func (s *Store) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("semantic cache sqlite adapter: not wired")
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM semantic_cache_entries WHERE stored_at < ?`,
		before.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("semantic cache delete expired: %w", err)
	}
	return res.RowsAffected()
}

// schemaVersion is stored alongside each row so an operator can see which
// extraction contract produced it. The cache key already pins the version;
// this column makes the mismatch visible without hashing the key.
const schemaVersion = "semantic-cache/v1"
