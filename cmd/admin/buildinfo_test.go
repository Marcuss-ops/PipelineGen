package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestBuildRevisionFromReadsGoVCSStamps(t *testing.T) {
	rev := buildRevisionFrom(&debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "0123456789abcdef"},
		{Key: "vcs.modified", Value: "true"},
		{Key: "vcs.time", Value: "2026-12-11T09:00:00Z"},
	}})
	if !rev.Known || rev.Revision != "0123456789abcdef" || !rev.Modified || rev.Time == "" {
		t.Fatalf("revision = %+v, want the stamped revision/modified/time", rev)
	}
}

func TestBuildRevisionFromTreatsMissingVCSAsUnknown(t *testing.T) {
	if rev := buildRevisionFrom(&debug.BuildInfo{}); rev.Known {
		t.Fatalf("revision = %+v, want unknown without vcs.revision", rev)
	}
	if rev := buildRevisionFrom(nil); rev.Known {
		t.Fatalf("revision = %+v, want unknown for nil build info", rev)
	}
}

func TestStripRequireCleanConsumesTheTopLevelFlag(t *testing.T) {
	got, found := stripRequireClean([]string{"index-drive-clip", "--asset-id", "planner:1:0", "--require-clean"})
	if !found {
		t.Fatal("--require-clean was not detected")
	}
	want := []string{"index-drive-clip", "--asset-id", "planner:1:0"}
	if len(got) != len(want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("args = %v, want %v", got, want)
		}
	}
	if _, found := stripRequireClean([]string{"db-status"}); found {
		t.Fatal("the flag must not be invented")
	}
}

func TestCheckoutRevisionAtFindsRepositoryBesideBinary(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.invalid")
	run("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(root, "tracked"), []byte("test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "tracked")
	run("commit", "-qm", "fixture")
	wantCmd := exec.Command("git", "rev-parse", "HEAD")
	wantCmd.Dir = root
	wantBytes, err := wantCmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkoutRevisionAt(filepath.Join(root, "bin", "admin"))
	if err != nil {
		t.Fatalf("checkoutRevisionAt: %v", err)
	}
	if got != strings.TrimSpace(string(wantBytes)) {
		t.Fatalf("revision = %q, want %q", got, wantBytes)
	}
}
