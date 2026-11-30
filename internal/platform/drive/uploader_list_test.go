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
