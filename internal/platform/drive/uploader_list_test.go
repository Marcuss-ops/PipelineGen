package drive

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	driveapi "google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

func TestListFilesPaginatesAllPages(t *testing.T) {
	testListFilesPaginatesAllPages(t, false)
}

func TestListFilesWithAppPropertiesPaginatesAllPages(t *testing.T) {
	testListFilesPaginatesAllPages(t, true)
}

// Ticket 03: the stock-pool preflight validates the same subtree the remote
// Master can expand. The walk must include subfolders, visit each folder once
// and never loop on a folder that reappears as its own child.
func TestListFilesRecursiveWalksSubfoldersOnce(t *testing.T) {
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("q")
		requests[query]++
		switch query {
		case "'root' in parents and trashed=false":
			_, _ = fmt.Fprint(w, `{"files":[{"id":"root-video","name":"root.mp4","mimeType":"video/mp4"},{"id":"child","name":"child","mimeType":"application/vnd.google-apps.folder"},{"id":"root","name":"loop","mimeType":"application/vnd.google-apps.folder"}]}`)
		case "'child' in parents and trashed=false":
			_, _ = fmt.Fprint(w, `{"files":[{"id":"nested-video","name":"nested.mp4","mimeType":"video/mp4"},{"id":"grandchild","name":"grandchild","mimeType":"application/vnd.google-apps.folder"}]}`)
		case "'grandchild' in parents and trashed=false":
			_, _ = fmt.Fprint(w, `{"files":[{"id":"deep-video","name":"deep.mp4","mimeType":"video/mp4"}]}`)
		default:
			t.Errorf("unexpected query %q", query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	service, err := driveapi.NewService(context.Background(),
		option.WithEndpoint(server.URL+"/drive/v3/"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatal(err)
	}
	files, err := (&Uploader{Service: service}).ListFilesRecursive(context.Background(), "root")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("recursive files = %+v, want root, nested and deep", files)
	}
	if requests["'child' in parents and trashed=false"] != 1 {
		t.Fatalf("child folder listed %d times, want 1", requests["'child' in parents and trashed=false"])
	}
}

// Ticket 03 (2026-12-07): the stock-pool preflight and the final-job expansion
// walk the same library minutes apart. One snapshot must serve both, and an
// explicit invalidation (an ingest in this process) must make a new clip
// visible immediately instead of waiting for the TTL.
func TestListFilesRecursiveReusesTheStockSnapshotUntilInvalidated(t *testing.T) {
	var rootListings int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "'library' in parents and trashed=false" {
			t.Errorf("unexpected query %q", got)
			http.Error(w, "unexpected query", http.StatusBadRequest)
			return
		}
		rootListings++
		if rootListings == 1 {
			_, _ = fmt.Fprint(w, `{"files":[{"id":"clip-1","name":"one.mp4","mimeType":"video/mp4"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"files":[{"id":"clip-1","name":"one.mp4","mimeType":"video/mp4"},{"id":"clip-2","name":"two.mp4","mimeType":"video/mp4"}]}`)
	}))
	defer server.Close()

	service, err := driveapi.NewService(context.Background(),
		option.WithEndpoint(server.URL+"/drive/v3/"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatal(err)
	}
	uploader := &Uploader{Service: service}

	first, err := uploader.ListFilesRecursive(context.Background(), "library")
	if err != nil {
		t.Fatal(err)
	}
	second, err := uploader.ListFilesRecursive(context.Background(), "library")
	if err != nil {
		t.Fatal(err)
	}
	if rootListings != 1 {
		t.Fatalf("Drive listings = %d after two preflight/expansion reads, want 1", rootListings)
	}
	if len(first) != 1 || len(second) != 1 || second[0].ID != "clip-1" {
		t.Fatalf("snapshot = %+v / %+v, want the same single clip", first, second)
	}

	uploader.InvalidateStockListing("library")
	third, err := uploader.ListFilesRecursive(context.Background(), "library")
	if err != nil {
		t.Fatal(err)
	}
	if rootListings != 2 {
		t.Fatalf("Drive listings = %d after invalidation, want 2", rootListings)
	}
	if len(third) != 2 || third[1].ID != "clip-2" {
		t.Fatalf("refreshed snapshot = %+v, want the new clip", third)
	}
}

// Ticket 03 criterion 4: `admin ingest-stock-folder` runs in another process,
// so it cannot drop the server's in-memory snapshot. The on-disk marker must
// make the next read refetch, without waiting for the TTL and without
// invalidating a folder that did not change.
func TestListFilesRecursiveSeesAnOutOfProcessRefreshMarker(t *testing.T) {
	var rootListings int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "'library' in parents and trashed=false" {
			t.Errorf("unexpected query %q", got)
			http.Error(w, "unexpected query", http.StatusBadRequest)
			return
		}
		rootListings++
		if rootListings == 1 {
			_, _ = fmt.Fprint(w, `{"files":[{"id":"clip-1","name":"one.mp4","mimeType":"video/mp4"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"files":[{"id":"clip-1","name":"one.mp4","mimeType":"video/mp4"},{"id":"clip-2","name":"two.mp4","mimeType":"video/mp4"}]}`)
	}))
	defer server.Close()

	service, err := driveapi.NewService(context.Background(),
		option.WithEndpoint(server.URL+"/drive/v3/"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatal(err)
	}
	refreshDir := t.TempDir()
	uploader := &Uploader{Service: service}
	uploader.SetStockListingRefreshDir(refreshDir)

	if _, err := uploader.ListFilesRecursive(context.Background(), "library"); err != nil {
		t.Fatal(err)
	}
	if _, err := uploader.ListFilesRecursive(context.Background(), "library"); err != nil {
		t.Fatal(err)
	}
	if rootListings != 1 {
		t.Fatalf("Drive listings = %d before the marker, want 1", rootListings)
	}

	// A marker for a different folder must not refetch this one.
	time.Sleep(10 * time.Millisecond)
	if err := WriteStockListingRefreshMarker(refreshDir, "another-library"); err != nil {
		t.Fatal(err)
	}
	if _, err := uploader.ListFilesRecursive(context.Background(), "library"); err != nil {
		t.Fatal(err)
	}
	if rootListings != 1 {
		t.Fatalf("Drive listings = %d after a marker for another folder, want 1", rootListings)
	}

	time.Sleep(10 * time.Millisecond)
	if err := WriteStockListingRefreshMarker(refreshDir, "library"); err != nil {
		t.Fatal(err)
	}
	refreshed, err := uploader.ListFilesRecursive(context.Background(), "library")
	if err != nil {
		t.Fatal(err)
	}
	if rootListings != 2 {
		t.Fatalf("Drive listings = %d after the marker, want 2", rootListings)
	}
	if len(refreshed) != 2 || refreshed[1].ID != "clip-2" {
		t.Fatalf("refreshed snapshot = %+v, want the new clip", refreshed)
	}
}

func testListFilesPaginatesAllPages(t *testing.T, withAppProperties bool) {
	t.Helper()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got := r.URL.Query().Get("q"); got != "'folder-1' in parents and trashed=false" {
			t.Errorf("query = %q", got)
		}
		switch r.URL.Query().Get("pageToken") {
		case "":
			_, _ = fmt.Fprint(w, `{"nextPageToken":"page-2","files":[{"id":"file-1","name":"one.mp4","size":"11"}]}`)
		case "page-2":
			_, _ = fmt.Fprint(w, `{"files":[{"id":"file-2","name":"two.mp4","size":"22","appProperties":{"owner":"pipeline"}}]}`)
		default:
			t.Errorf("unexpected page token %q", r.URL.Query().Get("pageToken"))
			http.Error(w, "unexpected page token", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	service, err := driveapi.NewService(context.Background(),
		option.WithEndpoint(server.URL+"/drive/v3/"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatal(err)
	}
	uploader := &Uploader{Service: service}

	var files []DriveFileInfo
	if withAppProperties {
		files, err = uploader.ListFilesWithAppProperties(context.Background(), "folder-1")
	} else {
		files, err = uploader.ListFiles(context.Background(), "folder-1")
	}
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("Drive list requests = %d, want 2", requests)
	}
	if len(files) != 2 || files[0].ID != "file-1" || files[1].ID != "file-2" {
		t.Fatalf("files = %+v, want both pages in order", files)
	}
	if withAppProperties && files[1].AppProperties["owner"] != "pipeline" {
		t.Fatalf("second page app properties = %+v", files[1].AppProperties)
	}
	if !withAppProperties && len(files[1].AppProperties) != 0 {
		t.Fatalf("ListFiles unexpectedly retained app properties: %+v", files[1].AppProperties)
	}
}
