package sqlite

// 311_cache_stock_source_schema_repair.sql closes the drift observed on
// 2026-12-08: `table stock_source_cache has no column named content_sha256`.
// The table was created in three eras (file_hash → legacy_file_md5 →
// content_sha256), so the repair must upgrade all of them and no-op on a
// current database. The backfill is Go-side (PRAGMA table_info) because a
// single SQL UPDATE cannot name a column an older era does not have.

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/stocksourcecache"
)

const stockSourceRepairDDL = `-- database: cache
ALTER TABLE stock_source_cache ADD COLUMN content_sha256 TEXT NOT NULL DEFAULT '';
`

func runStockSourceRepair(t *testing.T, dbPath string) {
	t.Helper()
	dir := writeLedgerFixture(t, map[string]string{"311_cache_stock_source_schema_repair.sql": stockSourceRepairDDL})
	if err := RunMigrationsOnDB(dbPath, nil, dir, "cache"); err != nil {
		t.Fatalf("run repair migration: %v", err)
	}
	db := openMigrationTestDB(t, dbPath)
	defer func() { _ = db.Close() }()
	if err := stocksourcecache.RepairStockSourceCacheSchema(t.Context(), db); err != nil {
		t.Fatalf("backfill repair: %v", err)
	}
}

func stockSourceColumns(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(stock_source_cache)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer func() { _ = rows.Close() }()
	cols := map[string]bool{}
	for rows.Next() {
		var (
			cid     int
			name    string
			typ     string
			notNull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		cols[name] = true
	}
	return cols
}

// A database created by 160 (file_hash) must gain content_sha256 and keep the
// existing hash, because the cache key already identified those bytes.
func TestStockSourceRepairUpgrades160FileHashTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cache-160.sqlite")
	db := openMigrationTestDB(t, dbPath)
	if _, err := db.Exec(`CREATE TABLE stock_source_cache (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		cache_key TEXT NOT NULL UNIQUE,
		provider TEXT NOT NULL DEFAULT '',
		external_id TEXT NOT NULL DEFAULT '',
		source_url TEXT NOT NULL,
		local_path TEXT NOT NULL,
		file_size INTEGER NOT NULL DEFAULT 0,
		file_hash TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'active'
	)`); err != nil {
		t.Fatalf("create 160 table: %v", err)
	}
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	legacy := "d41d8cd98f00b204e9800998ecf8427e"
	if _, err := db.Exec(`INSERT INTO stock_source_cache (cache_key, source_url, local_path, file_hash)
		VALUES ('k1', 'https://example/v', '/tmp/v.mp4', ?), ('k-legacy', 'https://example/w', '/tmp/w.mp4', ?)`,
		hash, legacy); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	_ = db.Close()

	runStockSourceRepair(t, dbPath)

	db = openMigrationTestDB(t, dbPath)
	defer func() { _ = db.Close() }()
	if cols := stockSourceColumns(t, db); !cols["content_sha256"] {
		t.Fatalf("content_sha256 missing after repair: %v", cols)
	}
	var got string
	if err := db.QueryRow(`SELECT content_sha256 FROM stock_source_cache WHERE cache_key = 'k1'`).Scan(&got); err != nil {
		t.Fatalf("read backfilled hash: %v", err)
	}
	if got != hash {
		t.Fatalf("backfill = %q, want %q", got, hash)
	}
	// A non-SHA legacy digest must not become a content address.
	if err := db.QueryRow(`SELECT content_sha256 FROM stock_source_cache WHERE cache_key = 'k-legacy'`).Scan(&got); err != nil {
		t.Fatalf("read legacy row: %v", err)
	}
	if got != "" {
		t.Fatalf("legacy md5 must be cleared, got %q", got)
	}
}

// A 269-era table carries legacy_file_md5; the repair must backfill from it.
func TestStockSourceRepairUpgrades269LegacyColumn(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cache-269.sqlite")
	db := openMigrationTestDB(t, dbPath)
	if _, err := db.Exec(`CREATE TABLE stock_source_cache (
		cache_key TEXT PRIMARY KEY,
		legacy_file_md5 TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		t.Fatalf("create 269 table: %v", err)
	}
	hash := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if _, err := db.Exec(`INSERT INTO stock_source_cache (cache_key, legacy_file_md5) VALUES ('k269', ?)`, hash); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	_ = db.Close()

	runStockSourceRepair(t, dbPath)

	db = openMigrationTestDB(t, dbPath)
	defer func() { _ = db.Close() }()
	var got string
	if err := db.QueryRow(`SELECT content_sha256 FROM stock_source_cache WHERE cache_key = 'k269'`).Scan(&got); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if got != hash {
		t.Fatalf("backfill = %q, want %q", got, hash)
	}
}

// A current (282-era) table must not be broken by the repair: the ADD COLUMN
// is soft-skipped and the existing content_sha256 is preserved.
func TestStockSourceRepairNoopsOnCurrentTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cache-current.sqlite")
	db := openMigrationTestDB(t, dbPath)
	if _, err := db.Exec(`CREATE TABLE stock_source_cache (
		cache_key TEXT PRIMARY KEY,
		content_sha256 TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		t.Fatalf("create current table: %v", err)
	}
	hash := "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	if _, err := db.Exec(`INSERT INTO stock_source_cache (cache_key, content_sha256) VALUES ('k2', ?)`, hash); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	_ = db.Close()

	runStockSourceRepair(t, dbPath)

	db = openMigrationTestDB(t, dbPath)
	defer func() { _ = db.Close() }()
	var got string
	if err := db.QueryRow(`SELECT content_sha256 FROM stock_source_cache WHERE cache_key = 'k2'`).Scan(&got); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if got != hash {
		t.Fatalf("current table hash changed: %q", got)
	}
}

// The Go backfill is idempotent: a second pass changes nothing.
func TestStockSourceRepairBackfillIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cache-idem.sqlite")
	db := openMigrationTestDB(t, dbPath)
	if _, err := db.Exec(`CREATE TABLE stock_source_cache (
		cache_key TEXT PRIMARY KEY,
		content_sha256 TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	hash := "1111111111111111111111111111111111111111111111111111111111111111"
	if _, err := db.Exec(`INSERT INTO stock_source_cache (cache_key, content_sha256) VALUES ('k', ?)`, hash); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := stocksourcecache.RepairStockSourceCacheSchema(t.Context(), db); err != nil {
			t.Fatalf("pass %d: %v", i, err)
		}
	}
	var got string
	if err := db.QueryRow(`SELECT content_sha256 FROM stock_source_cache WHERE cache_key = 'k'`).Scan(&got); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got != hash {
		t.Fatalf("hash changed across passes: %q", got)
	}
	_ = db.Close()
}

// The embedded production file must parse and declare the cache scope, so a
// primary migration run never tries to touch a cache-only table.
func TestStockSourceRepairProductionFileScope(t *testing.T) {
	path := filepath.Join("..", "..", "..", "migrations", "sqlite", "311_cache_stock_source_schema_repair.sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read production migration: %v", err)
	}
	if scope := parseMigrationScope(raw); scope != "cache" {
		t.Fatalf("scope = %q, want cache", scope)
	}
	if version, err := parseMigrationVersion("311_cache_stock_source_schema_repair.sql"); err != nil || version != 311 {
		t.Fatalf("version = %d, %v", version, err)
	}
}
