package search

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// folderSpyBackend records the Query the handler compiled. The handler owns
// the JSON contract, so the only way to prove `filters.folder_id` reached the
// catalog is to observe the Query a backend receives.
type folderSpyBackend struct {
	mu    sync.Mutex
	query Query
}

func (s *folderSpyBackend) Name() string               { return "local" }
func (s *folderSpyBackend) Capabilities() []Capability { return []Capability{CapVideo} }
func (s *folderSpyBackend) Universe() SearchUniverse   { return SearchCatalog }

func (s *folderSpyBackend) Search(_ context.Context, q Query) ([]Candidate, error) {
	s.mu.Lock()
	s.query = q
	s.mu.Unlock()
	return []Candidate{{
		AssetID: "clip-1", Source: "youtube", FolderID: "f-root", FolderPath: "Stock/matrimonio",
	}}, nil
}

func (s *folderSpyBackend) lastQuery() Query {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.query
}

func newFolderSpyHandler(t *testing.T) (*Handler, *folderSpyBackend) {
	t.Helper()
	spy := &folderSpyBackend{}
	registry := NewBackendRegistry()
	if err := registry.Register(spy); err != nil {
		t.Fatalf("register spy backend: %v", err)
	}
	return NewHandler(NewAggregator(registry, nil), nil, zap.NewNop()), spy
}

func postSearch(t *testing.T, handler *Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/media/search", handler.Search)
	req := httptest.NewRequest(http.MethodPost, "/api/media/search", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestSearchBindsRecursiveFolderScope pins ticket 10's folder enumeration: a
// request with an empty query and `filters.folder_id` + `recursive` must reach
// the catalog with both values, not be rejected as an empty search.
func TestSearchBindsRecursiveFolderScope(t *testing.T) {
	handler, spy := newFolderSpyHandler(t)
	rec := postSearch(t, handler, `{"query":"","filters":{"folder_id":"f-root","recursive":true}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	q := spy.lastQuery()
	if q.Filters.FolderID != "f-root" || !q.Filters.FolderRecursive {
		t.Fatalf("folder scope = %q recursive=%v, want f-root/true", q.Filters.FolderID, q.Filters.FolderRecursive)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"folder_path":"Stock/matrimonio"`)) {
		t.Fatalf("response lost the folder path: %s", rec.Body.String())
	}
}

// TestSearchKeepsFolderExactWhenRecursiveIsOmitted keeps the default honest:
// naming a folder without `recursive` enumerates only that folder.
func TestSearchKeepsFolderExactWhenRecursiveIsOmitted(t *testing.T) {
	handler, spy := newFolderSpyHandler(t)
	rec := postSearch(t, handler, `{"query":"","filters":{"folder_id":"f-root"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if q := spy.lastQuery(); q.Filters.FolderRecursive {
		t.Fatal("recursive was enabled without the flag")
	}
}

// TestSearchStillRejectsAnEmptyQueryWithoutScope keeps the guard: an empty
// body with no folder and no source_id must not fan out over the catalog.
func TestSearchStillRejectsAnEmptyQueryWithoutScope(t *testing.T) {
	handler, _ := newFolderSpyHandler(t)
	rec := postSearch(t, handler, `{"query":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s, want 400", rec.Code, rec.Body.String())
	}
}
