// Package storage provides SQLite database connectivity and migration
// infrastructure for PipelineGen. The package exposes a single SQLiteDB
// type that wraps *sql.DB with WAL mode, foreign keys, and a migration
// runner attached.
//
// All primary database operations flow through a single
// <DataDir>/media/media.db.sqlite file. Observability has its own
// explicitly separate database under <DataDir>/observability/.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3" // SQLite3 driver (CGO)
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/storage"
)

func GetAllDBs() []string {
	return []string{filepath.Join(storage.MediaDBDirectory, storage.MediaDBFilename)}
}

// GetDBPath resolves only the canonical primary database relative path.
// Returning an empty path makes unsupported or legacy health probes fail
// closed instead of opening another SQLite file. The canonical relative
// path is owned by storage.StorageTopology; this function only validates
// the caller-supplied path against it.
func GetDBPath(dataDir, dbRelPath string) string {
	canonical := filepath.Join(storage.MediaDBDirectory, storage.MediaDBFilename)
	if filepath.Clean(dbRelPath) != canonical {
		return ""
	}
	return filepath.Join(dataDir, canonical)
}

func OpenSQLiteDB(path string, log *zap.Logger) (*SQLiteDB, error) {
	if log == nil {
		log = zap.NewNop()
	}
	// _txlock=immediate takes the write lock at BEGIN. A deferred transaction that
	// reads and then writes gets SQLITE_BUSY on the upgrade immediately, and the
	// busy_timeout does not cover that path: the entity image catalog upsert was
	// failing intermittently with "database is locked" for exactly this reason.
	dsn := path + "?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: open %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: ping %s: %w", path, err)
	}

	// SQLite serialises writes; a single connection avoids "database is locked"
	// under concurrent workloads (WAL mode allows concurrent readers).
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := applyCanonicalPragmas(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: apply canonical pragmas on %s: %w", path, err)
	}

	return &SQLiteDB{DB: db, path: path, log: log}, nil
}

// The former DBMedia alias was removed in the 2026-11-18 deprecated-API sweep:
// storage.MediaDBFilename is the single canonical database-filename owner.

// SQLiteDB wraps a *sql.DB handle with the database file path and logger.
// It is the single connection point for the unified media database.
type SQLiteDB struct {
	*sql.DB

	path string
	log  *zap.Logger
}

// NewSQLiteDB opens (or creates) a SQLite database at
// <dataDir>/<dbName>. The database is configured with:
//   - WAL journal mode (better concurrency)
//   - foreign_keys = ON
//   - busy_timeout = 5000ms
//
// Returns an error if the data directory cannot be created or the
// database cannot be opened.
func NewSQLiteDB(dataDir, dbName string, log *zap.Logger) (*SQLiteDB, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("storage: create data dir %s: %w", dataDir, err)
	}

	fullPath := filepath.Join(dataDir, dbName)
	// Keep the write lock acquisition eager (see OpenSQLiteDB): read-then-write
	// deferred transactions must not fail with "database is locked".
	dsn := sqliteDSN(fullPath, true)

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: open %s: %w", dbName, err)
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: ping %s: %w", dbName, err)
	}

	// Enable WAL mode explicitly (belt-and-suspenders with DSN param)
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: enable WAL on %s: %w", dbName, err)
	}

	// Enable foreign keys explicitly
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: enable foreign keys on %s: %w", dbName, err)
	}

	// SQLite serialises writes; a single connection avoids "database is locked"
	// under concurrent workloads (WAL mode allows concurrent readers).
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := applyCanonicalPragmas(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("storage: apply canonical pragmas on %s: %w", dbName, err)
	}

	log.Info("SQLite database opened",
		zap.String("path", fullPath),
		zap.String("dbName", dbName),
	)

	return &SQLiteDB{
		DB:   db,
		path: fullPath,
		log:  log,
	}, nil
}

// Path returns the absolute filesystem path to the database file.
func (s *SQLiteDB) Path() string { return s.path }

// DBName returns the database filename component (e.g. "media.db.sqlite").
func (s *SQLiteDB) DBName() string { return filepath.Base(s.path) }

// DatabaseSizeBytes reports the main database file size after checkpoint and
// VACUUM. LEAN-07 needs this in the cleanup report, not inferred from row
// counts. The context is accepted for interface symmetry with other
// maintenance probes; the measurement itself is a local stat.
func (s *SQLiteDB) DatabaseSizeBytes(context.Context) (int64, error) {
	return DBSizeBytes(s.path)
}
