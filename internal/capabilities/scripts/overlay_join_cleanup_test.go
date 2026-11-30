package scriptgeneration

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupStaleFinalJoinRunsPreservesRecentAndRemovesOrphans(t *testing.T) {
	root := t.TempDir()
	joinRoot := filepath.Join(root, "pipelinegen-job-final")
	stale := filepath.Join(joinRoot, "run_abandoned")
	recent := filepath.Join(joinRoot, "run_resumable")
	for _, dir := range []string{stale, recent, filepath.Join(joinRoot, "not-owned")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := CleanupStaleFinalJoinRuns(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale run stat = %v, want removed", err)
	}
	for _, path := range []string{recent, filepath.Join(joinRoot, "not-owned")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("path %q should be preserved: %v", path, err)
		}
	}
}
