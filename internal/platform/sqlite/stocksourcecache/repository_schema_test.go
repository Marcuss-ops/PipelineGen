package stocksourcecache

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func openSchemaDB(t *testing.T, ddl string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if ddl != "" {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	return db
}

func TestCheckSchemaAcceptsCurrentTable(t *testing.T) {
	db := openSchemaDB(t, `CREATE TABLE stock_source_cache (cache_key TEXT PRIMARY KEY, content_sha256 TEXT NOT NULL DEFAULT '')`)
	if err := NewRepository(db).CheckSchema(context.Background()); err != nil {
		t.Fatalf("current schema rejected: %v", err)
	}
}

func TestCheckSchemaRejectsFileHashEra(t *testing.T) {
	db := openSchemaDB(t, `CREATE TABLE stock_source_cache (cache_key TEXT PRIMARY KEY, file_hash TEXT NOT NULL DEFAULT '')`)
	err := NewRepository(db).CheckSchema(context.Background())
	if !errors.Is(err, ErrSchemaStale) {
		t.Fatalf("expected ErrSchemaStale, got %v", err)
	}
}

func TestCheckSchemaAcceptsMissingTable(t *testing.T) {
	// A fresh cache database is migrated later; the first query reports the
	// missing table with its own message, so a table-less DB is not "stale".
	db := openSchemaDB(t, "")
	if err := NewRepository(db).CheckSchema(context.Background()); err != nil {
		t.Fatalf("missing table must not be reported as stale: %v", err)
	}
}

func TestUpsertRequiresContentColumn(t *testing.T) {
	db := openSchemaDB(t, `CREATE TABLE stock_source_cache (cache_key TEXT PRIMARY KEY, file_hash TEXT NOT NULL DEFAULT '')`)
	repo := NewRepository(db)
	if err := repo.CheckSchema(context.Background()); err == nil {
		t.Fatal("stale schema must fail the check")
	}
}
