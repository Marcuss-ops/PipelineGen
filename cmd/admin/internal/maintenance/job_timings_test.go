package maintenance

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestRecentScriptJobIDsFiltersProjectAndOrdersNewestFirst(t *testing.T) {
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "jobs.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`CREATE TABLE jobs (
		id TEXT PRIMARY KEY, type TEXT NOT NULL, project TEXT, created_at TEXT NOT NULL)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	rows := []struct{ id, typ, project, created string }{
		{"old", scriptpkg.TypeGenerate, "alpha", "2026-12-01T10:00:00Z"},
		{"new", scriptpkg.TypeGenerate, "alpha", "2026-12-09T10:00:00Z"},
		{"other", scriptpkg.TypeGenerate, "beta", "2026-12-08T10:00:00Z"},
		{"clip", "clip.render", "alpha", "2026-12-09T11:00:00Z"},
	}
	for _, row := range rows {
		if _, err := db.Exec(`INSERT INTO jobs (id,type,project,created_at) VALUES (?,?,?,?)`,
			row.id, row.typ, row.project, row.created); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}

	ids, err := recentScriptJobIDs(context.Background(), db, "alpha", 10)
	if err != nil {
		t.Fatalf("recentScriptJobIDs: %v", err)
	}
	want := []string{"new", "old"}
	if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
		t.Fatalf("ids = %v, want %v", ids, want)
	}

	ids, err = recentScriptJobIDs(context.Background(), db, "", 2)
	if err != nil {
		t.Fatalf("recentScriptJobIDs(all): %v", err)
	}
	if len(ids) != 2 || ids[0] != "new" || ids[1] != "other" {
		t.Fatalf("all ids = %v, want [new other]", ids)
	}
}
