package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeAgedFile(t *testing.T, path string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("scratch"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

// TestCmdGCCleansEphemeralScratchOnly is Ticket 06's GC contract: every
// ephemeral directory is collected at 24h, while the durable CAS tree (entity
// images) and files younger than the cutoff are untouched.
func TestCmdGCCleansEphemeralScratchOnly(t *testing.T) {
	// Never let a test sweep the real shared /var/tmp tree.
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	fresh := time.Now().Add(-time.Hour)

	fragments := filepath.Join(dataDir, "final-job-fragments", "job-1")
	audio := filepath.Join(dataDir, "final-audio", "job-1.m4a")
	staging := filepath.Join(dataDir, "finalize-staging", "objects", "aa", "abc")
	tmp := filepath.Join(dataDir, "tmp", "old.tmp")
	cas := filepath.Join(dataDir, "cas", "ab", "abcdef")
	young := filepath.Join(dataDir, "tmp", "young.tmp")
	for _, path := range []string{fragments, audio, staging, tmp, cas} {
		writeAgedFile(t, path, old)
	}
	writeAgedFile(t, young, fresh)

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	for name, path := range map[string]string{
		"final-job-fragments": fragments,
		"final-audio":         audio,
		"finalize-staging":    staging,
		"tmp":                 tmp,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s: %s must have been collected (stat err=%v)", name, path, err)
		}
	}
	if _, err := os.Stat(cas); err != nil {
		t.Errorf("the CAS tree must be untouched without --include-cas: %v", err)
	}
	if _, err := os.Stat(young); err != nil {
		t.Errorf("a file younger than the cutoff must be kept: %v", err)
	}
}

// TestSweepGCDoesNotTouchUnprefixedFiles pins the /var/tmp scoping: the shared
// directory is only swept for files this pipeline named.
func TestSweepGCDoesNotTouchUnprefixedFiles(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	owned := filepath.Join(root, "pipelinegen-final-job.mp4")
	foreign := filepath.Join(root, "someone-elses-file.txt")
	writeAgedFile(t, owned, old)
	writeAgedFile(t, foreign, old)

	var entry gcTarget
	if err := sweepGC(root, "pipelinegen-final-", time.Now().Add(-24*time.Hour), true, &entry); err != nil {
		t.Fatalf("sweepGC: %v", err)
	}
	if _, err := os.Stat(owned); !os.IsNotExist(err) {
		t.Fatalf("the pipeline-owned file must be removed (stat err=%v)", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("an unprefixed file must be kept: %v", err)
	}
}
