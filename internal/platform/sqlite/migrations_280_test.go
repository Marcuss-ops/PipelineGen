package sqlite

import (
	"path/filepath"
	"testing"
)

func TestMigrations_280_RenderAttemptCacheTimingColumns(t *testing.T) {
	// Migration 280 is a primary-plane historical migration; migration 314
	// later drops render_attempt_analytics from the primary plane (audit
	// 2026-12-23, ticket 03). Apply the chain up to 280 to verify the columns.
	targetDir, err := filepath.Abs(migrationsDirFrom)
	if err != nil {
		t.Fatal(err)
	}
	preDir := copyMigrationSubset(t, targetDir, 280, nil)
	dbPath := filepath.Join(t.TempDir(), "primary-280.sqlite")
	if err := RunMigrationsOnDB(dbPath, nil, preDir, "primary"); err != nil {
		t.Fatalf("apply primary migrations up to 280: %v", err)
	}
	db := openMigrationTestDB(t, dbPath)
	defer func() { _ = db.Close() }()

	for _, column := range []string{"cache_lookup_us", "cache_probe_us", "cache_store_us", "cache_outcome"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('render_attempt_analytics') WHERE name = ?`, column).Scan(&count); err != nil {
			t.Fatalf("inspect render_attempt_analytics.%s: %v", column, err)
		}
		if count != 1 {
			t.Errorf("migration 280 did not add render_attempt_analytics.%s", column)
		}
	}
}
