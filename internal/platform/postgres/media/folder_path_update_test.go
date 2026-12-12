package media

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// captureExecutor records the statement the mutation issues, so the SQL
// contract can be asserted without a live database.
type captureExecutor struct {
	query string
	args  []any
}

func (c *captureExecutor) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	c.query = query
	c.args = args
	return captureResult(1), nil
}

func (c *captureExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row { return nil }

type captureResult int64

func (r captureResult) LastInsertId() (int64, error) { return 0, nil }
func (r captureResult) RowsAffected() (int64, error) { return int64(r), nil }

// TestFolderPathUpdateNeverWipesOnEmpty pins ticket
// rossella-izzo-clips-20261212/03: an empty folder argument must leave the
// stored columns alone. The unconditional SET erased folder_path every time
// index-drive-clip re-indexed a clip.
func TestFolderPathUpdateNeverWipesOnEmpty(t *testing.T) {
	exec := &captureExecutor{}
	if err := UpdateMediaAssetFolderPath(context.Background(), exec, "asset-1", "", "", ""); err != nil {
		t.Fatalf("UpdateMediaAssetFolderPath: %v", err)
	}
	for _, want := range []string{
		"folder_id = COALESCE(NULLIF($1, ''), folder_id)",
		"folder_path = COALESCE(NULLIF($2, ''), folder_path)",
	} {
		if !strings.Contains(exec.query, want) {
			t.Fatalf("query does not preserve %q:\n%s", want, exec.query)
		}
	}
	if len(exec.args) != 4 || exec.args[3] != "asset-1" {
		t.Fatalf("args = %#v, want 4 args ending with the asset id", exec.args)
	}
}

// TestFolderPathClearIsExplicit keeps the escape hatch honest: clearing is a
// separate statement, never a side effect of an empty argument.
func TestFolderPathClearIsExplicit(t *testing.T) {
	exec := &captureExecutor{}
	if err := ClearMediaAssetFolderPath(context.Background(), exec, "asset-1", ""); err != nil {
		t.Fatalf("ClearMediaAssetFolderPath: %v", err)
	}
	if !strings.Contains(exec.query, "folder_id = ''") || !strings.Contains(exec.query, "folder_path = ''") {
		t.Fatalf("clear query does not empty both columns:\n%s", exec.query)
	}
	if len(exec.args) != 2 || exec.args[1] != "asset-1" {
		t.Fatalf("args = %#v, want [updatedAt asset-1]", exec.args)
	}
}

// TestDuplicateGroupQueryRequiresAWindow pins the sweep predicate added for
// ticket rossella-izzo-clips-20261212/02. Without it every clip of a video
// collapses into the single (vid, 0, 0) group.
func TestDuplicateGroupQueryRequiresAWindow(t *testing.T) {
	for _, want := range []string{
		"COALESCE(start_ms, 0) > 0",
		"COALESCE(end_ms, 0) > COALESCE(start_ms, 0)",
	} {
		if !strings.Contains(duplicateYouTubeIDGroupsQuery, want) {
			t.Fatalf("duplicate group query lacks %q:\n%s", want, duplicateYouTubeIDGroupsQuery)
		}
	}
}

// TestDuplicateAssetIDsWithoutWindowReturnsNothing is the fail-safe: an asset
// with no measured window has no clip identity, so it is never handed to the
// soft-deleter.
func TestDuplicateAssetIDsWithoutWindowReturnsNothing(t *testing.T) {
	// A non-nil (zero-value) handle: the window guard must fire before any
	// query, so nothing touches the database.
	reader := &MediaDuplicateGroupReader{db: &sql.DB{}}
	for _, tc := range []struct{ start, end int64 }{{0, 0}, {12000, 12000}, {30000, 12000}} {
		ids, err := reader.DuplicateAssetIDsByYouTubeID(context.Background(), "vid", tc.start, tc.end, "")
		if err != nil {
			t.Fatalf("start=%d end=%d: unexpected error %v", tc.start, tc.end, err)
		}
		if ids != nil {
			t.Fatalf("start=%d end=%d: got %v, want no duplicate candidates", tc.start, tc.end, ids)
		}
	}
}
