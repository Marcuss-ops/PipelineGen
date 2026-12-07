package semanticcache

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func openCacheDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func mustSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`CREATE TABLE semantic_cache_entries (
		cache_key TEXT PRIMARY KEY,
		kind TEXT NOT NULL CHECK (kind IN ('ner','phrases')),
		payload BLOB NOT NULL,
		schema_version TEXT NOT NULL,
		stored_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("schema: %v", err)
	}
}

func TestNewFailsClosedWithoutTable(t *testing.T) {
	if _, err := New(openCacheDB(t)); !errors.Is(err, ErrSchemaMissing) {
		t.Fatalf("New without table = %v, want ErrSchemaMissing", err)
	}
}

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openCacheDB(t)
	mustSchema(t, db)
	store, err := New(db)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	now := time.Now().UTC()
	if err := store.Save(ctx, "k1", "ner", []byte(`[{"name":"x"}]`), now); err != nil {
		t.Fatalf("Save: %v", err)
	}
	payload, storedAt, ok, err := store.Load(ctx, "k1")
	if err != nil || !ok {
		t.Fatalf("Load = ok %v err %v", ok, err)
	}
	if string(payload) != `[{"name":"x"}]` {
		t.Fatalf("payload = %q", payload)
	}
	if !storedAt.Equal(now) {
		t.Fatalf("storedAt = %v, want %v", storedAt, now)
	}

	// Re-saving converges on one row.
	if err := store.Save(ctx, "k1", "ner", []byte(`[{"name":"y"}]`), now.Add(time.Minute)); err != nil {
		t.Fatalf("Save upsert: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM semantic_cache_entries`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("rows = %d, want 1", count)
	}
}

func TestLoadMissingAndExpired(t *testing.T) {
	ctx := context.Background()
	db := openCacheDB(t)
	mustSchema(t, db)
	store, err := New(db)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, _, ok, err := store.Load(ctx, "missing"); err != nil || ok {
		t.Fatalf("missing Load = ok %v err %v", ok, err)
	}

	old := time.Now().UTC().Add(-48 * time.Hour)
	if err := store.Save(ctx, "old", "phrases", []byte(`[]`), old); err != nil {
		t.Fatalf("Save: %v", err)
	}
	deleted, err := store.DeleteExpired(ctx, time.Now().UTC().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	if _, _, ok, err := store.Load(ctx, "old"); err != nil || ok {
		t.Fatalf("expired Load = ok %v err %v", ok, err)
	}
}
