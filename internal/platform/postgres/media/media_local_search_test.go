package media

import (
	"strings"
	"testing"
)

// TestBuildLocalMediaSearchQuery_LanguageFilter pins the predicate that makes
// q.Filters.Language a real SQL filter on the PostgreSQL local path (the
// SQLite media mirror was retired). Before TICKET-MEDIA-ASSETS-LANGUAGE-COLUMN
// the value reached the backend struct and was dropped here.
func TestBuildLocalMediaSearchQuery_LanguageFilter(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		Text:     "greek salad",
		Language: "it",
		Limit:    10,
	})

	if !strings.Contains(query, "AND ($8 = '' OR language = $8)") {
		t.Fatalf("language predicate missing from query:\n%s", query)
	}
	if len(args) < 9 {
		t.Fatalf("args = %v, want at least 9 (language + limit)", args)
	}
	if got := args[7]; got != "it" {
		t.Fatalf("language arg = %v, want %q", got, "it")
	}
	if got := args[len(args)-1]; got != 10 {
		t.Fatalf("limit arg = %v, want 10", got)
	}
}

// TestBuildLocalMediaSearchQuery_EmptyLanguageMeansNoFilter pins the documented
// empty-value contract: the clause stays neutral, so a query without a
// language returns rows in every language rather than only rows with ”.
func TestBuildLocalMediaSearchQuery_EmptyLanguageMeansNoFilter(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{Text: "x"})

	if !strings.Contains(query, "AND ($8 = '' OR language = $8)") {
		t.Fatalf("language predicate missing from query:\n%s", query)
	}
	if got := args[7]; got != "" {
		t.Fatalf("language arg = %v, want empty (no filter)", got)
	}
}

// TestBuildLocalMediaSearchQuery_FolderExact pins the non-recursive folder
// filter: one equality on media_assets.folder_id, bound after the lifecycle
// allow-list so the LIMIT placeholder stays last (ticket 10).
func TestBuildLocalMediaSearchQuery_FolderExact(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		FolderID: "drive-folder-123",
		Limit:    25,
	})

	if !strings.Contains(query, "AND folder_id = $") {
		t.Fatalf("exact folder predicate missing:\n%s", query)
	}
	if strings.Contains(query, "clip_folders") {
		t.Fatalf("non-recursive folder filter must not scan clip_folders:\n%s", query)
	}
	if got := args[len(args)-2]; got != "drive-folder-123" {
		t.Fatalf("folder arg = %v, want drive-folder-123", got)
	}
	if got := args[len(args)-1]; got != 25 {
		t.Fatalf("limit arg = %v, want 25 (folder arg must precede it)", got)
	}
}

// TestBuildLocalMediaSearchQuery_FolderRecursive pins the recursive scope: the
// root's own clips OR every asset whose folder_path is a descendant path. The
// tree is encoded as folder_path because clip_folders has no parent column.
func TestBuildLocalMediaSearchQuery_FolderRecursive(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		FolderID:        "drive-folder-123",
		FolderRecursive: true,
		Limit:           10,
	})

	for _, want := range []string{"folder_id = $", "folder_path IN (", "FROM clip_folders", "LIKE"} {
		if !strings.Contains(query, want) {
			t.Fatalf("recursive folder predicate missing %q:\n%s", want, query)
		}
	}
	if got := args[len(args)-2]; got != "drive-folder-123" {
		t.Fatalf("folder arg = %v, want drive-folder-123", got)
	}
	if got := args[len(args)-1]; got != 10 {
		t.Fatalf("limit arg = %v, want 10", got)
	}
}

// TestCompileMediaSearchWhere_FolderRecursive proves the vector leg honours
// the same folder scope, so a hybrid answer cannot mix out-of-folder clips.
func TestCompileMediaSearchWhere_FolderRecursive(t *testing.T) {
	where, args, err := compileMediaSearchWhere("", true, mediaSearchFilterDims{
		folderID: "drive-folder-123", folderRecursive: true,
	}, nil)
	if err != nil {
		t.Fatalf("compileMediaSearchWhere: %v", err)
	}
	for _, want := range []string{"a.folder_id = $", "a.folder_path IN (", "FROM clip_folders"} {
		if !strings.Contains(where, want) {
			t.Fatalf("vector folder predicate missing %q:\n%s", want, where)
		}
	}
	if got := args[len(args)-1]; got != "drive-folder-123" {
		t.Fatalf("folder arg = %v, want drive-folder-123", got)
	}
}

// TestBuildLocalMediaSearchQuery_AllTermsKeepPositionalContract guards the
// dynamic placeholder arithmetic: adding the language parameter must not shift
// the per-term clauses or the LIMIT placeholder.
func TestBuildLocalMediaSearchQuery_AllTermsKeepPositionalContract(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		Text:     "a",
		AllTerms: []string{"b", "c"},
		Language: "en",
		Limit:    5,
	})

	// source_id ($9) and duration_ms ($10) were added ahead of the per-term
	// clauses, so the terms now occupy $11/$12. The invariant under test is
	// that both terms stay contiguous and ahead of the lifecycle pair.
	if !strings.Contains(query, "LIKE $11") || !strings.Contains(query, "LIKE $12") {
		t.Fatalf("per-term placeholders shifted:\n%s", query)
	}
	// The lifecycle allow-list is now bound from the canonical policy: two
	// values occupy $13/$14, so the LIMIT follows at $15.
	if !strings.Contains(query, "lifecycle_state IN ($13, $14)") {
		t.Fatalf("lifecycle placeholders missing:\n%s", query)
	}
	if !strings.Contains(query, "LIMIT $15") {
		t.Fatalf("limit placeholder should be $15:\n%s", query)
	}
	if len(args) != 15 {
		t.Fatalf("args length = %d, want 15: %v", len(args), args)
	}
	if args[12] != "ACTIVE" || args[13] != "PUBLISHED" {
		t.Fatalf("lifecycle args = %v, want the canonical allow-list [ACTIVE PUBLISHED]", args[12:14])
	}
}

// TestBuildLocalMediaSearchQuery_ExcludeIDs pins the cursor skip-set
// predicate in SQL before LIMIT so folder pagination can exceed MaxLimit.
func TestBuildLocalMediaSearchQuery_ExcludeIDs(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		FolderID:        "root",
		FolderRecursive: true,
		ExcludeIDs:      []string{"a1", "a2"},
		Limit:           100,
	})
	if !strings.Contains(query, "AND NOT (id = ANY($") {
		t.Fatalf("exclude predicate missing:\n%s", query)
	}
	found := false
	for _, a := range args {
		if ids, ok := a.([]string); ok && len(ids) == 2 && ids[0] == "a1" && ids[1] == "a2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("exclude IDs arg missing: %v", args)
	}
	if got := args[len(args)-1]; got != 100 {
		t.Fatalf("limit arg = %v, want 100", got)
	}
}
