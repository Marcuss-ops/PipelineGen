package worker

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrepareWritesTheHeartbeatMarker(t *testing.T) {
	root := t.TempDir()
	workspace, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	base, err := workspace.Prepare("job_123")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(base, ".active.json"))
	if err != nil {
		t.Fatalf("marker missing: %v", err)
	}
	var marker struct {
		PID         int    `json:"pid"`
		JobID       string `json:"job_id"`
		HeartbeatAt string `json:"heartbeat_at"`
	}
	if err := json.Unmarshal(raw, &marker); err != nil {
		t.Fatalf("marker is not JSON: %v", err)
	}
	if marker.PID != os.Getpid() || marker.JobID != "job_123" {
		t.Fatalf("marker = %+v, want pid=%d job=job_123", marker, os.Getpid())
	}
	if _, err := time.Parse(time.RFC3339, marker.HeartbeatAt); err != nil {
		t.Fatalf("heartbeat_at %q is not RFC3339: %v", marker.HeartbeatAt, err)
	}
}

func TestHeartbeatStopDoesNotLeaveTheMarkerOpen(t *testing.T) {
	workspace, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Prepare("job_hb"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stop := workspace.StartHeartbeat(ctx, "job_hb")
	stop()
	cancel()
	// The marker must still exist after cleanup of the ticker: the job dir is
	// removed by Cleanup, not by the heartbeat.
	if _, err := os.Stat(filepath.Join(workspace.JobDir("job_hb"), ".active.json")); err != nil {
		t.Fatalf("marker disappeared after stop: %v", err)
	}
}
