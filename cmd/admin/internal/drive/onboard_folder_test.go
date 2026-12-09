package drive

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

type folderListStub struct {
	files map[string][]drive.DriveFileInfo
}

func (s folderListStub) ListFiles(_ context.Context, parent string) ([]drive.DriveFileInfo, error) {
	return s.files[parent], nil
}

func TestListFolderVideosFiltersAndWalksRecursively(t *testing.T) {
	stub := folderListStub{files: map[string][]drive.DriveFileInfo{
		"root": {
			{ID: "clip-1", Name: "a.mp4", MimeType: "video/mp4"},
			{ID: "sub", Name: "sub", MimeType: "application/vnd.google-apps.folder"},
			{ID: "doc", Name: "notes.txt", MimeType: "text/plain"},
		},
		"sub": {{ID: "clip-2", Name: "b.mov", MimeType: "video/quicktime"}},
	}}
	files, err := listFolderVideos(context.Background(), stub, "root", true, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(files) != 2 || files[0].ID != "clip-1" || files[1].ID != "clip-2" {
		t.Fatalf("files = %+v, want clip-1 and clip-2", files)
	}

	flat, err := listFolderVideos(context.Background(), stub, "root", false, 10)
	if err != nil || len(flat) != 1 || flat[0].ID != "clip-1" {
		t.Fatalf("non-recursive = %+v (err %v), want only clip-1", flat, err)
	}
}

func TestListFolderVideosHonorsLimit(t *testing.T) {
	stub := folderListStub{files: map[string][]drive.DriveFileInfo{
		"root": {
			{ID: "clip-1", MimeType: "video/mp4"},
			{ID: "clip-2", MimeType: "video/mp4"},
		},
	}}
	files, err := listFolderVideos(context.Background(), stub, "root", false, 1)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v (err %v), want exactly one", files, err)
	}
}

func TestOnboardReportIsWrittenAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	report := &folderOnboardReport{FolderID: "folder-1", Project: "p"}
	report.add(folderOnboardFile{Location: folderOnboardLocation{DriveFileID: "a"}, Status: "indexed"})
	report.add(folderOnboardFile{Location: folderOnboardLocation{DriveFileID: "b"}, Status: "unchanged"})
	report.add(folderOnboardFile{Location: folderOnboardLocation{DriveFileID: "c"}, Status: "needs_normalization"})
	if err := report.write(path); err != nil {
		t.Fatalf("write: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		t.Fatalf("read report: %v", err)
	}
	var flat struct {
		Files []struct {
			DriveFileID string `json:"drive_file_id"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &flat); err != nil {
		t.Fatalf("report JSON: %v", err)
	}
	if len(flat.Files) != 3 || flat.Files[0].DriveFileID != "a" {
		t.Fatalf("report lost its flat drive_file_id shape: %s", raw)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, entry := range entries {
		if len(entry.Name()) > 9 && entry.Name()[:9] == ".onboard-" {
			t.Fatalf("temp report survived: %s", entry.Name())
		}
	}
	if report.Indexed != 1 || report.Unchanged != 1 || report.NeedsNormalization != 1 {
		t.Fatalf("counts = %+v", report)
	}
}
