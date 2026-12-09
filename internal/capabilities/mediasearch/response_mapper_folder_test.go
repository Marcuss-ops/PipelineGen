package mediasearch

import (
	"testing"

	search "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
)

// TestSearchQueryFromRequestCarriesFolderScope pins the internal v1 surface:
// it must compile the same folder predicate as the admin route instead of
// silently dropping the keys the JSON decoder accepts (ticket 10).
func TestSearchQueryFromRequestCarriesFolderScope(t *testing.T) {
	req := searchRequest{
		Query: "matrimonio",
		Filters: searchRequestFilter{
			FolderID:  " f-root ",
			Recursive: true,
		},
	}
	q := searchQueryFromRequest(req, search.ParseMode("hybrid"), 20, search.Actor{})
	if q.Filters.FolderID != "f-root" || !q.Filters.FolderRecursive {
		t.Fatalf("folder scope = %q recursive=%v, want f-root/true", q.Filters.FolderID, q.Filters.FolderRecursive)
	}
}

// TestResultToResponseKeepsFolderFacts pins the flat contract: a caller
// grouping an answer back into a tree needs folder_id/folder_path on the item.
func TestResultToResponseKeepsFolderFacts(t *testing.T) {
	res := &search.Result{Items: []search.Candidate{{
		AssetID: "a-1", Title: "Cerimonia", FolderID: "f-1", FolderPath: "Stock/Cerimonia",
	}}}
	resp := resultToResponse(res, "matrimonio", search.ParseMode("hybrid"), search.ParseUniverse("catalog"), "")
	if len(resp.Items) != 1 {
		t.Fatalf("items = %d", len(resp.Items))
	}
	if resp.Items[0].FolderID != "f-1" || resp.Items[0].FolderPath != "Stock/Cerimonia" {
		t.Fatalf("folder facts = %#v", resp.Items[0])
	}
}
