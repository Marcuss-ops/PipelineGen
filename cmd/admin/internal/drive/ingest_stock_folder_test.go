// cmd/admin/ingest_stock_folder_test.go — pure-function tests for the bulk
// stock ingest: the Drive-tree walk and the synthesized catalog manifest. The
// encode/upload/index runtime needs a live Drive, ffmpeg and the outbox, and is
// exercised by the command itself against a real library.

package drive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

type stubFolderTree map[string][]drive.DriveFileInfo

func (s stubFolderTree) list(_ context.Context, parentID string) ([]drive.DriveFileInfo, error) {
	files, ok := s[parentID]
	if !ok {
		return nil, errors.New("unexpected folder " + parentID)
	}
	return files, nil
}

func TestWalkStockFolderKeepsRelativePathsAndSkipsNonVideo(t *testing.T) {
	tree := stubFolderTree{
		"root": {
			{ID: "folder-a", Name: "lib-a", MimeType: "application/vnd.google-apps.folder"},
			{ID: "root-clip", Name: "root_clip.mp4", MimeType: "video/mp4"},
			{ID: "notes", Name: "notes.txt", MimeType: "text/plain"},
		},
		"folder-a": {
			{ID: "child-clip", Name: "child_clip.mp4", MimeType: "video/mp4"},
			{ID: "orphan", Name: "orphan.bin"},
		},
	}
	files, err := walkStockFolder(context.Background(), "root", tree.list)
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("files = %+v, want the two video files", files)
	}
	byID := map[string]stockFile{}
	for _, file := range files {
		byID[file.info.ID] = file
	}
	if got := byID["root-clip"]; got.relPath != "root_clip.mp4" || got.parentID != "root" {
		t.Fatalf("root clip = %+v", got)
	}
	if got := byID["child-clip"]; got.relPath != "lib-a/child_clip.mp4" || got.parentID != "folder-a" {
		t.Fatalf("nested clip = %+v", got)
	}
}

func TestWalkStockFolderRejectsNamesWithPathSeparators(t *testing.T) {
	tree := stubFolderTree{"root": {{ID: "x", Name: "../escape.mp4", MimeType: "video/mp4"}}}
	if _, err := walkStockFolder(context.Background(), "root", tree.list); err == nil || !strings.Contains(err.Error(), "path separator") {
		t.Fatalf("err = %v, want a path-separator rejection", err)
	}
}

func TestWalkStockFolderStopsAtTheDepthCeiling(t *testing.T) {
	folder := func(id string) drive.DriveFileInfo {
		return drive.DriveFileInfo{ID: id, Name: id, MimeType: "application/vnd.google-apps.folder"}
	}
	tree := stubFolderTree{}
	prev := "root"
	for _, id := range []string{"d1", "d2", "d3", "d4", "d5", "d6", "d7", "d8"} {
		tree[prev] = []drive.DriveFileInfo{folder(id)}
		prev = id
	}
	if _, err := walkStockFolder(context.Background(), "root", tree.list); err == nil || !strings.Contains(err.Error(), "nesting exceeds") {
		t.Fatalf("err = %v, want a nesting rejection", err)
	}
}

func TestManifestForDescribesTheDriveLocation(t *testing.T) {
	cfg := &config.Config{}
	cfg.Storage.MediaDir = "media"
	ing := &stockFolderIngest{
		cfg: cfg,
		opts: stockFolderOptions{
			folderID:    "folder-root",
			localSubdir: "stock",
			category:    "stock",
			group:       "albano",
			source:      "clip_drive",
			tags:        []string{"Al Bano"},
		},
	}
	file := stockFile{
		info:     drive.DriveFileInfo{ID: "drive-1", Name: "5mi4ZM_kKPU_main_02_part01.mp4", MimeType: "video/mp4"},
		relPath:  "5mi4ZM_kKPU/5mi4ZM_kKPU_main_02_part01.mp4",
		parentID: "folder-lib",
	}
	manifest := ing.manifestFor(file)
	if err := manifest.Validate(); err != nil {
		t.Fatalf("synthesized manifest is invalid: %v", err)
	}
	if manifest.Name != "5mi4ZM kKPU main 02 part01" {
		t.Fatalf("name = %q", manifest.Name)
	}
	if manifest.FolderID != "folder-lib" || manifest.FolderPath != "5mi4ZM_kKPU" {
		t.Fatalf("folder placement = %q/%q, want folder-lib/5mi4ZM_kKPU", manifest.FolderID, manifest.FolderPath)
	}
	if manifest.LocalSubdir != filepath.Join("stock", "5mi4ZM_kKPU") {
		t.Fatalf("local_subdir = %q, want the library subfolder preserved", manifest.LocalSubdir)
	}
	if !strings.Contains(manifest.Description, "folder-root") || !strings.Contains(manifest.Description, file.relPath) {
		t.Fatalf("description = %q, want the Drive path and folder", manifest.Description)
	}
	joined := strings.Join(manifest.Tags, ",")
	for _, want := range []string{"stock", "5mi4zm kkpu", "al bano"} {
		if !strings.Contains(joined, want) {
			t.Errorf("tags %q missing %q", joined, want)
		}
	}
	if got, want := ing.localPath(file), cfg.Storage.FullPath(filepath.Join("media", "stock", file.info.ID, "5mi4ZM_kKPU", "5mi4ZM_kKPU_main_02_part01.mp4")); got != want {
		t.Fatalf("localPath = %q, want %q", got, want)
	}
}

func TestManifestForRootLevelFileUsesTheRootSubdir(t *testing.T) {
	ing := &stockFolderIngest{
		cfg:  &config.Config{},
		opts: stockFolderOptions{folderID: "f", localSubdir: "stock", category: "stock", group: "g", source: "clip_drive"},
	}
	manifest := ing.manifestFor(stockFile{info: drive.DriveFileInfo{ID: "d", Name: "clip.mp4"}})
	if manifest.LocalSubdir != "stock" {
		t.Fatalf("local_subdir = %q, want stock", manifest.LocalSubdir)
	}
	if manifest.FolderID != "f" || manifest.FolderPath != "" {
		t.Fatalf("root folder placement = %q/%q, want f/empty", manifest.FolderID, manifest.FolderPath)
	}
	if manifest.Group != "g" || manifest.Category != "stock" || manifest.Source != "clip_drive" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.Tags) == 0 {
		t.Fatal("root-level manifest has no tags; the indexer requires a non-empty list")
	}
}

func TestClipIdentityFromName(t *testing.T) {
	cases := map[string]string{
		"yt_-tovqVj6Wuc_124_180_v1_galileo-bellarmino-e-il-cannocchiale-rif.mp4": "yt_-tovqVj6Wuc_124_180_v1",
		"yt_ABCDEFGHIJK_0_29_v2_slug.mp4":                                        "yt_ABCDEFGHIJK_0_29_v2",
		"clip_08.mp4":                                                            "",
		"hook_01.mp4":                                                            "",
		"yt_short_1_2_v1_x.mp4":                                                  "",
		"":                                                                       "",
	}
	for name, want := range cases {
		if got := clipIdentityFromName(name); got != want {
			t.Errorf("clipIdentityFromName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseStockNormalizeModeDefaultsToDerivedAndReservesInplace(t *testing.T) {
	cases := []struct {
		name          string
		raw           string
		legacySet     bool
		legacyNorm    bool
		allowInplace  bool
		wantMode      string
		wantErrSubstr string
	}{
		{name: "default", raw: "derived", wantMode: "derived"},
		{name: "legacy disable", raw: "derived", legacySet: true, legacyNorm: false, wantMode: "off"},
		{name: "inplace refused", raw: "inplace", wantErrSubstr: "allow-inplace-overwrite"},
		{name: "inplace acknowledged", raw: "inplace", allowInplace: true, wantMode: "inplace"},
		{name: "off", raw: "off", wantMode: "off"},
		{name: "invalid", raw: "overwrite", wantErrSubstr: "derived, inplace or off"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStockNormalizeMode(tc.raw, tc.legacySet, tc.legacyNorm, tc.allowInplace)
			if tc.wantErrSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrSubstr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErrSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got != tc.wantMode {
				t.Fatalf("mode = %q, want %q", got, tc.wantMode)
			}
		})
	}
}

type fakeStockUploader struct {
	commands []delivery.AdminUploadCommand
	result   *delivery.PublishResult
	err      error
}

func (f *fakeStockUploader) Publish(_ context.Context, cmd delivery.AdminUploadCommand) (*delivery.PublishResult, error) {
	f.commands = append(f.commands, cmd)
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeStockFolderCreator struct {
	name     string
	parentID string
	id       string
}

func (f *fakeStockFolderCreator) GetOrCreateFolder(_ context.Context, name, parentID string) (string, error) {
	f.name = name
	f.parentID = parentID
	return f.id, nil
}

func TestPublishDerivedCreatesNewFileAndNeverOverwritesOriginal(t *testing.T) {
	dir := t.TempDir()
	tempPath := filepath.Join(dir, "normalized.mp4")
	if err := os.WriteFile(tempPath, []byte("assembly-ready bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	uploader := &fakeStockUploader{result: &delivery.PublishResult{FileID: "derived-drive-id"}}
	folders := &fakeStockFolderCreator{id: "normalized-folder-id"}
	ing := &stockFolderIngest{
		upload:        uploader,
		folderCreator: folders,
		opts:          stockFolderOptions{folderID: "root-folder"},
	}
	original := stockFile{
		info:     drive.DriveFileInfo{ID: "original-drive-id", Name: "raw clip.mp4", MimeType: "video/mp4"},
		relPath:  "sub/raw clip.mp4",
		parentID: "source-folder-id",
	}
	derived, err := ing.publishDerived(context.Background(), original, tempPath)
	if err != nil {
		t.Fatalf("publishDerived: %v", err)
	}
	if folders.name != "_normalized" || folders.parentID != "source-folder-id" {
		t.Fatalf("folder lookup = %s under %s, want _normalized under source-folder-id", folders.name, folders.parentID)
	}
	if len(uploader.commands) != 1 {
		t.Fatalf("upload calls = %d, want 1", len(uploader.commands))
	}
	cmd := uploader.commands[0]
	if cmd.TargetFileID != "" {
		t.Fatalf("derived upload set TargetFileID=%q; original must never be overwritten", cmd.TargetFileID)
	}
	if cmd.FolderID != "normalized-folder-id" {
		t.Fatalf("upload folder = %q, want normalized-folder-id", cmd.FolderID)
	}
	if cmd.Filename == original.info.Name || !strings.Contains(cmd.Filename, "_normalized_") {
		t.Fatalf("derived filename = %q, want a distinct normalized name", cmd.Filename)
	}
	if cmd.ConflictPolicy != delivery.ConflictSkip {
		t.Fatalf("conflict policy = %v, want ConflictSkip", cmd.ConflictPolicy)
	}
	if derived.info.ID != "derived-drive-id" || derived.sourceDriveID != "original-drive-id" || derived.parentID != "normalized-folder-id" {
		t.Fatalf("derived file = %+v", derived)
	}
	if derived.relPath != filepath.ToSlash(filepath.Join("sub", "_normalized", cmd.Filename)) {
		t.Fatalf("derived relPath = %q", derived.relPath)
	}
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("original working file disappeared: %v", err)
	}
}

func TestManifestForDerivedRegistersSourceAndCopyEligible(t *testing.T) {
	ing := &stockFolderIngest{
		cfg:  &config.Config{},
		opts: stockFolderOptions{folderID: "root", localSubdir: "stock", category: "stock", group: "g", source: "clip_drive"},
	}
	derived := stockFile{
		info:          drive.DriveFileInfo{ID: "derived-1", Name: "raw_normalized_orig1_deadbeef.mp4", MimeType: "video/mp4"},
		relPath:       "_normalized/raw_normalized_orig1_deadbeef.mp4",
		parentID:      "normalized-folder",
		sourceDriveID: "original-1",
		normalizedSHA: strings.Repeat("a", 64),
	}
	manifest := ing.manifestFor(derived)
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	for key, want := range map[string]string{
		derivedMetadataSourceAssetID:     "original-1",
		derivedMetadataSourceDriveFileID: "original-1",
		derivedMetadataNormalizationMode: "derived",
		derivedMetadataCopyEligible:      "true",
	} {
		if got := manifest.Metadata[key]; got != want {
			t.Errorf("metadata[%q] = %q, want %q", key, got, want)
		}
	}
	if !strings.Contains(strings.Join(manifest.Tags, ","), "normalized") {
		t.Fatalf("tags = %v, want normalized", manifest.Tags)
	}
}

func TestIsStockVideoInfoMatchesThePoolGate(t *testing.T) {
	if !isStockVideoInfo(drive.DriveFileInfo{Name: "a.MP4"}) {
		t.Fatal("uppercase .MP4 must be a stock candidate")
	}
	if !isStockVideoInfo(drive.DriveFileInfo{Name: "noext", MimeType: "video/quicktime"}) {
		t.Fatal("video MIME type must be a stock candidate")
	}
	if isStockVideoInfo(drive.DriveFileInfo{Name: "notes.txt", MimeType: "text/plain"}) {
		t.Fatal("text file was treated as a stock candidate")
	}
}
