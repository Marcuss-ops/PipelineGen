package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// TestStockInspectFolderCountsReadiness pins the operator answer ticket 10
// asks for: the subtree total, the three readiness buckets and the named
// reasons, computed from the same catalog rows the render consumes.
func TestStockInspectFolderCountsReadiness(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/media/search" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		var body struct {
			Query   string `json:"query"`
			Filters struct {
				FolderID  string `json:"folder_id"`
				Recursive bool   `json:"recursive"`
			} `json:"filters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.Query != "" || body.Filters.FolderID != "f-root" || !body.Filters.Recursive {
			http.Error(w, "unexpected folder scope", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"asset_id":"ready-1","title":"Cerimonia","folder_id":"f-root","folder_path":"Stock/matrimonio","assembly_ready":true},
			{"asset_id":"notready-1","title":"Festa","folder_id":"f-sub","folder_path":"Stock/matrimonio/Festa","assembly_ready":false,"assembly_ready_reason":"off_gop_grid"},
			{"asset_id":"unmeasured-1","title":"Vecchia","folder_id":"f-sub","folder_path":"Stock/matrimonio/Festa","assembly_ready":null}
		],"total":3,"next_cursor":""}`))
	}))
	defer srv.Close()
	t.Setenv("VELOX_BASE_URL", srv.URL)
	t.Setenv("VELOX_ADMIN_TOKEN", "test-token")

	code, out, errOut := capture(t, func() int {
		return run([]string{"stock", "inspect-folder", "f-root", "--recursive"})
	})
	if code != exitOK {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	for _, want := range []string{
		"video: 3 (certificati 1, non certificati 1, non indicizzati 1)",
		"Stock/matrimonio/Festa  video 2 (certificati 0, non certificati 1, non indicizzati 1)",
		"notready-1  off_gop_grid",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("search calls = %d, want 1", calls.Load())
	}
}

// TestClipsInspectFolderJSONEmitsPerFolderBuckets pins the machine-readable
// shape so a caller never has to parse the human report.
func TestClipsInspectFolderJSONEmitsPerFolderBuckets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[
			{"asset_id":"a","folder_id":"f-root","folder_path":"Stock","assembly_ready":true}
		],"total":1}`))
	}))
	defer srv.Close()
	t.Setenv("VELOX_BASE_URL", srv.URL)

	code, out, errOut := capture(t, func() int {
		return run([]string{"clips", "inspect-folder", "f-root", "--recursive", "--json"})
	})
	if code != exitOK {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	var payload struct {
		OK      bool `json:"ok"`
		Total   int  `json:"total"`
		Ready   int  `json:"ready"`
		Folders []struct {
			Path  string `json:"path"`
			Ready int    `json:"ready"`
		} `json:"folders"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if !payload.OK || payload.Total != 1 || payload.Ready != 1 || len(payload.Folders) != 1 || payload.Folders[0].Ready != 1 {
		t.Fatalf("payload = %#v", payload)
	}
}
