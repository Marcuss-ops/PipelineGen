package drive

import (
	"strings"
	"testing"
)

// TestGuardCASPathRejectsOpsJobs pins ticket
// rossella-izzo-clips-20261212/05: an index run started from a job directory
// must not create a second content store under ops/jobs.
func TestGuardCASPathRejectsOpsJobs(t *testing.T) {
	for _, path := range []string{
		"/repo/refactored/ops/jobs/rossella_izzo_clips_20261212/data/cas/sha256",
		"/repo/ops/jobs",
	} {
		err := guardCASPath(path)
		if err == nil {
			t.Fatalf("%s accepted", path)
		}
		if !strings.Contains(err.Error(), "ops/jobs") {
			t.Fatalf("error does not name the guard: %v", err)
		}
	}
}

// TestGuardCASPathRejectsRelative keeps the content store absolute.
func TestGuardCASPathRejectsRelative(t *testing.T) {
	if err := guardCASPath("data/cas/sha256"); err == nil {
		t.Fatal("relative CAS path accepted")
	}
}

// TestGuardCASPathAcceptsCanonical is the control.
func TestGuardCASPathAcceptsCanonical(t *testing.T) {
	for _, path := range []string{
		"/repo/refactored/data/cas/sha256",
		"/var/lib/pipelinegen/data/cas/sha256",
	} {
		if err := guardCASPath(path); err != nil {
			t.Fatalf("%s rejected: %v", path, err)
		}
	}
}
