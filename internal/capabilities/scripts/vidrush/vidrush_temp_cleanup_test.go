package vidrush

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempDownload(t *testing.T, tempRoot, pattern string) string {
	t.Helper()
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(tempRoot, pattern)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("downloaded bytes"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(file.Name()) })
	return file.Name()
}

func TestCleanupVidRushDownloadedTempArtifactRemovesPromotedDownload(t *testing.T) {
	root := t.TempDir()
	path := writeTempDownload(t, root, "vidrush-image-*")
	cleanupVidRushDownloadedTempArtifact(root, path, "/data/cas/ab/cd/abcdef")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stat = %v, want the promoted download to be removed", err)
	}
}

func TestCleanupVidRushDownloadedTempArtifactKeepsThePersistedPath(t *testing.T) {
	root := t.TempDir()
	path := writeTempDownload(t, root, "vidrush-image-*")
	cleanupVidRushDownloadedTempArtifact(root, path, path)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the persisted local path must survive cleanup: %v", err)
	}
}

func TestCleanupVidRushDownloadedTempArtifactIgnoresForeignFiles(t *testing.T) {
	root := t.TempDir()
	foreignRoot := t.TempDir()
	path := writeTempDownload(t, foreignRoot, "some-other-download-*")
	cleanupVidRushDownloadedTempArtifact(root, path, "")
	if filepath.Dir(path) == root {
		t.Fatal("fixture must live outside the configured root")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("a file the image provider does not own must not be removed: %v", err)
	}
}
