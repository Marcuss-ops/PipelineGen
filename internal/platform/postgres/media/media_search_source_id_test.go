package media

import (
	"strings"
	"testing"
)

// TestCompileMediaSearchWhere_SourceIDCompiles pins ticket 22: the ANN and
// Hybrid legs must compile the exact-identity filter. Before this test the
// predicate existed only in buildLocalMediaSearchQuery, so a text query with
// filters.source_id returned the whole catalog.
func TestCompileMediaSearchWhere_SourceIDCompiles(t *testing.T) {
	where, args, err := compileMediaSearchWhere("ws-1", false, mediaSearchFilterDims{
		sourceID: "P4KzhCY8QhE",
	}, nil)
	if err != nil {
		t.Fatalf("compileMediaSearchWhere: %v", err)
	}
	for _, want := range []string{
		"a.id = $",
		"a.source_video_id = $",
		"a.drive_file_id = $",
	} {
		if !strings.Contains(where, want) {
			t.Fatalf("WHERE missing %q:\n%s", want, where)
		}
	}
	found := false
	for _, arg := range args {
		if arg == "P4KzhCY8QhE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("source_id not bound in args: %#v", args)
	}
}

// TestCompileMediaSearchWhere_SourceIDDropsWhenEmpty keeps every existing
// caller's SQL unchanged: an absent filter must not add a clause (or a
// placeholder) that would narrow the search.
func TestCompileMediaSearchWhere_SourceIDDropsWhenEmpty(t *testing.T) {
	where, _, err := compileMediaSearchWhere("ws-1", false, mediaSearchFilterDims{}, nil)
	if err != nil {
		t.Fatalf("compileMediaSearchWhere: %v", err)
	}
	if strings.Contains(where, "source_video_id") {
		t.Fatalf("empty source_id leaked a clause:\n%s", where)
	}
}

// TestBuildLocalMediaSearchQuery_SourceIDStillFilters guards the lexical leg
// against a future refactor that removes the source predicate while adding it
// to the ANN leg.
func TestBuildLocalMediaSearchQuery_SourceIDStillFilters(t *testing.T) {
	query, args := buildLocalMediaSearchQuery(LocalMediaSearchRequest{
		Text:     "tupac",
		SourceID: "P4KzhCY8QhE",
		Limit:    25,
	})
	if !strings.Contains(query, "id = $9 OR source_video_id = $9 OR drive_file_id = $9") {
		t.Fatalf("lexical source_id predicate missing:\n%s", query)
	}
	if len(args) < 9 || args[8] != "P4KzhCY8QhE" {
		t.Fatalf("lexical source_id arg = %#v", args)
	}
}
