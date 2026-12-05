package database

import (
	"testing"

	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
)

func TestCriticalColumnsForPlane_PrimaryKeepsGlobalList(t *testing.T) {
	cols := criticalColumnsForPlane("primary")
	if len(cols) != len(storage.CriticalColumns) {
		t.Fatalf("primary critical columns = %d, want %d", len(cols), len(storage.CriticalColumns))
	}
	found := false
	for _, col := range cols {
		if col.Table == "media_assets" && col.Column == "id" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("primary plane must require media_assets.id")
	}
}

func TestCriticalColumnsForPlane_ObservabilityOnlyRequiresOwnedTables(t *testing.T) {
	allowed := observabilityTableAllowlist()
	cols := criticalColumnsForPlane("observability")
	for _, col := range cols {
		if !allowed[col.Table] {
			t.Fatalf("observability plane must not require table it does not own: %s.%s", col.Table, col.Column)
		}
	}
	if len(cols) == 0 {
		t.Fatal("observability plane still needs its own critical columns")
	}

	// The operational columns the observability plane really carries must
	// survive the filter, and the primary-only tables must not.
	needed := map[string]bool{"api_requests.ts": false, "schema_migrations.version": false}
	for _, col := range cols {
		key := col.Table + "." + col.Column
		if _, ok := needed[key]; ok {
			needed[key] = true
		}
		if col.Table == "media_assets" || col.Table == "jobs" {
			t.Fatalf("observability plane must not require %s.%s", col.Table, col.Column)
		}
	}
	for key, ok := range needed {
		if !ok {
			t.Fatalf("observability plane is missing required column %s", key)
		}
	}
}
