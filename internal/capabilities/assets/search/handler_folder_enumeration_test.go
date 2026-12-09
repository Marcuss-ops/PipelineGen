package search

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// catalogEnumerationBackend records the Query the aggregator fans out, so the
// test can prove the folder filters survive the JSON binder and reach the
// catalog leg instead of being silently dropped.
type catalogEnumerationBackend struct {
	query Query
	items []Candidate
}

func (b *catalogEnumerationBackend) Name() string { return "local" }
func (b *catalogEnumerationBackend) Capabilities() []Capability {
	return []Capability{CapVideo}
}
func (b *catalogEnumerationBackend) Universe() SearchUniverse { return SearchCatalog }
func (b *catalogEnumerationBackend) Search(_ context.Context, q Query) ([]Candidate, error) {
	b.query = q
	return b.items, nil
}

func newFolderEnumerationHandler(t *testing.T, backend *catalogEnumerationBackend) *Handler {
	t.Helper()
	registry := NewBackendRegistry()
	if err := registry.Register(backend); err != nil {
		t.Fatal(err)
	}
	registry.Freeze()
	return NewHandler(NewAggregator(registry, nil), nil, zap.NewNop())
}

// TestMediaSearchFolderEnumerationNeedsNoTextQuery pins the enumeration
// contract: filters.folder_id IS the question, so an empty query is accepted
// and the recursive flag reaches the catalog backend (ticket 10).
func TestMediaSearchFolderEnumerationNeedsNoTextQuery(t *testing.T) {
	backend := &catalogEnumerationBackend{items: []Candidate{{
		AssetID: "asset-1", Source: "drive", Title: "Cerimonia", FolderID: "folder-1",
		FolderPath: "Stock/Matrimonio/Cerimonia", Score: 1,
	}}}
	handler := newFolderEnumerationHandler(t, backend)

	rec := runMediaSearchHandler(t, handler, `{
		"query":"",
		"filters":{"folder_id":"folder-1","recursive":true},
		"limit":50
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if backend.query.Filters.FolderID != "folder-1" {
		t.Fatalf("FolderID = %q, want folder-1", backend.query.Filters.FolderID)
	}
	if !backend.query.Filters.FolderRecursive {
		t.Fatal("FolderRecursive = false, want true")
	}
	var envelope struct {
		Items []Candidate `json:"items"`
		Total *int        `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if len(envelope.Items) != 1 || envelope.Items[0].FolderPath != "Stock/Matrimonio/Cerimonia" {
		t.Fatalf("items = %+v, want one item carrying its folder path", envelope.Items)
	}
	if envelope.Total == nil || *envelope.Total != 1 {
		t.Fatalf("total = %v, want the numeric page count 1", envelope.Total)
	}
}

// TestMediaSearchEmptyQueryWithoutFolderStillRefused keeps the enumeration
// exception narrow: an accidental empty search must not scan the catalog.
func TestMediaSearchEmptyQueryWithoutFolderStillRefused(t *testing.T) {
	handler := newFolderEnumerationHandler(t, &catalogEnumerationBackend{})

	rec := runMediaSearchHandler(t, handler, `{"query":"   ","filters":{}}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "query is required") {
		t.Fatalf("body = %s, want the query requirement", rec.Body.String())
	}
}

// TestMediaSearchEmptyResultIsArrayNotNull pins the response shape: an empty
// answer is `[]`, so a consumer parses the contract once.
func TestMediaSearchEmptyResultIsArrayNotNull(t *testing.T) {
	handler := newFolderEnumerationHandler(t, &catalogEnumerationBackend{})

	rec := runMediaSearchHandler(t, handler, `{"query":"","filters":{"folder_id":"empty-folder"}}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("body = %s, want items as []", rec.Body.String())
	}
}
