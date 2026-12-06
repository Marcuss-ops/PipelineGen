package drive

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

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
