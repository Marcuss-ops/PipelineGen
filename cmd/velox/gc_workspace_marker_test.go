package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeMarker(t *testing.T, dir string, pid int, heartbeat time.Time) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"pid":          pid,
		"heartbeat_at": heartbeat.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, workspaceMarkerName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A dead PID is stale even when the tree has a fresh mtime: this is the
// workspace that blocked the GC from 2026-12-09 to the 97% disk alert.
func TestActiveWorkspaceIgnoresADeadPIDMarker(t *testing.T) {
	jobs := t.TempDir()
	stale := filepath.Join(jobs, "job_dead")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, stale, 999999, time.Now())
	if err := os.WriteFile(filepath.Join(stale, "recent.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := activeJobWorkspace(jobs, "job_", time.Now().Add(-24*time.Hour))
	if got != "" {
		t.Fatalf("activeJobWorkspace = %q, want empty for a dead PID", got)
	}
}

func TestActiveWorkspaceHonoursALiveHeartbeat(t *testing.T) {
	jobs := t.TempDir()
	live := filepath.Join(jobs, "job_live")
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, live, os.Getpid(), time.Now())
	got := activeJobWorkspace(jobs, "job_", time.Now().Add(-24*time.Hour))
	if got != "job_live" {
		t.Fatalf("activeJobWorkspace = %q, want job_live", got)
	}
}

func TestActiveWorkspaceTreatsAnOldHeartbeatAsStale(t *testing.T) {
	jobs := t.TempDir()
	old := filepath.Join(jobs, "job_old")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, old, os.Getpid(), time.Now().Add(-workspaceHeartbeatMaxAge-time.Minute))
	got := activeJobWorkspace(jobs, "job_", time.Now().Add(-24*time.Hour))
	if got != "" {
		t.Fatalf("activeJobWorkspace = %q, want empty for a stale heartbeat", got)
	}
}

// No marker keeps the historical mtime rule for older runners.
func TestActiveWorkspaceWithoutMarkerUsesMtime(t *testing.T) {
	jobs := t.TempDir()
	legacy := filepath.Join(jobs, "job_legacy")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	got := activeJobWorkspace(jobs, "job_", time.Now().Add(-24*time.Hour))
	if got != "job_legacy" {
		t.Fatalf("activeJobWorkspace = %q, want the recent legacy workspace", got)
	}
}
